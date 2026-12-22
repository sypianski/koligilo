package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TASK-76: checking for new app versions and downloading after acceptance.
// No real network anywhere: GitHub is faked by httptest.

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		nw, cur string
		want    bool
	}{
		{"0.11.2", "0.11.1", true},
		{"0.12.0", "0.11.9", true},
		{"1.0.0", "0.99.99", true},
		{"0.11.1", "0.11.1", false},
		{"0.11.0", "0.11.1", false}, // no downgrade
		{"0.9.0", "0.11.1", false},  // numeric comparison, not textual
		{"0.10.0", "0.9.9", true},
		{"v0.12.0", "0.11.1", false}, // "v" is stripped by parseRelease, here it is an unrecognized number
		{"0.12", "0.11.1", false},
		{"0.12.0-beta", "0.11.1", false},
		{"", "0.11.1", false},
		{"0.12.0", "dev", false},
	}
	for _, c := range cases {
		if got := versionNewer(c.nw, c.cur); got != c.want {
			t.Errorf("versionNewer(%q, %q) = %v, chcę %v", c.nw, c.cur, got, c.want)
		}
	}
}

// TASK-98: beta channel - numbering X.Y.Z-beta.N.
func TestVersionNewerBeta(t *testing.T) {
	cases := []struct {
		nw, cur string
		want    bool
	}{
		{"0.14.0-beta.2", "0.14.0-beta.1", true},
		{"0.14.0-beta.10", "0.14.0-beta.9", true}, // numerically, not textually
		{"0.14.0-beta.1", "0.14.0-beta.2", false},
		{"0.14.0-beta.1", "0.14.0-beta.1", false},
		{"0.14.0", "0.14.0-beta.3", true}, // stable is newer than its own beta
		{"0.14.0-beta.3", "0.14.0", false},
		{"0.14.0-beta.1", "0.13.9", true},
		{"0.13.9", "0.14.0-beta.1", false},
		{"0.14.1-beta.1", "0.14.0", true},
		{"0.14.0-beta.0", "0.13.0", false}, // beta.0 does not exist
		{"0.14.0-beta", "0.13.0", false},
		{"0.14.0-rc.1", "0.13.0", false},
		{"0.14.0-BETA.1", "0.13.0", false},
		{"0.14.0-beta.1.2", "0.13.0", false},
		{"0.14.0-beta.1234", "0.13.0", false},
	}
	for _, c := range cases {
		if got := versionNewer(c.nw, c.cur); got != c.want {
			t.Errorf("versionNewer(%q, %q) = %v, chcę %v", c.nw, c.cur, got, c.want)
		}
	}
}

func TestParseReleaseBeta(t *testing.T) {
	// stable channel: a tag with -beta.N is not a stable release, even without the prerelease flag
	for name, body := range map[string]string{
		"z flagą":   `{"tag_name":"v0.14.0-beta.1","prerelease":true}`,
		"bez flagi": `{"tag_name":"v0.14.0-beta.1","prerelease":false}`,
	} {
		if _, err := parseRelease([]byte(body)); err != errUpdNotStable {
			t.Errorf("%s: błąd %v, chcę errUpdNotStable", name, err)
		}
	}
	rel, err := parseReleaseAny([]byte(`{"tag_name":"v0.14.0-beta.1","prerelease":true}`))
	if err != nil || rel.Version != "0.14.0-beta.1" || !rel.Prerelease {
		t.Errorf("parseReleaseAny: %+v %v", rel, err)
	}
	// list: the highest number; drafts and odd tags skipped; stable wins over a beta of the same number
	list := `[
		{"tag_name":"v0.13.4","prerelease":false},
		{"tag_name":"v0.14.0-beta.1","prerelease":true},
		{"tag_name":"v0.14.0-beta.2","prerelease":true},
		{"tag_name":"v0.15.0-beta.1","prerelease":true,"draft":true},
		{"tag_name":"nightly","prerelease":true},
		{"tag_name":"v0.14.0-rc1","prerelease":true}]`
	got, err := parseReleaseList([]byte(list))
	if err != nil || got.Version != "0.14.0-beta.2" || !got.Prerelease {
		t.Errorf("lista: %+v %v", got, err)
	}
	got, err = parseReleaseList([]byte(`[{"tag_name":"v0.14.0-beta.3","prerelease":true},{"tag_name":"v0.14.0"}]`))
	if err != nil || got.Version != "0.14.0" || got.Prerelease {
		t.Errorf("stabilna ma wygrać z betą: %+v %v", got, err)
	}
	for name, body := range map[string]string{"pusta": `[]`, "nie lista": `{}`, "same szkice": `[{"tag_name":"v1.0.0","draft":true}]`, "śmieci": `<html>`} {
		if _, err := parseReleaseList([]byte(body)); err != errUpdFormat {
			t.Errorf("%s: błąd %v, chcę errUpdFormat", name, err)
		}
	}
}

