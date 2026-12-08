package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Parowanie kablem: panel na komputerze sam znajduje podłączony czytnik,
// zakłada go na serwerze, wgrywa plugin i zapisuje na czytniku adres serwera
// z kluczem. Działa tam, gdzie wykrywanie w Wi-Fi nie ma szans (sieci
// uczelniane z izolacją klientów, komputer na kablu, czytnik w innej sieci).
//
// Dwie drogi do czytnika:
//   - Android (Bigme, Boox, telefon): adb — wymaga włączonego debugowania USB,
//   - Kobo / Kindle / PocketBook: czytnik montuje się jako dysk z katalogiem KOReadera.

type Reader struct {
	ID       string `json:"id"`       // serial adb albo ścieżka katalogu KOReadera na dysku
	Kind     string `json:"kind"`     // "android" | "dysk"
	Label    string `json:"label"`    // np. "Bigme HiBreak", "Kobo (KOBOeReader)"
	Platform string `json:"platform"` // Android / Kobo / Kindle / PocketBook
	Paired   bool   `json:"paired"`   // na czytniku jest już konfiguracja koligilo
	// Unauthorized: urządzenie adb czeka na zgodę na debugowanie USB na swoim ekranie
	// (TASK-85) — pokazujemy je z podpowiedzią, ale nie da się go sparować.
	Unauthorized bool `json:"unauthorized,omitempty"`
}

var androidKOReaderPackages = []string{"org.koreader.launcher", "org.koreader.launcher.fdroid"}

const androidKOReaderDir = "/sdcard/koreader"

