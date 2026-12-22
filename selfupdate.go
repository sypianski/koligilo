package main

import (
	"bufio"
	"context"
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
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Desktop app updates (TASK-76, stage 1: checking + download after acceptance).
//
// Threat model: the GitHub response and the release file are network data. Therefore:
//   - we query ONLY the fixed release-API address of the repository (https, host api.github.com);
//     redirects are allowed only to the same hosts, with no tokens, cookies or user data
//     (apart from the User-Agent header with the version number, which GitHub requires);
//   - we build the file address OURSELVES from the tag and the file name for this system (the address from the API
//     response is not used), and download redirects are allowed only to GitHub hosts (the release CDN);
//   - connections go through the address check after DNS resolution, like the dictionary catalog
//     (dictDialPolicy: public internet only);
//   - the sha256 sum from the release's `digest` field (or from the SHA256SUMS file); a mismatch = the file is thrown away;
//     without a sum the download requires explicit confirmation in the panel;
//   - nothing is installed or run: the file lands in the Downloads directory and that is all.
// Checking works only in desktop mode (routes /api/local/update*); `koligilo serve` has none.
//
// Stage 2 (macOS): the koligilo.app application has its own updater (Sparkle) and sets for this process
// KOLIGILO_UPDATES=sparkle, but only when Sparkle actually started. Then the Updater is "managed":
// it does not query GitHub, does not download, the NoUpdateCheck setting is ignored, and the panel shows no banner
// (otherwise the user would get two different offers of the same update).

const (
	updRepo     = "sypianski/koligilo"
	updAPIURL   = "https://api.github.com/repos/" + updRepo + "/releases/latest"
	updListURL  = "https://api.github.com/repos/" + updRepo + "/releases?per_page=20" // beta channel: prereleases too
	updDLBase   = "https://github.com/" + updRepo + "/releases/download"
	updPageBase = "https://github.com/" + updRepo + "/releases/tag"

	updCacheTTL    = 6 * time.Hour
	updErrTTL      = 30 * time.Minute // after an error we do not pester GitHub more often
	updForceGap    = 30 * time.Second // "Sprawdź teraz" (check now) no more often than this
	updAPITimeout  = 15 * time.Second
	updMaxAPIBody  = 2 << 20
	updMaxNotes    = 4000
	updMaxDownload = 300 << 20
	updMaxSums     = 256 << 10
	updDLTimeout   = 20 * time.Minute
)

// Hosts we may talk to: the release API and downloads (github.com + the release CDN).
var (
	updAPIHosts = map[string]bool{"api.github.com": true}
	updDLHosts  = map[string]bool{
		"github.com":                            true,
		"objects.githubusercontent.com":         true,
		"release-assets.githubusercontent.com":  true,
		"github-releases.githubusercontent.com": true,
	}
)

// Messages (translated in i18n_en.go).
var (
	errUpdNetwork   = errors.New("nie mogę sprawdzić nowych wersji — brak połączenia z GitHubem")
	errUpdFormat    = errors.New("odpowiedź GitHuba ma nieoczekiwany format")
	errUpdNotStable = errors.New("najnowsze wydanie nie jest stabilne")
	errUpdNoNewer   = errors.New("nie ma nowszej wersji do pobrania")
	errUpdStale     = errors.New("wersja do pobrania zmieniła się — odśwież panel")
	errUpdNoPlat    = errors.New("dla tego systemu nie ma gotowego pliku — otwórz stronę wydania")
	errUpdNoAsset   = errors.New("w wydaniu nie ma pliku dla tego systemu")
	errUpdNoSum     = errors.New("wydanie nie publikuje sumy kontrolnej — potwierdź pobranie bez weryfikacji")
	errUpdBusy      = errors.New("pobieranie już trwa")
	errUpdSumBad    = errors.New("suma sha256 pobranego pliku nie zgadza się z wydaniem — plik odrzucony")
	errUpdSizeBad   = errors.New("pobrany plik ma inny rozmiar niż w wydaniu — plik odrzucony")
	errUpdRedirect  = errors.New("przekierowanie poza hosty GitHuba — odrzucone")
	errUpdSumMiss   = errors.New("nie udało się odczytać sumy kontrolnej tego pliku z wydania — plik odrzucony")
	errUpdTooMany   = errors.New("za dużo przekierowań")
	errUpdDownload  = errors.New("pobieranie nie powiodło się (brak połączenia z GitHubem)")
	errUpdManaged   = errors.New("aktualizacjami zarządza aplikacja (Sparkle) — użyj menu „Sprawdź aktualizacje…”")
)

// updManagedSparkle: the value of KOLIGILO_UPDATES set by koligilo.app with Sparkle.
const updManagedSparkle = "sparkle"

// OS and architecture of this binary (variables so tests can pretend to be others).
var (
	goosNow   = runtime.GOOS
	goarchNow = runtime.GOARCH
)

// ---------- versions ----------

// Update channels (TASK-98). "stable" is regular releases (GitHub /releases/latest);
// "beta" is the newest of all releases, including those marked as prerelease (tag vX.Y.Z-beta.N).
const (
	ChannelStable = "stable"
	ChannelBeta   = "beta"
)

// normChannel: an unknown value = stable (safer).
func normChannel(c string) string {
	if c == ChannelBeta {
		return ChannelBeta
	}
	return ChannelStable
}

// A version is X.Y.Z or X.Y.Z-beta.N (the only suffix we issue). Ordering as in semver:
// 0.14.0-beta.1 < 0.14.0-beta.2 < 0.14.0 < 0.14.1-beta.1. Mirror: Sync.versionParse (sync.lua).
var updVerRe = regexp.MustCompile(`^(\d{1,4})\.(\d{1,4})\.(\d{1,4})(?:-beta\.(\d{1,3}))?$`)

// updVer: [major minor patch beta]; beta == 0 means a stable release, and beta numbering starts at 1.
type updVer [4]int

// updParseVersion: "0.11.1" -> [0 11 1 0], "0.14.0-beta.2" -> [0 14 0 2]; anything else
// (other suffixes, "v", empty, beta.0) -> false.
func updParseVersion(v string) (updVer, bool) {
	var out updVer
	m := updVerRe.FindStringSubmatch(v)
	if m == nil {
		return out, false
	}
	for i := 0; i < 3; i++ {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	if m[4] != "" {
		out[3], _ = strconv.Atoi(m[4])
		if out[3] == 0 {
			return out, false
		}
	}
	return out, true
}

// versionNewer: whether `nw` is strictly newer than `cur` (like Sync.versionNewer in the plugin:
// an unrecognized number = no, so we never offer a "downgrade").
func versionNewer(nw, cur string) bool {
	n, ok1 := updParseVersion(nw)
	c, ok2 := updParseVersion(cur)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if n[i] != c[i] {
			return n[i] > c[i]
		}
	}
	// same major number: stable (0) is newer than any beta, and beta.N than beta.M for N>M
	if n[3] == c[3] {
		return false
	}
	if n[3] == 0 {
		return true
	}
	if c[3] == 0 {
		return false
	}
	return n[3] > c[3]
}

// ---------- file for the platform ----------

// updAssetFor: the release file name for the system ("" = no ready file) and the name saved
// in Downloads (with the version number, so subsequent releases do not overwrite each other).
func updAssetFor(goos, goarch, ver string) (asset, saveAs string) {
	switch {
	case goos == "darwin":
		return "koligilo.dmg", "koligilo-" + ver + ".dmg"
	case goos == "windows" && goarch == "amd64":
		return "koligilo-windows-amd64.exe", "koligilo-" + ver + "-windows-amd64.exe"
	case goos == "linux" && (goarch == "amd64" || goarch == "arm64"):
		return "koligilo-linux-" + goarch, "koligilo-" + ver + "-linux-" + goarch
	}
	return "", ""
}

// ---------- API response ----------

type updAsset struct {
	Name   string
	Size   int64
	SHA256 string // from the digest field ("sha256:<hex>"), empty when GitHub did not provide it
}

type updRelease struct {
	Version    string // without "v"
	Prerelease bool   // beta release (beta channel)
	Notes      string
	Assets     map[string]updAsset
}

var (
	updSHARe = regexp.MustCompile(`^[0-9a-f]{64}$`)
	updTagRe = regexp.MustCompile(`^v?(\d{1,4}\.\d{1,4}\.\d{1,4}(?:-beta\.\d{1,3})?)$`)
)

// parseRelease reads the /releases/latest response (stable channel): it rejects prereleases and drafts.
// It takes only what we need; addresses from the response are not used (see updDownloadURL).
func parseRelease(b []byte) (updRelease, error) {
	rel, err := parseReleaseAny(b)
	if err != nil {
		return updRelease{}, err
	}
	if rel.Prerelease || updIsBetaVersion(rel.Version) {
		return updRelease{}, errUpdNotStable
	}
	return rel, nil
}

// updIsBetaVersion: whether the number has a -beta.N suffix (in case of a release without the prerelease flag).
func updIsBetaVersion(v string) bool {
	n, ok := updParseVersion(v)
	return ok && n[3] != 0
}

// parseReleaseAny reads one release without judging the channel; drafts are always rejected.
func parseReleaseAny(b []byte) (updRelease, error) {
	var raw struct {
		Tag        string `json:"tag_name"`
		Body       string `json:"body"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name   string `json:"name"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return updRelease{}, errUpdFormat
	}
	m := updTagRe.FindStringSubmatch(raw.Tag)
	if m == nil {
		return updRelease{}, errUpdFormat
	}
	if raw.Draft {
		return updRelease{}, errUpdNotStable
	}
	rel := updRelease{Version: m[1], Prerelease: raw.Prerelease || updIsBetaVersion(m[1]),
		Notes: clip(strings.TrimSpace(raw.Body), updMaxNotes), Assets: map[string]updAsset{}}
	for _, a := range raw.Assets {
		if a.Name == "" || strings.ContainsAny(a.Name, "/\\") || a.Size < 0 {
			continue
		}
		as := updAsset{Name: a.Name, Size: a.Size}
		if h, ok := strings.CutPrefix(strings.ToLower(a.Digest), "sha256:"); ok && updSHARe.MatchString(h) {
			as.SHA256 = h
		}
		rel.Assets[a.Name] = as
	}
	return rel, nil
}

// parseReleaseList reads the /releases response (beta channel): of all readable, non-draft
// releases it picks the one with the highest number (stable 0.14.0 beats beta 0.14.0-beta.3).
// Entries with an unknown tag are skipped - one odd label does not break checking.
func parseReleaseList(b []byte) (updRelease, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(b, &items); err != nil {
		return updRelease{}, errUpdFormat
	}
	var best updRelease
	found := false
	for _, it := range items {
		rel, err := parseReleaseAny(it)
		if err != nil {
			continue
		}
		if !found || versionNewer(rel.Version, best.Version) {
			best, found = rel, true
		}
	}
	if !found {
		return updRelease{}, errUpdFormat
	}
	return best, nil
}

// updSumsNames: checksum files we accept when the asset has no digest field.
var updSumsNames = []string{"SHA256SUMS", "SHA256SUMS.txt", "sha256sums.txt"}

// parseSums reads a file in sha256sum format ("<hex>  <name>" or "<hex> *<name>").
func parseSums(r io.Reader, name string) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		if strings.TrimPrefix(f[1], "*") == name && updSHARe.MatchString(strings.ToLower(f[0])) {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

// ---------- download state ----------

type updDownload struct {
	State   string `json:"state"` // "" | "running" | "done" | "error"
	Version string `json:"version,omitempty"`
	Got     int64  `json:"got"`
	Total   int64  `json:"total"`
	Path    string `json:"path,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ---------- Updater ----------

type Updater struct {
	fetchMu sync.Mutex // one check at a time
	mu      sync.Mutex // state below

	rel       *updRelease
	checkedAt time.Time
	lastTry   time.Time
	lastErr   error
	dl        updDownload

	// Set by tests; in production the defaults stay.
	apiURL    string
	listURL   string // beta channel: the release list
	dlBase    string
	policy    dialPolicy
	testHosts map[string]bool // host:port of a test server (http) - tests only
	dirFn     func() (string, error)
	goos      string
	goarch    string
	version   string
	now       func() time.Time

	// the channel we take releases from; changing it clears the cache (see SetChannel)
	channel string

	// managed != "": something else handles updates (today only Sparkle in koligilo.app);
	// the Updater then makes no network requests. Set at creation from the env.
	managed string
}

func NewUpdater() *Updater {
	up := &Updater{apiURL: updAPIURL, listURL: updListURL, channel: ChannelStable, dlBase: updDLBase, policy: dictDialPolicy, dirFn: downloadsDir,
		goos: goosNow, goarch: goarchNow, version: Version, now: time.Now}
	if os.Getenv("KOLIGILO_UPDATES") == updManagedSparkle { // only a known value; other env values change nothing
		up.managed = updManagedSparkle
	}
	return up
}

// SetChannel switches the channel. The result of the previous check (another channel) stops being valid:
// the cache and the "no more often than every 30 s" refusal start over, and a download in progress is not interrupted.
func (up *Updater) SetChannel(ch string) {
	ch = normChannel(ch)
	up.mu.Lock()
	defer up.mu.Unlock()
	if up.channel == ch {
		return
	}
	up.channel = ch
	up.rel, up.checkedAt, up.lastErr, up.lastTry = nil, time.Time{}, nil, time.Time{}
}

func (up *Updater) hostOK(u *url.URL, hosts map[string]bool) bool {
	if u == nil || u.User != nil || u.Host == "" {
		return false
	}
	if up.testHosts[u.Host] {
		return true
	}
	return u.Scheme == "https" && u.Port() == "" && hosts[strings.ToLower(u.Hostname())]
}

// client: no proxy from the environment (the address check concerns a direct connection),
// no cookies, redirects only to allowed hosts.
func (up *Updater) client(hosts map[string]bool, timeout time.Duration) *http.Client {
	tr := &http.Transport{
		DialContext:           up.policy.dialer(15 * time.Second).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DisableCompression:    true,
		DisableKeepAlives:     true, // the client is created per request; otherwise it would leave dangling connections
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errUpdTooMany
			}
			if !up.hostOK(req.URL, hosts) {
				return errUpdRedirect
			}
			return nil
		},
	}
}

func (up *Updater) get(ctx context.Context, raw string, hosts map[string]bool, timeout time.Duration, accept string) (*http.Response, error) {
	u, err := url.Parse(raw)
	if err != nil || !up.hostOK(u, hosts) {
		return nil, errUpdRedirect
	}
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "koligilo/"+up.version) // GitHub requires a UA; nothing besides the version
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	return up.client(hosts, timeout).Do(req)
}

// Check returns the last known release. Without force it uses the cache (6 h; 30 min after an error);
// with force it queries GitHub, but no more often than every updForceGap.
func (up *Updater) Check(ctx context.Context, force bool) (*updRelease, time.Time, error) {
	if up.managed != "" {
		return nil, time.Time{}, errUpdManaged
	}
	up.fetchMu.Lock()
	defer up.fetchMu.Unlock()
	now := up.now()
	up.mu.Lock()
	var due bool
	switch {
	case force:
		due = up.lastTry.IsZero() || now.Sub(up.lastTry) >= updForceGap
	case up.lastErr != nil:
		due = now.Sub(up.lastTry) >= updErrTTL
	case up.rel == nil:
		due = true
	default:
		due = now.Sub(up.checkedAt) >= updCacheTTL
	}
	if !due {
		rel, at, err := up.rel, up.checkedAt, up.lastErr
		up.mu.Unlock()
		return rel, at, err
	}
	up.lastTry = now
	up.mu.Unlock()

	rel, err := up.fetchRelease(ctx)
	up.mu.Lock()
	defer up.mu.Unlock()
	if err != nil {
		up.lastErr = err
		return up.rel, up.checkedAt, err
	}
	up.rel, up.checkedAt, up.lastErr = &rel, now, nil
	return up.rel, up.checkedAt, nil
}

func (up *Updater) fetchRelease(ctx context.Context) (updRelease, error) {
	up.mu.Lock()
	beta := up.channel == ChannelBeta
	up.mu.Unlock()
	apiURL := up.apiURL
	if beta {
		apiURL = up.listURL
	}
	resp, err := up.get(ctx, apiURL, updAPIHosts, updAPITimeout, "application/vnd.github+json")
	if err != nil {
		if re := redirectRefused(err); re != nil {
			return updRelease{}, re
		}
		return updRelease{}, errUpdNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return updRelease{}, fmt.Errorf("GitHub odpowiedział nieoczekiwanie (HTTP %d)", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, updMaxAPIBody+1))
	if err != nil {
		return updRelease{}, errUpdNetwork
	}
	if len(b) > updMaxAPIBody {
		return updRelease{}, errUpdFormat
	}
	if beta {
		return parseReleaseList(b)
	}
	return parseRelease(b)
}

// updStatus: what the panel sees.
type updStatus struct {
	Managed    string      `json:"managed,omitempty"` // "sparkle": the application handles updates, the panel proposes nothing
	Enabled    bool        `json:"enabled"`
	Channel    string      `json:"channel"` // "stable" | "beta" (the channel we check)
	Current    string      `json:"current"`
	Available  bool        `json:"available"`
	Version    string      `json:"version,omitempty"`
	Prerelease bool        `json:"prerelease,omitempty"` // the offered version is a beta
	Notes      string      `json:"notes,omitempty"`
	URL        string      `json:"url,omitempty"`
	CheckedAt  string      `json:"checked_at,omitempty"`
	Error      string      `json:"error,omitempty"`
	Supported  bool        `json:"supported"` // there is a ready file for this system
	Asset      string      `json:"asset,omitempty"`
	Size       int64       `json:"size,omitempty"`
	Verified   bool        `json:"verified"` // the release publishes a sha256 sum
	Download   updDownload `json:"download"`
}

// Status builds the response from what is in the cache (after a possible check).
func (up *Updater) Status(ctx context.Context, enabled, check, force bool) updStatus {
	if up.managed != "" {
		// Neither a request nor the cache: the "check" setting does not matter here (Enabled=false
		// also stops polling from the panel).
		up.mu.Lock()
		ch := up.channel
		up.mu.Unlock()
		return updStatus{Managed: up.managed, Channel: ch, Current: up.version}
	}
	up.mu.Lock()
	ch := up.channel
	up.mu.Unlock()
	st := updStatus{Enabled: enabled, Channel: ch, Current: up.version}
	var rel *updRelease
	var at time.Time
	var err error
	if check {
		rel, at, err = up.Check(ctx, force)
	} else {
		up.mu.Lock()
		rel, at, err = up.rel, up.checkedAt, up.lastErr
		up.mu.Unlock()
	}
	if err != nil {
		st.Error = err.Error()
	}
	if rel != nil {
		st.Prerelease = rel.Prerelease
		if !at.IsZero() {
			st.CheckedAt = at.UTC().Format(time.RFC3339)
		}
		if versionNewer(rel.Version, up.version) {
			st.Available, st.Version, st.Notes = true, rel.Version, rel.Notes
			st.URL = updPageBase + "/v" + rel.Version
			if name, _ := updAssetFor(up.goos, up.goarch, rel.Version); name != "" {
				if a, ok := rel.Assets[name]; ok {
					st.Supported, st.Asset, st.Size = true, a.Name, a.Size
					st.Verified = a.SHA256 != "" || updHasSums(rel)
				}
			}
		}
	}
	up.mu.Lock()
	st.Download = up.dl
	up.mu.Unlock()
	return st
}

func updHasSums(rel *updRelease) bool {
	for _, n := range updSumsNames {
		if _, ok := rel.Assets[n]; ok {
			return true
		}
	}
	return false
}

// StartDownload starts the download in the background. `version` is the version the user saw in the banner
// (it must still be the one in the cache); without a checksum it requires allowUnverified.
func (up *Updater) StartDownload(version string, allowUnverified bool) error {
	if up.managed != "" {
		return errUpdManaged
	}
	up.mu.Lock()
	defer up.mu.Unlock()
	if up.dl.State == "running" {
		return errUpdBusy
	}
	rel := up.rel
	if rel == nil || !versionNewer(rel.Version, up.version) {
		return errUpdNoNewer
	}
	if rel.Version != version {
		return errUpdStale
	}
	name, saveAs := updAssetFor(up.goos, up.goarch, rel.Version)
	if name == "" {
		return errUpdNoPlat
	}
	asset, ok := rel.Assets[name]
	if !ok {
		return errUpdNoAsset
	}
	if asset.Size > updMaxDownload {
		return fmt.Errorf("plik większy niż %d MB", updMaxDownload>>20)
	}
	if asset.SHA256 == "" && !updHasSums(rel) && !allowUnverified {
		return errUpdNoSum
	}
	relCopy := *rel
	up.dl = updDownload{State: "running", Version: rel.Version, Total: asset.Size}
	go up.runDownload(relCopy, asset, saveAs)
	return nil
}

func (up *Updater) setDL(f func(d *updDownload)) {
	up.mu.Lock()
	f(&up.dl)
	up.mu.Unlock()
}

func (up *Updater) runDownload(rel updRelease, asset updAsset, saveAs string) {
	ctx, cancel := context.WithTimeout(context.Background(), updDLTimeout)
	defer cancel()
	path, err := up.download(ctx, rel, asset, saveAs)
	up.setDL(func(d *updDownload) {
		if err != nil {
			d.State, d.Error, d.Path = "error", err.Error(), ""
			return
		}
		d.State, d.Path, d.Error = "done", path, ""
	})
}

func (up *Updater) assetURL(rel updRelease, name string) string {
	return up.dlBase + "/v" + rel.Version + "/" + name
}

// wantSum determines the expected sum: the digest field, and without it the SHA256SUMS file from the same release.
func (up *Updater) wantSum(ctx context.Context, rel updRelease, asset updAsset) (string, error) {
	if asset.SHA256 != "" {
		return asset.SHA256, nil
	}
	hadSums := false
	for _, n := range updSumsNames {
		sa, ok := rel.Assets[n]
		if !ok {
			continue
		}
		hadSums = true
		if sa.Size > updMaxSums {
			continue
		}
		resp, err := up.get(ctx, up.assetURL(rel, n), updDLHosts, time.Minute, "")
		if err != nil {
			return "", updNetErr(err)
		}
		func() {
			defer resp.Body.Close()
			if resp.StatusCode == 200 {
				asset.SHA256 = parseSums(io.LimitReader(resp.Body, updMaxSums), asset.Name)
			}
		}()
		if asset.SHA256 != "" {
			return asset.SHA256, nil
		}
	}
	if hadSums {
		// The release publishes sums, but we cannot read the one for our file: this is not a
		// "release without sums", so consent to skipping verification does not cover it.
		return "", errUpdSumMiss
	}
	return "", nil // no sum: allowed only after confirmation (checked in StartDownload)
}

// redirectRefused: whether the client error is a refused redirect (and not a plain lack of network).
func redirectRefused(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, errUpdRedirect) || errors.Is(err, errUpdTooMany) {
		return err
	}
	return nil
}

func updNetErr(err error) error {
	if re := redirectRefused(err); re != nil {
		return re
	}
	return errUpdDownload
}

func (up *Updater) download(ctx context.Context, rel updRelease, asset updAsset, saveAs string) (string, error) {
	want, err := up.wantSum(ctx, rel, asset)
	if err != nil {
		return "", err
	}
	dir, err := up.dirFn()
	if err != nil {
		return "", fmt.Errorf("nie mogę zapisać pliku w katalogu Pobrane (%v)", err)
	}
	resp, err := up.get(ctx, up.assetURL(rel, asset.Name), updDLHosts, updDLTimeout, "application/octet-stream")
	if err != nil {
		return "", updNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("pobieranie: serwer odpowiedział %d", resp.StatusCode)
	}
	if resp.ContentLength > updMaxDownload {
		return "", fmt.Errorf("plik większy niż %d MB", updMaxDownload>>20)
	}
	tmp, err := os.CreateTemp(dir, ".koligilo-update-*.part")
	if err != nil {
		return "", fmt.Errorf("nie mogę zapisać pliku w katalogu Pobrane (%v)", err)
	}
	ok := false
	defer func() {
		tmp.Close()
		if !ok {
			os.Remove(tmp.Name())
		}
	}()
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var got int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if got += int64(n); got > updMaxDownload {
				return "", fmt.Errorf("plik większy niż %d MB", updMaxDownload>>20)
			}
			h.Write(buf[:n])
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				return "", fmt.Errorf("nie mogę zapisać pliku w katalogu Pobrane (%v)", werr)
			}
			g := got
			up.setDL(func(d *updDownload) { d.Got = g })
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", updNetErr(rerr)
		}
	}
	if asset.Size > 0 && got != asset.Size {
		return "", errUpdSizeBad
	}
	if want != "" && hex.EncodeToString(h.Sum(nil)) != want {
		return "", errUpdSumBad
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("nie mogę zapisać pliku w katalogu Pobrane (%v)", err)
	}
	final := filepath.Join(dir, saveAs)
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", fmt.Errorf("nie mogę zapisać pliku w katalogu Pobrane (%v)", err)
	}
	ok = true
	return final, nil
}

// downloadsDir: the user's Downloads directory. Linux: XDG_DOWNLOAD_DIR from user-dirs.dirs
// (for a Polish user that is ~/Pobrane), otherwise ~/Downloads (created if missing).
func downloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Downloads")
	if cfg, err := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
		for _, line := range strings.Split(string(cfg), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_DOWNLOAD_DIR="); ok {
				v = strings.Trim(v, `"`)
				v = strings.Replace(v, "$HOME", home, 1)
				if filepath.IsAbs(v) && v != home {
					dir = v
				}
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// ---------- panel routes (Desktop) ----------

func (dk *Desktop) updateEnabled() bool { return !dk.get().NoUpdateCheck }

// updateStatus: the state for the panel after setting the channel from the saved configuration (single source of truth).
func (dk *Desktop) updateStatus(ctx context.Context, enabled, check, force bool) updStatus {
	dk.upd.SetChannel(dk.get().UpdateChannel)
	return dk.upd.Status(ctx, enabled, check, force)
}

func (dk *Desktop) updateRoutes(m *http.ServeMux) {
	// State: with checking enabled it refreshes the cache when it is stale (no more often than every 6 h).
	m.HandleFunc("GET /api/local/update", func(w http.ResponseWriter, r *http.Request) {
		en := dk.updateEnabled()
		writeJSON(w, 200, dk.updateStatus(r.Context(), en, en, false))
	})
	// "Sprawdź teraz" (check now): a deliberate user request, so it works even with automatic
	// checking disabled (the setting concerns background checking only).
	m.HandleFunc("POST /api/local/update/check", func(w http.ResponseWriter, r *http.Request) {
		if dk.upd.managed != "" {
			writeJSON(w, 409, map[string]string{"error": errUpdManaged.Error()})
			return
		}
		writeJSON(w, 200, dk.updateStatus(r.Context(), dk.updateEnabled(), true, true))
	})
	m.HandleFunc("POST /api/local/update/settings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Enabled bool    `json:"enabled"`
			Channel *string `json:"channel"` // no field = channel unchanged (older panel)
		}
		if !readJSON(w, r, &in) {
			return
		}
		// Sparkle handles updates itself, so "check" does not matter here; the channel does:
		// koligilo.app reads it from the configuration on every check (allowedChannels).
		if dk.upd.managed != "" && in.Channel == nil {
			writeJSON(w, 409, map[string]string{"error": errUpdManaged.Error()})
			return
		}
		if in.Channel != nil && *in.Channel != ChannelStable && *in.Channel != ChannelBeta {
			writeJSON(w, 400, map[string]string{"error": "nieznany kanał aktualizacji"})
			return
		}
		managed := dk.upd.managed != ""
		if err := dk.update(func(c *LocalConfig) {
			if !managed {
				c.NoUpdateCheck = !in.Enabled
			}
			if in.Channel != nil {
				c.UpdateChannel = normChannel(*in.Channel)
				if c.UpdateChannel == ChannelStable {
					c.UpdateChannel = "" // stable is the default: no trace in the file
				}
			}
		}); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		// app beta = readers on the beta channel get the plugin beta right after the next sync
		if in.Channel != nil && *in.Channel == ChannelBeta {
			dk.beta.Poke()
		}
		writeJSON(w, 200, dk.updateStatus(r.Context(), in.Enabled, false, false))
	})
	// Download after acceptance: every click in the panel is one download of one, seen version.
	m.HandleFunc("POST /api/local/update/download", func(w http.ResponseWriter, r *http.Request) {
		if dk.upd.managed != "" {
			writeJSON(w, 409, map[string]string{"error": errUpdManaged.Error()})
			return
		}
		var in struct {
			Version         string `json:"version"`
			AllowUnverified bool   `json:"allow_unverified"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		if err := dk.upd.StartDownload(in.Version, in.AllowUnverified); err != nil {
			code := 409
			if errors.Is(err, errUpdNoSum) {
				code = 412
			}
			writeJSON(w, code, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 202, dk.updateStatus(r.Context(), dk.updateEnabled(), false, false))
	})
}
