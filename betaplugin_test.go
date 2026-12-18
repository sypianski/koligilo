package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TASK-98: wtyczka beta pobierana przez serwer z wydań dla czytników na kanale beta.
// Nigdzie prawdziwa sieć: GitHub udaje fakeGitHub z selfupdate_test.go.

// betaZip składa ZIP wtyczki; mod pozwala zepsuć zawartość.
func betaZip(t *testing.T, ver string, mod func(files map[string]string) map[string]string) []byte {
	t.Helper()
	files := map[string]string{
		"koligilo.koplugin/_meta.lua": `return { name = "koligilo", version = "` + ver + `" }` + "\n",
		"koligilo.koplugin/main.lua":  "return {}\n",
		"koligilo.koplugin/sync.lua":  "return {}\n",
	}
	if mod != nil {
		files = mod(files)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCheckPluginZip(t *testing.T) {
	if err := checkPluginZip(betaZip(t, "0.14.0-beta.1", nil), "0.14.0-beta.1"); err != nil {
		t.Fatalf("poprawny zip: %v", err)
	}
	cases := map[string]struct {
		mod  func(map[string]string) map[string]string
		want string
	}{
		"inna wersja w _meta": {nil, "0.14.0-beta.2"},
		"brak main.lua": {func(f map[string]string) map[string]string {
			delete(f, "koligilo.koplugin/main.lua")
			return f
		}, "0.14.0-beta.1"},
		"brak sync.lua": {func(f map[string]string) map[string]string {
			delete(f, "koligilo.koplugin/sync.lua")
			return f
		}, "0.14.0-beta.1"},
		"zip-slip": {func(f map[string]string) map[string]string {
			f["koligilo.koplugin/../evil.lua"] = "x"
			return f
		}, "0.14.0-beta.1"},
		"drugi katalog": {func(f map[string]string) map[string]string {
			f["inna.koplugin/main.lua"] = "x"
			return f
		}, "0.14.0-beta.1"},
		"ścieżka bezwzględna": {func(f map[string]string) map[string]string {
			f["/etc/passwd"] = "x"
			return f
		}, "0.14.0-beta.1"},
		"backslash": {func(f map[string]string) map[string]string {
			f["koligilo.koplugin\\x.lua"] = "x"
			return f
		}, "0.14.0-beta.1"},
	}
	for name, c := range cases {
		if err := checkPluginZip(betaZip(t, "0.14.0-beta.1", c.mod), c.want); err == nil {
			t.Errorf("%s: powinno być odrzucone", name)
		}
	}
	if err := checkPluginZip([]byte("to nie zip"), "0.14.0-beta.1"); err == nil {
		t.Error("śmieci zamiast zipa")
	}
	// bomba rozpakowania: jeden plik większy niż limit
	big := betaZip(t, "0.14.0-beta.1", func(f map[string]string) map[string]string {
		f["koligilo.koplugin/duzy.bin"] = strings.Repeat("a", betaMaxUnz+1)
		return f
	})
	if err := checkPluginZip(big, "0.14.0-beta.1"); err == nil {
		t.Error("limit rozpakowania")
	}
}

// betaGitHub: wydania z betą i stabilną; plik wtyczki w assecie `koligilo.koplugin.zip`.
func betaGitHub(t *testing.T, ver string, zipBody []byte, digest bool) *fakeGitHub {
	t.Helper()
	d := ""
	if digest {
		d = shaHex(zipBody)
	}
	g := newFakeGitHub(t, releaseJSON("0.13.4"), map[string][]byte{"v" + ver + "/koligilo.koplugin.zip": zipBody})
	g.list = `[` + releaseJSON("0.13.4") + `,{"tag_name":"v` + ver + `","prerelease":true,"body":"beta","assets":[` +
		assetJSON(betaAsset, len(zipBody), d) + `]}]`
	return g
}

func newTestBeta(t *testing.T, g *fakeGitHub) (*betaPlugin, string) {
	t.Helper()
	dir := t.TempDir()
	bp := newBetaPlugin(dir)
	up := g.updater(t, "0.13.4")
	up.SetChannel(ChannelBeta)
	up.dirFn = bp.dir
	bp.up = up
	return bp, dir
}

func TestBetaPluginRefresh(t *testing.T) {
	zb := betaZip(t, "0.14.0-beta.1", nil)
	g := betaGitHub(t, "0.14.0-beta.1", zb, true)
	bp, dir := newTestBeta(t, g)

	if bp.Info() != nil || bp.Status() != nil {
		t.Fatal("przed pierwszym sprawdzeniem nic nie ma być")
	}
	bp.refresh(context.Background())
	info := bp.Info()
	if info == nil || info["version"] != "0.14.0-beta.1" || info["sha256"] != shaHex(zb) || info["size"] != len(zb) || info["url"] != betaZipPath {
		t.Fatalf("Info: %v (status %+v)", info, bp.Status())
	}
	if !bytes.Equal(bp.bytes(), zb) {
		t.Error("bajty pliku")
	}
	st := bp.Status()
	if st == nil || st.Version != "0.14.0-beta.1" || st.Error != "" || st.CheckedAt == "" {
		t.Errorf("status: %+v", st)
	}
	// plik zostaje na dysku (tylko ta wersja) i wraca po restarcie bez sieci
	ents, _ := os.ReadDir(filepath.Join(dir, "selfupdate"))
	if len(ents) != 1 || ents[0].Name() != "koligilo.koplugin-0.14.0-beta.1.zip" {
		t.Errorf("katalog roboczy: %v", ents)
	}
	again := newBetaPlugin(dir)
	if again.Info() == nil || again.Info()["version"] != "0.14.0-beta.1" {
		t.Errorf("po restarcie: %v", again.Info())
	}
	// kolejne sprawdzenie tej samej wersji nie pobiera pliku drugi raz
	files := g.fileHits.Load()
	bp.refresh(context.Background())
	if g.fileHits.Load() != files {
		t.Error("ta sama wersja nie powinna być pobierana ponownie")
	}
}

func TestBetaPluginRejects(t *testing.T) {
	ctx := context.Background()
	zb := betaZip(t, "0.14.0-beta.1", nil)

	// bez sumy w wydaniu: to kod, więc żadnego „pobierz bez weryfikacji”
	g := betaGitHub(t, "0.14.0-beta.1", zb, false)
	bp, _ := newTestBeta(t, g)
	bp.refresh(ctx)
	if bp.Info() != nil || bp.Status() == nil || bp.Status().Error == "" {
		t.Errorf("bez sumy: info %v, status %+v", bp.Info(), bp.Status())
	}

	// plik nie zgadza się z sumą z wydania
	g = betaGitHub(t, "0.14.0-beta.1", zb, true)
	g.files["v0.14.0-beta.1/koligilo.koplugin.zip"] = append(append([]byte{}, zb...), 'x')
	bp, _ = newTestBeta(t, g)
	bp.refresh(ctx)
	if bp.Info() != nil || bp.Status().Error == "" {
		t.Errorf("zła suma: %v %+v", bp.Info(), bp.Status())
	}

	// wersja w _meta.lua inna niż tag wydania
	bad := betaZip(t, "0.99.0", nil)
	g = betaGitHub(t, "0.14.0-beta.1", bad, true)
	bp, dir := newTestBeta(t, g)
	bp.refresh(ctx)
	if bp.Info() != nil || bp.Status().Error == "" {
		t.Errorf("zła wersja w _meta: %v %+v", bp.Info(), bp.Status())
	}
	if ents, _ := os.ReadDir(filepath.Join(dir, "selfupdate")); len(ents) != 0 {
		t.Errorf("odrzucony plik nie może zostać na dysku: %v", ents)
	}

	// wydanie bez pliku wtyczki
	g = betaGitHub(t, "0.14.0-beta.1", zb, true)
	g.list = `[{"tag_name":"v0.14.0-beta.1","prerelease":true,"assets":[` + assetJSON("koligilo.dmg", 3, "") + `]}]`
	bp, _ = newTestBeta(t, g)
	bp.refresh(ctx)
	if bp.Info() != nil || !strings.Contains(bp.Status().Error, betaAsset) {
		t.Errorf("brak assetu: %v %+v", bp.Info(), bp.Status())
	}

	// uszkodzony plik na dysku nie wraca po restarcie
	dir2 := t.TempDir()
	os.MkdirAll(filepath.Join(dir2, "selfupdate"), 0o755)
	os.WriteFile(filepath.Join(dir2, "selfupdate", "koligilo.koplugin-0.14.0-beta.1.zip"), []byte("śmieci"), 0o644)
	if newBetaPlugin(dir2).Info() != nil {
		t.Error("uszkodzony plik z dysku nie może być podawany czytnikom")
	}
}

func TestBetaPluginNoDowngrade(t *testing.T) {
	ctx := context.Background()
	zb := betaZip(t, "0.14.0-beta.2", nil)
	g := betaGitHub(t, "0.14.0-beta.2", zb, true)
	bp, _ := newTestBeta(t, g)
	bp.refresh(ctx)
	if bp.Info()["version"] != "0.14.0-beta.2" {
		t.Fatal("beta.2")
	}
	// GitHub chwilowo pokazuje tylko starszą betę: zostajemy przy beta.2
	older := betaZip(t, "0.14.0-beta.1", nil)
	g.list = `[{"tag_name":"v0.14.0-beta.1","prerelease":true,"assets":[` + assetJSON(betaAsset, len(older), shaHex(older)) + `]}]`
	g.files["v0.14.0-beta.1/koligilo.koplugin.zip"] = older
	bp.up.SetChannel(ChannelStable)
	bp.up.SetChannel(ChannelBeta) // kasuje cache Updatera, jak po upływie 6 h
	bp.refresh(ctx)
	if bp.Info()["version"] != "0.14.0-beta.2" {
		t.Errorf("cofnięcie do starszej bety: %v", bp.Info())
	}
}

// stableBuild: udaje serwer zbudowany ze stabilnej wersji, niezależnie od numeru bieżącego buildu.
func stableBuild(t *testing.T) {
	t.Helper()
	old := embeddedVersion
	embeddedVersion = func() string { return "0.13.4" }
	t.Cleanup(func() { embeddedVersion = old })
}

func TestSelfUpdateFor(t *testing.T) {
	stableBuild(t)
	emb := selfUpdateInfo()
	if emb == nil {
		t.Fatal("brak wbudowanej wtyczki")
	}
	embVer := emb["version"].(string)
	s := &Server{}

	// bez bety: kanał beta dostaje wbudowaną, tak samo stabilny
	if got := s.selfUpdateFor(true); got["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("beta bez pobranej bety: %v", got)
	}
	if got := s.selfUpdateFor(false); got["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("stabilny: %v", got)
	}

	// pobrana beta nowsza niż wbudowana: tylko dla kanału beta
	bp := &betaPlugin{zip: []byte("zip"), sha: strings.Repeat("a", 64), version: "99.0.0-beta.1"}
	s.beta = bp
	if got := s.selfUpdateFor(true); got["version"] != "99.0.0-beta.1" || got["url"] != betaZipPath {
		t.Errorf("beta nowsza: %v", got)
	}
	if got := s.selfUpdateFor(false); got["version"] != embVer || got["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("czytnik stabilny nie może dostać bety: %v", got)
	}
	// pobrana beta starsza niż wbudowana: wbudowana wygrywa
	bp.version = "0.0.1-beta.1"
	if got := s.selfUpdateFor(true); got["version"] != embVer {
		t.Errorf("starsza beta: %v", got)
	}
	// ta sama wersja: wbudowana (bez pobierania z sieci)
	bp.version = embVer
	if got := s.selfUpdateFor(true); got["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("remis: %v", got)
	}
}

// Czytnik prosi o betę parametrem update_channel; serwer zapamiętuje wybór (panel pokazuje plakietkę),
// podaje betę pod osobnym adresem i nie podaje jej nikomu innemu.
func TestSyncServesBetaToBetaReaders(t *testing.T) {
	stableBuild(t)
	e := newPluginEnv(t)
	d, tok, _ := e.s.st.Provision("Kobo", "", "", "")
	_ = d
	bp := &betaPlugin{zip: betaZip(t, "99.0.0-beta.1", func(f map[string]string) map[string]string {
		f["koligilo.koplugin/_meta.lua"] = `return { name = "koligilo", version = "99.0.0-beta.1" }` + "\n"
		return f
	}), sha: strings.Repeat("b", 64), version: "99.0.0-beta.1", lastPoke: time.Now()} // lastPoke: bez wyjścia do sieci
	e.s.beta = bp

	syncInfo := func(q string) map[string]any {
		rec := e.do(tok, "GET", "/api/v1/sync"+q, nil, "")
		if rec.Code != 200 {
			t.Fatalf("sync%s: %d", q, rec.Code)
		}
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		su, _ := out["self_update"].(map[string]any)
		return su
	}
	deviceChannel := func() any {
		rec := e.do(e.admin, "GET", "/api/admin/state", nil, "")
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return out["devices"].([]any)[0].(map[string]any)["update_channel"]
	}

	if su := syncInfo("?self_update=1"); su == nil || su["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("stabilny: %v", su)
	}
	if deviceChannel() != nil {
		t.Errorf("kanał stabilny nie powinien być w stanie: %v", deviceChannel())
	}
	su := syncInfo("?self_update=1&update_channel=beta")
	if su == nil || su["url"] != betaZipPath || su["version"] != "99.0.0-beta.1" {
		t.Errorf("beta: %v", su)
	}
	if deviceChannel() != "beta" {
		t.Errorf("stan urządzenia: %v", deviceChannel())
	}
	// bez zgody na samoaktualizację serwer niczego nie wskazuje, ale kanał i tak jest zapamiętany
	if su := syncInfo("?update_channel=beta"); su != nil {
		t.Errorf("bez self_update: %v", su)
	}
	// nieznana wartość = stabilny
	if su := syncInfo("?self_update=1&update_channel=nightly"); su == nil || su["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("nieznany kanał: %v", su)
	}
	if deviceChannel() != nil {
		t.Errorf("nieznany kanał nie może trafić do stanu: %v", deviceChannel())
	}

	// pobieranie bety: stały adres, bez uwierzytelnienia jak /koligilo.koplugin.zip
	rec := e.do("", "GET", betaZipPath, nil, "")
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), bp.zip) || rec.Header().Get("Content-Type") != "application/zip" {
		t.Errorf("GET beta: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	// admin state niesie status bety
	rec = e.do(e.admin, "GET", "/api/admin/state", nil, "")
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if bpst, _ := out["beta_plugin"].(map[string]any); bpst["version"] != "99.0.0-beta.1" {
		t.Errorf("beta_plugin w stanie: %v", out["beta_plugin"])
	}
	// serwer bez bety: 404
	e.s.beta = nil
	if rec := e.do("", "GET", betaZipPath, nil, ""); rec.Code != 404 {
		t.Errorf("brak bety: %d", rec.Code)
	}
}

// Serwer zbudowany z bety: jego wbudowana wtyczka to beta, więc dostają ją tylko czytniki, które same
// wybrały kanał beta; czytnik na stabilnym nie dostaje nic (jego wybór ma być uszanowany).
func TestSelfUpdateForBetaBuild(t *testing.T) {
	old := embeddedVersion
	embeddedVersion = func() string { return "0.14.0-beta.1" }
	t.Cleanup(func() { embeddedVersion = old })
	s := &Server{}
	if got := s.selfUpdateFor(false); got != nil {
		t.Errorf("stabilny czytnik przy serwerze beta: %v", got)
	}
	if got := s.selfUpdateFor(true); got == nil || got["version"] != "0.14.0-beta.1" || got["url"] != "/koligilo.koplugin.zip" {
		t.Errorf("beta czytnik przy serwerze beta: %v", got)
	}
	// pobrana nowsza beta wygrywa z wbudowaną
	s.beta = &betaPlugin{zip: []byte("z"), sha: strings.Repeat("c", 64), version: "0.14.0-beta.2"}
	if got := s.selfUpdateFor(true); got["version"] != "0.14.0-beta.2" {
		t.Errorf("nowsza pobrana beta: %v", got)
	}
}
