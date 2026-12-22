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

// Go does not know .woff2 without a system mime.types - the panel font (web/fonts).
func init() { mime.AddExtensionType(".woff2", "font/woff2") }

//go:embed web
var webFS embed.FS

type Server struct {
	st        *Store
	publicURL string
	rv        *Rendezvous
	rvc       rvClient
	gal       *Gallery
	// pubFn (desktop mode): the address for readers, computed on the fly
	// (LAN/Tailscale interface or overridden in the panel); nil = publicURL.
	pubFn func() string
	// pubErr (desktop mode, TASK-84): an error when the reader listener is not running -
	// then the address from pubFn points at a port where someone else is listening.
	pubErr func() error
	// trustAdmin: only the instance behind the local panel (127.0.0.1 + guard) -
	// there, access to the panel = being on this machine, no token exists.
	// The device listener ALWAYS uses a separate instance without this field.
	trustAdmin bool
	// beta: the beta plugin fetched from releases for readers on the beta channel (TASK-98); shared by the panel
	// and reader-listener instances; nil = the server does not serve beta (tests without GitHub).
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
	// Device API (KOReader plugin)
	m.HandleFunc("GET "+betaZipPath, s.serveBetaZip)
	m.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"koligilo": Version})
	})
	m.HandleFunc("POST /api/v1/pair", s.pairStart)
	m.HandleFunc("GET /api/v1/pair/{id}", s.pairPoll)
	m.HandleFunc("DELETE /api/v1/pair/{id}", s.pairCancel)
	m.HandleFunc("GET /api/v1/sync", s.device(s.syncGet))
	m.HandleFunc("POST /api/v1/sync", s.device(s.syncPost))
	// Panel API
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
		// The desktop is downloading the export (TASK-70): a write would be lost.
		if s.st.Moving() {
			writeJSON(w, 503, map[string]string{"error": "koligilo przenosi dane — spróbuj za chwilę"})
			return
		}
		// Data was migrated (TASK-15): a paired reader gets the new address
		// and re-points itself; the device token on the new server is the same.
		if moved := s.st.MovedTo(); moved != "" {
			writeJSON(w, 410, map[string]string{"moved_to": moved,
				"error": "koligilo przeniesiono na " + moved})
			return
		}
		s.st.SetSeenHost(d.ID, r.Host)
		s.st.DropDelivered(d.ID) // token collected and used: the request with it need not wait until its deadline
		h(w, r, d)
	}
}

// --- pairing ---

// pairRefused: during and after migration we do not create new devices (TASK-81, TASK-83)
// - a freshly paired reader would get 410 on its first sync and go to a
// server that does not know its token (401 deletes the token on the reader). Applies to the start of a
// request, approval, code claim and USB pairing.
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

// pairCancel (TASK-83): the reader withdraws a request when the code window was closed or its
// deadline passed. No token - `id` is the reader's secret. Always 200: the result says nothing
// about other people's requests, and the reader ignores it anyway.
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

// --- synchronization ---

