package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Data migration between servers (TASK-15): desktop <-> own server.
//
// The archive is a tar.gz:
//   manifest.json          {"format":1,"koligilo":"0.4.0","created":"…"}
//   state.json             devices (with token hashes), values, plugins
//   plugins/<sha256>.zip   plugin store (name = byte sum, verified on import)
//   fonts/<sha256>         font store (TASK-36; same, without extension)
//   gallery.json, gallery-updates.json   gallery cache (optional)
//
// Device tokens are in state.json as hashes, so they pass unchanged:
// the reader keeps sending the same token, only to the new address. The administrator
// token hash is NOT exported -- the target keeps its own.

const (
	transferFormat  = 1
	transferMaxSize = 512 << 20 // total after unpacking
)

var galleryFiles = []string{"gallery.json", "gallery-updates.json"}

type transferManifest struct {
	Format   int       `json:"format"`
	Koligilo string    `json:"koligilo"`
	Created  time.Time `json:"created"`
}

type ImportSummary struct {
	Devices int `json:"devices"`
	Values  int `json:"values"`
	Plugins int `json:"plugins"`
}

// errNotEmpty: the target already has data and overwrite was not requested.
type errNotEmpty struct{ have ImportSummary }

func (e *errNotEmpty) Error() string {
	return fmt.Sprintf("na tym serwerze są już dane (%d urządzeń, %d wartości, %d wtyczek) — import je zastąpi; potwierdź nadpisanie",
		e.have.Devices, e.have.Values, e.have.Plugins)
}

func (st *Store) summary() ImportSummary {
	st.mu.Lock()
	defer st.mu.Unlock()
	return ImportSummary{len(st.S.Devices), len(st.S.Values), len(st.S.Plugins)}
}

