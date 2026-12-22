package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// KOReader plugin store (PC-004). A plugin is Lua code with full
// privileges, so the server only stores and assigns versions -- consent to
// installation is given solely by the reader (?plugins_allowed=1 in GET /api/v1/sync),
// and every operation is confirmed by a human on the reader.
//
// ZIPs live in <data>/plugins/<sha256>.zip. We store the normalized form
// (only X.koplugin/... entries, sorted, fixed time, no __MACOSX): the reader
// gets exactly what passed validation, we compute sha256 from the same
// bytes that we serve, and the same code uploaded a second time gives the same sha.

const (
	pluginMaxZip      = 20 << 20  // limit for an uploaded ZIP
	pluginMaxUnpacked = 100 << 20 // limit after unpacking (zip bomb)
	pluginMaxFiles    = 5000
	pluginMaxMeta     = 64 << 10
)

// Version sources.
const (
	SrcUpload  = "upload"
	SrcGallery = "galeria"
	SrcDevice  = "urządzenie"
)

type PluginVersion struct {
	SHA256      string    `json:"sha256"`
	Dir         string    `json:"dir"` // e.g. "foo.koplugin"
	Name        string    `json:"name"`
	Fullname    string    `json:"fullname"`
	Description string    `json:"description"`
	Version     string    `json:"version"`
	Size        int64     `json:"size"`
	Source      string    `json:"source"`               // upload | gallery | device
	SourceRef   string    `json:"source_ref,omitempty"` // owner/repo@sha or device ID
	Path        string    `json:"path,omitempty"`       // TASK-12: path of *.koplugin relative to the repo root (gallery, monorepo); "" = root
	Approved    bool      `json:"approved"`             // a version from a device awaits admin approval
	Added       time.Time `json:"added"`
	Dev         string    `json:"dev,omitempty"` // TASK-68.4: ID of the reader that sent the version (limits on pending ones)
}

// InstalledPlugin -- an inventory entry reported by the reader.
type InstalledPlugin struct {
	Dir  string `json:"dir"`
	Name string `json:"name,omitempty"`
	// Fullname: human-readable name from the reader's _meta.lua (e.g. "Calibre") -- for plugins
	// that are not in the store, so the panel does not know their fullname. Older plugins do not send it.
	Fullname string `json:"fullname,omitempty"`
	Version  string `json:"version,omitempty"`
	Managed  bool   `json:"managed"` // has the .koligilo marker
	SHA256   string `json:"sha256,omitempty"`
	// Origin (TASK-43): where the plugin on the reader came from -- "builtin" (built into KOReader),
	// "manual" (put by hand into the data directory) or "" (cannot be determined:
	// old plugin, shared data and install directory, managed plugin).
	Origin string `json:"origin,omitempty"`
}

// normalizePluginOrigin: the reader is untrusted, so we allow only known
// values. When the origin is missing (old plugin or the same data directory as
// the install), it guesses from the name in builtinPlugins -- the list is incomplete, so this is
// only a hint for the panel, never a basis for deciding whether to touch a plugin.
func normalizePluginOrigin(dir, origin string, managed bool) string {
	switch origin {
	case "builtin", "manual":
		return origin
	}
	if managed {
		return ""
	}
	if builtinPlugins[strings.ToLower(strings.TrimSuffix(dir, ".koplugin"))] {
		return "builtin"
	}
	return ""
}

// PluginResult -- the result of one operation on a reader.
type PluginResult struct {
	Dir    string    `json:"dir"`
	SHA256 string    `json:"sha256,omitempty"`
	Action string    `json:"action,omitempty"` // install | update | adopt | remove
	Status string    `json:"status"`           // ok | rejected | error | pending
	Error  string    `json:"error,omitempty"`
	At     time.Time `json:"at"`
}

// PluginReport -- the "plugins" field in POST /api/v1/sync.
type PluginReport struct {
	Installed []InstalledPlugin `json:"installed"`
	Results   []PluginResult    `json:"results"`
	// TASK-65: the directory koligilo installs into (pluginRoot), and whether KOReader's
	// PluginLoader loads it (extra_plugin_paths set without the data directory -> no).
	// An older plugin does not send root_loaded (nil) -- then we know nothing and do not warn.
	Root       string   `json:"root"`
	RootLoaded *bool    `json:"root_loaded"`
	ExtraPaths []string `json:"extra_paths"`
}

// maxPluginResults: how many operation results (one per directory) we remember per device.
const maxPluginResults = 300

// Plugins built into KOReader (plugins/ in the release). The list is incomplete and only
// auxiliary -- what not to touch is decided mainly by the reader (the
// .koligilo marker). The server refuses to accept a ZIP with such a name, so as not to
// shadow a plugin from the release.
var builtinPlugins = map[string]bool{
	"archiveviewer": true, "autodim": true, "autofrontlight": true, "autostandby": true,
	"autosuspend": true, "autoturn": true, "autowarmth": true, "backgroundrunner": true,
	"batterystat": true, "bookshortcuts": true, "calibre": true, "coverbrowser": true,
	"coverimage": true, "docsettingtweak": true, "exporter": true, "externalkeyboard": true,
	"gestures": true, "hello": true, "hotkeys": true, "httpinspector": true,
	"japanese": true, "keepalive": true, "kosync": true, "movetoarchive": true,
	"newsdownloader": true, "opds": true, "patchmanagement": true, "perceptionexpander": true,
	"profiles": true, "qrclipboard": true, "readtimer": true, "ssh": true,
	"statistics": true, "systemstat": true, "terminal": true, "texteditor": true,
	"timesync": true, "vocabbuilder": true, "wallabag": true, "zsync": true,
}

var pluginDirRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}\.koplugin$`)
var shaRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// inventoryDirRe (TASK-68.4): plugin directory name in the reader's report. Looser
// than pluginDirRe, because manually installed plugins can be named arbitrarily (e.g. with a space),
// but with no paths, control characters or leading dot (the installer's
// working directories). Entries with another name are rejected, not trimmed.
var inventoryDirRe = regexp.MustCompile(`^[^./\\\x00-\x1f\x7f][^/\\\x00-\x1f\x7f]{0,70}\.koplugin$`)

// reportedSHA: sum from the reader's report -- only a valid sha256, otherwise empty.
func reportedSHA(s string) string {
	if shaRe.MatchString(s) {
		return s
	}
	return ""
}

// checkPluginDir: whether a plugin with this directory name may be accepted/assigned.
func checkPluginDir(dir string) error {
	if !pluginDirRe.MatchString(dir) {
		return fmt.Errorf("zła nazwa katalogu wtyczki %q", dir)
	}
	base := strings.ToLower(strings.TrimSuffix(dir, ".koplugin"))
	if base == "koligilo" {
		return errors.New("koligilo.koplugin nie może być zarządzany przez koligilo")
	}
	if builtinPlugins[base] {
		return fmt.Errorf("%s to wtyczka wbudowana w KOReadera", dir)
	}
	return nil
}

// --- ZIP validation and normalization ---

type pluginMeta struct{ Name, Fullname, Description, Version string }

// NormalizePluginZip checks a plugin ZIP and returns its normalized form,
// the directory name and the fields from _meta.lua. An error = ZIP rejected (400).
func NormalizePluginZip(b []byte) ([]byte, string, pluginMeta, error) {
	var meta pluginMeta
	if len(b) > pluginMaxZip {
		return nil, "", meta, fmt.Errorf("ZIP większy niż %d MB", pluginMaxZip>>20)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, "", meta, fmt.Errorf("to nie jest poprawny ZIP: %v", err)
	}
	if len(zr.File) > pluginMaxFiles {
		return nil, "", meta, errors.New("za dużo plików w ZIP-ie")
	}
	type file struct {
		name string
		data []byte
	}
	var files []file
	dirs := map[string]bool{}
	seen := map[string]bool{}
	top := ""
	var total int64
	for _, f := range zr.File {
		name := f.Name
		if strings.HasPrefix(name, "__MACOSX/") || path.Base(name) == ".DS_Store" {
			continue // Finder junk
		}
		if err := checkZipName(name); err != nil {
			return nil, "", meta, err
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return nil, "", meta, fmt.Errorf("symlink w ZIP-ie: %s", name)
		}
		isDir := strings.HasSuffix(name, "/")
		if (isDir && !mode.IsDir() && mode.Type() != 0) || (!isDir && !mode.IsRegular()) {
			return nil, "", meta, fmt.Errorf("nietypowy wpis w ZIP-ie: %s", name)
		}
		if f.Flags&0x1 != 0 {
			return nil, "", meta, errors.New("zaszyfrowany ZIP")
		}
		first := strings.SplitN(strings.TrimSuffix(name, "/"), "/", 2)[0]
		if top == "" {
			top = first
		} else if first != top {
			return nil, "", meta, fmt.Errorf("więcej niż jeden katalog w ZIP-ie (%s, %s)", top, first)
		}
		clean := strings.TrimSuffix(name, "/")
		if seen[clean] {
			return nil, "", meta, fmt.Errorf("powtórzony wpis: %s", name)
		}
		seen[clean] = true
		if isDir {
			dirs[clean] = true
			continue
		}
		if clean == top {
			return nil, "", meta, fmt.Errorf("plik %s poza katalogiem *.koplugin", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, "", meta, fmt.Errorf("%s: %v", name, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, pluginMaxUnpacked-total+1))
		rc.Close()
		if err != nil {
			return nil, "", meta, fmt.Errorf("%s: %v", name, err)
		}
		total += int64(len(data))
		if total > pluginMaxUnpacked {
			return nil, "", meta, fmt.Errorf("po rozpakowaniu ponad %d MB", pluginMaxUnpacked>>20)
		}
		files = append(files, file{clean, data})
	}
	if top == "" {
		return nil, "", meta, errors.New("pusty ZIP")
	}
	if !strings.HasSuffix(top, ".koplugin") {
		return nil, "", meta, fmt.Errorf("katalog %q nie kończy się na .koplugin", top)
	}
	if err := checkPluginDir(top); err != nil {
		return nil, "", meta, err
	}
	var metaSrc []byte
	hasMain := false
	for _, f := range files {
		switch f.name {
		case top + "/_meta.lua":
			metaSrc = f.data
		case top + "/main.lua":
			hasMain = true
		}
	}
	if metaSrc == nil {
		return nil, "", meta, errors.New("brak _meta.lua")
	}
	if !hasMain {
		return nil, "", meta, errors.New("brak main.lua")
	}
	if len(metaSrc) > pluginMaxMeta {
		return nil, "", meta, errors.New("_meta.lua za duży")
	}
	meta = parsePluginMeta(string(metaSrc))

	// Normalized form: directories and files sorted, fixed time and modes.
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	dirList := []string{top}
	for d := range dirs {
		if d != top {
			dirList = append(dirList, d)
		}
	}
	for _, f := range files { // intermediate directories that the ZIP did not list
		for d := path.Dir(f.name); d != top && d != "."; d = path.Dir(d) {
			if !dirs[d] {
				dirs[d] = true
				dirList = append(dirList, d)
			}
		}
	}
	sort.Strings(dirList)
	stamp := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, d := range dirList {
		h := &zip.FileHeader{Name: d + "/", Method: zip.Store, Modified: stamp}
		h.SetMode(os.ModeDir | 0o755)
		if _, err := zw.CreateHeader(h); err != nil {
			return nil, "", meta, err
		}
	}
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: stamp}
		h.SetMode(0o644)
		wr, err := zw.CreateHeader(h)
		if err != nil {
			return nil, "", meta, err
		}
		if _, err := wr.Write(f.data); err != nil {
			return nil, "", meta, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", meta, err
	}
	return out.Bytes(), top, meta, nil
}

// checkZipName rejects absolute paths, '..', backslashes and other oddities
// (zip-slip). Allows only an already canonical form.
func checkZipName(name string) error {
	bad := func() error { return fmt.Errorf("niedozwolona ścieżka w ZIP-ie: %q", name) }
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00:") {
		return bad()
	}
	trim := strings.TrimSuffix(name, "/")
	if trim == "" || path.Clean(trim) != trim {
		return bad()
	}
	for _, part := range strings.Split(trim, "/") {
		if part == ".." || part == "." || part == "" {
			return bad()
		}
	}
	return nil
}

// --- _meta.lua: field extractor, never executes code ---

// parsePluginMeta extracts name/fullname/description/version from _meta.lua.
// Typical form: `local _ = require("gettext") return { name = "x",
// fullname = _("X"), description = _([[...]]), version = "1.2" }`.
// The tokenizer understands comments, strings "..."/'...'/[[...]]/[==[...]==], numbers
// and identifiers; we take the first occurrence of `field = value`, where
// value is a string, a number or `_(string)`. What we do not understand -> empty.
func parsePluginMeta(src string) pluginMeta {
	toks := luaTokens(src)
	found := map[string]string{}
	for i := 0; i+2 < len(toks); i++ {
		t := toks[i]
		if t.kind != tkIdent || toks[i+1].kind != tkPunct || toks[i+1].s != "=" {
			continue
		}
		switch t.s {
		case "name", "fullname", "description", "version":
		default:
			continue
		}
		if _, ok := found[t.s]; ok {
			continue
		}
		v := toks[i+2]
		switch {
		case v.kind == tkString || v.kind == tkNumber:
			found[t.s] = v.s
		case v.kind == tkIdent && v.s == "_" && i+4 < len(toks) &&
			toks[i+3].kind == tkPunct && toks[i+3].s == "(" && toks[i+4].kind == tkString:
			found[t.s] = toks[i+4].s
		case v.kind == tkIdent && v.s == "_" && i+3 < len(toks) && toks[i+3].kind == tkString:
			found[t.s] = toks[i+3].s // _"x" / _[[x]] without parentheses
		}
	}
	return pluginMeta{
		Name:        clip(strings.TrimSpace(found["name"]), 100),
		Fullname:    clip(strings.TrimSpace(found["fullname"]), 200),
		Description: clip(strings.TrimSpace(found["description"]), 2000),
		Version:     clip(strings.TrimSpace(found["version"]), 60),
	}
}

const (
	tkIdent = iota
	tkString
	tkNumber
	tkPunct
)

type luaTok struct {
	kind int
	s    string
}

// longBracket: if src[i:] starts with [==[ returns the level and the opening length.
func longBracket(src string, i int) (int, int) {
	if i >= len(src) || src[i] != '[' {
		return -1, 0
	}
	j := i + 1
	for j < len(src) && src[j] == '=' {
		j++
	}
	if j < len(src) && src[j] == '[' {
		return j - i - 1, j - i + 1
	}
	return -1, 0
}

func luaTokens(src string) []luaTok {
	var out []luaTok
	i := 0
	for i < len(src) && len(out) < 10000 {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			i++
		case strings.HasPrefix(src[i:], "--"):
			i += 2
			if lvl, n := longBracket(src, i); lvl >= 0 {
				end := strings.Index(src[i+n:], "]"+strings.Repeat("=", lvl)+"]")
				if end < 0 {
					return out
				}
				i += n + end + lvl + 2
			} else {
				for i < len(src) && src[i] != '\n' {
					i++
				}
			}
		case c == '[':
			if lvl, n := longBracket(src, i); lvl >= 0 {
				closer := "]" + strings.Repeat("=", lvl) + "]"
				end := strings.Index(src[i+n:], closer)
				if end < 0 {
					return out
				}
				s := src[i+n : i+n+end]
				s = strings.TrimPrefix(strings.TrimPrefix(s, "\r"), "\n") // Lua skips the first newline character
				out = append(out, luaTok{tkString, s})
				i += n + end + len(closer)
			} else {
				out = append(out, luaTok{tkPunct, "["})
				i++
			}
		case c == '"' || c == '\'':
			s, n, ok := luaQuoted(src[i:])
			if !ok {
				return out
			}
			out = append(out, luaTok{tkString, s})
			i += n
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i
			for j < len(src) && (src[j] == '_' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9') {
				j++
			}
			out = append(out, luaTok{tkIdent, src[i:j]})
			i = j
		case c >= '0' && c <= '9':
			j := i
			for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z') {
				j++
			}
			out = append(out, luaTok{tkNumber, src[i:j]})
			i = j
		default:
			out = append(out, luaTok{tkPunct, string(c)})
			i++
		}
	}
	return out
}

