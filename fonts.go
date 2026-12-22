package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Font store (TASK-36, PC-018). A font is data, not code, so -- unlike with
// plugins (PC-004) -- the reader does not ask about every change. What remains
// is what guards against abuse: consent only from the reader
// (?fonts_allowed=1 in GET /api/v1/sync), sha256-addressed files, hard limits
// and validation of the name and the file header.
//
// Files live in <data>/fonts/<sha256> (no extension; the name and type are kept
// in FontFile). The same file uploaded a second time yields the same sha.

const (
	fontMaxSize  = 40 << 20 // one file (large CJK fonts are 15-25 MB)
	fontMaxCount = 300      // approved versions in the store (pending ones from readers have their own limits)
)

// Limits for fonts from readers awaiting approval (TASK-68.4). A family is
// usually 4 files of 0.1-1 MB, so 20 files / 200 MB per reader fits a few
// families or a couple of large CJK faces; globally 60 / 400 MB. Pending ones
// do not take room in fontMaxCount, so they do not block adding from the panel and catalog.
const (
	devPendingFontsMax     = 20
	devPendingFontBytesMax = 200 << 20
	pendingFontsMax        = 60
	pendingFontBytesMax    = 400 << 20
)

type FontFile struct {
	SHA256    string    `json:"sha256"`
	File      string    `json:"file"` // file name on the reader, e.g. "Charis-Regular.ttf"
	Size      int64     `json:"size"`
	Source    string    `json:"source"`               // upload | device
	SourceRef string    `json:"source_ref,omitempty"` // name (ID) of the device
	Approved  bool      `json:"approved"`             // a font from a device awaits the admin
	Added     time.Time `json:"added"`
	Dev       string    `json:"dev,omitempty"`    // TASK-68.4: ID of the reader that sent the file (limits on pending ones)
	Active    bool      `json:"active,omitempty"` // response only: this version goes to the readers
	Family    string    `json:"family,omitempty"` // response only: the family (fontFamilyName)
}

// InstalledFont -- an inventory entry of fonts managed by koligilo on the reader.
type InstalledFont struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// FontReport -- the "fonts" field in POST /api/v1/sync.
type FontReport struct {
	Installed []InstalledFont `json:"installed"`
}

var fontNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._+()\-]{0,95}\.(?i:ttf|otf|ttc|otc)$`)

// checkFontName: a file name without a path, only safe characters and a font extension.
func checkFontName(name string) error {
	if !fontNameRe.MatchString(name) || strings.Contains(name, "..") {
		return errors.New("zła nazwa pliku czcionki — dozwolone litery, cyfry, spacja i . _ + ( ) -, rozszerzenie .ttf, .otf, .ttc albo .otc")
	}
	return nil
}

// checkFontData checks the header (sfnt: TrueType, OpenType/CFF, collection) and consistency with the extension.
func checkFontData(name string, b []byte) error {
	if len(b) > fontMaxSize {
		return fmt.Errorf("plik większy niż %d MB", fontMaxSize>>20)
	}
	if len(b) < 12 {
		return errors.New("plik za krótki, żeby być czcionką")
	}
	magic := string(b[:4])
	collection := magic == "ttcf"
	switch {
	case magic == "\x00\x01\x00\x00", magic == "OTTO", magic == "true":
		if collection {
			break
		}
	case collection:
	default:
		return errors.New("to nie jest czcionka TrueType/OpenType (zły nagłówek pliku)")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if collection != (ext == ".ttc" || ext == ".otc") {
		return errors.New("rozszerzenie nie pasuje do zawartości (kolekcje to .ttc/.otc, pojedyncze kroje .ttf/.otf)")
	}
	return nil
}

func (st *Store) fontDir() string { return filepath.Join(filepath.Dir(st.path), "fonts") }

func (st *Store) fontPath(sha string) string { return filepath.Join(st.fontDir(), sha) }

type badFont struct{ error }

// AddFont validates and stores the file. The same sha -> the existing version (name unchanged).
func (st *Store) AddFont(raw []byte, file, source, ref string) (*FontFile, error) {
	return st.addFont(raw, file, source, ref, "")
}

// AddDeviceFont: a font sent by reader d -- it awaits approval in the panel
// and is subject to the pending limits (TASK-68.4).
func (st *Store) AddDeviceFont(raw []byte, file string, d *Device) (*FontFile, error) {
	st.mu.Lock()
	ref, id := fmt.Sprintf("%s (%s)", d.Name, d.ID), d.ID // d.Name is changed by Rename under the lock
	st.mu.Unlock()
	return st.addFont(raw, file, SrcDevice, ref, id)
}

// checkFontRoomLocked: is there room for a new version. Pending ones from a reader
// are counted separately (per reader and globally), the rest toward fontMaxCount. Under st.mu.
func (st *Store) checkFontRoomLocked(pending bool, devID string, size int64) error {
	var approved, n, dn int
	var total, dtotal int64
	for _, v := range st.S.Fonts {
		if v.Approved {
			approved++
			continue
		}
		n, total = n+1, total+v.Size
		if fromDevice(v.Dev, v.SourceRef, devID) {
			dn, dtotal = dn+1, dtotal+v.Size
		}
	}
	if !pending {
		if approved >= fontMaxCount {
			return &badFont{fmt.Errorf("w magazynie jest już %d czcionek — usuń niepotrzebne", fontMaxCount)}
		}
		return nil
	}
	if devID != "" && (dn+1 > devPendingFontsMax || dtotal+size > devPendingFontBytesMax) {
		return &errUploadLimit{fmt.Errorf("z tego czytnika czeka już na akceptację %d czcionek (limit: %d plików, %d MB) — zaakceptuj albo usuń je w panelu",
			dn, devPendingFontsMax, devPendingFontBytesMax>>20)}
	}
	if n+1 > pendingFontsMax || total+size > pendingFontBytesMax {
		return &errUploadLimit{fmt.Errorf("na akceptację czeka już %d czcionek z czytników (limit: %d plików, %d MB) — zaakceptuj albo usuń je w panelu",
			n, pendingFontsMax, pendingFontBytesMax>>20)}
	}
	return nil
}

func (st *Store) addFont(raw []byte, file, source, ref, devID string) (*FontFile, error) {
	if err := checkFontName(file); err != nil {
		return nil, &badFont{err}
	}
	if err := checkFontData(file, raw); err != nil {
		return nil, &badFont{err}
	}
	sum := sha256.Sum256(raw)
	sha := hex.EncodeToString(sum[:])
	pending := source == SrcDevice
	size := int64(len(raw))
	st.mu.Lock()
	if v := st.S.Fonts[sha]; v != nil {
		c := *v
		st.mu.Unlock()
		return &c, nil
	}
	if err := st.checkFontRoomLocked(pending, devID, size); err != nil {
		st.mu.Unlock()
		return nil, err
	}
	st.mu.Unlock()
	// The file is content-addressed -- writing outside the lock is safe.
	if err := os.MkdirAll(st.fontDir(), 0o700); err != nil {
		return nil, err
	}
	p := st.fontPath(sha)
	created := false
	if _, err := os.Stat(p); err != nil {
		if err := writeAtomic(p, raw); err != nil {
			return nil, err
		}
		created = true
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Fonts == nil {
		st.S.Fonts = map[string]*FontFile{}
	}
	if v := st.S.Fonts[sha]; v != nil {
		c := *v
		return &c, nil
	}
	// parallel uploads may have taken the room while we were writing the file
	if err := st.checkFontRoomLocked(pending, devID, size); err != nil {
		if created {
			os.Remove(p)
		}
		return nil, err
	}
	// The file may have vanished if a parallel upload of the same content bounced off the limit.
	if _, err := os.Stat(p); err != nil {
		if err := writeAtomic(p, raw); err != nil {
			return nil, err
		}
	}
	v := &FontFile{
		SHA256: sha, File: file, Size: size, Source: source,
		SourceRef: clip(ref, 200), Approved: !pending, Added: time.Now(), Dev: devID,
	}
	st.S.Fonts[sha] = v
	c := *v
	return &c, st.saveLocked()
}

// activeFontsLocked: for each file name, the newest approved version.
// Names are compared case-insensitively (TASK-70): on FAT/exFAT and in macOS
// "Foo.ttf" and "foo.ttf" are one file, so both must not reach the reader.
func (st *Store) activeFontsLocked() map[string]*FontFile {
	act := map[string]*FontFile{}
	for _, v := range st.S.Fonts {
		if !v.Approved {
			continue
		}
		k := strings.ToLower(v.File)
		if cur := act[k]; cur == nil || v.Added.After(cur.Added) ||
			(v.Added.Equal(cur.Added) && v.SHA256 > cur.SHA256) {
			act[k] = v
		}
	}
	return act
}

// ListFonts: all versions; Active marks the one that goes to the readers.
func (st *Store) ListFonts() []FontFile {
	st.mu.Lock()
	defer st.mu.Unlock()
	act := st.activeFontsLocked()
	out := []FontFile{}
	for _, v := range st.S.Fonts {
		c := *v
		c.Active = act[strings.ToLower(v.File)] == v
		c.Family = fontFamilyName(v)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if li, lj := strings.ToLower(out[i].File), strings.ToLower(out[j].File); li != lj {
			return li < lj
		}
		return out[i].Added.Before(out[j].Added)
	})
	return out
}

func (st *Store) ApproveFont(sha string) (*FontFile, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	v := st.S.Fonts[sha]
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

// DeleteFont removes a version from the store; readers that have it will delete the file at
// the next sync (unless there is a newer version of the same name).
func (st *Store) DeleteFont(sha string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Fonts[sha] == nil {
		return errNotFound
	}
	delete(st.S.Fonts, sha)
	if err := st.saveLocked(); err != nil {
		return err
	}
	os.Remove(st.fontPath(sha))
	return nil
}

// FontTarget returns the device's target font state and remembers whether the
// reader reported consent. Consent comes solely from the reader's request.
func (st *Store) FontTarget(d *Device, allowed bool) []FontFile {
	st.mu.Lock()
	defer st.mu.Unlock()
	if d.FontsAllowed != allowed {
		d.FontsAllowed = allowed
		st.saveLocked()
	}
	out := []FontFile{}
	if !allowed {
		return out
	}
	for _, v := range st.activeFontsLocked() {
		if d.fontOff(fontFamilyName(v)) {
			continue
		}
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

// ReportFonts stores the inventory of fonts managed by koligilo.
func (st *Store) ReportFonts(d *Device, rep *FontReport) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	inv := []InstalledFont{}
	for _, f := range rep.Installed {
		if len(inv) >= fontMaxCount {
			break
		}
		if checkFontName(f.File) != nil || !shaRe.MatchString(f.SHA256) {
			continue
		}
		inv = append(inv, InstalledFont{File: f.File, SHA256: f.SHA256})
	}
	sort.Slice(inv, func(i, j int) bool { return inv[i].File < inv[j].File })
	d.FontInventory = inv // new slices, no in-place modification
	d.FontReportAt = &now
	return st.saveLocked()
}

// FontForDevice: the file path, provided the device has consent and the version is approved.
func (st *Store) FontForDevice(d *Device, sha string) (string, int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !d.FontsAllowed {
		return "", 403
	}
	v := st.S.Fonts[sha]
	if v == nil {
		return "", 404
	}
	if !v.Approved || d.fontOff(fontFamilyName(v)) {
		return "", 403
	}
	return st.fontPath(sha), 200
}

// fontFamilyName is the family of a file, shared by the panel and the reader filter.
// The catalog stores the family name in SourceRef; the rest get it from the file name
// (the part before the first "-", "_" as a space). The same rule is in
// web/app.js (fontFamily) -- change both together. We do not read the `name` table
// from the file: the panel and server would have to agree on every odd face.
func fontFamilyName(f *FontFile) string {
	if f.Source == SrcCatalog && f.SourceRef != "" {
		return f.SourceRef
	}
	stem := strings.TrimSuffix(f.File, filepath.Ext(f.File))
	head, _, _ := strings.Cut(stem, "-")
	if n := strings.TrimSpace(strings.ReplaceAll(head, "_", " ")); n != "" {
		return n
	}
	return stem
}

func (d *Device) fontOff(family string) bool {
	for _, x := range d.FontsOff {
		if x == family {
			return true
		}
	}
	return false
}

const fontsOffMax = 200

// SetFontFamily enables or disables a family for a reader (devID "*" = all).
// Disabling drops its files from the target state, so the reader removes them at the
// next sync (only those in the koligilo manifest). Only a family
// that is in the store can be disabled.
func (st *Store) SetFontFamily(devID, family string, on bool) error {
	family = strings.TrimSpace(family)
	if family == "" || len(family) > 100 || strings.ContainsAny(family, "\x00\n\r") {
		return errors.New("zła nazwa rodziny")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !on {
		found := false
		for _, v := range st.S.Fonts {
			if fontFamilyName(v) == family {
				found = true
				break
			}
		}
		if !found {
			return errNotFound
		}
	}
	var targets []*Device
	if devID == "*" {
		for _, d := range st.S.Devices {
			targets = append(targets, d)
		}
	} else if d := st.S.Devices[devID]; d != nil {
		targets = []*Device{d}
	} else {
		return errors.New("nieznane urządzenie")
	}
	for _, d := range targets {
		off := d.fontOff(family)
		switch {
		case on && off:
			next := make([]string, 0, len(d.FontsOff))
			for _, x := range d.FontsOff {
				if x != family {
					next = append(next, x)
				}
			}
			d.FontsOff = next
		case !on && !off:
			if len(d.FontsOff) >= fontsOffMax {
				return errors.New("za dużo wyłączonych rodzin dla jednego czytnika")
			}
			d.FontsOff = append(append([]string(nil), d.FontsOff...), family)
			sort.Strings(d.FontsOff)
		}
	}
	return st.saveLocked()
}

// FontStored: the file path from the store, provided the version is stored (regardless
// of approval and reader consent -- this is the administrator's view).
func (st *Store) FontStored(sha string) (string, bool) {
	if !shaRe.MatchString(sha) {
		return "", false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.S.Fonts[sha] == nil {
		return "", false
	}
	return st.fontPath(sha), true
}

// --- HTTP ---

func (s *Server) fontRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/fonts/{sha}", s.device(s.fontDownload))
	m.HandleFunc("POST /api/v1/fonts", s.device(s.deviceFontUpload))
	m.HandleFunc("GET /api/admin/fonts", s.admin(s.adminFonts))
	m.HandleFunc("POST /api/admin/fonts", s.admin(s.adminFontUpload))
	m.HandleFunc("POST /api/admin/fonts/assign", s.admin(s.adminFontAssign))
	m.HandleFunc("GET /api/admin/fonts/{sha}/file", s.admin(s.adminFontFile))
	m.HandleFunc("POST /api/admin/fonts/{sha}/approve", s.admin(s.adminFontApprove))
	m.HandleFunc("DELETE /api/admin/fonts/{sha}", s.admin(s.adminFontDelete))
}

func (s *Server) fontDownload(w http.ResponseWriter, r *http.Request, d *Device) {
	sha := r.PathValue("sha")
	if !shaRe.MatchString(sha) {
		writeJSON(w, 404, map[string]string{"error": "nie ma takiego pliku"})
		return
	}
	p, code := s.st.FontForDevice(d, sha)
	if code != 200 {
		msg := "czytnik nie pozwala synchronizować czcionek albo ta czcionka czeka na akceptację w panelu"
		if code == 404 {
			msg = "nie ma takiej czcionki"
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
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Koligilo-Sha256", sha)
	http.ServeContent(w, r, sha, time.Time{}, f)
}

// adminFontFile returns the bytes of a stored font for preview in the panel (a typeface
// sample). Unlike fontDownload it requires neither reader consent nor
// approval: the admin may also view what still awaits a decision.
// The file is sha256-addressed, so the content at a given address does not change.
func (s *Server) adminFontFile(w http.ResponseWriter, r *http.Request) {
	sha := r.PathValue("sha")
	p, ok := s.st.FontStored(sha)
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "nie ma takiej czcionki"})
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "brak pliku w magazynie"})
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, sha, time.Time{}, f)
}

// adminFontAssign: {"device": "<id>" | "*", "family": "Literata", "on": false}.
// An assignment is only a target-state filter; consent for fonts is still given
// solely by the reader (PC-018).
func (s *Server) adminFontAssign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Device string `json:"device"`
		Family string `json:"family"`
		On     bool   `json:"on"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "zły JSON"})
		return
	}
	err := s.st.SetFontFamily(in.Device, in.Family, in.On)
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": "nie ma takiej rodziny w magazynie"})
	case err != nil:
		writeJSON(w, 400, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}

