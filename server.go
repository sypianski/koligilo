package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Go nie zna .woff2 bez systemowego mime.types — czcionka panelu (web/fonts).
func init() { mime.AddExtensionType(".woff2", "font/woff2") }

//go:embed web
var webFS embed.FS

type Server struct {
	st        *Store
	publicURL string
	rv        *Rendezvous
	rvc       rvClient
	gal       *Gallery
	// pubFn (tryb komputera): adres dla czytników liczony na bieżąco
	// (interfejs LAN/Tailscale albo nadpisany w panelu); nil = publicURL.
	pubFn func() string
	// pubErr (tryb komputera, TASK-84): błąd, gdy nasłuch czytników nie działa —
	// wtedy adres z pubFn wskazuje port, pod którym słucha ktoś inny.
	pubErr func() error
	// trustAdmin: tylko instancja za panelem lokalnym (127.0.0.1 + guard) —
	// tam dostęp do panelu = bycie na tej maszynie, token nie istnieje.
	// Nasłuch urządzeń używa ZAWSZE osobnej instancji bez tego pola.
	trustAdmin bool
	// beta: wtyczka beta pobierana z wydań dla czytników na kanale beta (TASK-98); wspólna dla instancji
	// panelu i nasłuchu czytników; nil = serwer nie obsługuje bety (testy bez GitHuba).
	beta *betaPlugin
}

func (s *Server) public() string {
	if s.pubFn != nil {
		return s.pubFn()
	}
	return s.publicURL
}

func (s *Server) Routes() *http.ServeMux {
	m := http.NewServeMux()
	// API urządzeń (plugin KOReadera)
	m.HandleFunc("GET "+betaZipPath, s.serveBetaZip)
	m.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"koligilo": Version})
	})
	m.HandleFunc("POST /api/v1/pair", s.pairStart)
	m.HandleFunc("GET /api/v1/pair/{id}", s.pairPoll)
	m.HandleFunc("DELETE /api/v1/pair/{id}", s.pairCancel)
	m.HandleFunc("GET /api/v1/sync", s.device(s.syncGet))
	m.HandleFunc("POST /api/v1/sync", s.device(s.syncPost))
	// API panelu
	m.HandleFunc("GET /api/admin/state", s.admin(s.adminState))
	m.HandleFunc("POST /api/admin/values", s.admin(s.adminSetValues))
	m.HandleFunc("GET /api/admin/values/{id...}", s.admin(s.adminGetValue))
	m.HandleFunc("POST /api/admin/pair/{id}", s.admin(s.adminDecide))
	m.HandleFunc("POST /api/admin/devices", s.admin(s.adminProvision))
	m.HandleFunc("POST /api/admin/devices/{id}/groups", s.admin(s.adminGroups))
	m.HandleFunc("POST /api/admin/devices/{id}/rename", s.admin(s.adminRename))
	m.HandleFunc("DELETE /api/admin/devices/{id}", s.admin(s.adminForget))
	s.readerGroupRoutes(m)
	s.accountRoutes(m)
	s.connRoutes(m)
	s.pluginRoutes(m)
	s.fontRoutes(m)
	s.fontCatalogRoutes(m)
	s.dictRoutes(m)
	s.galleryRoutes(m)
	s.transferRoutes(m)
	m.HandleFunc("GET /koligilo.koplugin.zip", servePluginZip)
	if s.rv == nil {
		s.rv = NewRendezvous()
		s.rvc.self = s.rv
	}
	s.rv.Routes(m)
	m.HandleFunc("GET /api/admin/rv/{code}", s.admin(s.adminRVLookup))
	m.HandleFunc("POST /api/admin/rv/{code}/claim", s.admin(s.adminRVClaim))
	// UI
	sub, _ := fs.Sub(webFS, "web")
	m.Handle("GET /", http.FileServerFS(sub))
	return m
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.trustAdmin && !s.st.CheckAdmin(bearer(r)) {
			writeJSON(w, 401, map[string]string{"error": "brak albo zły token administratora"})
			return
		}
		h(w, r)
	}
}

type devHandler func(http.ResponseWriter, *http.Request, *Device)