// luaQuoted reads a quoted string (s[0] is ' or "). Returns the content,
// the number of bytes consumed and whether the string was closed.
func luaQuoted(s string) (string, int, bool) {
	q := s[0]
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == q:
			return b.String(), i + 1, true
		case c == '\n':
			return "", 0, false
		case c == '\\' && i+1 < len(s):
			i++
			e := s[i]
			switch e {
			case 'n', '\n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'a', 'b', 'f', 'v':
			case 'z':
				for i+1 < len(s) && strings.IndexByte(" \t\r\n", s[i+1]) >= 0 {
					i++
				}
			case 'x':
				if i+2 < len(s) {
					if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
						b.WriteByte(byte(v))
						i += 2
					}
				}
			default:
				if e >= '0' && e <= '9' {
					j := i
					for j < len(s) && j < i+3 && s[j] >= '0' && s[j] <= '9' {
						j++
					}
					if v, err := strconv.Atoi(s[i:j]); err == nil && v < 256 {
						b.WriteByte(byte(v))
					}
					i = j - 1
				} else {
					b.WriteByte(e) // \\ \" \' and others
				}
			}
		default:
			b.WriteByte(c)
		}
	}
	return "", 0, false
}

// --- store ---

func (st *Store) pluginDir() string { return filepath.Join(filepath.Dir(st.path), "plugins") }