func adbPath() string {
	if p, err := exec.LookPath("adb"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		"/opt/homebrew/bin/adb", "/usr/local/bin/adb",
		filepath.Join(home, "Library/Android/sdk/platform-tools/adb"),
		filepath.Join(home, "Android/Sdk/platform-tools/adb"),
		filepath.Join(home, "AppData/Local/Android/Sdk/platform-tools/adb.exe"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func adb(args ...string) (string, error) {
	p := adbPath()
	if p == "" {
		return "", errors.New("brak adb")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Wyniki findReaders (TASK-85): panel pyta co 3 s, a jedno przejście to `adb devices`
// i kilka `adb shell` z limitem 60 s — bez zamka zawieszone adb mnożyło procesy.
// Jedno skanowanie naraz; czekający dostają świeży wynik z pamięci podręcznej.
var (
	readersMu  sync.Mutex
	readersAt  time.Time
	readersVal []Reader
)

// readersTTL: jak długo wynik skanowania jest świeży. Zmienna na potrzeby testów.
var readersTTL = 2500 * time.Millisecond

// scanReaders: właściwe skanowanie; zmienna, żeby test mógł je podmienić.
var scanReaders = scanReadersNow

// findReaders zwraca czytniki z KOReaderem podłączone kablem.
func findReaders() []Reader {
	readersMu.Lock()
	defer readersMu.Unlock()
	if !readersAt.IsZero() && time.Since(readersAt) < readersTTL {
		return readersVal
	}
	readersVal = scanReaders()
	readersAt = time.Now()
	return readersVal
}

// forgetReaders: po parowaniu stan „już ma konfigurację” się zmienił.
func forgetReaders() {
	readersMu.Lock()
	readersAt = time.Time{}
	readersMu.Unlock()
}

func scanReadersNow() []Reader {
	var out []Reader
	if adbPath() != "" {
		list, _ := adb("devices")
		for _, line := range strings.Split(list, "\n")[1:] {
			f := strings.Fields(line)
			if len(f) >= 2 && f[1] == "unauthorized" {
				out = append(out, Reader{ID: f[0], Kind: "android", Label: "Android (" + f[0] + ")",
					Platform: "Android", Unauthorized: true})
				continue
			}
			if len(f) < 2 || f[1] != "device" {
				continue
			}
			serial := f[0]
			if has, _ := adb("-s", serial, "shell", "ls", "-d", androidKOReaderDir); !strings.Contains(has, androidKOReaderDir) || strings.Contains(has, "No such") {
				continue
			}
			brand, _ := adb("-s", serial, "shell", "getprop", "ro.product.brand")
			model, _ := adb("-s", serial, "shell", "getprop", "ro.product.model")
			label := strings.TrimSpace(capitalize(brand) + " " + model)
			cfg, _ := adb("-s", serial, "shell", "cat", androidKOReaderDir+"/settings/koligilo.lua")
			out = append(out, Reader{ID: serial, Kind: "android", Label: label, Platform: "Android",
				Paired: strings.Contains(cfg, `["token"]`)})
		}
	}
	for _, root := range volumeRoots() {
		for rel, platform := range map[string]string{".adds/koreader": "Kobo", "koreader": "Kindle", "applications/koreader": "PocketBook"} {
			dir := filepath.Join(root, filepath.FromSlash(rel))
			if st, err := os.Stat(filepath.Join(dir, "plugins")); err == nil && st.IsDir() {
				cfg, _ := os.ReadFile(filepath.Join(dir, "settings", "koligilo.lua"))
				out = append(out, Reader{ID: dir, Kind: "dysk",
					Label: fmt.Sprintf("%s (%s)", platform, filepath.Base(root)), Platform: platform,
					Paired: bytes.Contains(cfg, []byte(`["token"]`))})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

func volumeRoots() []string {
	var globs []string
	switch runtime.GOOS {
	case "darwin":
		globs = []string{"/Volumes/*"}
	case "windows":
		for c := 'D'; c <= 'Z'; c++ {
			globs = append(globs, string(c)+`:\`)
		}
	default:
		u := os.Getenv("USER")
		globs = []string{"/media/" + u + "/*", "/run/media/" + u + "/*", "/media/*"}
	}
	var out []string
	for _, g := range globs {
		m, _ := filepath.Glob(g)
		out = append(out, m...)
	}
	return dedupRoots(out)
}

// dedupRoots: ten sam dysk pod kilkoma ścieżkami (dowiązania, /media/<user>/X i /media/X
// przy pustym $USER) pokazujemy raz (TASK-85). Porównanie po ścieżce kanonicznej.
func dedupRoots(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range in {
		key := p
		if r, err := filepath.EvalSymlinks(p); err == nil {
			key = r
		}
		key = filepath.Clean(key)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func capitalize(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Lokalne wybory czytnika, które ponowne parowanie kablem zachowuje (TASK-85). Zgody
// i baza NIE — to połączenie z (być może) innym serwerem. Czytamy je z istniejącego pliku
// LuaSettings wyłącznie wzorcem dla wartości prostych (bool / bezpieczny napis), na
// poziomie głównej tabeli (4 spacje wcięcia, jak pisze KOReader i koligiloSettings).
var keepBoolRe = regexp.MustCompile(`(?m)^    \["(auto_sync|consents_hint_shown)"\] = (true|false),?\r?$`)
var keepRVRe = regexp.MustCompile(`(?m)^    \["rendezvous"\] = "(https?://[A-Za-z0-9.:/_~-]{1,200})",?\r?$`)

type keptSettings struct {
	bools      map[string]bool
	rendezvous string
}

func readKeptSettings(cfg []byte) keptSettings {
	k := keptSettings{bools: map[string]bool{}}
	for _, m := range keepBoolRe.FindAllSubmatch(cfg, -1) {
		k.bools[string(m[1])] = string(m[2]) == "true"
	}
	if m := keepRVRe.FindSubmatch(cfg); m != nil {
		k.rendezvous = string(m[1])
	}
	return k
}

// koligiloSettings: plik settings/koligilo.lua w formacie LuaSettings (dofile).
func koligiloSettings(server, token, deviceID string, keep keptSettings) []byte {
	// literał Lua — nie JSON: LuaJIT nie rozumie ucieczek \uXXXX
	q := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(s) + `"`
	}
	var extra strings.Builder
	for _, key := range []string{"auto_sync", "consents_hint_shown"} {
		if v, ok := keep.bools[key]; ok {
			fmt.Fprintf(&extra, "    [%q] = %t,\n", key, v)
		}
	}
	if keep.rendezvous != "" {
		fmt.Fprintf(&extra, "    [\"rendezvous\"] = %s,\n", q(keep.rendezvous))
	}
	return []byte(fmt.Sprintf(`-- zapisane przez koligilo (parowanie kablem)
return {
    ["base"] = {},
    ["device_id"] = %s,
    ["server"] = %s,
    ["token"] = %s,
%s}
`, q(deviceID), q(server), q(token), extra.String()))
}

// writeFileAtomic: plik tymczasowy w tym samym katalogu, fsync, rename (TASK-85).
// Odłączenie kabla w trakcie zostawia stary plik albo nowy, nigdy ucięty.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".koligilo-tmp"
	// Plik tymczasowy zawsze świeży: os.Remove usuwa dowiązanie, nie jego cel, a O_EXCL
	// nie idzie za dowiązaniem podłożonym na dysku czytnika (zapis poza dysk).
	os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Katalogi robocze wymiany wtyczki — NIE mogą kończyć się na .koplugin (PluginLoader
// wczytałby je jako drugą kopię; ten sam wzorzec co instalator w pluginie).
const (
	usbPluginNew = ".koligilo-new-koligilo"
	usbPluginOld = ".koligilo-old-koligilo"
	usbPluginDir = "koligilo.koplugin"
)

// installPluginDir wymienia plugin w katalogu …/plugins (TASK-85): nowa wersja trafia
// najpierw do .koligilo-new-koligilo, potem zamiana katalogów. Nowy katalog ma tylko
// pliki z nowej wersji (pliki usunięte w nowszej wersji znikają). Błąd zamiany przywraca
// starą wersję.
func installPluginDir(pluginsDir string) error {
	newDir := filepath.Join(pluginsDir, usbPluginNew)
	oldDir := filepath.Join(pluginsDir, usbPluginOld)
	dst := filepath.Join(pluginsDir, usbPluginDir)
	os.RemoveAll(newDir)
	os.RemoveAll(oldDir) // pozostałość po przerwanej wymianie
	if err := writePluginTo(newDir); err != nil {
		os.RemoveAll(newDir)
		return err
	}
	hadOld := false
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, oldDir); err != nil {
			os.RemoveAll(newDir)
			return err
		}
		hadOld = true
	}
	if err := pluginRename(newDir, dst); err != nil {
		if hadOld {
			os.Rename(oldDir, dst)
		}
		os.RemoveAll(newDir)
		return err
	}
	os.RemoveAll(oldDir)
	return nil
}

// pluginRename: zmienna, żeby test mógł zasymulować błąd zamiany katalogów.
var pluginRename = os.Rename

// writePluginTo zapisuje pliki wbudowanego pluginu wprost do katalogu dir
// (zawartość koligilo.koplugin, bez samego katalogu).
func writePluginTo(dir string) error {
	return fs.WalkDir(pluginFS, "plugin/"+usbPluginDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "plugin/"+usbPluginDir+"/")))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		b, _ := pluginFS.ReadFile(p)
		return os.WriteFile(dst, b, 0o644)
	})
}

// provision zakłada urządzenie na serwerze (API administratora).
func provision(c LocalConfig, r Reader) (id, token string, err error) {
	body, _ := json.Marshal(map[string]string{"name": r.Label, "model": r.Label, "platform": r.Platform})
	req, _ := http.NewRequest("POST", c.Server+"/api/admin/devices", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := adminHTTPClient(10 * time.Second).Do(req) // bez przekierowań: niesie token admina
	if err != nil {
		return "", "", fmt.Errorf("serwer nie odpowiada: %w", err)
	}
	defer resp.Body.Close()
	if redirectStatus(resp.StatusCode) {
		return "", "", redirectError(resp, "/api/admin/devices")
	}
	var out struct {
		Device struct{ ID string } `json:"device"`
		Token  string              `json:"token"`
		Error  string              `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("serwer odmówił: %s", out.Error)
	}
	return out.Device.ID, out.Token, nil
}

func forget(c LocalConfig, id string) {
	req, _ := http.NewRequest("DELETE", c.Server+"/api/admin/devices/"+id, nil)
	req.Header.Set("Authorization", "Bearer "+c.AdminToken)
	if resp, err := adminHTTPClient(10 * time.Second).Do(req); err == nil {
		resp.Body.Close()
	}
}

// usbTarget: gdzie założyć urządzenie. Tryb komputera — wprost w lokalnym
// Store (bez HTTP do samego siebie: panel lokalny nie ma tokenu admina, a
// Provision i tak jest tą samą funkcją, którą woła API). Tryb „Mój serwer” —
// przez API administratora zewnętrznego serwera.
type usbTarget struct {
	server string // adres zapisywany na czytniku
	add    func(r Reader) (id, token string, err error)
	undo   func(id string)
}

func (dk *Desktop) usbTarget() (usbTarget, error) {
	c := dk.get()
	if c.Mode == ModeRemote {
		if c.Server == "" {
			return usbTarget{}, errors.New("najpierw połącz panel z serwerem")
		}
		// adres, pod którym serwer widzi się sam (public_url), nie adres panelu (TASK-84)
		srv, err := dk.remoteReaderURL(c, true)
		if err != nil {
			return usbTarget{}, err
		}
		return usbTarget{server: srv,
			add:  func(r Reader) (string, string, error) { return provision(c, r) },
			undo: func(id string) { forget(c, id) }}, nil
	}
	if err := dk.readerListenErr(); err != nil {
		return usbTarget{}, err
	}
	raw := dk.publicURL()
	if raw == "" {
		return usbTarget{}, errors.New("nie znam adresu tego komputera w sieci — wpisz go w ustawieniach serwera („Adres dla czytników”)")
	}
	pub, err := readerURLOK(raw)
	if err != nil {
		return usbTarget{}, readerURLErr(raw, err)
	}
	return usbTarget{server: pub,
		add: func(r Reader) (string, string, error) {
			d, tok, err := dk.st.Provision(r.Label, r.Label, r.Platform, "")
			if err != nil {
				return "", "", err
			}
			dk.st.SetSeenHost(d.ID, hostOfURL(pub))
			return d.ID, tok, nil
		},
		undo: func(id string) { dk.st.Forget(id) }}, nil
}

// pairUSB: serwer → plugin → konfiguracja na czytniku. Przy błędzie kopiowania
// wycofuje urządzenie z serwera, żeby nie zostawić „martwego” wpisu.
func pairUSB(t usbTarget, r Reader) (string, error) {
	if r.Unauthorized {
		return "", errors.New("potwierdź debugowanie USB na ekranie urządzenia, potem spróbuj ponownie")
	}
	if r.Kind != "android" && r.Kind != "dysk" {
		return "", errors.New("nieznany rodzaj czytnika")
	}
	id, token, err := t.add(r)
	if err != nil {
		return "", err
	}
	defer forgetReaders() // stan „już ma konfigurację” się zmienił
	switch r.Kind {
	case "android":
		err = pairAndroid(r.ID, t.server, token, id)
	case "dysk":
		err = pairDisk(r.ID, t.server, token, id)
	}
	if err != nil {
		t.undo(id)
		return "", err
	}
	if r.Kind == "android" {
		return "Gotowe. KOReader na czytniku uruchomił się ponownie i zapyta o pierwszą synchronizację.", nil
	}
	return "Gotowe. Wysuń czytnik i uruchom KOReadera ponownie (jeśli był włączony), żeby wczytał nowe połączenie — zapyta wtedy o pierwszą synchronizację.", nil
}

// pairDisk: czytnik jako dysk USB. Plugin przez wymianę katalogów, konfiguracja przez
// plik tymczasowy i rename; lokalne wybory z poprzedniej konfiguracji zostają.
// diskNoSymlinks: na dysku czytnika (który mógł przygotować ktoś inny) żaden z katalogów,
// do których piszemy, ani sam plik konfiguracji nie może być dowiązaniem — inaczej zapis
// i odczyt poszłyby poza dysk, np. do katalogu domowego na komputerze. Sprawdzamy też
// katalog nadrzędny w układach Kobo (.adds/koreader) i PocketBook (applications/koreader).
func diskNoSymlinks(dir string) error {
	paths := []string{dir, filepath.Join(dir, "settings"), filepath.Join(dir, "plugins"),
		filepath.Join(dir, "settings", "koligilo.lua")}
	if b := filepath.Base(filepath.Dir(dir)); b == ".adds" || b == "applications" {
		paths = append(paths, filepath.Dir(dir))
	}
	for _, p := range paths {
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("na czytniku %s jest dowiązaniem, a nie zwykłym katalogiem albo plikiem — nie zapisuję", p)
		}
	}
	return nil
}

func pairDisk(dir, server, token, id string) error {
	if err := diskNoSymlinks(dir); err != nil {
		return err
	}
	cfgPath := filepath.Join(dir, "settings", "koligilo.lua")
	old, _ := os.ReadFile(cfgPath)
	if err := installPluginDir(filepath.Join(dir, "plugins")); err != nil {
		return err
	}
	return writeFileAtomic(cfgPath, koligiloSettings(server, token, id, readKeptSettings(old)))
}

func pairAndroid(serial, server, token, id string) error {
	tmp, err := os.MkdirTemp("", "koligilo-usb")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	localPlugin := filepath.Join(tmp, usbPluginNew)
	if err := writePluginTo(localPlugin); err != nil {
		return err
	}
	// KOReader trzyma koligilo.lua w pamięci — zatrzymujemy go, żeby przy
	// wyjściu nie nadpisał nowej konfiguracji starą.
	installed := "" // pakiet KOReadera zainstalowany na urządzeniu (nie: uruchomiony)
	for _, pkg := range androidKOReaderPackages {
		if out, _ := adb("-s", serial, "shell", "pm", "path", pkg); strings.HasPrefix(out, "package:") {
			installed = pkg
			adb("-s", serial, "shell", "am", "force-stop", pkg)
		}
	}
	// stara konfiguracja czytana dopiero po zatrzymaniu KOReadera (mógł ją właśnie zapisać)
	oldCfg, _ := adb("-s", serial, "shell", "cat", androidKOReaderDir+"/settings/koligilo.lua")
	cfgPath := filepath.Join(tmp, "koligilo.lua")
	if err := os.WriteFile(cfgPath, koligiloSettings(server, token, id, readKeptSettings([]byte(oldCfg))), 0o644); err != nil {
		return err
	}
	// Wymiana jak na dysku (TASK-85): wgranie do katalogu roboczego (nazwa bez .koplugin),
	// potem zamiana katalogów jednym poleceniem powłoki; przy błędzie stara wersja wraca.
	plugins := androidKOReaderDir + "/plugins"
	adb("-s", serial, "shell", "mkdir", "-p", plugins)
	adb("-s", serial, "shell", "rm", "-rf", plugins+"/"+usbPluginNew, plugins+"/"+usbPluginOld)
	if out, err := adb("-s", serial, "push", localPlugin, plugins+"/"+usbPluginNew); err != nil {
		adb("-s", serial, "shell", "rm", "-rf", plugins+"/"+usbPluginNew)
		return fmt.Errorf("nie udało się wgrać pluginu: %s", out)
	}
	swap := fmt.Sprintf("cd %s && { [ ! -e %s ] || mv %s %s; } && { mv %s %s || { [ ! -e %s ] || mv %s %s; false; }; } && rm -rf %s && echo koligilo-ok",
		plugins, usbPluginDir, usbPluginDir, usbPluginOld, usbPluginNew, usbPluginDir, usbPluginOld, usbPluginOld, usbPluginDir, usbPluginOld)
	if out, _ := adb("-s", serial, "shell", swap); !strings.Contains(out, "koligilo-ok") {
		adb("-s", serial, "shell", "rm", "-rf", plugins+"/"+usbPluginNew)
		return fmt.Errorf("nie udało się podmienić pluginu: %s", out)
	}
	adb("-s", serial, "shell", "mkdir", "-p", androidKOReaderDir+"/settings")
	tmpCfg := androidKOReaderDir + "/settings/koligilo.lua.koligilo-tmp"
	if out, err := adb("-s", serial, "push", cfgPath, tmpCfg); err != nil {
		return fmt.Errorf("nie udało się zapisać konfiguracji: %s", out)
	}
	if out, _ := adb("-s", serial, "shell", "mv -f "+tmpCfg+" "+androidKOReaderDir+"/settings/koligilo.lua && echo koligilo-ok"); !strings.Contains(out, "koligilo-ok") {
		return fmt.Errorf("nie udało się zapisać konfiguracji: %s", out)
	}
	if installed != "" {
		adb("-s", serial, "shell", "monkey", "-p", installed, "-c", "android.intent.category.LAUNCHER", "1")
	}
	return nil
}

// --- HTTP (tylko tryb desktopowy) ---

var usbPairMu sync.Mutex

func (dk *Desktop) usbRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/local/usb", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"readers": findReaders(), "adb": adbPath() != ""})
	})
	m.HandleFunc("POST /api/local/usb/pair", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		// jedno parowanie kablem naraz (TASK-85): dwie karty panelu = dwa urządzenia, jedno sierota
		if !usbPairMu.TryLock() {
			writeJSON(w, 409, map[string]string{"error": "parowanie kablem już trwa — poczekaj na jego koniec"})
			return
		}
		defer usbPairMu.Unlock()
		t, err := dk.usbTarget()
		if err != nil {
			writeJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
		for _, rd := range findReaders() {
			if rd.ID == in.ID {
				msg, err := pairUSB(t, rd)
				if err != nil {
					writeJSON(w, 500, map[string]string{"error": err.Error()})
					return
				}
				writeJSON(w, 200, map[string]string{"message": msg})
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "czytnik zniknął — sprawdź kabel"})
	})
}
