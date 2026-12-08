package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TASK-85: kabel USB — atomowa wymiana pluginu i konfiguracji, zachowane lokalne
// wybory, jedno skanowanie i jedno parowanie naraz.

func embeddedPluginFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := pluginFS.ReadFile("plugin/koligilo.koplugin/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func noWorkDirs(t *testing.T, pluginsDir string) {
	t.Helper()
	ents, _ := os.ReadDir(pluginsDir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".koligilo-") {
			t.Errorf("została pozostałość wymiany: %s", e.Name())
		}
		if strings.HasSuffix(e.Name(), ".koplugin") && e.Name() != usbPluginDir {
			t.Errorf("drugi katalog *.koplugin: %s", e.Name())
		}
	}
}

func TestInstallPluginDirReplacesWholeDirectory(t *testing.T) {
	plugins := t.TempDir()
	old := filepath.Join(plugins, usbPluginDir)
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "main.lua"), []byte("-- stara"), 0o644)
	os.WriteFile(filepath.Join(old, "usuniety_w_nowej.lua"), []byte("x"), 0o644)
	if err := installPluginDir(plugins); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(old, "main.lua"))
	if string(got) != string(embeddedPluginFile(t, "main.lua")) {
		t.Error("main.lua nie jest nową wersją")
	}
	if _, err := os.Stat(filepath.Join(old, "usuniety_w_nowej.lua")); err == nil {
		t.Error("plik usunięty w nowej wersji został na czytniku")
	}
	noWorkDirs(t, plugins)
	// świeży czytnik (bez starego katalogu)
	fresh := t.TempDir()
	if err := installPluginDir(fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fresh, usbPluginDir, "_meta.lua")); err != nil {
		t.Error("brak _meta.lua po instalacji na świeżym czytniku")
	}
	noWorkDirs(t, fresh)
}

func TestInstallPluginDirRestoresOldOnFailure(t *testing.T) {
	plugins := t.TempDir()
	old := filepath.Join(plugins, usbPluginDir)
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "main.lua"), []byte("-- stara"), 0o644)
	saved := pluginRename
	pluginRename = func(string, string) error { return errors.New("dysk zniknął") }
	defer func() { pluginRename = saved }()
	if err := installPluginDir(plugins); err == nil {
		t.Fatal("błąd zamiany nie został zgłoszony")
	}
	got, _ := os.ReadFile(filepath.Join(old, "main.lua"))
	if string(got) != "-- stara" {
		t.Errorf("stara wersja nie wróciła: %q", got)
	}
	noWorkDirs(t, plugins)
}

const sampleLuaSettings = `-- /mnt/onboard/.adds/koreader/settings/koligilo.lua
return {
    ["auto_sync"] = false,
    ["base"] = {
        ["auto_sync"] = true,
        ["settings/x.lua|rendezvous"] = "\"https://zle.example\"",
    },
    ["consents_hint_shown"] = true,
    ["plugins_allowed"] = true,
    ["rendezvous"] = "https://rv.example.org",
    ["server"] = "http://192.168.1.2:7210",
    ["token"] = "dev-stary",
}
`

func TestReadKeptSettings(t *testing.T) {
	k := readKeptSettings([]byte(sampleLuaSettings))
	if v, ok := k.bools["auto_sync"]; !ok || v {
		t.Errorf("auto_sync: %v %v (zagnieżdżony wpis w base nie może wygrać)", v, ok)
	}
	if !k.bools["consents_hint_shown"] {
		t.Error("consents_hint_shown nie przeczytane")
	}
	if k.rendezvous != "https://rv.example.org" {
		t.Errorf("rendezvous: %q", k.rendezvous)
	}
	for _, bad := range []string{
		"    [\"rendezvous\"] = \"https://a.example\\\"..os.exit()..\\\"\",\n",
		"    [\"rendezvous\"] = \"javascript:alert(1)\",\n",
		"    [\"auto_sync\"] = nil,\n",
		"error('x')",
		"",
	} {
		k := readKeptSettings([]byte("return {\n" + bad + "}\n"))
		if k.rendezvous != "" || len(k.bools) != 0 {
			t.Errorf("przyjęto %q: %+v", bad, k)
		}
	}
}

