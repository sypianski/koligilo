package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const testMeta = `local _ = require("gettext")
-- name = "podpucha w komentarzu"
--[[ version = "0.0" ]]
return {
    name = 'foo',
    fullname = _("Foo \"plus\""),
    description = _([[
Opis
w dwóch liniach.]]),
    version = 1.2,
}
`

type zent struct {
	name, body string
	mode       os.FileMode // 0 = regular file
}

func mkZip(t *testing.T, ents ...zent) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range ents {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: time.Now()}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, e.body)
	}
	zw.Close()
	return buf.Bytes()
}

func goodZip(t *testing.T, dir string) []byte {
	return mkZip(t,
		zent{name: dir + "/_meta.lua", body: testMeta},
		zent{name: dir + "/main.lua", body: "return {}"},
		zent{name: dir + "/lib/x.lua", body: "return 1"},
	)
}

func TestPluginMetaParser(t *testing.T) {
	m := parsePluginMeta(testMeta)
	if m.Name != "foo" || m.Fullname != `Foo "plus"` || m.Description != "Opis\nw dwóch liniach." || m.Version != "1.2" {
		t.Errorf("meta = %+v", m)
	}
	m = parsePluginMeta(`return { name = [==[a]]b]==], version = _"2.0" }`)
	if m.Name != "a]]b" || m.Version != "2.0" {
		t.Errorf("meta2 = %+v", m)
	}
	// Code instead of a literal - we execute nothing, fields empty.
	m = parsePluginMeta(`os.execute("rm -rf /") return { name = os.getenv("X") }`)
	if m != (pluginMeta{}) {
		t.Errorf("meta3 = %+v", m)
	}
	parsePluginMeta(`return { name = "niedomknięty`) // no panic
}

// pluginEnv: server, admin token and a function for requests with an arbitrary Bearer.
type pluginEnv struct {
	t     *testing.T
	s     *Server
	mux   http.Handler
	admin string
}

func newPluginEnv(t *testing.T) *pluginEnv {
	st, admin, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}
	return &pluginEnv{t: t, s: s, mux: s.Routes(), admin: admin}
}

func (e *pluginEnv) do(tok, method, path string, body io.Reader, ctype string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, body)
	r.Header.Set("Authorization", "Bearer "+tok)
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	return rec
}

func (e *pluginEnv) jsonDo(tok, method, path string, in any) (int, map[string]any) {
	var rd io.Reader = bytes.NewReader(nil)
	if in != nil {
		b, _ := json.Marshal(in)
		rd = bytes.NewReader(b)
	}
	rec := e.do(tok, method, path, rd, "application/json")
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *pluginEnv) upload(zipb []byte) (int, map[string]any) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "x.zip")
	fw.Write(zipb)
	mw.Close()
	rec := e.do(e.admin, "POST", "/api/admin/plugins", &buf, mw.FormDataContentType())
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *pluginEnv) uploadOK(zipb []byte) map[string]any {
	c, out := e.upload(zipb)
	if c != 200 {
		e.t.Fatalf("upload: %d %v", c, out)
	}
	return out["plugin"].(map[string]any)
}