func (st *Store) pluginPath(sha string) string {
	return filepath.Join(st.pluginDir(), sha+".zip")
}

// Limits on versions sent from readers and awaiting approval (TASK-68.4).
// A paired reader could send 20 MB ZIPs in a loop and fill the disk.
// A reader usually has several manually installed plugins, and the ZIP of
// a typical plugin is hundreds of kB -- 10 versions / 100 MB per reader fits any
// reasonable move (also 5 plugins at the 20 MB limit). The global limit
// (30 / 300 MB) bounds the damage with many readers. Approved versions
// and versions from the panel/gallery do not count, so junk from a reader never
// blocks the administrator.
const (
	devPendingPluginsMax     = 10
	devPendingPluginBytesMax = 100 << 20
	pendingPluginsMax        = 30
	pendingPluginBytesMax    = 300 << 20
)

// errUploadLimit: limit on versions awaiting approval exceeded -> HTTP 429.
type errUploadLimit struct{ error }

// fromDevice: whether the entry comes from reader devID. Older entries (from before the
// Dev field) are recognized by the trailing "(ID)" in SourceRef.
func fromDevice(dev, ref, devID string) bool {
	if devID == "" {
		return false
	}
	return dev == devID || (dev == "" && strings.HasSuffix(ref, "("+devID+")"))
}

// checkPendingPluginsLocked: whether a pending version of size size from
// reader devID may be added ("" = no per-reader limit). Call under st.mu.
func (st *Store) checkPendingPluginsLocked(devID string, size int64) error {
	var n, dn int
	var total, dtotal int64
	for _, v := range st.S.Plugins {
		if v.Approved {
			continue
		}
		n, total = n+1, total+v.Size
		if fromDevice(v.Dev, v.SourceRef, devID) {
			dn, dtotal = dn+1, dtotal+v.Size
		}
	}
	if devID != "" && (dn+1 > devPendingPluginsMax || dtotal+size > devPendingPluginBytesMax) {
		return &errUploadLimit{fmt.Errorf("z tego czytnika czeka już na akceptację %d wtyczek (limit: %d wersji, %d MB) — zaakceptuj albo usuń je w panelu",
			dn, devPendingPluginsMax, devPendingPluginBytesMax>>20)}
	}
	if n+1 > pendingPluginsMax || total+size > pendingPluginBytesMax {
		return &errUploadLimit{fmt.Errorf("na akceptację czeka już %d wtyczek z czytników (limit: %d wersji, %d MB) — zaakceptuj albo usuń je w panelu",
			n, pendingPluginsMax, pendingPluginBytesMax>>20)}
	}
	return nil
}

// AddPlugin validates, normalizes and stores a ZIP. The same sha -> the existing version.
// path (TASK-12) is the *.koplugin path relative to the repo root -- only for
// source == SrcGallery, remembered so that POST /api/admin/gallery/update
// knows which monorepo candidate to pick again without asking the admin.
func (st *Store) AddPlugin(raw []byte, source, ref, path string) (*PluginVersion, error) {
	return st.addPlugin(raw, source, ref, path, "")
}

// AddDevicePlugin (TASK-13): a version sent by reader d -- awaits
// approval in the panel and is subject to the pending limits (TASK-68.4).
func (st *Store) AddDevicePlugin(raw []byte, d *Device) (*PluginVersion, error) {
	st.mu.Lock()
	ref, id := fmt.Sprintf("%s (%s)", d.Name, d.ID), d.ID // d.Name is changed by Rename under the lock
	st.mu.Unlock()
	return st.addPlugin(raw, SrcDevice, ref, "", id)
}