func fontError(w http.ResponseWriter, err error) bool {
	var bf *badFont
	var lim *errUploadLimit
	switch {
	case err == nil:
		return false
	case errors.As(err, &bf):
		writeJSON(w, 400, map[string]string{"error": bf.Error()})
	case errors.As(err, &lim):
		writeJSON(w, 429, map[string]string{"error": lim.Error()})
	default:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	}
	return true
}

// deviceFontUpload: the reader sends a font from its fonts/ directory (raw
// body, name in ?file=). The version arrives unapproved -- until the admin
// approves it in the panel, it is not distributed to other readers.
func (s *Server) deviceFontUpload(w http.ResponseWriter, r *http.Request, d *Device) {
	r.Body = http.MaxBytesReader(w, r.Body, fontMaxSize+1<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("wyślij plik czcionki jako ciało żądania (do %d MB)", fontMaxSize>>20)})
		return
	}
	v, err := s.st.AddDeviceFont(raw, r.URL.Query().Get("file"), d)
	if fontError(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"font": v})
}

func (s *Server) adminFonts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"fonts": s.st.ListFonts()})
}

// adminFontUpload: multipart, field "file"; the file name from the part header
// (without a path) or from the "name" field when the panel wants to change it.
func (s *Server) adminFontUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, fontMaxSize+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("wyślij czcionkę w polu „file” (multipart/form-data, do %d MB)", fontMaxSize>>20)})
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, fontMaxSize+1))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = hdr.Filename
		if i := strings.LastIndexAny(name, `/\`); i >= 0 {
			name = name[i+1:]
		}
	}
	v, err := s.st.AddFont(raw, name, SrcUpload, "")
	if fontError(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"font": v})
}

func (s *Server) adminFontApprove(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.ApproveFont(r.PathValue("sha"))
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": "nie ma takiej czcionki"})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]any{"font": v})
	}
}

func (s *Server) adminFontDelete(w http.ResponseWriter, r *http.Request) {
	err := s.st.DeleteFont(r.PathValue("sha"))
	switch {
	case errors.Is(err, errNotFound):
		writeJSON(w, 404, map[string]string{"error": "nie ma takiej czcionki"})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}

// fontsWire -- the "fonts" field in GET /api/v1/sync.
func fontsWire(vs []FontFile) []map[string]any {
	out := []map[string]any{}
	for _, v := range vs {
		out = append(out, map[string]any{
			"file": v.File, "sha256": v.SHA256, "size": v.Size,
			"url": "/api/v1/fonts/" + v.SHA256,
		})
	}
	return out
}