func (s *Server) device(h devHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		d := s.st.DeviceByToken(bearer(r))
		if d == nil {
			writeJSON(w, 401, map[string]string{"error": "urządzenie niesparowane albo usunięte z panelu"})
			return
		}
		// Trwa pobieranie eksportu przez komputer (TASK-70): zapis zginąłby.
		if s.st.Moving() {
			writeJSON(w, 503, map[string]string{"error": "koligilo przenosi dane — spróbuj za chwilę"})
			return
		}
		// Dane przeniesiono (TASK-15): sparowany czytnik dostaje nowy adres
		// i sam się przepina; token urządzenia na nowym serwerze jest ten sam.
		if moved := s.st.MovedTo(); moved != "" {
			writeJSON(w, 410, map[string]string{"moved_to": moved,
				"error": "koligilo przeniesiono na " + moved})
			return
		}
		s.st.SetSeenHost(d.ID, r.Host)
		s.st.DropDelivered(d.ID) // token odebrany i użyty: prośba z nim nie musi czekać do terminu
		h(w, r, d)
	}
}

// --- parowanie ---

// pairRefused: w trakcie i po przenosinach nie zakładamy nowych urządzeń (TASK-81, TASK-83)
// — świeżo sparowany czytnik dostałby przy pierwszej synchronizacji 410 i poszedł na
// serwer, który jego tokenu nie zna (401 kasuje token na czytniku). Dotyczy startu
// prośby, zatwierdzenia, przejęcia kodu i parowania kablem.
func (s *Server) pairRefused(w http.ResponseWriter) bool {
	if s.st.Moving() {
		writeJSON(w, 503, map[string]string{"error": "koligilo przenosi dane — spróbuj za chwilę"})
		return true
	}
	if moved := s.st.MovedTo(); moved != "" {
		writeJSON(w, 409, map[string]string{"error": "koligilo przeniesiono na " + moved})
		return true
	}
	return false
}

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Model, Platform, KOVersion string }
	var raw map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&raw); err != nil {
		writeJSON(w, 400, map[string]string{"error": "zły JSON"})
		return
	}
	if s.pairRefused(w) {
		return
	}
	in.Name, in.Model, in.Platform, in.KOVersion = raw["name"], raw["model"], raw["platform"], raw["ko_version"]
	if in.Name == "" {
		in.Name = in.Model
	}
	p, err := s.st.NewPairRequestFrom(addrKey(clientIP(r)), in.Name, in.Model, in.Platform, in.KOVersion)
	if err != nil {
		writeJSON(w, 429, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"id": p.ID, "code": p.Code, "expires_in": int(pairTTL.Seconds())})
}

// pairCancel (TASK-83): czytnik wycofuje prośbę, gdy zamknięto okno z kodem albo minął
// jego termin. Bez tokenu — `id` jest sekretem czytnika. Zawsze 200: wynik nic nie mówi
// o cudzych prośbach, a czytnik i tak go ignoruje.
func (s *Server) pairCancel(w http.ResponseWriter, r *http.Request) {
	s.st.CancelPair(r.PathValue("id"))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) pairPoll(w http.ResponseWriter, r *http.Request) {
	p, tok := s.st.PollPair(r.PathValue("id"))
	if p == nil {
		writeJSON(w, 404, map[string]string{"status": "expired"})
		return
	}
	out := map[string]any{"status": p.Status}
	if p.Status == "approved" {
		out["device_id"], out["token"] = p.DeviceID, tok
		s.st.SetSeenHost(p.DeviceID, r.Host)
	}
	writeJSON(w, 200, out)
}

// --- synchronizacja ---

