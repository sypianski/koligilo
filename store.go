package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server state -- a single state.json file in the data directory, written atomically
// (tmp + rename). The scale is a few devices of one person, so no database.

type Device struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Model     string          `json:"model"`
	Platform  string          `json:"platform"`
	KOVersion string          `json:"ko_version"`
	TokenHash string          `json:"token_hash"`
	PairedAt  time.Time       `json:"paired_at"`
	LastSeen  time.Time       `json:"last_seen"`
	LastSync  *SyncReport     `json:"last_sync,omitempty"`
	Groups    map[string]bool `json:"groups"` // no key = Group.Default
	// ReaderGroup: reader group (readergroups.go, TASK-90); "" = shared values only.
	ReaderGroup string  `json:"reader_group,omitempty"`
	Screen      *Screen `json:"screen,omitempty"` // reported by the plugin during sync (page preview in the panel)
	// SeenHost: host:port at which the reader last reached the server (the request's Host
	// header) or, before the first sync, the address it got during pairing.
	// The panel shows it on the reader card (an old Tailscale address is a common cause of timeouts).
	SeenHost string `json:"seen_host,omitempty"`

	// Plugins (plugins.go, PC-004). PluginsAllowed is set solely by the reader.
	PluginsAllowed  bool              `json:"plugins_allowed"`
	Plugins         map[string]string `json:"plugins,omitempty"` // target: directory -> sha256
	PluginInventory []InstalledPlugin `json:"plugin_inventory,omitempty"`
	PluginResults   []PluginResult    `json:"plugin_results,omitempty"`
	PluginReportAt  *time.Time        `json:"plugin_report_at,omitempty"`
	// TASK-65: the reader reported that KOReader does NOT load the directory koligilo
	// installs into (extra_plugin_paths without the data directory). Reported solely by the reader.
	PluginRootUnloaded bool     `json:"plugin_root_unloaded,omitempty"`
	PluginRoot         string   `json:"plugin_root,omitempty"`
	PluginExtraPaths   []string `json:"plugin_extra_paths,omitempty"`

	// Fonts (fonts.go, PC-018). FontsAllowed is set solely by the reader.
	FontsAllowed  bool            `json:"fonts_allowed"`
	FontInventory []InstalledFont `json:"font_inventory,omitempty"`
	FontReportAt  *time.Time      `json:"font_report_at,omitempty"`
	FontsOff      []string        `json:"fonts_off,omitempty"` // families disabled for this reader (TASK-38); all enabled by default

	// Dictionaries (dicts.go, PC-020). DictsAllowed is set solely by the reader.
	DictsAllowed  bool            `json:"dicts_allowed"`
	DictInventory []InstalledDict `json:"dict_inventory,omitempty"`
	DictReportAt  *time.Time      `json:"dict_report_at,omitempty"`

	// The koligilo plugin on the reader (TASK-49). Both fields are reported solely by the reader during
	// sync; SelfUpdateAllowed is the consent from the menu (PC-019), the panel does not set it.
	PluginVersion string `json:"plugin_version,omitempty"`
	// UpdateChannel: "beta" when the reader chose the plugin's beta channel in its menu (TASK-98); otherwise empty.
	UpdateChannel     string `json:"update_channel,omitempty"`
	SelfUpdateAllowed bool   `json:"self_update_allowed"`
	// Consent to silent merging of statistics and vocabulary builder after sync (TASK-42/46) -- also only
	// from the reader menu; the panel shows it, does not set it.
	MergeAfterSync bool `json:"merge_after_sync"`
	// Consent to downloading Wallabag articles after sync (TASK-45) -- only outside a book;
	// also solely from the reader menu.
	WallabagAfterSync bool `json:"wallabag_after_sync"`

	// Sync blocked by the plugin's safeguard (TASK-50): the reader returns before
	// sending anything, so without this report the panel would see it as "silent".
	// Reported solely by the reader; cleared by a successful sync (Apply) or a report without a count.
	SyncBlocked *SyncBlocked `json:"sync_blocked,omitempty"`
}

// SyncBlocked: when the reader reported the block and how many settings "vanished at once".
type SyncBlocked struct {
	At    time.Time `json:"at"`
	Count int       `json:"count"`
	// Kind (TASK-70): "remote" = the server wanted to delete settings (tombstones), empty = settings
	// vanished from the reader itself. The panel describes these two cases differently.
	Kind string `json:"kind,omitempty"`
}