func TestUpdaterBetaChannel(t *testing.T) {
	bin := []byte("beta-binarka")
	g := newFakeGitHub(t, releaseJSON("0.13.4"), map[string][]byte{"v0.14.0-beta.1/koligilo-linux-amd64": bin})
	g.list = `[` + releaseJSON("0.13.4") + `,{"tag_name":"v0.14.0-beta.1","prerelease":true,"body":"beta","assets":[` +
		assetJSON("koligilo-linux-amd64", len(bin), shaHex(bin)) + `]}]`
	up := g.updater(t, "0.13.3")
	ctx := context.Background()

	st := up.Status(ctx, true, true, false)
	if st.Channel != ChannelStable || st.Version != "0.13.4" || st.Prerelease {
		t.Fatalf("stabilny: %+v", st)
	}
	up.SetChannel(ChannelBeta)
	hits := g.apiHits.Load()
	st = up.Status(ctx, true, true, false)
	if g.apiHits.Load() != hits+1 {
		t.Error("zmiana kanału musi unieważnić cache (sprawdzenie od nowa)")
	}
	if st.Channel != ChannelBeta || st.Version != "0.14.0-beta.1" || !st.Prerelease || !st.Available {
		t.Fatalf("beta: %+v", st)
	}
	if !strings.HasSuffix(st.URL, "/v0.14.0-beta.1") {
		t.Errorf("adres strony wydania: %q", st.URL)
	}
	// downloading the beta: we build the file address ourselves from the tag
	if err := up.StartDownload("0.14.0-beta.1", false); err != nil {
		t.Fatal(err)
	}
	if d := waitDL(t, up); d.State != "done" || !strings.Contains(d.Path, "0.14.0-beta.1") {
		t.Fatalf("pobieranie bety: %+v", d)
	}
	// setting the same channel again does not clear the cache
	up.SetChannel(ChannelBeta)
	hits = g.apiHits.Load()
	up.Status(ctx, true, true, false)
	if g.apiHits.Load() != hits {
		t.Error("ten sam kanał nie powinien odpytywać GitHuba ponownie")
	}
	// back to stable: /releases/latest again
	up.SetChannel("cokolwiek") // unknown value = stable
	st = up.Status(ctx, true, true, false)
	if st.Channel != ChannelStable || st.Version != "0.13.4" || st.Prerelease {
		t.Errorf("powrót na stabilny: %+v", st)
	}
	// from beta to a stable with a higher number: the stable one is offered
	up2 := g.updater(t, "0.14.0-beta.1")
	if st := up2.Status(ctx, true, true, false); st.Available {
		t.Errorf("0.13.4 nie jest nowsza niż 0.14.0-beta.1: %+v", st)
	}
	g.release = releaseJSON("0.14.0")
	up3 := g.updater(t, "0.14.0-beta.1")
	if st := up3.Status(ctx, true, true, false); !st.Available || st.Version != "0.14.0" || st.Prerelease {
		t.Errorf("stabilna 0.14.0 po becie: %+v", st)
	}
}

func TestUpdateRoutesChannel(t *testing.T) {
	g := newFakeGitHub(t, releaseJSON("0.13.4"), nil)
	g.list = `[` + releaseJSON("0.13.4") + `,{"tag_name":"v0.14.0-beta.1","prerelease":true,"assets":[]}]`
	dk := newUpdDesktop(t, g)

	code, st := panelDo(t, dk, "GET", "/api/local/update", nil)
	if code != 200 || st["channel"] != "stable" || st["version"] != "0.13.4" {
		t.Fatalf("domyślnie stabilny: %d %v", code, st)
	}
	code, st = panelDo(t, dk, "POST", "/api/local/update/settings", map[string]any{"enabled": true, "channel": "beta"})
	if code != 200 || st["channel"] != "beta" || dk.get().UpdateChannel != ChannelBeta {
		t.Fatalf("ustawienie bety: %d %v", code, st)
	}
	b, _ := os.ReadFile(dk.path)
	if !strings.Contains(string(b), `"update_channel": "beta"`) {
		t.Errorf("config.json: %s", b)
	}
	code, st = panelDo(t, dk, "GET", "/api/local/update", nil)
	if code != 200 || st["version"] != "0.14.0-beta.1" || st["prerelease"] != true {
		t.Errorf("GET po przełączeniu: %d %v", code, st)
	}
	// an older panel without the channel field does not change the channel
	code, st = panelDo(t, dk, "POST", "/api/local/update/settings", map[string]any{"enabled": true})
	if code != 200 || dk.get().UpdateChannel != ChannelBeta || st["channel"] != "beta" {
		t.Errorf("brak pola channel zmienił kanał: %d %v", code, st)
	}
	// unknown value -> 400 and no change
	code, _ = panelDo(t, dk, "POST", "/api/local/update/settings", map[string]any{"enabled": true, "channel": "nightly"})
	if code != 400 || dk.get().UpdateChannel != ChannelBeta {
		t.Errorf("zły kanał: %d, %q", code, dk.get().UpdateChannel)
	}
	// "disconnect server" does not change the channel
	panelDo(t, dk, "POST", "/api/local/disconnect", nil)
	if dk.get().UpdateChannel != ChannelBeta {
		t.Error("disconnect zgubił kanał aktualizacji")
	}
	// going back to stable leaves no trace in the file
	code, st = panelDo(t, dk, "POST", "/api/local/update/settings", map[string]any{"enabled": true, "channel": "stable"})
	b, _ = os.ReadFile(dk.path)
	if code != 200 || st["channel"] != "stable" || strings.Contains(string(b), "update_channel") {
		t.Errorf("powrót na stabilny: %d %v %s", code, st, b)
	}
}

func TestUpdAssetFor(t *testing.T) {
	cases := []struct{ os, arch, asset, save string }{
		{"darwin", "arm64", "koligilo.dmg", "koligilo-1.2.3.dmg"},
		{"darwin", "amd64", "koligilo.dmg", "koligilo-1.2.3.dmg"},
		{"windows", "amd64", "koligilo-windows-amd64.exe", "koligilo-1.2.3-windows-amd64.exe"},
		{"linux", "amd64", "koligilo-linux-amd64", "koligilo-1.2.3-linux-amd64"},
		{"linux", "arm64", "koligilo-linux-arm64", "koligilo-1.2.3-linux-arm64"},
		{"windows", "arm64", "", ""},
		{"linux", "386", "", ""},
		{"freebsd", "amd64", "", ""},
	}
	for _, c := range cases {
		a, s := updAssetFor(c.os, c.arch, "1.2.3")
		if a != c.asset || s != c.save {
			t.Errorf("%s/%s → (%q, %q), chcę (%q, %q)", c.os, c.arch, a, s, c.asset, c.save)
		}
	}
}