func (s *Server) syncGet(w http.ResponseWriter, r *http.Request, d *Device) {
	// Lekkie zgłoszenie wstrzymanej synchronizacji (TASK-50): tylko zapis liczby, bez wartości,
	// i bez dotykania reszty stanu (brak plugin_version itd. nie może zerować danych o wtyczce).
	if r.URL.Query().Get("report_only") == "1" {
		if err := s.st.SetSyncBlocked(d, ParseSyncBlocked(r.URL.Query().Get("sync_blocked")), ParseSyncBlockedKind(r.URL.Query().Get("sync_blocked_kind"))); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if err := s.st.SetScreen(d, ParseScreen(r.URL.Query().Get("screen"))); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	q := r.URL.Query()
	if err := s.st.SetPluginInfo(d, PluginInfo{Version: q.Get("plugin_version"), SelfUpdate: q.Get("self_update") == "1",
		MergeAfterSync: q.Get("merge_after_sync") == "1", WallabagAfterSync: q.Get("wallabag_after_sync") == "1",
		Channel: q.Get("update_channel")}); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// Bez `sync_blocked` zgłoszenie jest czyszczone: ta synchronizacja idzie dalej (a jeśli bezpiecznik
	// znów ją wstrzyma, wtyczka od razu zgłosi to osobnym żądaniem report_only).
	if err := s.st.SetSyncBlocked(d, ParseSyncBlocked(q.Get("sync_blocked")), ParseSyncBlockedKind(q.Get("sync_blocked_kind"))); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// Pod zamkiem (TASK-81): SetGroup pisze do d.Groups z panelu; odczyt mapy
	// bez zamka w tej samej chwili kończy proces („concurrent map read and map write”).
	entries, groups := s.st.DeviceEntries(d)
	// Usunięcia osobną listą, bez JSON null — dekodery Lua bywają różne
	// (rapidjson.null vs nil), a zgubiony nagrobek wskrzesiłby ustawienie.
	vals, deleted := map[string]string{}, []string{}
	for id, v := range s.st.Snapshot(d) {
		if v == nil {
			deleted = append(deleted, id)
		} else {
			vals[id] = *v
		}
	}
	s.st.mu.Lock()
	name := d.Name // Rename zmienia nazwę pod zamkiem
	s.st.mu.Unlock()
	out := map[string]any{
		"device":  map[string]string{"id": d.ID, "name": name},
		"groups":  groups,
		"entries": entries,
		"values":  vals,
		"deleted": deleted,
	}
	// Wtyczki tylko dla czytnika, który sam zgłosił zgodę (PC-004).
	allowed := r.URL.Query().Get("plugins_allowed") == "1"
	if vs := s.st.DevicePluginTarget(d, allowed); allowed {
		out["plugins"] = pluginsWire(vs)
	}
	// Czcionki — tak samo: tylko dla czytnika, który sam zgłosił zgodę (PC-018).
	fontsAllowed := r.URL.Query().Get("fonts_allowed") == "1"
	if fs := s.st.FontTarget(d, fontsAllowed); fontsAllowed {
		out["fonts"] = fontsWire(fs)
	}
	// Słowniki — tak samo (PC-020).
	dictsAllowed := r.URL.Query().Get("dicts_allowed") == "1"
	if ds := s.st.DictTarget(d, dictsAllowed); dictsAllowed {
		out["dicts"] = dictsWire(ds)
	}
	// Aktualizacja samego koligilo — tak samo tylko dla czytnika, który sam zgłosił zgodę
	// (TASK-39, PC-019). Serwer tylko wskazuje wersję; instaluje wyłącznie czytnik, po potwierdzeniu.
	if r.URL.Query().Get("self_update") == "1" {
		// Kanał beta (TASK-98): czytnik sam o niego prosi (`update_channel=beta`); serwer w razie potrzeby
		// pobiera betę wtyczki z wydań (pierwsza prośba czeka na nią chwilę), a podaje tylko nowszą od swojej.
		wantBeta := r.URL.Query().Get("update_channel") == ChannelBeta && s.beta != nil
		if wantBeta {
			s.beta.WaitFirst(s.beta.Poke())
		}
		if info := s.selfUpdateFor(wantBeta); info != nil {
			out["self_update"] = info
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) syncPost(w http.ResponseWriter, r *http.Request, d *Device) {
	var in struct {
		Set      map[string]string `json:"set"`
		Delete   []string          `json:"delete"`
		Received int               `json:"received"`
		Note     string            `json:"note"`
		Plugins  *PluginReport     `json:"plugins"`
		Fonts    *FontReport       `json:"fonts"`
		Dicts    *DictReport       `json:"dicts"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]string{"error": "zły JSON"})
		return
	}
	set := map[string]*string{}
	for id, v := range in.Set {
		set[id] = &v
	}
	for _, id := range in.Delete {
		set[id] = nil
	}
	rej, err := s.st.Apply(d, set, in.Received, in.Note)
	if err == nil && in.Plugins != nil {
		err = s.st.ReportPlugins(d, in.Plugins)
	}
	if err == nil && in.Fonts != nil {
		err = s.st.ReportFonts(d, in.Fonts)
	}
	if err == nil && in.Dicts != nil {
		err = s.st.ReportDicts(d, in.Dicts)
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"rejected": rej})
}

// --- panel ---

type valueView struct {
	ID      string    `json:"id"`
	Group   string    `json:"group"`
	Preview string    `json:"preview"`
	Deleted bool      `json:"deleted"`
	T       time.Time `json:"t"`
	From    string    `json:"from"`
}

func (s *Server) adminState(w http.ResponseWriter, r *http.Request) {
	devs, vals, rgs := s.adminSnapshot()
	// rendezvous: punkt kontaktowy parowania kodem, "" = ten serwer (TASK-84; panel mówi, dokąd idzie kod)
	writeJSON(w, 200, map[string]any{
		"version":               Version,
		"server_plugin_version": embeddedPluginVersion(),
		"beta_plugin":           s.beta.Status(),
		"public_url":            s.public(),
		"rendezvous":            s.rvc.remote,
		"moved_to":              s.st.MovedTo(),
		"devices":               devs,
		"pending":               s.st.Pending(),
		"catalog":               localizedCatalog(langOf(r)),
		"categories":            localizedCategories(langOf(r)),
		"never":                 localizedNever(langOf(r)),
		"values":                vals,
		"reader_groups":         rgs,
		"favorites":             s.st.Favorites(),
		"shared_plugins":        s.st.SharedPluginList(),
		"fonts":                 s.st.ListFonts(),
	})
}

// adminSnapshot: kopie urządzeń i wartości zrobione pod zamkiem (defer — panika
// w środku nie zostawi zamka zajętego); serializujemy je już po jego zwolnieniu.
func (s *Server) adminSnapshot() ([]Device, []valueView, []readerGroupView) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	devs := []Device{}
	for _, d := range s.st.S.Devices {
		c := *d
		c.Groups = map[string]bool{}
		for _, g := range Catalog { // efektywny stan (z domyślnymi), nie surowa mapa
			c.Groups[g.ID] = d.GroupOn(&g)
		}
		devs = append(devs, c)
	}
	sort.Slice(devs, func(i, j int) bool { return devs[i].PairedAt.Before(devs[j].PairedAt) })
	vals := s.effectiveViewLocked("")
	return devs, vals, s.readerGroupViewsLocked()
}

// adminSetValues: panel zapisuje/usuwa wartości wspólne wprost (edytor w
// zakładce „Wspólne ustawienia”). ID musi należeć do katalogu, a literał
// przejść ten sam parser co Sync.deserialize po stronie pluginu — inaczej
// panel mógłby zapisać śmieci, których żaden czytnik nie odczyta.
// Usunięcia to osobna lista (`delete`), zgodnie z niezmiennikiem — nie JSON null.
func (s *Server) adminSetValues(w http.ResponseWriter, r *http.Request) {
	// Wymagamy jawnego Content-Type: proste żądanie z formularza w obcej
	// karcie (CSRF) nie potrafi go ustawić na application/json.
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeJSON(w, 415, map[string]string{"error": "oczekuję Content-Type: application/json"})
		return
	}
	var in struct {
		Set    map[string]string `json:"set"`
		Delete []string          `json:"delete"`
		// Group (TASK-90): grupa czytników, z której punktu widzenia panel edytuje ("" = wspólne).
		// Ustawienia spoza jej osobnego zestawu i tak idą do wspólnych.
		Group string `json:"group"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.st.validReaderGroup(in.Group) {
		writeJSON(w, 400, map[string]string{"error": "nieznana grupa czytników"})
		return
	}
	set := map[string]*string{}
	for id, lit := range in.Set {
		if GroupOf(id) == nil {
			writeJSON(w, 400, map[string]string{"error": "nieznane ID spoza katalogu: " + id})
			return
		}
		if _, err := decodeLua(lit); err != nil {
			writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("niepoprawny literał Lua dla %s: %v", id, err)})
			return
		}
		if err := validateValue(id, lit); err != nil {
			writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("niepoprawna wartość %s: %v", id, err)})
			return
		}
		v := lit
		set[id] = &v
	}
	for _, id := range in.Delete {
		if GroupOf(id) == nil {
			writeJSON(w, 400, map[string]string{"error": "nieznane ID spoza katalogu: " + id})
			return
		}
		set[id] = nil
	}
	if err := s.st.SetFromPanelIn(in.Group, set); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// adminGetValue: pełny literał jednej wartości (podgląd w adminState jest
// przycięty do 400 znaków). Grupy Secret nigdy nie oddają swojej treści.
func (s *Server) adminGetValue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g := GroupOf(id)
	if g == nil {
		writeJSON(w, 404, map[string]string{"error": "nieznane ID spoza katalogu"})
		return
	}
	if g.Secret {
		writeJSON(w, 403, map[string]string{"error": "grupa zawiera dane logowania — treść nie jest oddawana panelowi"})
		return
	}
	rg := r.URL.Query().Get("group")
	if !s.st.validReaderGroup(rg) {
		writeJSON(w, 400, map[string]string{"error": "nieznana grupa czytników"})
		return
	}
	v := s.st.GetIn(rg, id)
	if v == nil {
		writeJSON(w, 404, map[string]string{"error": "brak wartości"})
		return
	}
	writeJSON(w, 200, map[string]string{"value": *v})
}

