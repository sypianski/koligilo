package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// TASK-70: data directory lock - a second process (here: a second OpenStore) gets
// a readable error instead of overwriting the state; reading (export) goes without the lock.
func TestOpenStoreLocksDataDir(t *testing.T) {
	dir := t.TempDir()
	st, _, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = OpenStore(dir)
	if err == nil || !strings.Contains(err.Error(), "inny proces") {
		t.Fatalf("drugie OpenStore: %v, chcę czytelny błąd o zajętym katalogu", err)
	}
	sh, _, err := OpenStoreShared(dir)
	if err != nil {
		t.Fatalf("odczyt bez blokady: %v", err)
	}
	if sh.lock != nil {
		t.Error("OpenStoreShared nie powinien trzymać blokady")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st2, _, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("po Close blokada powinna być wolna: %v", err)
	}
	st2.Close()
	st2.Close() // idempotent
}

// A failed open (corrupted state.json) releases the lock.
func TestOpenStoreFailureReleasesLock(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/state.json", []byte("{nie json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenStore(dir); err == nil {
		t.Fatal("uszkodzony stan powinien dać błąd")
	}
	os.Remove(dir + "/state.json")
	st, _, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("blokada została po nieudanym otwarciu: %v", err)
	}
	st.Close()
}

// Pending()/PollPair return copies: a parallel Decide does not race with JSON
// serialized after the lock is released (meaningful under -race).
func TestPendingReturnsCopies(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.NewPairRequest("Kobo", "Libra", "kobo", "2026.06")
	if err != nil {
		t.Fatal(err)
	}
	list := st.Pending()
	if len(list) != 1 || list[0] == p || list[0].ID != p.ID {
		t.Fatalf("Pending ma oddać kopię: %v", list)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); st.Decide(p.ID, true) }()
	go func() {
		defer wg.Done()
		for _, q := range list {
			_ = q.Status // read without the lock, as adminState does
		}
	}()
	wg.Wait()
	if list[0].Status != "pending" {
		t.Errorf("kopia nie powinna zmieniać się po Decide: %q", list[0].Status)
	}
	got, _ := st.PollPair(p.ID)
	if got == p {
		t.Error("PollPair ma oddać kopię")
	}
}

func TestAnnounceFirstAdminNotToPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	announceFirstAdmin(w, "kol-SEKRET", "/dane")
	w.Close()
	var buf bytes.Buffer
	buf.ReadFrom(r)
	out := buf.String()
	if strings.Contains(out, "kol-SEKRET") {
		t.Errorf("token trafił do strumienia nie-terminalowego: %q", out)
	}
	if !strings.Contains(out, "admin-token") || !strings.Contains(out, "--out") {
		t.Errorf("brak podpowiedzi: %q", out)
	}
}

func TestSanitizeDictNameAlwaysValid(t *testing.T) {
	for in, want := range map[string]string{
		"Słownik #1; [PL]":     "Słownik 1 [PL]",
		"-_-wiodące":           "wiodące",
		"$$$":                  "",
		"emoji 📚 book":         "emoji book",
		"a%b$c@d~e":            "a b c d e",
		"(nawias) na początku": "nawias) na początku",
		"różne​znaki\u0007":    "różne znaki",
	} {
		got := sanitizeDictName(in)
		if got != want {
			t.Errorf("sanitize(%q) = %q, chcę %q", in, got, want)
		}
		if got != "" {
			if err := checkDictName(got); err != nil {
				t.Errorf("sanitize(%q) = %q nie przechodzi checkDictName: %v", in, got, err)
			}
		}
	}
}

// FAT/macOS do not distinguish letter case: two fonts "Foo.ttf"/"foo.ttf"
// cannot be active at the same time.
func TestFontCaseCollisionOneActive(t *testing.T) {
	e := newPluginEnv(t)
	_, tok, _ := e.s.st.Provision("Kobo", "", "", "")
	e.fontOK("Foo.ttf", fakeFont("\x00\x01\x00\x00", 1))
	time.Sleep(2 * time.Millisecond)
	newer := e.fontOK("foo.ttf", fakeFont("\x00\x01\x00\x00", 2))
	fs, _ := e.syncFonts(tok, true)["fonts"].([]any)
	if len(fs) != 1 || fs[0].(map[string]any)["sha256"] != newer {
		t.Fatalf("na czytnik ma trafić jedna (nowsza) wersja: %v", fs)
	}
	active := 0
	for _, f := range e.s.st.ListFonts() {
		if f.Active {
			active++
		}
	}
	if active != 1 {
		t.Errorf("aktywnych wersji: %d, chcę 1", active)
	}
}