func TestParseRelease(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	ok := `{"tag_name":"v0.12.0","body":"Nowości","draft":false,"prerelease":false,"assets":[
		{"name":"koligilo.dmg","size":10,"digest":"sha256:` + sum + `","browser_download_url":"https://evil.example/x"},
		{"name":"koligilo-linux-amd64","size":20,"digest":null},
		{"name":"../zly","size":1,"digest":""},
		{"name":"koligilo-windows-amd64.exe","size":30,"digest":"md5:abc"}]}`
	rel, err := parseRelease([]byte(ok))
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "0.12.0" || rel.Notes != "Nowości" {
		t.Errorf("wersja/notatki: %+v", rel)
	}
	if rel.Assets["koligilo.dmg"].SHA256 != sum || rel.Assets["koligilo.dmg"].Size != 10 {
		t.Errorf("digest dmg: %+v", rel.Assets["koligilo.dmg"])
	}
	if rel.Assets["koligilo-linux-amd64"].SHA256 != "" || rel.Assets["koligilo-windows-amd64.exe"].SHA256 != "" {
		t.Errorf("zły/pusty digest powinien dać pustą sumę: %+v", rel.Assets)
	}
	if _, bad := rel.Assets["../zly"]; bad {
		t.Error("nazwa ze ścieżką nie może trafić do listy plików")
	}

	for name, body := range map[string]string{
		"nie JSON":     `<html>`,
		"zły tag":      `{"tag_name":"latest","assets":[]}`,
		"tag z sufiks": `{"tag_name":"v0.12.0-rc1","assets":[]}`,
		"pusty":        `{}`,
	} {
		if _, err := parseRelease([]byte(body)); err != errUpdFormat {
			t.Errorf("%s: błąd %v, chcę errUpdFormat", name, err)
		}
	}
	for name, body := range map[string]string{
		"szkic":      `{"tag_name":"v0.12.0","draft":true}`,
		"prerelease": `{"tag_name":"v0.12.0","prerelease":true}`,
	} {
		if _, err := parseRelease([]byte(body)); err != errUpdNotStable {
			t.Errorf("%s: błąd %v, chcę errUpdNotStable", name, err)
		}
	}
	long := `{"tag_name":"v0.12.0","body":"` + strings.Repeat("x", 3*updMaxNotes) + `"}`
	if r, err := parseRelease([]byte(long)); err != nil || len([]rune(r.Notes)) != updMaxNotes {
		t.Errorf("notatki powinny być przycięte do %d znaków (err %v)", updMaxNotes, err)
	}
}

func TestParseSums(t *testing.T) {
	a, b := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	txt := a + "  koligilo.dmg\n" + strings.ToUpper(b) + " *koligilo-linux-amd64\nśmieci\n" + strings.Repeat("c", 10) + "  koligilo.exe\n"
	if got := parseSums(strings.NewReader(txt), "koligilo.dmg"); got != a {
		t.Errorf("dmg: %q", got)
	}
	if got := parseSums(strings.NewReader(txt), "koligilo-linux-amd64"); got != b {
		t.Errorf("linux (gwiazdka, wielkie litery): %q", got)
	}
	if got := parseSums(strings.NewReader(txt), "koligilo.exe"); got != "" {
		t.Errorf("zła suma nie może przejść: %q", got)
	}
	if got := parseSums(strings.NewReader(txt), "nie-ma"); got != "" {
		t.Errorf("brak wpisu: %q", got)
	}
}

// fakeGitHub: release API + release files on one test server.
type fakeGitHub struct {
	srv      *httptest.Server
	apiHits  atomic.Int32
	fileHits atomic.Int32
	release  string            // API response (/releases/latest)
	list     string            // release list response (beta channel)
	files    map[string][]byte // path -> content
	lastHdr  http.Header
}