// Screen is the reader screen as seen by KOReader (pixels and ppi). The panel builds
// the page preview profile from it, so a new model needs no code changes.
type Screen struct {
	W     int  `json:"w"`
	H     int  `json:"h"`
	DPI   int  `json:"dpi"`
	Color bool `json:"color,omitempty"`
}

// ParseScreen reads the sync parameter `screen`: "1404x1872@227" with an
// optional ",c" (colour screen). Values outside sensible ranges are dropped --
// the panel computes the font size from them, and the data comes from the device.
func ParseScreen(v string) *Screen {
	var s Screen
	rest, color := strings.CutSuffix(v, ",c")
	if n, err := fmt.Sscanf(rest, "%dx%d@%d", &s.W, &s.H, &s.DPI); err != nil || n != 3 {
		return nil
	}
	if fmt.Sprintf("%dx%d@%d", s.W, s.H, s.DPI) != rest { // no junk after the numbers
		return nil
	}
	if s.W < 200 || s.W > 10000 || s.H < 200 || s.H > 10000 || s.DPI < 50 || s.DPI > 1000 {
		return nil
	}
	s.Color = color
	return &s
}

// SetScreen stores the screen reported by the reader; state.json is touched only
// on change (sync calls this every time).
func (st *Store) SetScreen(d *Device, s *Screen) error {
	if s == nil {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if d.Screen != nil && *d.Screen == *s {
		return nil
	}
	c := *s
	d.Screen = &c
	return st.saveLocked()
}

// SetSeenHost stores the address at which the reader connects to the server; no disk write
// when it did not change (sync calls this every few minutes).
func (st *Store) SetSeenHost(devID, host string) {
	host = clip(host, 100)
	if host == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	d := st.S.Devices[devID]
	if d == nil || d.SeenHost == host {
		return
	}
	d.SeenHost = host
	if err := st.saveLocked(); err != nil {
		log.Printf("koligilo: zapis adresu czytnika: %v", err)
	}
}

// hostOfURL returns host:port from an http(s) address or "".
func hostOfURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

var pluginVersionRe = regexp.MustCompile(`^\d{1,4}\.\d{1,5}\.\d{1,6}(?:-beta\.\d{1,3})?$`)

// PluginInfo is data about the koligilo plugin reported by the reader in the sync request.
type PluginInfo struct {
	Version           string
	SelfUpdate        bool
	MergeAfterSync    bool
	WallabagAfterSync bool
	Channel           string // "beta" or empty; any other value = stable
}

// SetPluginInfo remembers the koligilo plugin version and the consents reported by the reader.
// The data is untrusted: a bad version format = empty field, and an old plugin without parameters
// zeroes everything (never corrupts the state).
func (st *Store) SetPluginInfo(d *Device, in PluginInfo) error {
	if !pluginVersionRe.MatchString(in.Version) {
		in.Version = ""
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if in.Channel != ChannelBeta {
		in.Channel = ""
	}
	if d.PluginVersion == in.Version && d.SelfUpdateAllowed == in.SelfUpdate && d.MergeAfterSync == in.MergeAfterSync && d.WallabagAfterSync == in.WallabagAfterSync && d.UpdateChannel == in.Channel {
		return nil
	}
	d.PluginVersion, d.SelfUpdateAllowed, d.MergeAfterSync, d.UpdateChannel = in.Version, in.SelfUpdate, in.MergeAfterSync, in.Channel
	d.WallabagAfterSync = in.WallabagAfterSync
	return st.saveLocked()
}

var syncBlockedRe = regexp.MustCompile(`^[0-9]{1,7}$`)

// ParseSyncBlocked: number of settings from the `sync_blocked` query. Returns 0 (= no report)
// when the text is not an integer in the range 1..1000000 -- data from the reader is untrusted.
func ParseSyncBlocked(raw string) int {
	if !syncBlockedRe.MatchString(raw) {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 1000000 {
		return 0
	}
	return n
}

// ParseSyncBlockedKind: kind of block from the `sync_blocked_kind` query; only "remote", anything else is empty.
func ParseSyncBlockedKind(raw string) string {
	if raw == "remote" {
		return "remote"
	}
	return ""
}

// SetSyncBlocked stores (count > 0) or clears (count == 0) the report of a blocked sync.
// Repeating the same count does not refresh the time: "since when" must stay the first report.
func (st *Store) SetSyncBlocked(d *Device, count int, kind string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if count <= 0 {
		if d.SyncBlocked == nil {
			return nil
		}
		d.SyncBlocked = nil
		return st.saveLocked()
	}
	if d.SyncBlocked != nil && d.SyncBlocked.Count == count && d.SyncBlocked.Kind == kind {
		return nil
	}
	d.SyncBlocked = &SyncBlocked{At: time.Now(), Count: count, Kind: kind}
	return st.saveLocked()
}

type SyncReport struct {
	At       time.Time `json:"at"`
	Sent     int       `json:"sent"`
	Received int       `json:"received"`
	Note     string    `json:"note,omitempty"`
}

type PairRequest struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Model     string    `json:"model"`
	Platform  string    `json:"platform"`
	KOVersion string    `json:"ko_version"`
	Created   time.Time `json:"created"`
	Status    string    `json:"status"` // pending | approved | rejected
	DeviceID  string    `json:"device_id,omitempty"`
	token     string    // in memory only: the plugin picks it up by polling (until the deadline or the first sync)
	from      string    // in memory only: the reader's address key (addrKey), limit pairPerAddr
	polled    time.Time // in memory only: the reader's last poll (abandoned = silence longer than pairAbandoned)
}

type Value struct {
	V   *string   `json:"v"` // Lua literal; nil = deleted
	T   time.Time `json:"t"`
	Dev string    `json:"dev"`
}

type State struct {
	AdminHash string             `json:"admin_hash"`
	Devices   map[string]*Device `json:"devices"`
	Values    map[string]*Value  `json:"values"`
	// ReaderGroups (TASK-90): reader groups with their own values of selected catalog groups.
	ReaderGroups map[string]*ReaderGroup   `json:"reader_groups,omitempty"`
	Plugins      map[string]*PluginVersion `json:"plugins"`         // sha256 -> version
	Fonts        map[string]*FontFile      `json:"fonts,omitempty"` // sha256 -> font file (fonts.go)
	Dicts        map[string]*DictFile      `json:"dicts,omitempty"` // sha256 -> StarDict dictionary (dicts.go)
	// Favorites (TASK-20): favorite plugins, shared by the panel on the desktop and
	// on the server -- "gh:owner/repo" (gallery) or "dir:name.koplugin"
	// (store); the prefix distinguishes the two namespaces. Does not mean
	// installation -- only a bookmark/filter in the panel. Goes through
	// export/import with the rest of State (transfer.go), with no separate code.
	Favorites []string `json:"favorites,omitempty"`
	// SharedPlugins (TASK-33, PC-017): "shared plugins" -- directory -> sha256 of the approved
	// version. Every newly paired reader gets them as its target state (applySharedLocked),
	// and a change to the list also goes to already paired ones (SetSharedPlugins). This is only the target
	// state: consent and confirmation of installation are still given solely by the reader (PC-004).
	SharedPlugins map[string]string `json:"shared_plugins,omitempty"`
	// MovedTo: the data was moved to another server (TASK-15). A reader with a known
	// token gets a 410 {moved_to} response on /api/v1/* and re-points itself.
	MovedTo string `json:"moved_to,omitempty"`
	// CatalogRev: up to which catalog change the state has already been migrated (catalog_migrate.go).
	CatalogRev int `json:"catalog_rev,omitempty"`
	pending    map[string]*PairRequest
}

type Store struct {
	mu   sync.Mutex
	path string
	S    State
	lock *os.File // data directory lock (lock.go); nil for OpenStoreShared

	// movingUntil: until this moment the reader API answers 503 -- the desktop is downloading the
	// export (moveHere), and a write in this window would be lost. In memory
	// only and expiring, so an interrupted migration does not block the server.
	movingUntil time.Time
}

const pairTTL = 10 * time.Minute

func OpenStore(dir string) (*Store, string, error) { return openStore(dir, true) }

// OpenStoreShared opens the state without the directory lock -- read-only use
// (`koligilo export` also works while the server is running; state.json is
// written atomically, so a read always sees a consistent copy).
func OpenStoreShared(dir string) (*Store, string, error) { return openStore(dir, false) }

func openStore(dir string, lock bool) (*Store, string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	st := &Store{path: filepath.Join(dir, "state.json")}
	if lock {
		lf, err := lockDataDir(dir)
		if err != nil {
			return nil, "", err
		}
		st.lock = lf
	}
	// Every early return with an error releases the lock.
	ok := false
	defer func() {
		if !ok {
			st.Close()
		}
	}()
	st.S.Devices = map[string]*Device{}
	st.S.Values = map[string]*Value{}
	b, err := os.ReadFile(st.path)
	if err == nil {
		if err := json.Unmarshal(b, &st.S); err != nil {
			return nil, "", fmt.Errorf("state.json uszkodzony: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}
	fillStateMaps(&st.S)
	st.S.pending = map[string]*PairRequest{}
	// First run: we generate the administrator token and return it
	// ONCE, to be printed on the console. Only the hash is stored on disk.
	var newAdmin string
	if st.S.AdminHash == "" {
		newAdmin = "kol-" + randHex(16)
		st.S.AdminHash = hash(newAdmin)
		if err := st.saveLocked(); err != nil {
			return nil, "", err
		}
	}
	ok = true
	return st, newAdmin, nil
}

// Close releases the data directory lock (idempotent). The server process holds
// it until the end of its life; needed mainly by tests and reopening the state.
func (st *Store) Close() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.lock == nil {
		return nil
	}
	err := st.lock.Close()
	st.lock = nil
	return err
}

// SetMoving turns on (d > 0) or off (d <= 0) the "migrating" mode.
func (st *Store) SetMoving(d time.Duration) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if d <= 0 {
		st.movingUntil = time.Time{}
		return
	}
	st.movingUntil = time.Now().Add(d)
}

// Moving: whether a migration is in progress (see movingUntil).
func (st *Store) Moving() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return time.Now().Before(st.movingUntil)
}

// fillStateMaps (TASK-68.4): missing maps from state.json or from the migration
// archive are turned into empty ones, and `null` entries are removed. Without this e.g. SetGroup
// (d.Groups[g] = ...) panics on a device with `"groups": null`, and adminState --
// on a `null` value.
func fillStateMaps(s *State) {
	defer func() {
		migrateCatalog(s)   // after the maps are cleaned; before normalizing the reader group scopes
		fillReaderGroups(s) // after the devices are cleaned (null entries) below
	}()
	if s.Devices == nil {
		s.Devices = map[string]*Device{}
	}
	for id, d := range s.Devices {
		if d == nil {
			delete(s.Devices, id)
		} else if d.Groups == nil {
			d.Groups = map[string]bool{}
		}
	}
	if s.Values == nil {
		s.Values = map[string]*Value{}
	}
	for id, v := range s.Values {
		if v == nil {
			delete(s.Values, id)
		}
	}
	if s.Plugins == nil {
		s.Plugins = map[string]*PluginVersion{}
	}
	for sha, v := range s.Plugins {
		if v == nil {
			delete(s.Plugins, sha)
		}
	}
	if s.Fonts == nil {
		s.Fonts = map[string]*FontFile{}
	}
	for sha, v := range s.Fonts {
		if v == nil {
			delete(s.Fonts, sha)
		}
	}
	if s.Dicts == nil {
		s.Dicts = map[string]*DictFile{}
	}
	for sha, v := range s.Dicts {
		if v == nil {
			delete(s.Dicts, sha)
		}
	}
}

// Dir: data directory (state.json, plugins/, gallery*.json).
func (st *Store) Dir() string { return filepath.Dir(st.path) }

func (st *Store) MovedTo() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.S.MovedTo
}

// SetMovedTo sets (or clears with an empty string) the address the data was moved to.
func (st *Store) SetMovedTo(u string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.S.MovedTo = u
	return st.saveLocked()
}

// Empty: no devices and no values -- an import has nothing to overwrite.
func (st *Store) Empty() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.S.Devices) == 0 && len(st.S.Values) == 0 && len(st.S.Plugins) == 0
}