func TestDictCaseCollisionReplacesOlder(t *testing.T) {
	e := newPluginEnv(t)
	e.dictOK("a.zip", zipOf(t, withPrefix("x/", starDict("x", "Pierwszy"))), "Gcide")
	e.dictOK("b.zip", zipOf(t, withPrefix("x/", starDict("x", "Drugi"))), "gcide")
	var names []string
	for _, d := range e.s.st.ListDicts() {
		names = append(names, d.Name)
	}
	if len(names) != 1 || names[0] != "gcide" {
		t.Errorf("starsza wersja o nazwie różniącej się wielkością liter powinna zniknąć: %v", names)
	}
}

func TestGHRedirectRefusesDowngradeWithToken(t *testing.T) {
	mk := func(raw string) *http.Request { r, _ := http.NewRequest("GET", raw, nil); return r }
	if err := ghCheckRedirect(mk("http://codeload.github.com/x"), []*http.Request{mk("https://api.github.com/y")}); err == nil {
		t.Error("https→http powinno być odrzucone")
	}
	if err := ghCheckRedirect(mk("https://codeload.github.com/x"), []*http.Request{mk("https://api.github.com/y")}); err != nil {
		t.Errorf("https→https wolno: %v", err)
	}
	via := make([]*http.Request, 5)
	for i := range via {
		via[i] = mk("https://api.github.com/y")
	}
	if err := ghCheckRedirect(mk("https://api.github.com/z"), via); err == nil {
		t.Error("za długi łańcuch przekierowań")
	}
	// the local test (http->http) still works
	if err := ghCheckRedirect(mk("http://127.0.0.1/b"), []*http.Request{mk("http://127.0.0.1/a")}); err != nil {
		t.Errorf("http→http: %v", err)
	}
}

func TestGalleryZipballEntryLimit(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i <= galleryMaxEntries; i++ {
		zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("repo-sha/d/%d", i), Method: zip.Store})
	}
	zw.Close()
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := packGalleryPlugin(zr, "x.koplugin", "", ""); err == nil || !strings.Contains(err.Error(), "wpisów") {
		t.Errorf("zipball z za dużą liczbą wpisów: %v", err)
	}
}

// moveHere: the computer sets the "migrating" state on the server - readers get 503,
// until the server gets "moved" (then 410) or the computer turns the state off.
func TestServerMovingState(t *testing.T) {
	e := newPairEnv(t, "")
	_, tok, _ := e.s.st.Provision("Deck", "", "", "")
	if c, _ := e.do("GET", "/api/v1/sync", nil, tok, ""); c != 200 {
		t.Fatalf("przed przenosinami: %d", c)
	}
	if c, _ := e.adm("POST", "/api/admin/moving", map[string]bool{"on": true}); c != 200 {
		t.Fatalf("moving on: %d", c)
	}
	if c, _ := e.do("GET", "/api/v1/sync", nil, tok, ""); c != 503 {
		t.Errorf("w trakcie przenosin: %d, chcę 503", c)
	}
	if c, _ := e.do("POST", "/api/admin/moving", map[string]bool{"on": true}, "zly", ""); c != 401 {
		t.Errorf("bez tokenu admina: %d", c)
	}
	e.adm("POST", "/api/admin/moving", map[string]bool{"on": false})
	if c, _ := e.do("GET", "/api/v1/sync", nil, tok, ""); c != 200 {
		t.Errorf("po wyłączeniu: %d", c)
	}
	// "moved" ends the migration state and switches to 410
	e.adm("POST", "/api/admin/moving", map[string]bool{"on": true})
	if c, _ := e.adm("POST", "/api/admin/moved", map[string]string{"moved_to": "http://192.168.1.5:7210"}); c != 200 {
		t.Fatalf("moved: %d", c)
	}
	if e.s.st.Moving() {
		t.Error("moved powinno zdjąć stan przenoszenia")
	}
	if c, _ := e.do("GET", "/api/v1/sync", nil, tok, ""); c != 410 {
		t.Errorf("po przenosinach: %d, chcę 410", c)
	}
}

func TestMovingExpires(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.SetMoving(20 * time.Millisecond)
	if !st.Moving() {
		t.Fatal("stan powinien trwać")
	}
	time.Sleep(40 * time.Millisecond)
	if st.Moving() {
		t.Error("stan powinien wygasnąć sam")
	}
}