func newFakeGitHub(t *testing.T, release string, files map[string][]byte) *fakeGitHub {
	t.Helper()
	g := &fakeGitHub{release: release, files: files}
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		g.apiHits.Add(1)
		g.lastHdr = r.Header.Clone()
		fmt.Fprint(w, g.release)
	})
	mux.HandleFunc("/list", func(w http.ResponseWriter, r *http.Request) {
		g.apiHits.Add(1)
		g.lastHdr = r.Header.Clone()
		fmt.Fprint(w, g.list)
	})
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) {
		g.fileHits.Add(1)
		b, ok := g.files[strings.TrimPrefix(r.URL.Path, "/dl/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	})
	g.srv = httptest.NewServer(mux)
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGitHub) updater(t *testing.T, cur string) *Updater {
	t.Helper()
	u, _ := url.Parse(g.srv.URL)
	up := NewUpdater()
	up.apiURL = g.srv.URL + "/api"
	up.listURL = g.srv.URL + "/list"
	up.dlBase = g.srv.URL + "/dl"
	up.policy = nil
	up.testHosts = map[string]bool{u.Host: true}
	up.version = cur
	up.goos, up.goarch = "linux", "amd64"
	dir := t.TempDir()
	up.dirFn = func() (string, error) { return dir, nil }
	return up
}

func shaHex(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func releaseJSON(ver string, assets ...string) string {
	return `{"tag_name":"v` + ver + `","body":"notatki","assets":[` + strings.Join(assets, ",") + `]}`
}

func assetJSON(name string, size int, digest string) string {
	d := "null"
	if digest != "" {
		d = `"sha256:` + digest + `"`
	}
	return fmt.Sprintf(`{"name":%q,"size":%d,"digest":%s}`, name, size, d)
}

func waitDL(t *testing.T, up *Updater) updDownload {
	t.Helper()
	for i := 0; i < 200; i++ {
		up.mu.Lock()
		d := up.dl
		up.mu.Unlock()
		if d.State != "running" {
			return d
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("pobieranie nie skończyło się w czasie")
	return updDownload{}
}

func dirEntries(t *testing.T, up *Updater) []string {
	t.Helper()
	dir, _ := up.dirFn()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestUpdaterCacheAndHeaders(t *testing.T) {
	g := newFakeGitHub(t, releaseJSON("0.12.0"), nil)
	up := g.updater(t, "0.11.1")
	clock := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	up.now = func() time.Time { return clock }

	st := up.Status(t.Context(), true, true, false)
	if !st.Available || st.Version != "0.12.0" || st.Current != "0.11.1" || st.Error != "" {
		t.Fatalf("status: %+v", st)
	}
	if st.URL != "https://github.com/sypianski/koligilo/releases/tag/v0.12.0" {
		t.Errorf("adres strony wydania budujemy sami: %q", st.URL)
	}
	// We send nothing besides the User-Agent with the version.
	h := g.lastHdr
	for _, k := range []string{"Authorization", "Cookie", "X-Koligilo", "Referer"} {
		if h.Get(k) != "" {
			t.Errorf("żądanie do GitHuba niesie nagłówek %s", k)
		}
	}
	if h.Get("User-Agent") != "koligilo/0.11.1" {
		t.Errorf("User-Agent: %q", h.Get("User-Agent"))
	}

	up.Status(t.Context(), true, true, false)
	if g.apiHits.Load() != 1 {
		t.Fatalf("drugie sprawdzenie powinno wyjść z cache, żądań: %d", g.apiHits.Load())
	}
	// "Sprawdź teraz" no more often than every updForceGap
	clock = clock.Add(5 * time.Second)
	up.Status(t.Context(), true, true, true)
	if g.apiHits.Load() != 1 {
		t.Errorf("wymuszone sprawdzenie w oknie %v nie powinno iść do sieci (żądań: %d)", updForceGap, g.apiHits.Load())
	}
	clock = clock.Add(updForceGap)
	up.Status(t.Context(), true, true, true)
	if g.apiHits.Load() != 2 {
		t.Errorf("po oknie wymuszone sprawdzenie idzie do sieci (żądań: %d)", g.apiHits.Load())
	}
	// the cache expires after updCacheTTL
	clock = clock.Add(updCacheTTL - time.Minute)
	up.Status(t.Context(), true, true, false)
	if g.apiHits.Load() != 2 {
		t.Errorf("cache jeszcze ważny (żądań: %d)", g.apiHits.Load())
	}
	clock = clock.Add(2 * time.Minute)
	up.Status(t.Context(), true, true, false)
	if g.apiHits.Load() != 3 {
		t.Errorf("cache wygasł, powinno być nowe żądanie (żądań: %d)", g.apiHits.Load())
	}
}

func TestUpdaterNoDowngradeNoUpdate(t *testing.T) {
	for _, tag := range []string{"0.11.1", "0.11.0", "0.9.0"} {
		g := newFakeGitHub(t, releaseJSON(tag), nil)
		up := g.updater(t, "0.11.1")
		st := up.Status(t.Context(), true, true, false)
		if st.Available || st.Error != "" {
			t.Errorf("wydanie %s przy 0.11.1: %+v", tag, st)
		}
		if err := up.StartDownload(tag, true); err != errUpdNoNewer {
			t.Errorf("pobranie starszej/tej samej wersji %s: %v", tag, err)
		}
	}
}

func TestUpdaterErrorsBackOff(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "limit", 403)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	up := NewUpdater()
	up.apiURL, up.policy, up.testHosts = srv.URL, nil, map[string]bool{u.Host: true}
	clock := time.Now()
	up.now = func() time.Time { return clock }

	st := up.Status(t.Context(), true, true, false)
	if st.Available || !strings.Contains(st.Error, "403") {
		t.Fatalf("status po błędzie: %+v", st)
	}
	up.Status(t.Context(), true, true, false)
	if hits.Load() != 1 {
		t.Errorf("po błędzie nie ponawiamy od razu (żądań: %d)", hits.Load())
	}
	clock = clock.Add(updErrTTL + time.Second)
	up.Status(t.Context(), true, true, false)
	if hits.Load() != 2 {
		t.Errorf("po updErrTTL ponawiamy (żądań: %d)", hits.Load())
	}
}

func TestUpdaterRejectsForeignRedirect(t *testing.T) {
	var evil atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evil.Add(1)
		fmt.Fprint(w, releaseJSON("9.9.9"))
	}))
	defer other.Close()
	g := newFakeGitHub(t, "", nil)
	// the API redirects to a foreign host
	g.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/api", http.StatusFound)
	})
	up := g.updater(t, "0.11.1")
	st := up.Status(t.Context(), true, true, false)
	if st.Available || st.Error != errUpdRedirect.Error() {
		t.Errorf("przekierowanie na obcy host: %+v", st)
	}
	if evil.Load() != 0 {
		t.Error("obcy host nie powinien dostać żądania")
	}
}