func (s *Server) adminDecide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Approve bool `json:"approve"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Approve && s.pairRefused(w) { // odrzucić wolno zawsze
		return
	}
	d, err := s.st.Decide(r.PathValue("id"), in.Approve)
	if errors.Is(err, ErrPairGone) {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	if err != nil { // błąd zapisu stanu (TASK-83): zmiana cofnięta, prośba dalej czeka
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"device": d})
}

func (s *Server) adminRVLookup(w http.ResponseWriter, r *http.Request) {
	info, status := s.rvc.lookup(clientIP(r), r.PathValue("code"))
	writeJSON(w, status, info)
}

// adminRVClaim: czytnik z kodem → nowe urządzenie na tym serwerze → adres
// i klucz do punktu kontaktowego, skąd odbierze je czytnik.
func (s *Server) adminRVClaim(w http.ResponseWriter, r *http.Request) {
	if s.pairRefused(w) {
		return
	}
	// Ta sama reguła adresu co we wtyczce (TASK-84), sprawdzona PRZED założeniem
	// urządzenia: adres, którego czytnik nie przyjmie, zostawiłby sierotę.
	pub, err := s.readerURL()
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	code := r.PathValue("code")
	info, status := s.rvc.lookup(clientIP(r), code)
	if status != 200 {
		writeJSON(w, status, info)
		return
	}
	d, tok, err := s.st.Provision(info["name"], info["model"], info["platform"], info["ko_version"])
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	s.st.SetSeenHost(d.ID, hostOfURL(pub))
	if st, msg := s.rvc.claim(clientIP(r), code, pub, tok, d.ID); st != 200 {
		s.st.Forget(d.ID) // nie zostawiamy urządzenia, którego czytnik nigdy nie odbierze
		writeJSON(w, st, map[string]string{"error": msg})
		return
	}
	writeJSON(w, 200, map[string]any{"device": d})
}

func (s *Server) adminProvision(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || in["name"] == "" {
		writeJSON(w, 400, map[string]string{"error": "podaj nazwę urządzenia"})
		return
	}
	if s.pairRefused(w) {
		return
	}
	d, tok, err := s.st.Provision(in["name"], in["model"], in["platform"], in["ko_version"])
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	s.st.SetSeenHost(d.ID, hostOfURL(s.public()))
	writeJSON(w, 200, map[string]any{"device": d, "token": tok})
}

func (s *Server) adminGroups(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Group string `json:"group"`
		On    bool   `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.st.SetGroup(r.PathValue("id"), in.Group, in.On); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) adminRename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeJSON(w, 400, map[string]string{"error": "pusta nazwa"})
		return
	}
	if err := s.st.Rename(r.PathValue("id"), in.Name); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) adminForget(w http.ResponseWriter, r *http.Request) {
	if err := s.st.Forget(r.PathValue("id")); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	// Język innego niż polski (nakładka z withLang): tłumaczymy pola error/message.
	// Po polsku (i w testach bez nakładki) odpowiedź idzie bez żadnych zmian.
	if lw, ok := w.(*langWriter); ok && lw.lang == "en" {
		if b, err := translateJSON(v, lw.lang); err == nil {
			w.WriteHeader(code)
			w.Write(b)
			return
		}
	}
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