func (s *Server) syncGet(w http.ResponseWriter, r *http.Request, d *Device) {
	// Lightweight report of a held sync (TASK-50): only stores the count, no values,
	// and without touching the rest of the state (missing plugin_version etc. must not zero the plugin data).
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
	// Without `sync_blocked` the report is cleared: this sync proceeds (and if the safeguard
	// holds it again, the plugin immediately reports it in a separate report_only request).
	if err := s.st.SetSyncBlocked(d, ParseSyncBlocked(q.Get("sync_blocked")), ParseSyncBlockedKind(q.Get("sync_blocked_kind"))); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	// Under the lock (TASK-81): SetGroup writes to d.Groups from the panel; reading the map
	// without the lock at the same moment kills the process ("concurrent map read and map write").
	entries, groups := s.st.DeviceEntries(d)
	// Deletions as a separate list, without JSON null - Lua decoders differ
	// (rapidjson.null vs nil), and a lost tombstone would resurrect the setting.
	vals, deleted := map[string]string{}, []string{}
	for id, v := range s.st.Snapshot(d) {
		if v == nil {
			deleted = append(deleted, id)
		} else {
			vals[id] = *v
		}
	}
	s.st.mu.Lock()
	name := d.Name // Rename changes the name under the lock
	s.st.mu.Unlock()
	out := map[string]any{
		"device":  map[string]string{"id": d.ID, "name": name},
		"groups":  groups,
		"entries": entries,
		"values":  vals,
		"deleted": deleted,
	}
	// Plugins only for a reader that reported consent itself (PC-004).
	allowed := r.URL.Query().Get("plugins_allowed") == "1"
	if vs := s.st.DevicePluginTarget(d, allowed); allowed {
		out["plugins"] = pluginsWire(vs)
	}
	// Fonts - the same: only for a reader that reported consent itself (PC-018).
	fontsAllowed := r.URL.Query().Get("fonts_allowed") == "1"
	if fs := s.st.FontTarget(d, fontsAllowed); fontsAllowed {
		out["fonts"] = fontsWire(fs)
	}
	// Dictionaries - the same (PC-020).
	dictsAllowed := r.URL.Query().Get("dicts_allowed") == "1"
	if ds := s.st.DictTarget(d, dictsAllowed); dictsAllowed {
		out["dicts"] = dictsWire(ds)
	}
	// Updating koligilo itself - likewise only for a reader that reported consent itself
	// (TASK-39, PC-019). The server only points at the version; only the reader installs, after confirmation.
	if r.URL.Query().Get("self_update") == "1" {
		// Beta channel (TASK-98): the reader asks for it itself (`update_channel=beta`); the server fetches
		// the beta plugin from releases if needed (the first request waits for it a moment) and serves only one newer than its own.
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
	// rendezvous: the rendezvous point for code pairing, "" = this server (TASK-84; the panel says where the code goes)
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

// adminSnapshot: copies of devices and values taken under the lock (defer - a panic
// in the middle will not leave the lock held); we serialize them after it is released.
func (s *Server) adminSnapshot() ([]Device, []valueView, []readerGroupView) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	devs := []Device{}
	for _, d := range s.st.S.Devices {
		c := *d
		c.Groups = map[string]bool{}
		for _, g := range Catalog { // effective state (with defaults), not the raw map
			c.Groups[g.ID] = d.GroupOn(&g)
		}
		devs = append(devs, c)
	}
	sort.Slice(devs, func(i, j int) bool { return devs[i].PairedAt.Before(devs[j].PairedAt) })
	vals := s.effectiveViewLocked("")
	return devs, vals, s.readerGroupViewsLocked()
}

// adminSetValues: the panel writes/deletes shared values directly (the editor in the
// "Wspólne ustawienia" tab). The ID must belong to the catalog, and the literal must
// pass the same parser as Sync.deserialize on the plugin side - otherwise the
// panel could store garbage that no reader can read.
// Deletions are a separate list (`delete`), per the invariant - not JSON null.
func (s *Server) adminSetValues(w http.ResponseWriter, r *http.Request) {
	// We require an explicit Content-Type: a simple form request from a foreign
	// tab (CSRF) cannot set it to application/json.
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeJSON(w, 415, map[string]string{"error": "oczekuję Content-Type: application/json"})
		return
	}
	var in struct {
		Set    map[string]string `json:"set"`
		Delete []string          `json:"delete"`
		// Group (TASK-90): the reader group whose point of view the panel edits ("" = shared).
		// Settings outside its separate set go to shared values anyway.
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

// adminGetValue: the full literal of one value (the preview in adminState is
// truncated to 400 characters). Secret groups never return their content.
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
	if in.Approve && s.pairRefused(w) { // rejecting is always allowed
		return
	}
	d, err := s.st.Decide(r.PathValue("id"), in.Approve)
	if errors.Is(err, ErrPairGone) {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	if err != nil { // state write error (TASK-83): the change is rolled back, the request keeps waiting
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"device": d})
}

func (s *Server) adminRVLookup(w http.ResponseWriter, r *http.Request) {
	info, status := s.rvc.lookup(clientIP(r), r.PathValue("code"))
	writeJSON(w, status, info)
}

// adminRVClaim: a reader with a code -> a new device on this server -> the address
// and key to the rendezvous point, from where the reader will collect them.
func (s *Server) adminRVClaim(w http.ResponseWriter, r *http.Request) {
	if s.pairRefused(w) {
		return
	}
	// The same address rule as in the plugin (TASK-84), checked BEFORE creating
	// the device: an address the reader would not accept would leave an orphan.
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
		s.st.Forget(d.ID) // we do not leave behind a device the reader will never collect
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
	// A language other than Polish (overlay from withLang): we translate the error/message fields.
	// In Polish (and in tests without the overlay) the response goes out unchanged.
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