func TestUpdaterRejectsForeignAPIHost(t *testing.T) {
	// Default rules (without testHosts): an API address outside the list, http and an address with a port are rejected.
	up := NewUpdater()
	for _, raw := range []string{
		"https://evil.example/repos/x/releases/latest",
		"http://api.github.com/repos/x",
		"https://api.github.com:8443/repos/x",
		"https://user:pw@api.github.com/repos/x",
		"https://github.com/sypianski/koligilo", // a host from the download list, but not from the API list
		"https://api.github.com.evil.example/x",
	} {
		u, _ := url.Parse(raw)
		if up.hostOK(u, updAPIHosts) {
			t.Errorf("host API zaakceptowany: %s", raw)
		}
	}
	for _, raw := range []string{
		"https://github.com/sypianski/koligilo/releases/download/v1.0.0/koligilo.dmg",
		"https://objects.githubusercontent.com/x",
		"https://release-assets.githubusercontent.com/x",
	} {
		u, _ := url.Parse(raw)
		if !up.hostOK(u, updDLHosts) {
			t.Errorf("host pobierania odrzucony: %s", raw)
		}
	}
	for _, raw := range []string{
		"https://api.github.com/x",
		"http://github.com/x",
		"https://raw.githubusercontent.com/x",
		"https://evilgithub.com/x",
		"https://github.com.evil.example/x",
	} {
		u, _ := url.Parse(raw)
		if up.hostOK(u, updDLHosts) {
			t.Errorf("host pobierania zaakceptowany: %s", raw)
		}
	}
	if up.assetURL(updRelease{Version: "1.2.3"}, "koligilo.dmg") != "https://github.com/sypianski/koligilo/releases/download/v1.2.3/koligilo.dmg" {
		t.Errorf("adres pliku: %s", up.assetURL(updRelease{Version: "1.2.3"}, "koligilo.dmg"))
	}
}

// Address check after DNS resolution (netguard): with the default policy loopback is blocked,
// so even an "allowed" host will not turn the app into an internal-network probe.
func TestUpdaterBlocksNonPublicAddress(t *testing.T) {
	g := newFakeGitHub(t, releaseJSON("0.12.0"), nil)
	up := g.updater(t, "0.11.1")
	up.policy = dictDialPolicy
	st := up.Status(t.Context(), true, true, false)
	if st.Available || st.Error != errUpdNetwork.Error() {
		t.Errorf("loopback powinien być zablokowany: %+v", st)
	}
	if g.apiHits.Load() != 0 {
		t.Error("żądanie nie powinno dotrzeć do serwera")
	}
}

func TestDownloadVerified(t *testing.T) {
	body := []byte(strings.Repeat("koligilo-binary-", 1000))
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), shaHex(body))),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})
	up := g.updater(t, "0.11.1")
	st := up.Status(t.Context(), true, true, false)
	if !st.Supported || !st.Verified || st.Asset != "koligilo-linux-amd64" || st.Size != int64(len(body)) {
		t.Fatalf("status: %+v", st)
	}
	if err := up.StartDownload("0.12.0", false); err != nil {
		t.Fatal(err)
	}
	d := waitDL(t, up)
	if d.State != "done" || d.Error != "" {
		t.Fatalf("pobieranie: %+v", d)
	}
	dir, _ := up.dirFn()
	if d.Path != filepath.Join(dir, "koligilo-0.12.0-linux-amd64") {
		t.Errorf("ścieżka: %q", d.Path)
	}
	got, err := os.ReadFile(d.Path)
	if err != nil || string(got) != string(body) {
		t.Errorf("treść pliku: %v", err)
	}
	if es := dirEntries(t, up); len(es) != 1 {
		t.Errorf("w katalogu zostały śmieci: %v", es)
	}
	if fi, _ := os.Stat(d.Path); fi.Mode()&0o111 != 0 {
		t.Errorf("pobrany plik nie ma być wykonywalny: %v", fi.Mode())
	}
}

func TestDownloadBadSum(t *testing.T) {
	body := []byte("prawdziwa treść")
	wrong := shaHex([]byte("inna treść"))
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), wrong)),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})
	up := g.updater(t, "0.11.1")
	up.Status(t.Context(), true, true, false)
	// even consent to no verification does not help when a checksum is given and does not match
	if err := up.StartDownload("0.12.0", true); err != nil {
		t.Fatal(err)
	}
	d := waitDL(t, up)
	if d.State != "error" || d.Error != errUpdSumBad.Error() || d.Path != "" {
		t.Fatalf("zła suma: %+v", d)
	}
	if es := dirEntries(t, up); len(es) != 0 {
		t.Errorf("odrzucony plik nie może zostać na dysku: %v", es)
	}
}

func TestDownloadBadSize(t *testing.T) {
	body := []byte("0123456789")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body)+5, shaHex(body))),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})
	up := g.updater(t, "0.11.1")
	up.Status(t.Context(), true, true, false)
	up.StartDownload("0.12.0", false)
	d := waitDL(t, up)
	if d.State != "error" || d.Error != errUpdSizeBad.Error() {
		t.Fatalf("zły rozmiar: %+v", d)
	}
	if es := dirEntries(t, up); len(es) != 0 {
		t.Errorf("zostały pliki: %v", es)
	}
}

func TestDownloadWithoutSumNeedsConfirmation(t *testing.T) {
	body := []byte("bez sumy")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), "")),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})
	up := g.updater(t, "0.11.1")
	st := up.Status(t.Context(), true, true, false)
	if st.Verified {
		t.Error("bez digest i SHA256SUMS wydanie nie jest weryfikowalne")
	}
	if err := up.StartDownload("0.12.0", false); err != errUpdNoSum {
		t.Fatalf("bez potwierdzenia: %v", err)
	}
	if g.fileHits.Load() != 0 {
		t.Error("bez zgody nic nie powinno być pobrane")
	}
	if err := up.StartDownload("0.12.0", true); err != nil {
		t.Fatal(err)
	}
	if d := waitDL(t, up); d.State != "done" {
		t.Fatalf("po potwierdzeniu: %+v", d)
	}
}