// ExportArchive writes the state in the migration format.
func ExportArchive(st *Store, w io.Writer) error {
	st.mu.Lock()
	c := st.S
	c.AdminHash, c.MovedTo = "", ""
	c.Dicts = nil // dictionaries are large and come back from the catalog -- they do not travel in the migration archive (PC-020)
	stateJSON, err := json.MarshalIndent(&c, "", "  ")
	shas := make([]string, 0, len(st.S.Plugins))
	for sha := range st.S.Plugins {
		shas = append(shas, sha)
	}
	fshas := make([]string, 0, len(st.S.Fonts))
	for sha := range st.S.Fonts {
		fshas = append(fshas, sha)
	}
	st.mu.Unlock()
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	add := func(name string, b []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(b)), ModTime: time.Now(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err := tw.Write(b)
		return err
	}
	man, _ := json.Marshal(transferManifest{Format: transferFormat, Koligilo: Version, Created: time.Now().UTC()})
	if err := add("manifest.json", man); err != nil {
		return err
	}
	if err := add("state.json", stateJSON); err != nil {
		return err
	}
	for _, sha := range shas {
		b, err := os.ReadFile(st.pluginPath(sha))
		if err != nil {
			return fmt.Errorf("brak pliku wtyczki %s w magazynie: %w", sha[:12], err)
		}
		if err := add("plugins/"+sha+".zip", b); err != nil {
			return err
		}
	}
	for _, sha := range fshas {
		b, err := os.ReadFile(st.fontPath(sha))
		if err != nil {
			return fmt.Errorf("brak pliku czcionki %s w magazynie: %w", sha[:12], err)
		}
		if err := add("fonts/"+sha, b); err != nil {
			return err
		}
	}
	for _, n := range galleryFiles {
		if b, err := os.ReadFile(filepath.Join(st.Dir(), n)); err == nil {
			if err := add(n, b); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// readArchive unpacks the archive into memory and checks its consistency
// before anything touches the disk.
func readArchive(r io.Reader) (*State, map[string][]byte, map[string][]byte, map[string][]byte, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, nil, nil, nil, errors.New("to nie jest archiwum koligilo (tar.gz)")
	}
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("uszkodzone archiwum: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		total += h.Size
		if total > transferMaxSize {
			return nil, nil, nil, nil, errors.New("archiwum za duże")
		}
		b, err := io.ReadAll(io.LimitReader(tr, h.Size))
		if err != nil {
			return nil, nil, nil, nil, err
		}
		files[h.Name] = b
	}
	var man transferManifest
	if err := json.Unmarshal(files["manifest.json"], &man); err != nil || man.Format == 0 {
		return nil, nil, nil, nil, errors.New("brak manifest.json — to nie jest eksport koligilo")
	}
	if man.Format > transferFormat {
		return nil, nil, nil, nil, fmt.Errorf("archiwum w nowszym formacie (%d) — zaktualizuj koligilo na tym serwerze", man.Format)
	}
	var s State
	if err := json.Unmarshal(files["state.json"], &s); err != nil {
		return nil, nil, nil, nil, errors.New("state.json w archiwum uszkodzony")
	}
	fillStateMaps(&s) // TASK-68.4: an archive with `"groups": null` etc. must not bring the server down later
	plugins := map[string][]byte{}
	for name, b := range files {
		if !strings.HasPrefix(name, "plugins/") {
			continue
		}
		sha := strings.TrimSuffix(strings.TrimPrefix(name, "plugins/"), ".zip")
		sum := sha256.Sum256(b)
		if !shaRe.MatchString(sha) || !strings.HasSuffix(name, ".zip") || hex.EncodeToString(sum[:]) != sha {
			return nil, nil, nil, nil, fmt.Errorf("plik %s w archiwum nie zgadza się z sumą sha256", name)
		}
		plugins[sha] = b
	}
	for sha := range s.Plugins {
		if plugins[sha] == nil {
			return nil, nil, nil, nil, fmt.Errorf("w archiwum brak pliku wtyczki %s", sha)
		}
	}
	fonts := map[string][]byte{}
	for name, b := range files {
		if !strings.HasPrefix(name, "fonts/") {
			continue
		}
		sha := strings.TrimPrefix(name, "fonts/")
		sum := sha256.Sum256(b)
		if !shaRe.MatchString(sha) || hex.EncodeToString(sum[:]) != sha {
			return nil, nil, nil, nil, fmt.Errorf("plik %s w archiwum nie zgadza się z sumą sha256", name)
		}
		fonts[sha] = b
	}
	for sha, f := range s.Fonts {
		if fonts[sha] == nil {
			return nil, nil, nil, nil, fmt.Errorf("w archiwum brak pliku czcionki %s", sha)
		}
		if checkFontName(f.File) != nil || checkFontData(f.File, fonts[sha]) != nil {
			return nil, nil, nil, nil, fmt.Errorf("czcionka %s w archiwum jest nieprawidłowa", sha)
		}
	}
	gal := map[string][]byte{}
	for _, n := range galleryFiles {
		if b, ok := files[n]; ok && json.Valid(b) {
			gal[n] = b
		}
	}
	return &s, plugins, fonts, gal, nil
}

func writeAtomic(p string, b []byte) error {
	tmp := p + ".tmp" + randHex(4)
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ImportArchive replaces devices, values, plugins (with the list of shared
// plugins), fonts and favorites with the state from the archive.
// Without replace it refuses when the target already has data (unless the target itself is
// "moved" -- then its data is stale by definition). Before
// writing it makes a copy in <data>/.pre-import-<time>/. The target's administrator
// token hash stays; MovedTo is cleared (this is now the live server).
func ImportArchive(st *Store, gal *Gallery, r io.Reader, replace bool) (ImportSummary, error) {
	s, plugins, fonts, galFiles, err := readArchive(r)
	if err != nil {
		return ImportSummary{}, err
	}
	if !replace && !st.Empty() && st.MovedTo() == "" {
		return ImportSummary{}, &errNotEmpty{st.summary()}
	}
	dir := st.Dir()
	backup := filepath.Join(dir, ".pre-import-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(backup, 0o700); err != nil {
		return ImportSummary{}, err
	}
	for _, n := range append([]string{"state.json"}, galleryFiles...) {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
			if err := os.WriteFile(filepath.Join(backup, n), b, 0o600); err != nil {
				return ImportSummary{}, err
			}
		}
	}
	// Content-addressed plugins -- we add, we do not delete old ones (backup).
	if err := os.MkdirAll(st.pluginDir(), 0o700); err != nil {
		return ImportSummary{}, err
	}
	for sha, b := range plugins {
		if _, err := os.Stat(st.pluginPath(sha)); err == nil {
			continue
		}
		if err := writeAtomic(st.pluginPath(sha), b); err != nil {
			return ImportSummary{}, err
		}
	}
	if len(fonts) > 0 {
		if err := os.MkdirAll(st.fontDir(), 0o700); err != nil {
			return ImportSummary{}, err
		}
	}
	for sha, b := range fonts {
		if _, err := os.Stat(st.fontPath(sha)); err == nil {
			continue
		}
		if err := writeAtomic(st.fontPath(sha), b); err != nil {
			return ImportSummary{}, err
		}
	}
	for n, b := range galFiles {
		if err := writeAtomic(filepath.Join(dir, n), b); err != nil {
			return ImportSummary{}, err
		}
	}
	st.mu.Lock()
	st.S.Devices, st.S.Values, st.S.Plugins = s.Devices, s.Values, s.Plugins
	st.S.Fonts = s.Fonts
	st.S.ReaderGroups = s.ReaderGroups
	st.S.Favorites = s.Favorites
	st.S.SharedPlugins = importedSharedPlugins(s)
	st.S.MovedTo = ""
	st.S.pending = map[string]*PairRequest{}
	err = st.saveLocked()
	sum := ImportSummary{len(s.Devices), len(s.Values), len(s.Plugins)}
	st.mu.Unlock()
	if gal != nil {
		gal.reload()
	}
	return sum, err
}

// importedSharedPlugins (TASK-68.4, PC-017): shared plugins from the archive -- only
// entries pointing to an approved version of the same directory that arrived
// in the archive (readArchive ensures that every version from state.json has its ZIP).
func importedSharedPlugins(s *State) map[string]string {
	out := map[string]string{}
	for dir, sha := range s.SharedPlugins {
		if v := s.Plugins[sha]; v != nil && v.Approved && v.Dir == dir && checkPluginDir(dir) == nil {
			out[dir] = sha
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// reload reloads the gallery cache from disk (after an import).
func (g *Gallery) reload() {
	g.mu.Lock()
	g.cache = galleryCache{}
	g.loadCache()
	g.mu.Unlock()
	g.updMu.Lock()
	g.upd = updatesCache{}
	g.loadUpdatesCache()
	g.updMu.Unlock()
}

// checkMoveURL: where readers may be redirected -- only http(s) with a host,
// without credentials in the address.
func checkMoveURL(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("adres musi mieć postać http(s)://host[:port]")
	}
	return s, nil
}

// --- HTTP (administrator API) ---

func (s *Server) transferRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/admin/export", s.admin(s.adminExport))
	m.HandleFunc("POST /api/admin/import", s.admin(s.adminImport))
	m.HandleFunc("POST /api/admin/moved", s.admin(s.adminMoved))
	m.HandleFunc("POST /api/admin/moving", s.admin(s.adminMoving))
}

// movingTTL: how long the server answers readers 503 after `moving: true`, if the
// desktop fails to (or cannot) turn it off. A migration takes seconds.
const movingTTL = 10 * time.Minute

// adminMoving (TASK-70) turns the "moving" state on/off: the reader API returns
// 503, so that a write from a reader does not land in data already fetched by the desktop
// (moveHere) and get lost. Expires by itself after movingTTL.
func (s *Server) adminMoving(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.On {
		s.st.SetMoving(movingTTL)
	} else {
		s.st.SetMoving(0)
	}
	writeJSON(w, 200, map[string]bool{"moving": in.On})
}

func (s *Server) adminExport(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := ExportArchive(s.st, &buf); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="koligilo-eksport-`+time.Now().Format("2006-01-02")+`.tar.gz"`)
	w.Write(buf.Bytes())
}

// adminImport: the body is the raw archive (application/gzip). ?replace=1
// confirms overwriting existing data.
func (s *Server) adminImport(w http.ResponseWriter, r *http.Request) {
	body := http.MaxBytesReader(w, r.Body, transferMaxSize)
	sum, err := ImportArchive(s.st, s.gal, body, r.URL.Query().Get("replace") == "1")
	var ne *errNotEmpty
	if errors.As(err, &ne) {
		writeJSON(w, 409, map[string]any{"error": ne.Error(), "have": ne.have})
		return
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "imported": sum})
}

// adminMoved sets or (empty moved_to) clears the redirect of readers.
func (s *Server) adminMoved(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MovedTo string `json:"moved_to"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u := ""
	if strings.TrimSpace(in.MovedTo) != "" {
		var err error
		if u, err = checkMoveURL(in.MovedTo); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	if err := s.st.SetMovedTo(u); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	s.st.SetMoving(0) // migration finished: it already answers 410 (or does normal work)
	writeJSON(w, 200, map[string]string{"moved_to": u})
}