func (st *Store) addPlugin(raw []byte, source, ref, path, devID string) (*PluginVersion, error) {
	norm, dir, meta, err := NormalizePluginZip(raw)
	if err != nil {
		return nil, &badZip{err}
	}
	sum := sha256.Sum256(norm)
	sha := hex.EncodeToString(sum[:])
	pending := source == SrcDevice
	size := int64(len(norm))
	// We check the limit before the file hits the disk (same sha = nothing new).
	if pending {
		st.mu.Lock()
		var err error
		if st.S.Plugins[sha] == nil {
			err = st.checkPendingPluginsLocked(devID, size)
		}
		st.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	// Content-addressed file -- writing outside the lock is safe.
	if err := os.MkdirAll(st.pluginDir(), 0o700); err != nil {
		return nil, err
	}
	p := st.pluginPath(sha)
	created := false
	if _, err := os.Stat(p); err != nil {
		if err := writeAtomic(p, norm); err != nil {
			return nil, err
		}
		created = true
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if v := st.S.Plugins[sha]; v != nil {
		c := *v
		return &c, nil
	}
	if pending {
		// parallel uploads could have reached the limit while we were writing the file
		if err := st.checkPendingPluginsLocked(devID, size); err != nil {
			if created {
				os.Remove(p)
			}
			return nil, err
		}
	}
	// The file could have vanished if a parallel upload of the same content bounced off the limit.
	if _, err := os.Stat(p); err != nil {
		if err := writeAtomic(p, norm); err != nil {
			return nil, err
		}
	}
	v := &PluginVersion{
		SHA256: sha, Dir: dir, Name: meta.Name, Fullname: meta.Fullname,
		Description: meta.Description, Version: meta.Version, Size: size,
		Source: source, SourceRef: clip(ref, 200), Path: clip(path, 300),
		Approved: !pending, Added: time.Now(), Dev: devID,
	}
	st.S.Plugins[sha] = v
	c := *v
	return &c, st.saveLocked()
}

type badZip struct{ error }

func (st *Store) ListPlugins() []PluginVersion {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []PluginVersion{}
	for _, v := range st.S.Plugins {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir < out[j].Dir
		}
		return out[i].Added.Before(out[j].Added)
	})
	return out
}

// DeletePlugin deletes a version unless it is assigned to any device
// (otherwise readers would get an uninstall command -- that must be a deliberate
// unassignment in the panel, not a side effect of cleaning up the store).
func (st *Store) DeletePlugin(sha string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Plugins[sha] == nil {
		return errNotFound
	}
	users := []string{}
	for _, d := range st.S.Devices {
		for _, s := range d.Plugins {
			if s == sha {
				users = append(users, d.Name)
			}
		}
	}
	for _, s := range st.S.SharedPlugins {
		if s == sha {
			users = append(users, "wtyczki wspólne")
		}
	}
	if len(users) > 0 {
		sort.Strings(users)
		return fmt.Errorf("wersja przypisana do: %s — najpierw ją odepnij", strings.Join(users, ", "))
	}
	delete(st.S.Plugins, sha)
	if err := st.saveLocked(); err != nil {
		return err
	}
	os.Remove(st.pluginPath(sha))
	return nil
}

var errNotFound = errors.New("nie ma takiej wersji")

// ApprovePlugin marks a version from a device (TASK-13) as approved by the
// admin -- only then will SetDevicePlugins allow assigning it to other devices.
func (st *Store) ApprovePlugin(sha string) (*PluginVersion, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	v := st.S.Plugins[sha]
	if v == nil {
		return nil, errNotFound
	}
	if !v.Approved {
		v.Approved = true
		if err := st.saveLocked(); err != nil {
			return nil, err
		}
	}
	c := *v
	return &c, nil
}

// UpdateGalleryPluginSHA (TASK-12) replaces, in the target state of devices, the old
// sha of a plugin from the given gallery repository (any version of that directory
// whose source_ref starts with "owner/repo@") with the new sha after an update.
// Returns a sorted list of names of the changed devices.
func (st *Store) UpdateGalleryPluginSHA(dir, repoFullName, newSHA string) ([]string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Plugins[newSHA] == nil {
		return nil, errNotFound
	}
	prefix := strings.ToLower(repoFullName) + "@"
	old := map[string]bool{}
	for sha, v := range st.S.Plugins {
		if v.Source == SrcGallery && v.Dir == dir && strings.HasPrefix(strings.ToLower(v.SourceRef), prefix) && sha != newSHA {
			old[sha] = true
		}
	}
	changed := []string{}
	if cur, ok := st.S.SharedPlugins[dir]; ok && old[cur] {
		shared := make(map[string]string, len(st.S.SharedPlugins))
		for k, v := range st.S.SharedPlugins {
			shared[k] = v
		}
		shared[dir] = newSHA
		st.S.SharedPlugins = shared
		changed = append(changed, "wtyczki wspólne")
	}
	for _, d := range st.S.Devices {
		cur, ok := d.Plugins[dir]
		if !ok || !old[cur] {
			continue
		}
		plugins := make(map[string]string, len(d.Plugins))
		for k, v := range d.Plugins {
			plugins[k] = v
		}
		plugins[dir] = newSHA
		d.Plugins = plugins // new map: adminState copies Device shallowly and serializes without the lock
		changed = append(changed, d.Name)
	}
	if len(changed) > 0 {
		if err := st.saveLocked(); err != nil {
			return nil, err
		}
	}
	sort.Strings(changed)
	return changed, nil
}