func TestDownloadSumsFile(t *testing.T) {
	body := []byte("z plikiem sum")
	sums := shaHex(body) + "  koligilo-linux-amd64\n" + shaHex([]byte("x")) + "  koligilo.dmg\n"
	rel := releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), ""), assetJSON("SHA256SUMS", len(sums), ""))
	g := newFakeGitHub(t, rel, map[string][]byte{
		"v0.12.0/koligilo-linux-amd64": body, "v0.12.0/SHA256SUMS": []byte(sums)})
	up := g.updater(t, "0.11.1")
	if st := up.Status(t.Context(), true, true, false); !st.Verified {
		t.Fatalf("SHA256SUMS w wydaniu = weryfikowalne: %+v", st)
	}
	if err := up.StartDownload("0.12.0", false); err != nil {
		t.Fatal(err)
	}
	if d := waitDL(t, up); d.State != "done" {
		t.Fatalf("pobranie z SHA256SUMS: %+v", d)
	}

	// wrong checksum in the SHA256SUMS file -> file rejected
	g.files["v0.12.0/SHA256SUMS"] = []byte(shaHex([]byte("nie to")) + "  koligilo-linux-amd64\n")
	if err := up.StartDownload("0.12.0", false); err != nil {
		t.Fatal(err)
	}
	if d := waitDL(t, up); d.State != "error" || d.Error != errUpdSumBad.Error() {
		t.Fatalf("zła suma w SHA256SUMS: %+v", d)
	}

	// SHA256SUMS does not list our file: this is NOT "no sums", consent to no verification does not help
	g.files["v0.12.0/SHA256SUMS"] = []byte(shaHex(body) + "  koligilo.dmg\n")
	if err := up.StartDownload("0.12.0", true); err != nil {
		t.Fatal(err)
	}
	if d := waitDL(t, up); d.State != "error" || d.Error != errUpdSumMiss.Error() {
		t.Fatalf("brak wpisu w SHA256SUMS: %+v", d)
	}
	if es := dirEntries(t, up); len(es) != 1 { // only the file from the first, successful download remained
		t.Errorf("zostały pliki: %v", es)
	}
}

func TestDownloadRejectsForeignRedirect(t *testing.T) {
	body := []byte("plik")
	var evil atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evil.Add(1)
		w.Write(body)
	}))
	defer other.Close()
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), shaHex(body))), nil)
	g.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			fmt.Fprint(w, g.release)
			return
		}
		http.Redirect(w, r, other.URL+"/plik", http.StatusFound)
	})
	up := g.updater(t, "0.11.1")
	up.Status(t.Context(), true, true, false)
	up.StartDownload("0.12.0", false)
	d := waitDL(t, up)
	if d.State != "error" || d.Error != errUpdRedirect.Error() {
		t.Fatalf("przekierowanie na obcy host: %+v", d)
	}
	if evil.Load() != 0 {
		t.Error("obcy host dostał żądanie")
	}
}

func TestDownloadGuards(t *testing.T) {
	body := []byte("x")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", 1, shaHex(body)), assetJSON("koligilo.dmg", 1, shaHex(body))),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})

	up := g.updater(t, "0.11.1")
	if err := up.StartDownload("0.12.0", true); err != errUpdNoNewer {
		t.Errorf("bez sprawdzenia nie ma co pobierać: %v", err)
	}
	up.Status(t.Context(), true, true, false)
	if err := up.StartDownload("0.99.0", true); err != errUpdStale {
		t.Errorf("inna wersja niż widziana przez użytkownika: %v", err)
	}
	up.goos, up.goarch = "windows", "arm64"
	if err := up.StartDownload("0.12.0", true); err != errUpdNoPlat {
		t.Errorf("system bez pliku: %v", err)
	}
	up.goos, up.goarch = "windows", "amd64" // the platform exists, but the release has no .exe
	if err := up.StartDownload("0.12.0", true); err != errUpdNoAsset {
		t.Errorf("brak pliku w wydaniu: %v", err)
	}
	if g.fileHits.Load() != 0 {
		t.Error("odrzucone żądania nie powinny pobierać plików")
	}
}

func TestDownloadSizeLimit(t *testing.T) {
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", updMaxDownload+1, shaHex([]byte("x")))), nil)
	up := g.updater(t, "0.11.1")
	up.Status(t.Context(), true, true, false)
	if err := up.StartDownload("0.12.0", true); err == nil || !strings.Contains(err.Error(), "plik większy niż") {
		t.Errorf("rozmiar ponad limit: %v", err)
	}
}

func TestDownloadBusy(t *testing.T) {
	release := make(chan struct{})
	body := []byte("dane")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), shaHex(body))), nil)
	g.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			fmt.Fprint(w, g.release)
			return
		}
		<-release
		w.Write(body)
	})
	up := g.updater(t, "0.11.1")
	up.Status(t.Context(), true, true, false)
	if err := up.StartDownload("0.12.0", false); err != nil {
		t.Fatal(err)
	}
	if err := up.StartDownload("0.12.0", false); err != errUpdBusy {
		t.Errorf("drugie pobranie naraz: %v", err)
	}
	close(release)
	if d := waitDL(t, up); d.State != "done" {
		t.Fatalf("%+v", d)
	}
}

// ---- panel routes ----

func newUpdDesktop(t *testing.T, g *fakeGitHub) *Desktop {
	t.Helper()
	dk := newTestDesktop(t)
	dk.upd = g.updater(t, "0.11.1")
	return dk
}