// TASK-6 AC1
func TestPluginUpload(t *testing.T) {
	e := newPluginEnv(t)
	p := e.uploadOK(goodZip(t, "foo.koplugin"))
	sha := p["sha256"].(string)
	if p["dir"] != "foo.koplugin" || p["name"] != "foo" || p["version"] != "1.2" || p["source"] != SrcUpload || p["approved"] != true {
		t.Errorf("plugin = %v", p)
	}
	b, err := os.ReadFile(e.s.st.pluginPath(sha))
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != sha {
		t.Error("sha256 nie zgadza się z bajtami w magazynie")
	}
	// Normalization: different order, different times, Finder junk -> the same sha.
	again := e.uploadOK(mkZip(t,
		zent{name: "__MACOSX/foo.koplugin/._main.lua", body: "x"},
		zent{name: "foo.koplugin/", mode: os.ModeDir | 0o755},
		zent{name: "foo.koplugin/lib/x.lua", body: "return 1"},
		zent{name: "foo.koplugin/main.lua", body: "return {}"},
		zent{name: "foo.koplugin/.DS_Store", body: "x"},
		zent{name: "foo.koplugin/_meta.lua", body: testMeta},
	))
	if again["sha256"] != sha {
		t.Errorf("ta sama treść, inny sha: %s vs %s", again["sha256"], sha)
	}
	c, list := e.jsonDo(e.admin, "GET", "/api/admin/plugins", nil)
	if c != 200 || len(list["plugins"].([]any)) != 1 {
		t.Errorf("lista: %d %v", c, list)
	}
	// No fields in _meta.lua -> empty, but accepted.
	p2 := e.uploadOK(mkZip(t, zent{name: "bar.koplugin/_meta.lua", body: "return {}"}, zent{name: "bar.koplugin/main.lua", body: ""}))
	if p2["name"] != "" || p2["version"] != "" {
		t.Errorf("puste meta = %v", p2)
	}
	// DELETE of an unassigned version also deletes the file.
	if c, _ := e.jsonDo(e.admin, "DELETE", "/api/admin/plugins/"+p2["sha256"].(string), nil); c != 200 {
		t.Errorf("delete: %d", c)
	}
	if _, err := os.Stat(e.s.st.pluginPath(p2["sha256"].(string))); !os.IsNotExist(err) {
		t.Error("plik po DELETE wciąż jest")
	}
	if c, _ := e.upload(goodZip(t, "foo.koplugin")); c != 200 {
		t.Error("ponowny upload")
	}
	if rec := e.do("", "POST", "/api/admin/plugins", nil, ""); rec.Code != 401 {
		t.Errorf("upload bez tokenu: %d", rec.Code)
	}
}

// TASK-6 AC2 + AC4
func TestPluginUploadRejects(t *testing.T) {
	e := newPluginEnv(t)
	meta := zent{name: "foo.koplugin/_meta.lua", body: testMeta}
	main := zent{name: "foo.koplugin/main.lua", body: ""}
	cases := map[string][]byte{
		"zip-slip ..":         mkZip(t, meta, main, zent{name: "foo.koplugin/../../evil.lua", body: "x"}),
		"zip-slip na starcie": mkZip(t, meta, main, zent{name: "../evil.lua", body: "x"}),
		"ścieżka absolutna":   mkZip(t, meta, main, zent{name: "/etc/evil", body: "x"}),
		"backslash":           mkZip(t, meta, main, zent{name: `foo.koplugin\..\..\evil`, body: "x"}),
		"symlink":             mkZip(t, meta, main, zent{name: "foo.koplugin/link", body: "/etc/passwd", mode: os.ModeSymlink | 0o777}),
		"bez _meta.lua":       mkZip(t, main),
		"bez main.lua":        mkZip(t, meta),
		"dwa katalogi":        mkZip(t, meta, main, zent{name: "bar.koplugin/main.lua", body: ""}),
		"plik w korzeniu":     mkZip(t, meta, main, zent{name: "README.md", body: ""}),
		"nie .koplugin":       mkZip(t, zent{name: "foo/_meta.lua", body: ""}, zent{name: "foo/main.lua", body: ""}),
		"koligilo.koplugin":   goodZip(t, "koligilo.koplugin"),
		"Koligilo.koplugin":   goodZip(t, "Koligilo.koplugin"),
		"wbudowana":           goodZip(t, "statistics.koplugin"),
		"nie ZIP":             []byte("to nie zip"),
		"pusty ZIP":           mkZip(t),
	}
	for name, b := range cases {
		c, out := e.upload(b)
		t.Logf("%s → %d %v", name, c, out["error"])
		if c != 400 {
			t.Errorf("%s: %d %v, chcę 400", name, c, out)
		}
	}
	if _, _, _, err := NormalizePluginZip(make([]byte, pluginMaxZip+1)); err == nil {
		t.Error("za duży ZIP przyjęty")
	}
	if n := len(e.s.st.ListPlugins()); n != 0 {
		t.Errorf("w magazynie %d wersji po samych odrzuceniach", n)
	}
}

