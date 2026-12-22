package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TASK-68.4: fixes after the audit - panel headers, reader upload limits,
// shared plugin import, number parser, redirects with the admin token.

func checkSecurityHeaders(t *testing.T, name string, h http.Header) {
	t.Helper()
	for k, want := range map[string]string{
		"X-Frame-Options":         "DENY",
		"Content-Security-Policy": "frame-ancestors 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
	} {
		if got := h.Values(k); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %s = %q, chcę dokładnie [%q]", name, k, got, want)
		}
	}
}

func TestSecurityHeadersDesktopAndServe(t *testing.T) {
	dk := newTestDesktop(t)
	panel := newHTTPServer(guard(DesktopPort, dk.Routes())).Handler
	host := fmt.Sprintf("127.0.0.1:%d", DesktopPort)
	for _, c := range []struct {
		name, path string
		hdr        bool
		want       int
	}{
		{"panel: statyk", "/", false, 200},
		{"panel: app.js", "/app.js", false, 200},
		{"panel: /api", "/api/local/config", true, 200},
		{"panel: /api/admin", "/api/admin/state", true, 200},
		{"panel: odmowa guard()", "/api/local/config", false, 403},
	} {
		req := httptest.NewRequest("GET", c.path, nil)
		req.Host = host
		if c.hdr {
			req.Header.Set(guardHeader, "1")
		}
		rec := httptest.NewRecorder()
		panel.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s → %d, chcę %d", c.name, rec.Code, c.want)
		}
		checkSecurityHeaders(t, c.name, rec.Header())
	}
	// reader listener in desktop mode
	dev := newHTTPServer(dk.devMux).Handler
	rec := httptest.NewRecorder()
	dev.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/ping", nil))
	checkSecurityHeaders(t, "czytniki: ping", rec.Header())

	// koligilo serve
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := newHTTPServer((&Server{st: st}).Routes()).Handler
	for _, c := range []struct {
		path string
		want int
	}{{"/", 200}, {"/style.css", 200}, {"/api/v1/ping", 200}, {"/api/admin/state", 401}, {"/api/v1/sync", 401}} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest("GET", c.path, nil))
		if rec.Code != c.want {
			t.Errorf("serve %s → %d, chcę %d", c.path, rec.Code, c.want)
		}
		checkSecurityHeaders(t, "serve "+c.path, rec.Header())
	}
}

// "Mój serwer": the proxy does not duplicate headers that the remote server also sets.
func TestSecurityHeadersProxyNotDuplicated(t *testing.T) {
	dk := newTestDesktop(t)
	st, admin, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	up := httptest.NewServer(newHTTPServer((&Server{st: st}).Routes()).Handler)
	t.Cleanup(up.Close)
	dk.update(func(c *LocalConfig) { c.Mode, c.Server, c.AdminToken = ModeRemote, up.URL, admin })
	req := httptest.NewRequest("GET", "/api/admin/state", nil)
	req.Host = fmt.Sprintf("127.0.0.1:%d", DesktopPort)
	req.Header.Set(guardHeader, "1")
	rec := httptest.NewRecorder()
	newHTTPServer(guard(DesktopPort, dk.Routes())).Handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("proxy → %d %s", rec.Code, rec.Body.String())
	}
	checkSecurityHeaders(t, "proxy", rec.Header())
}

// guard(): /api/* loaded in a frame or as an object is someone else's page.
func TestGuardRejectsFramedAPI(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	g := guard(47497, ok)
	for dest, want := range map[string]int{"iframe": 403, "frame": 403, "embed": 403, "object": 403, "empty": 200, "": 200} {
		req := httptest.NewRequest("GET", "/api/local/config", nil)
		req.Host = "127.0.0.1:47497"
		req.Header.Set(guardHeader, "1")
		if dest != "" {
			req.Header.Set("Sec-Fetch-Dest", dest)
		}
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Sec-Fetch-Dest=%q → %d, chcę %d", dest, rec.Code, want)
		}
	}
	// the browser will block static files in a frame anyway (frame-ancestors) - guard lets them through
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = "127.0.0.1:47497"
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("statyk z Sec-Fetch-Dest=iframe → %d", rec.Code)
	}
}