func TestUpdateRoutes(t *testing.T) {
	body := []byte("binarka")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", len(body), shaHex(body))),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})
	dk := newUpdDesktop(t, g)

	code, st := panelDo(t, dk, "GET", "/api/local/update", nil)
	if code != 200 || st["available"] != true || st["version"] != "0.12.0" || st["enabled"] != true {
		t.Fatalf("GET update: %d %v", code, st)
	}

	// disabling the check: the setting saved in config.json, GET no longer goes to the network
	g2 := newFakeGitHub(t, releaseJSON("0.12.0"), nil)
	dk2 := newUpdDesktop(t, g2)
	code, st = panelDo(t, dk2, "POST", "/api/local/update/settings", map[string]bool{"enabled": false})
	if code != 200 || st["enabled"] != false {
		t.Fatalf("settings: %d %v", code, st)
	}
	if !dk2.get().NoUpdateCheck {
		t.Error("ustawienie nie trafiło do konfiguracji")
	}
	b, _ := os.ReadFile(dk2.path)
	if !strings.Contains(string(b), `"no_update_check": true`) {
		t.Errorf("config.json: %s", b)
	}
	code, st = panelDo(t, dk2, "GET", "/api/local/update", nil)
	if code != 200 || st["enabled"] != false || st["available"] == true || g2.apiHits.Load() != 0 {
		t.Errorf("wyłączone sprawdzanie nie może pytać GitHuba: %d %v (żądań: %d)", code, st, g2.apiHits.Load())
	}
	// "disconnect server" does not turn the check back on
	panelDo(t, dk2, "POST", "/api/local/disconnect", nil)
	if !dk2.get().NoUpdateCheck {
		t.Error("disconnect zgubił ustawienie sprawdzania")
	}
	// an explicit "Sprawdź teraz" works despite the background check being disabled
	code, st = panelDo(t, dk2, "POST", "/api/local/update/check", nil)
	if code != 200 || st["available"] != true || st["enabled"] != false || g2.apiHits.Load() != 1 {
		t.Errorf("check przy wyłączonym: %d %v", code, st)
	}

	// download: wrong version -> 409, correct -> 202 and the downloaded file
	code, st = panelDo(t, dk, "POST", "/api/local/update/download", map[string]any{"version": "0.13.0"})
	if code != 409 {
		t.Errorf("download złej wersji: %d %v", code, st)
	}
	code, st = panelDo(t, dk, "POST", "/api/local/update/download", map[string]any{"version": "0.12.0"})
	if code != 202 {
		t.Fatalf("download: %d %v", code, st)
	}
	d := waitDL(t, dk.upd)
	if d.State != "done" {
		t.Fatalf("pobieranie: %+v", d)
	}
	code, st = panelDo(t, dk, "GET", "/api/local/update", nil)
	dl, _ := st["download"].(map[string]any)
	if code != 200 || dl["state"] != "done" || dl["path"] == "" {
		t.Errorf("status po pobraniu: %v", st)
	}
}

func TestUpdateRouteNoSumNeedsConsent(t *testing.T) {
	body := []byte("x")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo-linux-amd64", 1, "")),
		map[string][]byte{"v0.12.0/koligilo-linux-amd64": body})
	dk := newUpdDesktop(t, g)
	panelDo(t, dk, "GET", "/api/local/update", nil)
	code, st := panelDo(t, dk, "POST", "/api/local/update/download", map[string]any{"version": "0.12.0"})
	if code != 412 || st["error"] == "" {
		t.Fatalf("bez zgody: %d %v", code, st)
	}
	if g.fileHits.Load() != 0 {
		t.Error("nic nie powinno być pobrane bez zgody")
	}
	code, _ = panelDo(t, dk, "POST", "/api/local/update/download", map[string]any{"version": "0.12.0", "allow_unverified": true})
	if code != 202 {
		t.Fatalf("ze zgodą: %d", code)
	}
	waitDL(t, dk.upd)
}

// Update routes exist only in the panel (behind guard()): the reader listener and server mode do not have them.
func TestUpdateRoutesOnlyInPanel(t *testing.T) {
	dk := newTestDesktop(t)
	dk.startDevices()
	for _, p := range []string{"/api/local/update", "/api/local/update/check", "/api/local/update/download"} {
		if c, _ := devGet(t, devBase(dk), p, ""); c != 404 {
			t.Errorf("nasłuch czytników: %s → %d, chcę 404", p, c)
		}
	}
	// foreign Host (DNS rebinding) and a missing header are rejected by guard()
	for _, c := range []struct {
		host string
		hdr  bool
	}{{"evil.example:47471", true}, {"127.0.0.1:47471", false}} {
		req := httptest.NewRequest("GET", "/api/local/update", nil)
		req.Host = c.host
		if c.hdr {
			req.Header.Set(guardHeader, "1")
		}
		rec := httptest.NewRecorder()
		guard(DesktopPort, dk.Routes()).ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Errorf("host %s, nagłówek %v → %d, chcę 403", c.host, c.hdr, rec.Code)
		}
	}
	// POST without Origin too
	req := httptest.NewRequest("POST", "/api/local/update/download", strings.NewReader(`{"version":"0.12.0"}`))
	req.Host = fmt.Sprintf("127.0.0.1:%d", DesktopPort)
	req.Header.Set(guardHeader, "1")
	rec := httptest.NewRecorder()
	guard(DesktopPort, dk.Routes()).ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("POST bez Origin → %d, chcę 403", rec.Code)
	}
}

func TestUpdateStatusEnglishErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) }))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	dk := newTestDesktop(t)
	dk.upd.apiURL, dk.upd.policy, dk.upd.testHosts = srv.URL, nil, map[string]bool{u.Host: true}
	req := httptest.NewRequest("GET", "/api/local/update", nil)
	req.Host = fmt.Sprintf("127.0.0.1:%d", DesktopPort)
	req.Header.Set(guardHeader, "1")
	req.Header.Set(langHeader, "en")
	rec := httptest.NewRecorder()
	withLang(guard(DesktopPort, dk.Routes())).ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["error"] != "GitHub responded unexpectedly (HTTP 500)" {
		t.Errorf("błąd po angielsku: %v", out["error"])
	}
}