// TASK-6 AC3, TASK-7 AC1-AC3
func TestPluginAssignSyncReport(t *testing.T) {
	e := newPluginEnv(t)
	foo := e.uploadOK(goodZip(t, "foo.koplugin"))["sha256"].(string)
	bar := e.uploadOK(goodZip(t, "bar.koplugin"))["sha256"].(string)
	d1, tok1, _ := e.s.st.Provision("Kobo", "", "", "")
	_, tok2, _ := e.s.st.Provision("Kindle", "", "", "")
	assign := "/api/admin/devices/" + d1.ID + "/plugins"

	// Assignment validation.
	for name, body := range map[string]map[string]string{
		"nieznany sha":    {"foo.koplugin": strings.Repeat("0", 64)},
		"zły katalog":     {"bar.koplugin": foo},
		"koligilo":        {"koligilo.koplugin": foo},
		"nie ta wersja…":  {"foo.koplugin": bar},
		"pusty katalog…":  {"": foo},
		"sha jako nazwa…": {foo: foo},
	} {
		if c, _ := e.jsonDo(e.admin, "POST", assign, map[string]any{"plugins": body}); c != 400 {
			t.Errorf("przypisanie %s: %d, chcę 400", name, c)
		}
	}
	// The panel cannot turn on the reader's consent - the field is ignored.
	if c, _ := e.jsonDo(e.admin, "POST", assign, map[string]any{"plugins": map[string]string{"foo.koplugin": foo}, "plugins_allowed": true}); c != 200 {
		t.Fatalf("przypisanie: %d", c)
	}
	if e.s.st.S.Devices[d1.ID].PluginsAllowed {
		t.Fatal("panel włączył plugins_allowed")
	}
	// A version from a device waits for approval - it cannot be assigned.
	dv, err := e.s.st.AddPlugin(goodZip(t, "baz.koplugin"), SrcDevice, d1.ID, "")
	if err != nil || dv.Approved {
		t.Fatalf("wersja z urządzenia: %v %+v", err, dv)
	}
	if c, _ := e.jsonDo(e.admin, "POST", assign, map[string]any{"plugins": map[string]string{"baz.koplugin": dv.SHA256}}); c != 400 {
		t.Errorf("niezaakceptowana wersja przypisana: %d", c)
	}

	// AC1: without plugins_allowed there is no plugins field and no download.
	c, out := e.jsonDo(tok1, "GET", "/api/v1/sync", nil)
	if _, ok := out["plugins"]; c != 200 || ok {
		t.Errorf("sync bez zgody: %d, plugins obecne=%v", c, ok)
	}
	if rec := e.do(tok1, "GET", "/api/v1/plugins/"+foo+".zip", nil, ""); rec.Code != 403 {
		t.Errorf("pobranie bez zgody: %d, chcę 403", rec.Code)
	}

	// With consent: the plugins field and the download of the assigned version.
	c, out = e.jsonDo(tok1, "GET", "/api/v1/sync?plugins_allowed=1", nil)
	pl, _ := out["plugins"].([]any)
	if c != 200 || len(pl) != 1 {
		t.Fatalf("sync ze zgodą: %d %v", c, out["plugins"])
	}
	p := pl[0].(map[string]any)
	if p["dir"] != "foo.koplugin" || p["sha256"] != foo || p["version"] != "1.2" || p["url"] != "/api/v1/plugins/"+foo+".zip" {
		t.Errorf("wpis plugins = %v", p)
	}
	rec := e.do(tok1, "GET", p["url"].(string), nil, "")
	sum := sha256.Sum256(rec.Body.Bytes())
	if rec.Code != 200 || hex.EncodeToString(sum[:]) != foo || rec.Header().Get("Content-Type") != "application/zip" {
		t.Errorf("pobranie: %d, sha zgodny=%v", rec.Code, hex.EncodeToString(sum[:]) == foo)
	}
	// TASK-6 AC3: an unassigned version and another device's -> 403.
	if rec := e.do(tok1, "GET", "/api/v1/plugins/"+bar+".zip", nil, ""); rec.Code != 403 {
		t.Errorf("nieprzypisana: %d, chcę 403", rec.Code)
	}
	e.jsonDo(tok2, "GET", "/api/v1/sync?plugins_allowed=1", nil)
	if rec := e.do(tok2, "GET", "/api/v1/plugins/"+foo+".zip", nil, ""); rec.Code != 403 {
		t.Errorf("inne urządzenie: %d, chcę 403", rec.Code)
	}
	if rec := e.do("zly", "GET", "/api/v1/plugins/"+foo+".zip", nil, ""); rec.Code != 401 {
		t.Errorf("bez tokenu: %d, chcę 401", rec.Code)
	}
	if rec := e.do(tok1, "GET", "/api/v1/plugins/..%2fstate.json", nil, ""); rec.Code != 404 {
		t.Errorf("dziwna nazwa: %d, chcę 404", rec.Code)
	}
	// An assigned version cannot be deleted from the store.
	if c, _ := e.jsonDo(e.admin, "DELETE", "/api/admin/plugins/"+foo, nil); c != 409 {
		t.Errorf("delete przypisanej: %d, chcę 409", c)
	}

	// Report from the reader -> visible in the panel (AC2).
	rep := map[string]any{
		"set": map[string]string{}, "delete": []string{}, "received": 0,
		"plugins": map[string]any{
			"installed": []map[string]any{
				{"dir": "foo.koplugin", "name": "foo", "version": "1.2", "managed": true, "sha256": foo},
				{"dir": "reczna.koplugin", "version": "0.1", "managed": false},
			},
			"results": []map[string]any{
				{"dir": "foo.koplugin", "sha256": foo, "action": "install", "status": "ok"},
				{"dir": "bar.koplugin", "sha256": bar, "action": "install", "status": "rejected"},
				{"dir": "x.koplugin", "status": "cokolwiek", "error": "sha256 niezgodny"},
			},
		},
	}
	if c, out := e.jsonDo(tok1, "POST", "/api/v1/sync", rep); c != 200 {
		t.Fatalf("raport: %d %v", c, out)
	}
	// A subsequent sync without results does not delete the last install result.
	rep["plugins"] = map[string]any{"installed": []map[string]any{{"dir": "foo.koplugin", "fullname": "  Foo — coś  ", "version": "1.2", "managed": true}}}
	e.jsonDo(tok1, "POST", "/api/v1/sync", rep)
	// A sync without the plugins field (old plugin) does not touch the inventory.
	e.jsonDo(tok1, "POST", "/api/v1/sync", map[string]any{"set": map[string]string{}})

	_, st := e.jsonDo(e.admin, "GET", "/api/admin/state", nil)
	var dev map[string]any
	for _, x := range st["devices"].([]any) {
		if x.(map[string]any)["id"] == d1.ID {
			dev = x.(map[string]any)
		}
	}
	inv, _ := dev["plugin_inventory"].([]any)
	res, _ := dev["plugin_results"].([]any)
	if len(inv) != 1 || inv[0].(map[string]any)["managed"] != true {
		t.Errorf("inwentarz = %v", dev["plugin_inventory"])
	}
	if len(inv) == 1 && inv[0].(map[string]any)["fullname"] != "Foo — coś" {
		t.Errorf("fullname z czytnika = %v, chcę przyciętą nazwę", inv[0])
	}
	// TASK-66: results merged per directory (sorted by directory), not in report order
	resBy := map[string]string{}
	for _, r := range res {
		resBy[r.(map[string]any)["dir"].(string)] = r.(map[string]any)["status"].(string)
	}
	if len(res) != 3 || resBy["foo.koplugin"] != "ok" || resBy["bar.koplugin"] != "rejected" || resBy["x.koplugin"] != "error" {
		t.Errorf("wyniki = %v", dev["plugin_results"])
	}
	if dev["plugins_allowed"] != true || dev["plugins"].(map[string]any)["foo.koplugin"] != foo {
		t.Errorf("urządzenie w panelu = %v", dev)
	}

	// The reader revokes consent -> download is 403 again.
	e.jsonDo(tok1, "GET", "/api/v1/sync", nil)
	if rec := e.do(tok1, "GET", "/api/v1/plugins/"+foo+".zip", nil, ""); rec.Code != 403 {
		t.Errorf("po cofnięciu zgody: %d, chcę 403", rec.Code)
	}
	// Unassigning everything = an empty target set; then the version can be deleted.
	if c, _ := e.jsonDo(e.admin, "POST", assign, map[string]any{"plugins": map[string]string{}}); c != 200 {
		t.Errorf("odpięcie: %d", c)
	}
	if c, _ := e.jsonDo(e.admin, "DELETE", "/api/admin/plugins/"+foo, nil); c != 200 {
		t.Errorf("delete po odpięciu: %d", c)
	}
}