// checkPluginSetLocked checks a directory -> sha256 set: versions must exist, match the
// directory and be approved. Returns a copy. Call under st.mu.
func (st *Store) checkPluginSetLocked(want map[string]string) (map[string]string, error) {
	next := map[string]string{}
	for dir, sha := range want {
		v := st.S.Plugins[sha]
		if v == nil {
			return nil, fmt.Errorf("nie ma wersji %s", sha)
		}
		if v.Dir != dir {
			return nil, fmt.Errorf("wersja %s to %s, nie %s", sha[:12], v.Dir, dir)
		}
		if !v.Approved {
			return nil, fmt.Errorf("%s (%s) czeka na akceptację w panelu", dir, sha[:12])
		}
		if err := checkPluginDir(dir); err != nil {
			return nil, err
		}
		next[dir] = sha
	}
	return next, nil
}

// SetDevicePlugins replaces the device's target plugin set
// (directory -> sha256). Plugins are a set of versions, with no key-by-key merging.
func (st *Store) SetDevicePlugins(devID string, want map[string]string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	d := st.S.Devices[devID]
	if d == nil {
		return errors.New("nieznane urządzenie")
	}
	next, err := st.checkPluginSetLocked(want)
	if err != nil {
		return err
	}
	d.Plugins = next // new map: adminState copies Device shallowly
	return st.saveLocked()
}

// applySharedLocked (PC-017) adds shared plugins to the target state of a new
// device. Skips versions that stopped being approved or vanished from the store.
func (st *Store) applySharedLocked(d *Device) {
	for dir, sha := range st.S.SharedPlugins {
		if v := st.S.Plugins[sha]; v != nil && v.Approved && v.Dir == dir {
			if d.Plugins == nil {
				d.Plugins = map[string]string{}
			}
			d.Plugins[dir] = sha
		}
	}
}

// SharedPluginList returns a copy of the shared plugin list (directory -> sha256).
func (st *Store) SharedPluginList() map[string]string {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]string, len(st.S.SharedPlugins))
	for k, v := range st.S.SharedPlugins {
		out[k] = v
	}
	return out
}

// SetSharedPlugins (PC-017) replaces the shared plugin list and adds new and changed
// entries to the target state of ALL paired devices. Removing an entry from the list
// does not touch devices (it is not an uninstall) -- it only stops going to new ones.
// Returns sorted names of devices whose target state changed.
func (st *Store) SetSharedPlugins(want map[string]string) ([]string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	next, err := st.checkPluginSetLocked(want)
	if err != nil {
		return nil, err
	}
	st.S.SharedPlugins = next
	if len(next) == 0 {
		st.S.SharedPlugins = nil
	}
	changed := []string{}
	for _, d := range st.S.Devices {
		plugins := make(map[string]string, len(d.Plugins)+len(next))
		for k, v := range d.Plugins {
			plugins[k] = v
		}
		touched := false
		for dir, sha := range next {
			if plugins[dir] != sha {
				plugins[dir] = sha
				touched = true
			}
		}
		if touched {
			d.Plugins = plugins // new map: adminState copies Device shallowly
			changed = append(changed, d.Name)
		}
	}
	sort.Strings(changed)
	return changed, st.saveLocked()
}