// ---- Sparkle (macOS, TASK-76 stage 2): updates are managed by the app ----

func TestNewUpdaterManagedFromEnv(t *testing.T) {
	t.Setenv("KOLIGILO_UPDATES", "sparkle")
	if got := NewUpdater().managed; got != "sparkle" {
		t.Errorf("KOLIGILO_UPDATES=sparkle → managed %q", got)
	}
	for _, v := range []string{"", "off", "Sparkle", "1", "sparkle "} { // only the exact value
		t.Setenv("KOLIGILO_UPDATES", v)
		if got := NewUpdater().managed; got != "" {
			t.Errorf("KOLIGILO_UPDATES=%q → managed %q, chcę puste", v, got)
		}
	}
}

func TestManagedUpdaterNeverTouchesNetwork(t *testing.T) {
	body := []byte("dmg")
	g := newFakeGitHub(t,
		releaseJSON("0.12.0", assetJSON("koligilo.dmg", len(body), shaHex(body))),
		map[string][]byte{"v0.12.0/koligilo.dmg": body})
	up := g.updater(t, "0.11.1")
	up.managed = updManagedSparkle
	up.goos, up.goarch = "darwin", "arm64"

	for _, c := range []struct{ enabled, check, force bool }{{true, true, false}, {true, true, true}, {false, false, false}} {
		st := up.Status(t.Context(), c.enabled, c.check, c.force)
		if st.Managed != "sparkle" || st.Available || st.Enabled || st.Error != "" || st.Current != "0.11.1" {
			t.Errorf("Status(%+v) = %+v", c, st)
		}
	}
	if _, _, err := up.Check(t.Context(), true); err != errUpdManaged {
		t.Errorf("Check: %v", err)
	}
	if err := up.StartDownload("0.12.0", true); err != errUpdManaged {
		t.Errorf("StartDownload: %v", err)
	}
	if g.apiHits.Load() != 0 || g.fileHits.Load() != 0 {
		t.Errorf("managed nie może nic pobierać: api %d, pliki %d", g.apiHits.Load(), g.fileHits.Load())
	}
}

func TestManagedUpdateRoutes(t *testing.T) {
	g := newFakeGitHub(t, releaseJSON("0.12.0", assetJSON("koligilo.dmg", 3, shaHex([]byte("dmg")))), nil)
	dk := newUpdDesktop(t, g)
	dk.upd.managed = updManagedSparkle
	dk.upd.goos, dk.upd.goarch = "darwin", "arm64"

	// NoUpdateCheck does not matter: GET always gives "managed", no requests
	for _, off := range []bool{false, true} {
		if err := dk.update(func(c *LocalConfig) { c.NoUpdateCheck = off }); err != nil {
			t.Fatal(err)
		}
		code, st := panelDo(t, dk, "GET", "/api/local/update", nil)
		if code != 200 || st["managed"] != "sparkle" || st["available"] == true || st["enabled"] == true {
			t.Errorf("GET (NoUpdateCheck=%v): %d %v", off, code, st)
		}
	}
	if err := dk.update(func(c *LocalConfig) { c.NoUpdateCheck = false }); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		body any
	}{
		{"/api/local/update/check", nil},
		{"/api/local/update/download", map[string]any{"version": "0.12.0", "allow_unverified": true}},
		{"/api/local/update/settings", map[string]bool{"enabled": false}},
	} {
		code, st := panelDo(t, dk, "POST", c.path, c.body)
		if code != 409 || st["error"] == "" {
			t.Errorf("POST %s: %d %v, chcę 409 z komunikatem", c.path, code, st)
		}
	}
	if g.apiHits.Load() != 0 || g.fileHits.Load() != 0 {
		t.Errorf("managed nie może pytać GitHuba: api %d, pliki %d", g.apiHits.Load(), g.fileHits.Load())
	}
	// the setting from the panel was not changed by the blocked POST
	if dk.get().NoUpdateCheck {
		t.Error("POST settings w trybie managed zmienił konfigurację")
	}
	// the beta channel is the only setting Sparkle reads from the configuration - it passes, the rest unchanged
	code, st := panelDo(t, dk, "POST", "/api/local/update/settings", map[string]any{"enabled": false, "channel": "beta"})
	if code != 200 || st["managed"] != "sparkle" || st["channel"] != "beta" || dk.get().UpdateChannel != ChannelBeta {
		t.Errorf("kanał w trybie managed: %d %v", code, st)
	}
	if dk.get().NoUpdateCheck {
		t.Error("kanał w trybie managed zmienił NoUpdateCheck")
	}
	if g.apiHits.Load() != 0 {
		t.Error("zmiana kanału w trybie managed nie może pytać GitHuba")
	}
}

func TestManagedErrorEnglish(t *testing.T) {
	dk := newTestDesktop(t)
	dk.upd.managed = updManagedSparkle
	req := httptest.NewRequest("POST", "/api/local/update/check", nil)
	req.Host = fmt.Sprintf("127.0.0.1:%d", DesktopPort)
	req.Header.Set(guardHeader, "1")
	req.Header.Set("Origin", fmt.Sprintf("http://127.0.0.1:%d", DesktopPort))
	req.Header.Set(langHeader, "en")
	rec := httptest.NewRecorder()
	withLang(guard(DesktopPort, dk.Routes())).ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 409 || out["error"] != "Updates are handled by the app (Sparkle) — use the “Check for Updates…” menu item" {
		t.Errorf("%d %v", rec.Code, out)
	}
}