func TestPairDiskKeepsLocalChoicesOnly(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "settings"), 0o755)
	os.MkdirAll(filepath.Join(dir, "plugins"), 0o755)
	os.WriteFile(filepath.Join(dir, "settings", "koligilo.lua"), []byte(sampleLuaSettings), 0o644)
	if err := pairDisk(dir, "http://192.168.1.9:7210", "dev-nowy", "abcd"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings", "koligilo.lua"))
	s := string(b)
	for _, want := range []string{`["token"] = "dev-nowy"`, `["server"] = "http://192.168.1.9:7210"`, `["device_id"] = "abcd"`,
		`["auto_sync"] = false,`, `["consents_hint_shown"] = true,`, `["rendezvous"] = "https://rv.example.org",`, `["base"] = {},`} {
		if !strings.Contains(s, want) {
			t.Errorf("brak %s w:\n%s", want, s)
		}
	}
	for _, bad := range []string{"plugins_allowed", "dev-stary", "zle.example"} {
		if strings.Contains(s, bad) {
			t.Errorf("przeniesiono %s:\n%s", bad, s)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "settings", "koligilo.lua.koligilo-tmp")); err == nil {
		t.Error("został plik tymczasowy konfiguracji")
	}
	noWorkDirs(t, filepath.Join(dir, "plugins"))
	// świeży czytnik: same wymagane klucze
	fresh := t.TempDir()
	os.MkdirAll(filepath.Join(fresh, "plugins"), 0o755)
	if err := pairDisk(fresh, "http://192.168.1.9:7210", "dev-x", "id"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(fresh, "settings", "koligilo.lua"))
	if strings.Contains(string(b), "auto_sync") || strings.Contains(string(b), "rendezvous") {
		t.Errorf("świeży czytnik dostał niewybrane klucze:\n%s", b)
	}
}

func TestFindReadersSerializedAndCached(t *testing.T) {
	var calls int32
	savedScan, savedTTL := scanReaders, readersTTL
	scanReaders = func() []Reader {
		atomic.AddInt32(&calls, 1)
		time.Sleep(50 * time.Millisecond)
		return []Reader{{ID: "x", Kind: "dysk", Label: "Kobo"}}
	}
	readersTTL = time.Minute
	forgetReaders()
	defer func() { scanReaders, readersTTL = savedScan, savedTTL; forgetReaders() }()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := findReaders(); len(r) != 1 {
				t.Errorf("wynik: %v", r)
			}
		}()
	}
	wg.Wait()
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("równoległe zapytania skanowały %d razy, chcę 1", n)
	}
	forgetReaders()
	findReaders()
	if n := atomic.LoadInt32(&calls); n != 2 {
		t.Errorf("po unieważnieniu: %d skanowań, chcę 2", n)
	}
}

func TestUSBPairOneAtATime(t *testing.T) {
	dk := newTestDesktop(t)
	usbPairMu.Lock()
	code, out := panelDo(t, dk, "POST", "/api/local/usb/pair", map[string]string{"id": "x"})
	usbPairMu.Unlock()
	if code != 409 || out["error"] == nil {
		t.Errorf("drugie parowanie naraz: %d %v, chcę 409", code, out)
	}
}

func TestPairUSBRefusesUnauthorized(t *testing.T) {
	added := false
	tg := usbTarget{server: "http://192.168.1.2:7210",
		add:  func(Reader) (string, string, error) { added = true; return "id", "tok", nil },
		undo: func(string) {}}
	if _, err := pairUSB(tg, Reader{ID: "SER", Kind: "android", Unauthorized: true}); err == nil {
		t.Error("urządzenie bez zgody adb sparowane")
	}
	if added {
		t.Error("urządzenie bez zgody adb założone na serwerze")
	}
}

func TestDedupRoots(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "KOBOeReader")
	os.MkdirAll(real, 0o755)
	link := filepath.Join(base, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("brak dowiązań:", err)
	}
	got := dedupRoots([]string{real, link, real + string(os.PathSeparator)})
	if len(got) != 1 || got[0] != real {
		t.Errorf("dedupRoots: %v", got)
	}
}