// DevicePluginTarget returns the device's target state and remembers whether
// the reader reported consent. Consent comes solely from the reader's request.
func (st *Store) DevicePluginTarget(d *Device, allowed bool) []PluginVersion {
	st.mu.Lock()
	defer st.mu.Unlock()
	if d.PluginsAllowed != allowed {
		d.PluginsAllowed = allowed
		st.saveLocked()
	}
	out := []PluginVersion{}
	if !allowed {
		return out
	}
	for _, sha := range d.Plugins {
		if v := st.S.Plugins[sha]; v != nil {
			out = append(out, *v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

// ReportPlugins stores the inventory and installation results from the reader.
func (st *Store) ReportPlugins(d *Device, rep *PluginReport) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	inv := []InstalledPlugin{}
	for _, p := range rep.Installed {
		if len(inv) >= 300 {
			break
		}
		if !inventoryDirRe.MatchString(p.Dir) {
			continue
		}
		inv = append(inv, InstalledPlugin{
			Dir: p.Dir, Name: clip(p.Name, 100), Fullname: clip(strings.TrimSpace(p.Fullname), 100), Version: clip(p.Version, 60),
			Managed: p.Managed, SHA256: reportedSHA(p.SHA256),
			Origin: normalizePluginOrigin(p.Dir, clip(strings.TrimSpace(p.Origin), 20), p.Managed),
		})
	}
	sort.Slice(inv, func(i, j int) bool { return inv[i].Dir < inv[j].Dir })
	d.PluginInventory = inv // new slices, not an in-place modification
	d.PluginReportAt = &now
	// TASK-65: warning "koligilo plugins are not loaded on this reader"
	d.PluginRootUnloaded = rep.RootLoaded != nil && !*rep.RootLoaded
	d.PluginRoot, d.PluginExtraPaths = "", nil
	if d.PluginRootUnloaded {
		d.PluginRoot = clip(rep.Root, 300)
		for _, p := range rep.ExtraPaths {
			if len(d.PluginExtraPaths) >= 10 {
				break
			}
			d.PluginExtraPaths = append(d.PluginExtraPaths, clip(p, 300))
		}
	}
	if len(rep.Results) > 0 {
		d.PluginResults = mergePluginResults(d.PluginResults, rep.Results, now)
	}
	return st.saveLocked()
}

// mergePluginResults (TASK-66): we merge results PER DIRECTORY, the newer wins -- instead of
// replacing the whole list. The reader sends results only at the next sync
// (the POST goes before installation), and subsequent reports carry only new events; without
// merging, a report with just "vortpaf ok" would erase kopad's error and vice versa -- the old error
// would stay in the panel as the current state although the next run had installed the plugin.
// Within one report the entries are chronological, so a later entry for the same directory wins.
func mergePluginResults(prev []PluginResult, in []PluginResult, now time.Time) []PluginResult {
	byDir := map[string]PluginResult{}
	for _, r := range prev {
		byDir[r.Dir] = r
	}
	for i, r := range in {
		if i >= maxPluginResults {
			break
		}
		// "*" = error of the whole plugin plan (main.lua), otherwise only directory names
		if r.Dir != "*" && !inventoryDirRe.MatchString(r.Dir) {
			continue
		}
		switch r.Status {
		case "ok", "rejected", "error", "pending": // pending (TASK-97): the manual copy awaits consent to adoption
		default:
			r.Status = "error"
		}
		dir := r.Dir
		byDir[dir] = PluginResult{
			Dir: dir, SHA256: reportedSHA(r.SHA256), Action: clip(r.Action, 20),
			Status: r.Status, Error: clip(r.Error, 300), At: now,
		}
	}
	out := make([]PluginResult, 0, len(byDir))
	for _, r := range byDir {
		out = append(out, r)
	}
	// newest first; at the limit the oldest drop off
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].Dir < out[j].Dir
	})
	if len(out) > maxPluginResults {
		out = out[:maxPluginResults]
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

// PluginForDevice: path of the ZIP, provided the device has consent and this version assigned.
func (st *Store) PluginForDevice(d *Device, sha string) (string, int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	assigned := false
	for _, s := range d.Plugins {
		if s == sha {
			assigned = true
		}
	}
	if !d.PluginsAllowed || !assigned {
		return "", 403
	}
	if st.S.Plugins[sha] == nil {
		return "", 404
	}
	return st.pluginPath(sha), 200
}

// --- favorites (TASK-20) ---
//
// A favorite plugin key has one of two prefixes -- they distinguish two
// namespaces, so that a gallery repository with the same name as a
// plugin directory in the store do not collide with each other:
//   gh:owner/repo        -- entry from the GitHub gallery (whether or not already
//                           installed)
//   dir:name.koplugin     -- plugin directory in the store
// Favorites are shared by the panel on the desktop and on the server
// (State.Favorites, store.go) and go through export/import along with
// the rest of the state. A star mark does NOT install anything -- it is only a
// bookmark/filter in the panel.

var favKeyRe = regexp.MustCompile(`^(gh:[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}|dir:[A-Za-z0-9][A-Za-z0-9._-]{0,62}\.koplugin)$`)

// Favorites returns a sorted list of favorite plugin keys.
func (st *Store) Favorites() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := append([]string{}, st.S.Favorites...)
	sort.Strings(out)
	return out
}

// SetFavorite adds (on=true) or removes (on=false) a key from favorites and
// returns the full, sorted list after the change.
func (st *Store) SetFavorite(key string, on bool) ([]string, error) {
	if !favKeyRe.MatchString(key) {
		return nil, fmt.Errorf("zła nazwa ulubionej wtyczki: %q", key)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	idx := -1
	for i, k := range st.S.Favorites {
		if k == key {
			idx = i
			break
		}
	}
	changed := false
	switch {
	case on && idx < 0:
		st.S.Favorites = append(st.S.Favorites, key)
		changed = true
	case !on && idx >= 0:
		st.S.Favorites = append(st.S.Favorites[:idx], st.S.Favorites[idx+1:]...)
		changed = true
	}
	sort.Strings(st.S.Favorites)
	out := append([]string{}, st.S.Favorites...)
	if !changed {
		return out, nil // already in the requested state
	}
	if err := st.saveLocked(); err != nil {
		return nil, err
	}
	return out, nil
}

// --- HTTP ---

func (s *Server) pluginRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/plugins/{file}", s.device(s.pluginDownload))
	m.HandleFunc("POST /api/v1/plugins", s.device(s.devicePluginUpload))
	m.HandleFunc("GET /api/admin/plugins", s.admin(s.adminPlugins))
	m.HandleFunc("POST /api/admin/plugins", s.admin(s.adminPluginUpload))
	m.HandleFunc("POST /api/admin/plugins/{sha}/approve", s.admin(s.adminPluginApprove))
	m.HandleFunc("DELETE /api/admin/plugins/{sha}", s.admin(s.adminPluginDelete))
	m.HandleFunc("POST /api/admin/devices/{id}/plugins", s.admin(s.adminDevicePlugins))
	m.HandleFunc("POST /api/admin/shared-plugins", s.admin(s.adminSharedPlugins))
	m.HandleFunc("PUT /api/admin/plugins/favorites", s.admin(s.adminFavoritePut))
	m.HandleFunc("DELETE /api/admin/plugins/favorites", s.admin(s.adminFavoriteDelete))
}

// adminFavoritePut/adminFavoriteDelete: {"key": "gh:owner/repo" | "dir:name.koplugin"}.
func (s *Server) adminFavoritePut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	out, err := s.st.SetFavorite(strings.TrimSpace(in.Key), true)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"favorites": out})
}

func (s *Server) adminFavoriteDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	out, err := s.st.SetFavorite(strings.TrimSpace(in.Key), false)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"favorites": out})
}