// devicePluginUpload: a ZIP as the raw request body (not multipart).
func (e *pluginEnv) deviceUpload(tok string, zipb []byte) (int, map[string]any) {
	rec := e.do(tok, "POST", "/api/v1/plugins", bytes.NewReader(zipb), "application/zip")
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// TASK-13 AC2: a plugin sent from a reader waits for admin approval before it
// can be assigned to another device; after approval the assignment works.
func TestDevicePluginUpload(t *testing.T) {
	e := newPluginEnv(t)
	d1, tok1, err := e.s.st.Provision("Kobo", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	d2, tok2, _ := e.s.st.Provision("Kindle", "", "", "")

	c, out := e.deviceUpload(tok1, goodZip(t, "kopad.koplugin"))
	if c != 200 {
		t.Fatalf("upload z urządzenia: %d %v", c, out)
	}
	p := out["plugin"].(map[string]any)
	if p["source"] != SrcDevice || p["approved"] != false {
		t.Errorf("plugin = %v, chcę source=urządzenie approved=false", p)
	}
	wantRef := "Kobo (" + d1.ID + ")"
	if p["source_ref"] != wantRef {
		t.Errorf("source_ref = %v, chcę %q", p["source_ref"], wantRef)
	}
	sha := p["sha256"].(string)

	// AC2: it cannot be assigned before approval, not even to the sender, nor to another one.
	assign1 := "/api/admin/devices/" + d1.ID + "/plugins"
	if c, out := e.jsonDo(e.admin, "POST", assign1, map[string]any{"plugins": map[string]string{"kopad.koplugin": sha}}); c != 400 {
		t.Errorf("przypisanie przed akceptacją: %d %v, chcę 400", c, out)
	}

	// Approval in the panel.
	c, out = e.jsonDo(e.admin, "POST", "/api/admin/plugins/"+sha+"/approve", nil)
	if c != 200 || out["plugin"].(map[string]any)["approved"] != true {
		t.Fatalf("approve: %d %v", c, out)
	}
	// Wrong sha on approve -> 404.
	if c, _ := e.jsonDo(e.admin, "POST", "/api/admin/plugins/"+strings.Repeat("0", 64)+"/approve", nil); c != 404 {
		t.Errorf("approve nieznanej wersji: %d, chcę 404", c)
	}

	// AC1: after approval it can be assigned to ANOTHER device and downloaded without a cable.
	assign2 := "/api/admin/devices/" + d2.ID + "/plugins"
	if c, out := e.jsonDo(e.admin, "POST", assign2, map[string]any{"plugins": map[string]string{"kopad.koplugin": sha}}); c != 200 {
		t.Fatalf("przypisanie po akceptacji: %d %v", c, out)
	}
	e.jsonDo(tok2, "GET", "/api/v1/sync?plugins_allowed=1", nil) // reader's consent
	if rec := e.do(tok2, "GET", "/api/v1/plugins/"+sha+".zip", nil, ""); rec.Code != 200 {
		t.Errorf("pobranie przez drugie urządzenie: %d, chcę 200", rec.Code)
	}

	// Wrong token -> 401.
	if c, _ := e.deviceUpload("zly-token", goodZip(t, "x.koplugin")); c != 401 {
		t.Errorf("upload złym tokenem: %d, chcę 401", c)
	}
	// Bad ZIP -> 400, the source does not change in the admin's store.
	if c, out := e.deviceUpload(tok1, []byte("to nie zip")); c != 400 {
		t.Errorf("zły ZIP: %d %v, chcę 400", c, out)
	}
	// The same ZIP sent a second time from the device: the same sha, still unapproved
	// becomes irrelevant (already approved) - a sanity check of content identity.
	c, out = e.deviceUpload(tok1, goodZip(t, "kopad.koplugin"))
	if c != 200 || out["plugin"].(map[string]any)["sha256"] != sha {
		t.Errorf("ponowny upload tej samej treści: %d %v", c, out)
	}
}

// TASK-20 AC1, AC2: star - adding/removing, key validation, visibility
// in GET /api/admin/state (where the panel gets it for both tabs).
func TestFavorites(t *testing.T) {
	e := newPluginEnv(t)

	// Bad key (no prefix, bad form) -> 400, nothing saved.
	for _, bad := range []string{"owner/repo", "gh:owner", "dir:foo", "dir:foo.koplugin/../x", "gh:" + strings.Repeat("a", 200) + "/x", ""} {
		if c, out := e.jsonDo(e.admin, "PUT", "/api/admin/plugins/favorites", map[string]string{"key": bad}); c != 400 {
			t.Errorf("PUT favorites klucz %q: %d %v, chcę 400", bad, c, out)
		}
	}
	if rec := e.do("", "PUT", "/api/admin/plugins/favorites", strings.NewReader(`{"key":"gh:a/b"}`), "application/json"); rec.Code != 401 {
		t.Errorf("PUT bez tokenu: %d, chcę 401", rec.Code)
	}

	// Adding two (gallery + store), then GET /api/admin/state sees them, sorted.
	if c, out := e.jsonDo(e.admin, "PUT", "/api/admin/plugins/favorites", map[string]string{"key": "gh:koreader/plugin-example"}); c != 200 {
		t.Fatalf("PUT gh: %d %v", c, out)
	}
	if c, out := e.jsonDo(e.admin, "PUT", "/api/admin/plugins/favorites", map[string]string{"key": "dir:foo.koplugin"}); c != 200 {
		t.Fatalf("PUT dir: %d %v", c, out)
	}
	// Adding the same key again - no error, no duplicate.
	if c, out := e.jsonDo(e.admin, "PUT", "/api/admin/plugins/favorites", map[string]string{"key": "dir:foo.koplugin"}); c != 200 {
		t.Fatalf("PUT ponowny: %d %v", c, out)
	}
	_, st := e.jsonDo(e.admin, "GET", "/api/admin/state", nil)
	fav, _ := st["favorites"].([]any)
	if len(fav) != 2 || fav[0] != "dir:foo.koplugin" || fav[1] != "gh:koreader/plugin-example" {
		t.Errorf("favorites w state = %v", fav)
	}

	// Removing one.
	if c, out := e.jsonDo(e.admin, "DELETE", "/api/admin/plugins/favorites", map[string]string{"key": "dir:foo.koplugin"}); c != 200 {
		t.Fatalf("DELETE: %d %v", c, out)
	}
	_, st = e.jsonDo(e.admin, "GET", "/api/admin/state", nil)
	fav, _ = st["favorites"].([]any)
	if len(fav) != 1 || fav[0] != "gh:koreader/plugin-example" {
		t.Errorf("favorites po DELETE = %v", fav)
	}
	// Removing an absent key - no error (idempotent).
	if c, out := e.jsonDo(e.admin, "DELETE", "/api/admin/plugins/favorites", map[string]string{"key": "dir:foo.koplugin"}); c != 200 {
		t.Errorf("DELETE ponowny: %d %v", c, out)
	}
	// A plugin named "favorites" in DELETE /api/admin/plugins/{sha} does not collide with the route.
	if c, _ := e.jsonDo(e.admin, "DELETE", "/api/admin/plugins/"+strings.Repeat("0", 64), nil); c != 404 {
		t.Errorf("DELETE nieznanego sha: %d, chcę 404 (trasa favorites nie powinna go przechwycić)", c)
	}
}

// TASK-20 AC3: favorites pass through export/import together with the rest of the state.
func TestFavoritesExport(t *testing.T) {
	src, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.SetFavorite("gh:koreader/plugin-example", true); err != nil {
		t.Fatal(err)
	}
	if _, err := src.SetFavorite("dir:foo.koplugin", true); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := ExportArchive(src, &buf); err != nil {
		t.Fatal(err)
	}
	dst, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportArchive(dst, nil, &buf, false); err != nil {
		t.Fatal(err)
	}
	got := dst.Favorites()
	if len(got) != 2 || got[0] != "dir:foo.koplugin" || got[1] != "gh:koreader/plugin-example" {
		t.Errorf("favorites po imporcie = %v", got)
	}
}

// TASK-43: plugin origin from the inventory - only known values, fallback by name.
func TestReportPluginsOrigin(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Device{}
	rep := &PluginReport{Installed: []InstalledPlugin{
		{Dir: "reczna.koplugin", Origin: "manual"},
		{Dir: "calibre.koplugin", Origin: "builtin"},
		{Dir: "kosync.koplugin"},                                  // old plugin: fallback by name
		{Dir: "Calibre.koplugin"},                                 // letter case does not matter
		{Dir: "nieznana.koplugin"},                                // unknown, no origin
		{Dir: "obca.koplugin", Origin: "<script>"},                // junk from the reader
		{Dir: "dluga.koplugin", Origin: strings.Repeat("m", 500)}, // trimmed and rejected
		{Dir: "foo.koplugin", Managed: true, Origin: "builtin"},   // the reader reported it, the server accepts a known value
		{Dir: "wsparta.koplugin", Managed: true},                  // managed: no guessing
		{Dir: "statistics.koplugin", Origin: "manual"},            // the reader's report takes precedence over the list
	}}
	if err := st.ReportPlugins(d, rep); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range d.PluginInventory {
		got[p.Dir] = p.Origin
	}
	want := map[string]string{
		"reczna.koplugin": "manual", "calibre.koplugin": "builtin", "kosync.koplugin": "builtin", "Calibre.koplugin": "builtin",
		"nieznana.koplugin": "", "obca.koplugin": "", "dluga.koplugin": "", "foo.koplugin": "builtin", "wsparta.koplugin": "",
		"statistics.koplugin": "manual",
	}
	for dir, w := range want {
		if got[dir] != w {
			t.Errorf("origin %s = %q, chcę %q", dir, got[dir], w)
		}
	}
	// the origin field ends up in the panel JSON only when it is set
	b, _ := json.Marshal(d.PluginInventory)
	if !strings.Contains(string(b), `"origin":"manual"`) || strings.Contains(string(b), `"origin":""`) {
		t.Errorf("JSON inwentarza: %s", b)
	}
}

// TASK-66: results from successive reports merge per directory - the newer wins, and a report
// without an entry for a given directory does not delete its previous result.
func TestReportPluginsMergesResults(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Device{}
	inst := []InstalledPlugin{{Dir: "calibre.koplugin"}}
	shaKopad, shaVortpaf := strings.Repeat("e97e", 16), strings.Repeat("fedc", 16)
	// report 1 (23:20:01 on the Deck): a kopad error from an earlier run + vortpaf ok
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Results: []PluginResult{
		{Dir: "kopad.koplugin", SHA256: shaKopad, Action: "install", Status: "error", Error: "ręcznie"},
		{Dir: "vortpaf.koplugin", SHA256: shaVortpaf, Action: "update", Status: "ok"},
	}}); err != nil {
		t.Fatal(err)
	}
	first := d.PluginResults
	// report 2: the next run installed kopad; nothing new about vortpaf
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Results: []PluginResult{
		{Dir: "kopad.koplugin", SHA256: shaKopad, Action: "install", Status: "ok"},
	}}); err != nil {
		t.Fatal(err)
	}
	got := map[string]PluginResult{}
	for _, r := range d.PluginResults {
		got[r.Dir] = r
	}
	if len(d.PluginResults) != 2 || got["kopad.koplugin"].Status != "ok" || got["kopad.koplugin"].Error != "" {
		t.Fatalf("kopad: nowszy wynik ma wygrać: %+v", d.PluginResults)
	}
	if got["vortpaf.koplugin"].Status != "ok" || got["vortpaf.koplugin"].SHA256 != shaVortpaf {
		t.Fatalf("vortpaf: starszy wynik innego katalogu ma zostać: %+v", d.PluginResults)
	}
	if first[0].Status != "error" {
		t.Fatalf("poprzedni slice zmieniony w miejscu: %+v", first)
	}
	// within one report a later entry for the same directory wins; unknown status = error
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Results: []PluginResult{
		{Dir: "kopad.koplugin", Action: "update", Status: "error", Error: "x"},
		{Dir: "kopad.koplugin", Action: "update", Status: "rejected"},
		{Dir: "obca.koplugin", Status: "<script>"},
	}}); err != nil {
		t.Fatal(err)
	}
	got = map[string]PluginResult{}
	for _, r := range d.PluginResults {
		got[r.Dir] = r
	}
	if got["kopad.koplugin"].Status != "rejected" || got["obca.koplugin"].Status != "error" {
		t.Fatalf("kolejność w raporcie / status: %+v", d.PluginResults)
	}
	// a report without results deletes nothing
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst}); err != nil {
		t.Fatal(err)
	}
	if len(d.PluginResults) != 3 {
		t.Fatalf("raport bez wyników skasował wyniki: %+v", d.PluginResults)
	}
}