// ResetAdmin issues a new administrator token (only the hash on disk).
func (st *Store) ResetAdmin() (string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	tok := "kol-" + randHex(16)
	st.S.AdminHash = hash(tok)
	return tok, st.saveLocked()
}

func (st *Store) saveLocked() error {
	b, err := json.MarshalIndent(&st.S, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// Sync before Rename: otherwise after a power failure the rename may survive
	// while the file data does not -- and state.json (with device tokens) is left empty.
	_, werr := f.Write(b)
	if serr := f.Sync(); werr == nil {
		werr = serr
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	return os.Rename(tmp, st.path)
}

func (st *Store) CheckAdmin(tok string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return tok != "" && hash(tok) == st.S.AdminHash
}

func (st *Store) DeviceByToken(tok string) *Device {
	if tok == "" {
		return nil
	}
	h := hash(tok)
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, d := range st.S.Devices {
		if d.TokenHash == h {
			return d
		}
	}
	return nil
}

// --- pairing ---

// Limits on pending requests: pairMaxPending in total, pairPerAddr from one
// address key (addrKey: IPv4 = address, IPv6 = /64). Without a per-address limit
// one client took all the slots and blocked pairing for others
// (TASK-68.2); 2 leaves room for two readers in one home behind NAT.
const (
	pairMaxPending = 5
	pairPerAddr    = 2
)

// NewPairRequest: a request without a known address (internal calls and tests) --
// counts only toward the global limit. HTTP requests go through NewPairRequestFrom.
func (st *Store) NewPairRequest(name, model, platform, kover string) (*PairRequest, error) {
	return st.NewPairRequestFrom("", name, model, platform, kover)
}

// NewPairRequestFrom: from = the reader's address key (addrKey(clientIP(r))).
func (st *Store) NewPairRequestFrom(from, name, model, platform, kover string) (*PairRequest, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expireLocked()
	n := 0
	var mine []*PairRequest
	for _, p := range st.S.pending {
		if p.Status == "pending" {
			n++
			if from != "" && p.from == from {
				mine = append(mine, p)
			}
		}
	}
	// The same address already has a full set of pending requests (TASK-83): the new request replaces
	// the oldest ABANDONED one from that address instead of 429. Aborted attempts (a code window
	// closed with a tap, an older plugin without DELETE) otherwise blocked pairing
	// for 10 minutes. Abandoned = the reader has not polled it for pairAbandoned (a live one asks
	// every 2 s) -- so someone from the same address (home, NAT) does not push out
	// a request another reader is just waiting on; then 429 remains.
	for len(mine) >= pairPerAddr {
		old := -1
		for i, p := range mine {
			if time.Since(p.lastSeen()) < pairAbandoned {
				continue
			}
			if old < 0 || p.Created.Before(mine[old].Created) {
				old = i
			}
		}
		if old < 0 {
			return nil, errors.New("za dużo oczekujących próśb o połączenie z tego adresu — dokończ albo anuluj parowanie na czytniku")
		}
		delete(st.S.pending, mine[old].ID)
		mine = append(mine[:old], mine[old+1:]...)
		n--
	}
	if n >= pairMaxPending {
		return nil, errors.New("za dużo oczekujących próśb o połączenie — zatwierdź albo odrzuć istniejące")
	}
	code, _ := rand.Int(rand.Reader, big.NewInt(10000))
	p := &PairRequest{
		ID: randHex(16), Code: fmt.Sprintf("%04d", code.Int64()),
		Name: clip(name, 60), Model: clip(model, 60), Platform: clip(platform, 30),
		KOVersion: clip(kover, 40), Created: time.Now(), Status: "pending", from: from,
	}
	st.S.pending[p.ID] = p
	return p, nil
}

// pairAbandoned: after such silence (no poll by the reader) the request may be replaced by
// a new one from the same address. A variable for tests.
var pairAbandoned = 15 * time.Second

// lastSeen: the last poll or, if the reader has not polled yet, the creation time.
func (p *PairRequest) lastSeen() time.Time {
	if p.polled.After(p.Created) {
		return p.polled
	}
	return p.Created
}

func (st *Store) expireLocked() {
	for id, p := range st.S.pending {
		if time.Since(p.Created) > pairTTL {
			delete(st.S.pending, id)
		}
	}
}

// PollPair returns the request state. The token of an approved request is issued on EVERY
// poll until the end of the pickup deadline (TASK-83): a response with the token was lost on
// dropped Wi-Fi or sleep, and the next poll gave 404 -- the reader wrote
// "expired", and the panel was left with a device without an owner. `id` is a 128-bit
// secret known only to the reader, so reissuing it gives it to no one else.
// The request is deleted by the deadline or the device's first authenticated request
// (DropDelivered). A rejected one disappears after the first read.
func (st *Store) PollPair(id string) (*PairRequest, string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expireLocked()
	p := st.S.pending[id]
	if p == nil {
		return nil, ""
	}
	p.polled = time.Now()
	tok := p.token
	if p.Status == "rejected" {
		delete(st.S.pending, id)
	}
	cp := *p // copy: the caller reads it without the lock, and Decide changes the original
	return &cp, tok
}

// CancelPair: the reader withdraws its own, still unresolved request (TASK-83;
// closed code window). Does not touch an approved one -- the token awaits pickup.
func (st *Store) CancelPair(id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	p := st.S.pending[id]
	if p == nil || p.Status != "pending" {
		return false
	}
	delete(st.S.pending, id)
	return true
}

// DropDelivered: the device used the token, so the approved request with that token
// is no longer needed (TASK-83). Called on every authenticated request;
// the map has at most a few entries.
func (st *Store) DropDelivered(devID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for id, p := range st.S.pending {
		if p.Status == "approved" && p.DeviceID == devID {
			delete(st.S.pending, id)
		}
	}
}

func (st *Store) Pending() []*PairRequest {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expireLocked()
	// Copies (TASK-70): adminState serializes the result after the lock is released,
	// and a concurrent Decide changes Status/DeviceID/token on live pointers
	// (data race, noticeable under -race). The copy also carries private fields
	// (token, from), but JSON does not see them.
	out := []*PairRequest{}
	for _, p := range st.S.pending {
		if p.Status == "pending" {
			cp := *p
			out = append(out, &cp)
		}
	}
	return out
}

// ErrPairGone: the request does not exist (expired, withdrawn) or has already been resolved -- 409 in the panel.
// Any other Decide error is a state write error (500).
var ErrPairGone = errors.New("prośba wygasła albo została już rozpatrzona")

func (st *Store) Decide(id string, approve bool) (*Device, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	// Without this an expired request could be approved: a device was created
	// whose token would vanish from memory along with the request at the next PollPair.
	st.expireLocked()
	p := st.S.pending[id]
	if p == nil || p.Status != "pending" {
		return nil, ErrPairGone
	}
	if !approve {
		p.Status = "rejected"
		return nil, nil
	}
	tok := "dev-" + randHex(24)
	d := &Device{
		ID: randHex(8), Name: p.Name, Model: p.Model, Platform: p.Platform,
		KOVersion: p.KOVersion, TokenHash: hash(tok), PairedAt: time.Now(),
		Groups: map[string]bool{},
	}
	st.applySharedLocked(d)
	st.S.Devices[d.ID] = d
	if err := st.saveLocked(); err != nil {
		// Without the write the device would vanish on restart, and the reader would have had time to pick up
		// the token and then lose it (401). We roll the change back; the request keeps waiting (TASK-83).
		delete(st.S.Devices, d.ID)
		return nil, err
	}
	p.Status, p.DeviceID, p.token = "approved", d.ID, tok
	// The pickup deadline counts from approval (TASK-81): a request approved just
	// before the end of the TTL expired before the reader polled, leaving a device
	// whose token nobody picked up.
	p.Created = time.Now()
	return d, nil
}

// Provision creates a device right away, without a request with a code -- for pairing
// by cable from the panel (a physical connection is proof that the device is the owner's).
// Called solely by the administrator API.
func (st *Store) Provision(name, model, platform, kover string) (*Device, string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	tok := "dev-" + randHex(24)
	d := &Device{
		ID: randHex(8), Name: clip(name, 60), Model: clip(model, 60), Platform: clip(platform, 30),
		KOVersion: clip(kover, 40), TokenHash: hash(tok), PairedAt: time.Now(),
		Groups: map[string]bool{},
	}
	st.applySharedLocked(d)
	st.S.Devices[d.ID] = d
	if err := st.saveLocked(); err != nil {
		delete(st.S.Devices, d.ID) // without the write we do not leave the device only in memory (TASK-83)
		return nil, "", err
	}
	return d, tok, nil
}

// --- devices ---

func (st *Store) SetGroup(devID, group string, on bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	d := st.S.Devices[devID]
	if d == nil || groupByID(group) == nil {
		return errors.New("nieznane urządzenie albo grupa")
	}
	if d.Groups == nil {
		d.Groups = map[string]bool{}
	}
	d.Groups[group] = on
	return st.saveLocked()
}

func (st *Store) Rename(devID, name string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	d := st.S.Devices[devID]
	if d == nil {
		return errors.New("nieznane urządzenie")
	}
	d.Name = clip(name, 60)
	return st.saveLocked()
}

func (st *Store) Forget(devID string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.S.Devices, devID)
	return st.saveLocked()
}

func (d *Device) GroupOn(g *Group) bool {
	if v, ok := d.Groups[g.ID]; ok {
		return v
	}
	return g.Default
}

// DeviceEntries: the device's enabled groups and their catalog entries, computed under
// the lock (d.Groups is changed by SetGroup).
func (st *Store) DeviceEntries(d *Device) ([]Entry, []string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	entries, groups := []Entry{}, []string{}
	for i := range Catalog {
		g := &Catalog[i]
		if d.GroupOn(g) {
			entries = append(entries, g.Entries...)
			groups = append(groups, g.ID)
		}
	}
	return entries, groups
}

// Allowed: whether the device synchronizes data ID (the group exists and is enabled).
func (d *Device) Allowed(id string) bool {
	g := GroupOf(id)
	return g != nil && d.GroupOn(g)
}

// --- values ---

// Snapshot returns the values visible to the device (including tombstones): shared
// and, if the reader is in a reader group, its own (readergroups.go).
func (st *Store) Snapshot(d *Device) map[string]*string {
	st.mu.Lock()
	defer st.mu.Unlock()
	d.LastSeen = time.Now()
	rg := st.readerGroupOfLocked(d)
	out := map[string]*string{}
	for id, v := range st.S.Values {
		if !st.ownsLocked(rg, id) && d.Allowed(id) {
			out[id] = v.V
		}
	}
	if g := st.S.ReaderGroups[rg]; g != nil {
		for id, v := range g.Values {
			if st.ownsLocked(rg, id) && d.Allowed(id) {
				out[id] = v.V
			}
		}
	}
	return out
}

// Apply stores changes from the device (last-writer-wins by arrival order) into
// the space of its reader group or the shared one. Returns IDs rejected as outside the enabled groups.
func (st *Store) Apply(d *Device, set map[string]*string, received int, note string) ([]string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	rg := st.readerGroupOfLocked(d)
	rejected := []string{}
	now := time.Now()
	for id, v := range set {
		if !d.Allowed(id) {
			rejected = append(rejected, id)
			continue
		}
		if v != nil && len(*v) > 256*1024 {
			rejected = append(rejected, id)
			continue
		}
		st.spaceLocked(rg, id)[id] = &Value{V: v, T: now, Dev: d.ID}
	}
	d.LastSeen = now
	d.LastSync = &SyncReport{At: now, Sent: len(set) - len(rejected), Received: received, Note: clip(note, 200)}
	d.SyncBlocked = nil // successful sync (TASK-50)
	return rejected, st.saveLocked()
}

// PanelDev -- the author of values entered in the panel (instead of a device ID).
const PanelDev = "panel"

// SetFromPanel stores values entered in the panel (e.g. accounts). For a reader
// this is an ordinary remote change, as from another device. nil = deletion.
func (st *Store) SetFromPanel(set map[string]*string) error {
	return st.SetFromPanelIn("", set)
}

// SetFromPanelIn: like SetFromPanel, but "from the point of view" of reader group rg
// ("" = shared). A value from a catalog group that group rg does not keep separately still
// lands in the shared space -- a reader of that group sees it from there.
func (st *Store) SetFromPanelIn(rg string, set map[string]*string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if rg != "" && st.S.ReaderGroups[rg] == nil {
		return errors.New("nieznana grupa czytników")
	}
	now := time.Now()
	for id := range set {
		if GroupOf(id) == nil {
			return fmt.Errorf("%s nie należy do żadnej grupy", id)
		}
	}
	for id, v := range set {
		space := st.spaceLocked(rg, id)
		if v == nil && space[id] == nil {
			continue // nothing to delete -- no needless tombstones
		}
		space[id] = &Value{V: v, T: now, Dev: PanelDev}
	}
	return st.saveLocked()
}

// Get returns the current literal of a shared value (nil = absent or deleted).
func (st *Store) Get(id string) *string { return st.GetIn("", id) }

// GetIn: like Get, from the point of view of reader group rg.
func (st *Store) GetIn(rg, id string) *string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if v := st.spaceLocked(rg, id)[id]; v != nil {
		return v.V
	}
	return nil
}

// --- helpers ---

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