// Limits for plugins from readers waiting for approval: per reader and globally;
// the panel can still add, and a rejected upload leaves no file.
func TestDevicePluginUploadLimits(t *testing.T) {
	e := newPluginEnv(t)
	var toks []string
	for i := 0; i < 4; i++ {
		_, tok, err := e.s.st.Provision(fmt.Sprintf("Czytnik %d", i), "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		toks = append(toks, tok)
	}
	n := 0
	next := func() []byte { n++; return goodZip(t, fmt.Sprintf("p%03d.koplugin", n)) }
	var first string
	for i := 0; i < devPendingPluginsMax; i++ {
		c, out := e.deviceUpload(toks[0], next())
		if c != 200 {
			t.Fatalf("wysyłka %d: %d %v", i, c, out)
		}
		if i == 0 {
			first = out["plugin"].(map[string]any)["sha256"].(string)
		}
	}
	c, out := e.deviceUpload(toks[0], next())
	if c != 429 || !strings.Contains(fmt.Sprint(out["error"]), "z tego czytnika") {
		t.Fatalf("ponad limit czytnika: %d %v, chcę 429", c, out)
	}
	// the same content a second time is nothing new - no 429
	if c, out := e.deviceUpload(toks[0], goodZip(t, "p001.koplugin")); c != 200 {
		t.Errorf("powtórka tej samej wersji: %d %v", c, out)
	}
	// other readers reach the global limit
	for _, tok := range toks[1:3] {
		for i := 0; i < devPendingPluginsMax; i++ {
			if c, out := e.deviceUpload(tok, next()); c != 200 {
				t.Fatalf("drugi/trzeci czytnik: %d %v", c, out)
			}
		}
	}
	c, out = e.deviceUpload(toks[3], next())
	if c != 429 || !strings.Contains(fmt.Sprint(out["error"]), "z czytników") {
		t.Fatalf("ponad limit globalny: %d %v, chcę 429", c, out)
	}
	// the panel and gallery are not blocked by those waiting from readers
	e.uploadOK(goodZip(t, "zpanelu.koplugin"))
	// approval frees a slot for that reader
	if c, _ := e.jsonDo(e.admin, "POST", "/api/admin/plugins/"+first+"/approve", nil); c != 200 {
		t.Fatalf("akceptacja: %d", c)
	}
	if c, out := e.deviceUpload(toks[0], next()); c != 200 {
		t.Errorf("po akceptacji: %d %v", c, out)
	}
	// rejected uploads left no files in the store
	ents, _ := os.ReadDir(e.s.st.pluginDir())
	if len(ents) != len(e.s.st.ListPlugins()) {
		t.Errorf("plików %d, wersji %d — odrzucona wysyłka zostawiła plik", len(ents), len(e.s.st.ListPlugins()))
	}
	// size limit
	e.s.st.mu.Lock()
	err := e.s.st.checkPendingPluginsLocked("nowy", devPendingPluginBytesMax+1)
	e.s.st.mu.Unlock()
	var lim *errUploadLimit
	if !errors.As(err, &lim) {
		t.Errorf("rozmiar ponad limit czytnika: %v", err)
	}
}

// Entries from before the Dev field count toward the reader by the trailing "(ID)" in SourceRef.
func TestFromDeviceLegacyRef(t *testing.T) {
	if !fromDevice("", "Kobo (abc123)", "abc123") || fromDevice("", "Kobo (abc1234)", "abc123") ||
		!fromDevice("abc123", "", "abc123") || fromDevice("inny", "Kobo (abc123)", "abc123") || fromDevice("", "x ()", "") {
		t.Error("fromDevice")
	}
}

func TestDeviceFontUploadLimits(t *testing.T) {
	e := newPluginEnv(t)
	var toks []string
	for i := 0; i < 4; i++ {
		_, tok, _ := e.s.st.Provision(fmt.Sprintf("Czytnik %d", i), "", "", "")
		toks = append(toks, tok)
	}
	n := 0
	post := func(tok string) (int, map[string]any) {
		n++
		rec := e.do(tok, "POST", fmt.Sprintf("/api/v1/fonts?file=F%03d.otf", n), bytes.NewReader(fakeFont("OTTO", byte(n))), "application/octet-stream")
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	for i := 0; i < devPendingFontsMax; i++ {
		if c, out := post(toks[0]); c != 200 {
			t.Fatalf("czcionka %d: %d %v", i, c, out)
		}
	}
	if c, out := post(toks[0]); c != 429 {
		t.Fatalf("ponad limit czytnika: %d %v, chcę 429", c, out)
	}
	for _, tok := range toks[1:3] {
		for i := 0; i < devPendingFontsMax; i++ {
			if c, out := post(tok); c != 200 {
				t.Fatalf("kolejny czytnik: %d %v", c, out)
			}
		}
	}
	if c, out := post(toks[3]); c != 429 {
		t.Fatalf("ponad limit globalny: %d %v, chcę 429", c, out)
	}
	// the panel can still add
	e.fontOK("ZPanelu.otf", fakeFont("OTTO", 250))
	ents, _ := os.ReadDir(e.s.st.fontDir())
	if len(ents) != len(e.s.st.ListFonts()) {
		t.Errorf("plików %d, czcionek %d — odrzucona wysyłka zostawiła plik", len(ents), len(e.s.st.ListFonts()))
	}
}

// fontMaxCount counts only approved ones: those waiting from a reader do not block the panel,
// and a full store of approved ones does not block (separately limited) uploads from a reader.
func TestFontMaxCountOnlyApproved(t *testing.T) {
	e := newPluginEnv(t)
	_, tok, _ := e.s.st.Provision("Kobo", "", "", "")
	e.s.st.mu.Lock()
	for i := 0; i < fontMaxCount; i++ {
		sha := fmt.Sprintf("%064x", i)
		e.s.st.S.Fonts[sha] = &FontFile{SHA256: sha, File: fmt.Sprintf("X%03d.ttf", i), Approved: true, Added: time.Now()}
	}
	e.s.st.mu.Unlock()
	if c, _ := e.fontUpload("Nowa.otf", fakeFont("OTTO", 1)); c != 400 {
		t.Errorf("panel przy %d zaakceptowanych: %d, chcę 400", fontMaxCount, c)
	}
	rec := e.do(tok, "POST", "/api/v1/fonts?file=Moja.otf", bytes.NewReader(fakeFont("OTTO", 2)), "application/octet-stream")
	if rec.Code != 200 {
		t.Errorf("czytnik przy pełnym magazynie zaakceptowanych: %d %s", rec.Code, rec.Body.String())
	}
}

// ReportPlugins: directories and checksums from the reader are validated, not trimmed.
func TestReportPluginsValidatesDirAndSHA(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Device{}
	good := strings.Repeat("ab", 32)
	rep := &PluginReport{Installed: []InstalledPlugin{
		{Dir: "dobra.koplugin", SHA256: good, Managed: true},
		{Dir: "ze spacja.koplugin", SHA256: "zzz"},
		{Dir: "../zla.koplugin"},
		{Dir: "a/b.koplugin"},
		{Dir: `a\b.koplugin`},
		{Dir: ".koligilo-new-x.koplugin"},
		{Dir: "nowa\nlinia.koplugin"},
		{Dir: "bez-sufiksu"},
		{Dir: strings.Repeat("d", 90) + ".koplugin"},
	}, Results: []PluginResult{
		{Dir: "*", Action: "install", Status: "error", Error: "plan"},
		{Dir: "dobra.koplugin", SHA256: "krotki", Status: "ok"},
		{Dir: "../x.koplugin", Status: "ok"},
	}}
	if err := st.ReportPlugins(d, rep); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range d.PluginInventory {
		got[p.Dir] = p.SHA256
	}
	if want := map[string]string{"dobra.koplugin": good, "ze spacja.koplugin": ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("inwentarz = %v, chcę %v", got, want)
	}
	res := map[string]string{}
	for _, r := range d.PluginResults {
		res[r.Dir] = r.SHA256
	}
	if want := map[string]string{"*": "", "dobra.koplugin": ""}; !reflect.DeepEqual(res, want) {
		t.Errorf("wyniki = %v, chcę %v", res, want)
	}
}

// Export -> import carries shared plugins (only approved versions that
// arrived in the archive) and repairs devices with `"groups": null`.
func TestImportKeepsSharedPluginsAndFillsMaps(t *testing.T) {
	e := newPluginEnv(t)
	foo := e.uploadOK(goodZip(t, "foo.koplugin"))["sha256"].(string)
	src := e.s.st
	d, _, _ := src.Provision("Kobo", "", "", "")
	baz, err := src.AddPlugin(goodZip(t, "baz.koplugin"), SrcDevice, d.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.SetSharedPlugins(map[string]string{"foo.koplugin": foo}); err != nil {
		t.Fatal(err)
	}
	src.mu.Lock()
	// a hand-broken list (e.g. an edited archive): unapproved, unknown, bad directory
	src.S.SharedPlugins["baz.koplugin"] = baz.SHA256
	src.S.SharedPlugins["duch.koplugin"] = strings.Repeat("0", 64)
	src.S.SharedPlugins["inny.koplugin"] = foo
	src.S.Devices[d.ID].Groups = nil
	src.S.Devices["pusty"] = nil
	src.mu.Unlock()

	var buf bytes.Buffer
	if err := ExportArchive(src, &buf); err != nil {
		t.Fatal(err)
	}
	dst, _, _ := OpenStore(t.TempDir())
	if _, err := ImportArchive(dst, nil, &buf, false); err != nil {
		t.Fatal(err)
	}
	if got := dst.SharedPluginList(); !reflect.DeepEqual(got, map[string]string{"foo.koplugin": foo}) {
		t.Errorf("wtyczki wspólne po imporcie: %v", got)
	}
	if _, ok := dst.S.Devices["pusty"]; ok {
		t.Error("wpis null w urządzeniach przetrwał import")
	}
	if err := dst.SetGroup(d.ID, Catalog[0].ID, true); err != nil {
		t.Errorf("SetGroup po imporcie: %v", err)
	}
	// a new reader on the target gets the shared plugins
	nd, _, _ := dst.Provision("Kindle", "", "", "")
	if got := dst.S.Devices[nd.ID].Plugins; !reflect.DeepEqual(got, map[string]string{"foo.koplugin": foo}) {
		t.Errorf("nowy czytnik na celu: %v", got)
	}
	// the state saved on disk has the list too
	dst.Close()
	again, _, err := OpenStore(dst.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if got := again.SharedPluginList(); !reflect.DeepEqual(got, map[string]string{"foo.koplugin": foo}) {
		t.Errorf("wtyczki wspólne po ponownym otwarciu: %v", got)
	}
}

// decodeLua accepts numbers exactly like Sync.deserialize (pattern
// `^-?%d+%.?%d*[eE]?[-+]?%d*` + tonumber), without infinity and NaN.
func TestDecodeLuaNumbersMatchPlugin(t *testing.T) {
	for in, want := range map[string]float64{
		"1": 1, "-1": -1, "1.5": 1.5, "-3": -3, "1e+20": 1e20, "1E5": 1e5, "1e-3": 1e-3,
		"1.": 1, "1.e5": 1e5, "007": 7, "0": 0, "-0.25": -0.25,
	} {
		v, err := decodeLua(in)
		if err != nil || v != want {
			t.Errorf("decodeLua(%q) = %v, %v; chcę %v", in, v, err, want)
		}
	}
	for _, in := range []string{
		"+1", ".5", "-.5", "+.5", "-", "--1", "1e", "1e+", "1-", "1+5", "1.5.5", "1e999", "-1e999", "1e309",
		"0x10", "inf", "nan", "1_000", `{["a"]=.5}`, `{["a"]=+1}`, `{[+1]=1}`, `{["a"]=1e999}`,
	} {
		if v, err := decodeLua(in); err == nil {
			t.Errorf("decodeLua(%q) przyjął %v", in, v)
		}
	}
}

// Requests with the admin token do not follow redirects: the token does not
// reach the target address, and the human gets a message with the address.
func TestAdminRequestsDoNotFollowRedirects(t *testing.T) {
	var leaked atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			leaked.Add(1)
		}
		w.WriteHeader(200)
		w.Write([]byte(`{"koligilo":"x","device":{"id":"x"},"token":"x"}`))
	}))
	t.Cleanup(target.Close)
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/ping" {
			w.Write([]byte(`{"koligilo":"x"}`))
			return
		}
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redir.Close)

	if err := checkServer(redir.URL, "kol-tajny"); err == nil || !strings.Contains(err.Error(), "przekierowuje na "+target.URL+" —") {
		t.Errorf("checkServer: %v", err)
	}
	resp, err := remoteDo("POST", redir.URL, "kol-tajny", "/api/admin/import?replace=1", "application/gzip", strings.NewReader("x"))
	if err == nil || resp != nil || !strings.Contains(err.Error(), "przekierowuje na "+target.URL+" —") {
		t.Errorf("remoteDo: %v %v", resp, err)
	}
	if _, _, err := provision(LocalConfig{Server: redir.URL, AdminToken: "kol-tajny"}, Reader{Label: "Kobo"}); err == nil || !strings.Contains(err.Error(), "przekierowuje") {
		t.Errorf("provision: %v", err)
	}
	forget(LocalConfig{Server: redir.URL, AdminToken: "kol-tajny"}, "abc")
	if n := leaked.Load(); n != 0 {
		t.Errorf("token administratora trafił pod adres przekierowania %d razy", n)
	}

	// address typed without https, the server already redirects on the ping -> an address hint
	httpOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://koligilo.example"+r.URL.Path, http.StatusMovedPermanently)
	}))
	t.Cleanup(httpOnly.Close)
	if err := checkServer(httpOnly.URL, "kol-tajny"); err == nil || !strings.Contains(err.Error(), "przekierowuje na https://koligilo.example —") {
		t.Errorf("checkServer (przekierowanie pingu): %v", err)
	}
	// the English panel gets a translated message
	if got := tr("en", "serwer przekierowuje na https://x — wpisz w panelu ten adres serwera"); !strings.HasPrefix(got, "The server redirects to https://x") {
		t.Errorf("tłumaczenie: %q", got)
	}
}