// TASK-65: a warning about a directory that KOReader does not load - only when the reader explicitly
// reported root_loaded=false; an old plugin (without the field) and root_loaded=true clear it.
func TestReportPluginsRootUnloaded(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Device{}
	inst := []InstalledPlugin{{Dir: "calibre.koplugin"}}
	var rep PluginReport
	body := `{"installed":[{"dir":"calibre.koplugin"}],"root":"/home/deck/.var/app/rocks.koreader.KOReader/config/koreader/plugins","root_loaded":false,"extra_paths":["/opt/koreader-shared/plugins"]}`
	if err := json.Unmarshal([]byte(body), &rep); err != nil {
		t.Fatal(err)
	}
	if err := st.ReportPlugins(d, &rep); err != nil {
		t.Fatal(err)
	}
	if !d.PluginRootUnloaded || !strings.HasSuffix(d.PluginRoot, "/koreader/plugins") || len(d.PluginExtraPaths) != 1 {
		t.Fatalf("ostrzeżenie nie zapisane: %+v", d)
	}
	b, _ := json.Marshal(d)
	if !strings.Contains(string(b), `"plugin_root_unloaded":true`) {
		t.Fatalf("brak pola w JSON-ie panelu: %s", b)
	}
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst}); err != nil { // old plugin
		t.Fatal(err)
	}
	if d.PluginRootUnloaded || d.PluginRoot != "" || d.PluginExtraPaths != nil {
		t.Fatalf("stary plugin: ostrzeżenie ma zniknąć: %+v", d)
	}
	yes := true
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Root: "/x", RootLoaded: &yes}); err != nil {
		t.Fatal(err)
	}
	if d.PluginRootUnloaded || d.PluginRoot != "" {
		t.Fatalf("root_loaded=true: bez ostrzeżenia: %+v", d)
	}
}

