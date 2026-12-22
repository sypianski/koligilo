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

// USB pairing: the panel on the computer finds the connected reader itself,
// creates it on the server, uploads the plugin and writes the server address
// with the key on the reader. Works where Wi-Fi discovery has no chance (campus
// networks with client isolation, a computer on a cable, a reader on another network).
//
// Two ways to reach the reader:
//   - Android (Bigme, Boox, phone): adb - requires USB debugging enabled,
//   - Kobo / Kindle / PocketBook: the reader mounts as a disk with the KOReader directory.

type Reader struct {
	ID       string `json:"id"`       // adb serial or the path of the KOReader directory on the disk
	Kind     string `json:"kind"`     // "android" | "dysk" (disk)
	Label    string `json:"label"`    // e.g. "Bigme HiBreak", "Kobo (KOBOeReader)"
	Platform string `json:"platform"` // Android / Kobo / Kindle / PocketBook
	Paired   bool   `json:"paired"`   // the reader already has a koligilo configuration
	// Unauthorized: the adb device is waiting for USB debugging consent on its own screen
	// (TASK-85) - we show it with a hint, but it cannot be paired.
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

// findReaders results (TASK-85): the panel asks every 3 s, and one pass is `adb devices`
// plus several `adb shell` calls with a 60 s limit - without a lock, a hung adb multiplied processes.
// One scan at a time; waiters get a fresh result from the cache.
var (
	readersMu  sync.Mutex
	readersAt  time.Time
	readersVal []Reader
)

// readersTTL: how long a scan result stays fresh. A variable for tests.
var readersTTL = 2500 * time.Millisecond

// scanReaders: the actual scan; a variable so a test can replace it.
var scanReaders = scanReadersNow

// findReaders returns readers with KOReader connected by cable.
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

// forgetReaders: after pairing, the "already has a configuration" state changed.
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

// dedupRoots: the same disk under several paths (symlinks, /media/<user>/X and /media/X
// with an empty $USER) is shown once (TASK-85). Compared by canonical path.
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

// Local reader choices that re-pairing by cable preserves (TASK-85). Consents
// and the base do NOT - that is a connection to a (possibly) different server. We read them from the existing
// LuaSettings file solely with a pattern for simple values (bool / safe string), at the
// top-level table (4 spaces of indentation, as KOReader and koligiloSettings write it).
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

// koligiloSettings: the settings/koligilo.lua file in LuaSettings format (dofile).
func koligiloSettings(server, token, deviceID string, keep keptSettings) []byte {
	// Lua literal - not JSON: LuaJIT does not understand \uXXXX escapes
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

// writeFileAtomic: a temp file in the same directory, fsync, rename (TASK-85).
// Unplugging the cable midway leaves the old file or the new one, never a truncated one.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".koligilo-tmp"
	// The temp file is always fresh: os.Remove removes the symlink, not its target, and O_EXCL
	// does not follow a symlink planted on the reader's disk (a write outside the disk).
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

// Working directories of the plugin swap - they must NOT end in .koplugin (PluginLoader
// would load them as a second copy; the same pattern as the installer in the plugin).
const (
	usbPluginNew = ".koligilo-new-koligilo"
	usbPluginOld = ".koligilo-old-koligilo"
	usbPluginDir = "koligilo.koplugin"
)

// installPluginDir swaps the plugin in the .../plugins directory (TASK-85): the new version goes
// first to .koligilo-new-koligilo, then the directories are swapped. The new directory has only
// the files of the new version (files removed in the newer version disappear). A swap error restores
// the old version.
func installPluginDir(pluginsDir string) error {
	newDir := filepath.Join(pluginsDir, usbPluginNew)
	oldDir := filepath.Join(pluginsDir, usbPluginOld)
	dst := filepath.Join(pluginsDir, usbPluginDir)
	os.RemoveAll(newDir)
	os.RemoveAll(oldDir) // leftover from an interrupted swap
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

// pluginRename: a variable so a test can simulate a directory-swap error.
var pluginRename = os.Rename

// writePluginTo writes the files of the embedded plugin straight into directory dir
// (the contents of koligilo.koplugin, without the directory itself).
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

// provision creates the device on the server (administrator API).
func provision(c LocalConfig, r Reader) (id, token string, err error) {
	body, _ := json.Marshal(map[string]string{"name": r.Label, "model": r.Label, "platform": r.Platform})
	req, _ := http.NewRequest("POST", c.Server+"/api/admin/devices", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := adminHTTPClient(10 * time.Second).Do(req) // no redirects: it carries the admin token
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

// usbTarget: where to create the device. Desktop mode - directly in the local
// Store (no HTTP to itself: the local panel has no admin token, and
// Provision is the same function the API calls anyway). "Mój serwer" (remote server) mode -
// through the external server's administrator API.
type usbTarget struct {
	server string // the address written on the reader
	add    func(r Reader) (id, token string, err error)
	undo   func(id string)
}

func (dk *Desktop) usbTarget() (usbTarget, error) {
	c := dk.get()
	if c.Mode == ModeRemote {
		if c.Server == "" {
			return usbTarget{}, errors.New("najpierw połącz panel z serwerem")
		}
		// the address under which the server sees itself (public_url), not the panel address (TASK-84)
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

// pairUSB: server -> plugin -> configuration on the reader. On a copy error it
// rolls the device back from the server so as not to leave a "dead" entry.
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
	defer forgetReaders() // the "already has a configuration" state changed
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

// pairDisk: the reader as a USB disk. The plugin via directory swap, the configuration via a
// temp file and rename; local choices from the previous configuration are kept.
// diskNoSymlinks: on the reader's disk (which someone else may have prepared) none of the directories
// we write to, nor the configuration file itself, may be a symlink - otherwise writes
// and reads would go outside the disk, e.g. to the home directory on the computer. We also check
// the parent directory in the Kobo (.adds/koreader) and PocketBook (applications/koreader) layouts.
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
	// KOReader keeps koligilo.lua in memory - we stop it so that on
	// exit it does not overwrite the new configuration with the old one.
	installed := "" // a KOReader package installed on the device (not: running)
	for _, pkg := range androidKOReaderPackages {
		if out, _ := adb("-s", serial, "shell", "pm", "path", pkg); strings.HasPrefix(out, "package:") {
			installed = pkg
			adb("-s", serial, "shell", "am", "force-stop", pkg)
		}
	}
	// the old configuration is read only after KOReader is stopped (it may have just written it)
	oldCfg, _ := adb("-s", serial, "shell", "cat", androidKOReaderDir+"/settings/koligilo.lua")
	cfgPath := filepath.Join(tmp, "koligilo.lua")
	if err := os.WriteFile(cfgPath, koligiloSettings(server, token, id, readKeptSettings([]byte(oldCfg))), 0o644); err != nil {
		return err
	}
	// Swap as on the disk (TASK-85): upload to a working directory (name without .koplugin),
	// then swap directories with one shell command; on error the old version comes back.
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

// --- HTTP (desktop mode only) ---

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
		// one cable pairing at a time (TASK-85): two panel tabs = two devices, one of them an orphan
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
