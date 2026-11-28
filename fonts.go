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

// Magazyn czcionek (TASK-36, PC-018). Czcionka to dane, nie kod, więc — inaczej
// niż przy wtyczkach (PC-004) — czytnik nie pyta o każdą zmianę. Zostaje to,
// co chroni przed nadużyciem: zgoda wyłącznie z czytnika
// (?fonts_allowed=1 w GET /api/v1/sync), pliki adresowane sha256, twarde limity
// i walidacja nazwy oraz nagłówka pliku.
//
// Pliki leżą w <dane>/fonts/<sha256> (bez rozszerzenia; nazwę i typ trzyma
// FontFile). Ten sam plik wgrany drugi raz daje ten sam sha.

const (
	fontMaxSize  = 40 << 20 // jeden plik (duże CJK mają 15–25 MB)
	fontMaxCount = 300      // zaakceptowanych wersji w magazynie (czekające z czytników mają własne limity)
)

// Limity czcionek z czytników czekających na akceptację (TASK-68.4). Rodzina to
// zwykle 4 pliki po 0,1–1 MB, więc 20 plików / 200 MB na czytnik mieści kilka
// rodzin albo parę dużych krojów CJK; globalnie 60 / 400 MB. Czekające nie
// zabierają miejsca w fontMaxCount, więc nie blokują dodawania z panelu i katalogu.
const (
	devPendingFontsMax     = 20
	devPendingFontBytesMax = 200 << 20
	pendingFontsMax        = 60
	pendingFontBytesMax    = 400 << 20
)

type FontFile struct {
	SHA256    string    `json:"sha256"`
	File      string    `json:"file"` // nazwa pliku na czytniku, np. "Charis-Regular.ttf"
	Size      int64     `json:"size"`
	Source    string    `json:"source"`               // upload | urządzenie
	SourceRef string    `json:"source_ref,omitempty"` // nazwa (ID) urządzenia
	Approved  bool      `json:"approved"`             // czcionka z urządzenia czeka na admina
	Added     time.Time `json:"added"`
	Dev       string    `json:"dev,omitempty"`    // TASK-68.4: ID czytnika, który wysłał plik (limity czekających)
	Active    bool      `json:"active,omitempty"` // tylko w odpowiedzi: ta wersja trafia na czytniki
	Family    string    `json:"family,omitempty"` // tylko w odpowiedzi: rodzina (fontFamilyName)
}

// InstalledFont — wpis inwentarza czcionek zarządzanych przez koligilo na czytniku.
type InstalledFont struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// FontReport — pole "fonts" w POST /api/v1/sync.
type FontReport struct {
	Installed []InstalledFont `json:"installed"`
}

var fontNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._+()\-]{0,95}\.(?i:ttf|otf|ttc|otc)$`)

// checkFontName: nazwa pliku bez ścieżki, tylko bezpieczne znaki i rozszerzenie czcionki.
func checkFontName(name string) error {
	if !fontNameRe.MatchString(name) || strings.Contains(name, "..") {
		return errors.New("zła nazwa pliku czcionki — dozwolone litery, cyfry, spacja i . _ + ( ) -, rozszerzenie .ttf, .otf, .ttc albo .otc")
	}
	return nil
}

// checkFontData sprawdza nagłówek (sfnt: TrueType, OpenType/CFF, kolekcja) i zgodność z rozszerzeniem.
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

// AddFont waliduje i zapisuje plik. Ten sam sha → istniejąca wersja (bez zmiany nazwy).
func (st *Store) AddFont(raw []byte, file, source, ref string) (*FontFile, error) {
	return st.addFont(raw, file, source, ref, "")
}

// AddDeviceFont: czcionka wysłana przez czytnik d — czeka na akceptację w panelu
// i podlega limitom czekających (TASK-68.4).
func (st *Store) AddDeviceFont(raw []byte, file string, d *Device) (*FontFile, error) {
	st.mu.Lock()
	ref, id := fmt.Sprintf("%s (%s)", d.Name, d.ID), d.ID // d.Name zmienia Rename pod zamkiem
	st.mu.Unlock()
	return st.addFont(raw, file, SrcDevice, ref, id)
}

// checkFontRoomLocked: czy jest miejsce na nową wersję. Czekające z czytnika
// liczą się osobno (per czytnik i globalnie), pozostałe do fontMaxCount. Pod st.mu.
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
	// Plik adresowany treścią — zapis poza zamkiem jest bezpieczny.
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
	// równoległe wysyłki mogły zająć miejsce, kiedy zapisywaliśmy plik
	if err := st.checkFontRoomLocked(pending, devID, size); err != nil {
		if created {
			os.Remove(p)
		}
		return nil, err
	}
	// Plik mógł zniknąć, jeśli równoległa wysyłka tej samej treści odbiła się od limitu.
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

// activeFontsLocked: dla każdej nazwy pliku najnowsza zaakceptowana wersja.
// Nazwy porównujemy bez wielkości liter (TASK-70): na FAT/exFAT i w macOS
// „Foo.ttf” i „foo.ttf” to jeden plik, więc na czytnik nie mogą trafić oba.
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

// ListFonts: wszystkie wersje; Active oznacza tę, która trafia na czytniki.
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

// DeleteFont usuwa wersję z magazynu; czytniki, które ją mają, usuną plik przy
// następnej synchronizacji (o ile nie ma nowszej wersji tej samej nazwy).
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

// FontTarget zwraca stan docelowy czcionek urządzenia i zapamiętuje, czy
// czytnik zgłosił zgodę. Zgoda pochodzi wyłącznie z żądania czytnika.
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

// ReportFonts zapisuje inwentarz czcionek zarządzanych przez koligilo.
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
	d.FontInventory = inv // nowe slice'y, nie modyfikacja w miejscu
	d.FontReportAt = &now
	return st.saveLocked()
}

// FontForDevice: ścieżka pliku, o ile urządzenie ma zgodę, a wersja jest zaakceptowana.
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

// fontFamilyName to rodzina pliku, wspólna dla panelu i filtra czytników.
// Katalog zapisuje nazwę rodziny w SourceRef; reszta dostaje ją z nazwy pliku
// (początek przed pierwszym „-”, „_” jako spacja). Ta sama reguła jest w
// web/app.js (fontFamily) — zmieniaj obie naraz. Nie czytamy tabeli `name`
// z pliku: panel i serwer musiałyby się zgadzać co do każdego dziwnego kroju.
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

// SetFontFamily włącza albo wyłącza rodzinę dla czytnika (devID "*" = wszystkie).
// Wyłączenie wyrzuca jej pliki ze stanu docelowego, więc czytnik usunie je przy
// następnej synchronizacji (tylko te z manifestu koligilo). Wyłączyć można
// wyłącznie rodzinę, która jest w magazynie.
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

// FontStored: ścieżka pliku z magazynu, o ile wersja jest zapisana (bez względu
// na akceptację i zgodę czytnika — to widok administratora).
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

// adminFontFile oddaje bajty zapisanej czcionki do podglądu w panelu (próbka
// kroju). W odróżnieniu od fontDownload nie wymaga zgody czytnika ani
// akceptacji: admin ma prawo obejrzeć także to, co jeszcze czeka na decyzję.
// Plik jest adresowany sha256, więc treść pod danym adresem się nie zmienia.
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
// Przydział to tylko filtr stanu docelowego; zgodę na czcionki nadal daje
// wyłącznie czytnik (PC-018).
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

// deviceFontUpload: czytnik wysyła czcionkę ze swojego katalogu fonts/ (surowe
// ciało, nazwa w ?file=). Wersja trafia jako niezaakceptowana — dopóki admin
// jej nie zatwierdzi w panelu, nie jest dystrybuowana na inne czytniki.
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

// adminFontUpload: multipart, pole "file"; nazwa pliku z nagłówka części
// (bez ścieżki) albo z pola "name", gdy panel chce ją zmienić.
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

// fontsWire — pole "fonts" w GET /api/v1/sync.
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