// TASK-97: the reader reports "pending" (a manual copy waits for consent to adoption): the status
// stays, replaces the old "manually installed" error, and a later "ok" result replaces it.
func TestReportPluginsPendingAdopt(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &Device{}
	inst := []InstalledPlugin{{Dir: "simpleui.koplugin"}}
	sha := strings.Repeat("ab12", 16)
	last := func() PluginResult {
		if len(d.PluginResults) != 1 {
			t.Fatalf("chcę jeden wynik: %+v", d.PluginResults)
		}
		return d.PluginResults[0]
	}
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Results: []PluginResult{
		{Dir: "simpleui.koplugin", SHA256: sha, Action: "install", Status: "error", Error: "ręcznie zainstalowana"},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Results: []PluginResult{
		{Dir: "simpleui.koplugin", SHA256: sha, Action: "adopt", Status: "pending", Error: "czeka na zgodę"},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := last(); r.Status != "pending" || r.Action != "adopt" {
		t.Fatalf("pending ma zastąpić błąd i zostać pendingiem: %+v", r)
	}
	if err := st.ReportPlugins(d, &PluginReport{Installed: inst, Results: []PluginResult{
		{Dir: "simpleui.koplugin", SHA256: sha, Action: "adopt", Status: "ok"},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := last(); r.Status != "ok" || r.Error != "" {
		t.Fatalf("ok po pending: %+v", r)
	}
}