func (s *Server) pluginDownload(w http.ResponseWriter, r *http.Request, d *Device) {
	sha := strings.TrimSuffix(r.PathValue("file"), ".zip")
	if !shaRe.MatchString(sha) || !strings.HasSuffix(r.PathValue("file"), ".zip") {
		writeJSON(w, 404, map[string]string{"error": "nie ma takiego pliku"})
		return
	}
	p, code := s.st.PluginForDevice(d, sha)
	if code != 200 {
		msg := "ta wtyczka nie jest przypisana do tego urządzenia albo czytnik nie pozwala instalować wtyczek"
		if code == 404 {
			msg = "nie ma takiej wersji"
		}
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "brak pliku w magazynie"})
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("X-Koligilo-Sha256", sha)
	http.ServeContent(w, r, sha+".zip", time.Time{}, f)
}

// devicePluginUpload (TASK-13): a reader sends a plugin installed by hand
// (outside the gallery) so it can be moved to another reader without a cable. The body is
// a raw ZIP (Content-Type: application/zip), not multipart. We do not require
// plugins_allowed -- the reader is sending code, not accepting a command to
// run it, and either way the consent in the menu precedes the request itself (PC-004);
// the version lands as Approved=false anyway and awaits the admin in the panel.
func (s *Server) devicePluginUpload(w http.ResponseWriter, r *http.Request, d *Device) {
	r.Body = http.MaxBytesReader(w, r.Body, pluginMaxZip+1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "wyślij ZIP jako ciało żądania (application/zip, do 20 MB)"})
		return
	}
	v, err := s.st.AddDevicePlugin(raw, d)
	var bz *badZip
	var lim *errUploadLimit
	if errors.As(err, &bz) {
		writeJSON(w, 400, map[string]string{"error": bz.Error()})
		return
	} else if errors.As(err, &lim) {
		writeJSON(w, 429, map[string]string{"error": lim.Error()})
		return
	} else if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"plugin": v})
}

func (s *Server) adminPlugins(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"plugins": s.st.ListPlugins()})
}

// adminPluginUpload: multipart, field "file" with a ZIP.
func (s *Server) adminPluginUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, pluginMaxZip+1<<20)
	f, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "wyślij ZIP w polu „file” (multipart/form-data, do 20 MB)"})
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, pluginMaxZip+1))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	v, err := s.st.AddPlugin(raw, SrcUpload, "", "")
	var bz *badZip
	if errors.As(err, &bz) {
		writeJSON(w, 400, map[string]string{"error": bz.Error()})
		return
	} else if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"plugin": v})
}

// adminPluginApprove (TASK-13): approves a version sent from a reader -- only
// then will SetDevicePlugins allow assigning it to other devices.
func (s *Server) adminPluginApprove(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.ApprovePlugin(r.PathValue("sha"))
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": err.Error()})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]any{"plugin": v})
	}
}

func (s *Server) adminPluginDelete(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeletePlugin(r.PathValue("sha"))
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": err.Error()})
	case err != nil:
		writeJSON(w, 409, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}

// decodePluginSet reads the body {"plugins": {directory: sha256}} and requires the "plugins" field.
// An empty {} is a deliberate "nothing should be installed", but a body without that field (e.g. a bare
// directory -> sha256 map instead of {"plugins": ...}) must NOT decode as an empty set:
// an assignment is a full target state, so the reader would uninstall everything (this happened
// on 2026-12-18 to a deployment script). The 400 error has already been sent when ok == false.
func decodePluginSet(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	var in struct {
		Plugins *map[string]string `json:"plugins"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "zły JSON"})
		return nil, false
	}
	if in.Plugins == nil || *in.Plugins == nil {
		writeJSON(w, 400, map[string]string{"error": "brak pola \"plugins\" — czy to nie jest goła mapa zamiast {\"plugins\": {…}}? Pusty zestaw wyślij jako {\"plugins\": {}}"})
		return nil, false
	}
	return *in.Plugins, true
}

// adminDevicePlugins: {"plugins": {"foo.koplugin": "<sha256>", ...}} -- the full
// target state (missing directory = to be uninstalled, provided it has the .koligilo marker).
// The panel must NOT enable the device's installation consent here.
func (s *Server) adminDevicePlugins(w http.ResponseWriter, r *http.Request) {
	want, ok := decodePluginSet(w, r)
	if !ok {
		return
	}
	if err := s.st.SetDevicePlugins(r.PathValue("id"), want); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// adminSharedPlugins (PC-017): {"plugins": {"foo.koplugin": "<sha256>", ...}} -- the full list of
// shared plugins. Response: {"ok": true, "changed": [names of devices with a changed target]}.
// As with a single-device assignment: the panel does not enable the reader's consent.
func (s *Server) adminSharedPlugins(w http.ResponseWriter, r *http.Request) {
	want, ok := decodePluginSet(w, r)
	if !ok {
		return
	}
	changed, err := s.st.SetSharedPlugins(want)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "changed": changed})
}

// pluginsWire -- the "plugins" field in GET /api/v1/sync.
func pluginsWire(vs []PluginVersion) []map[string]any {
	out := []map[string]any{}
	for _, v := range vs {
		out = append(out, map[string]any{
			"dir": v.Dir, "sha256": v.SHA256, "name": v.Name, "version": v.Version,
			"size": v.Size, "url": "/api/v1/plugins/" + v.SHA256 + ".zip",
		})
	}
	return out
}
