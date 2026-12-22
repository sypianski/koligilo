package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Plugin gallery from GitHub (TASK-9). The server does not trust GitHub more than
// a plain upload: the zipball goes through the same validation/normalization
// as a ZIP uploaded by hand (NormalizePluginZip in plugins.go), and the version lands in
// the store with source "gallery" and SourceRef "owner/repo@sha" -- that is, a
// recorded, immutable commit, not a moving branch.
//
// The search results cache lives in <data>/gallery.json (TTL 24h) and is
// the only source for GET /api/admin/gallery -- the GitHub search itself
// is done by POST /api/admin/gallery/refresh, by GET once (when the cache is completely
// empty) and by RefreshIfStale in the background (ticker, and GET after the TTL is exceeded). The GitHub token (KOLIGILO_GITHUB_TOKEN) is optional:
// without it the limit is 60 requests/h, so fetching the "latest release" per
// repository cuts itself off when the limit runs out.

const (
	ghDefaultBase = "https://api.github.com"
	galleryMaxZip = 50 << 20 // GitHub zipball limit
	// galleryMaxEntries: entries in the whole zipball (not only in the plugin). A 50 MB
	// zip can have millions of them (empty/tiny files), and each costs
	// memory in zip.Reader and time in findKopluginCandidates (TASK-70).
	galleryMaxEntries = 100000
	galleryTTL        = 24 * time.Hour
	// After a failed background refresh (GitHub limit, no network) we do not retry
	// on every GET, only after this time.
	galleryRetry  = time.Hour
	galleryPageSz = 30

	// The koligilo author: the gallery shows his plugins separately, at the very top
	// ("Od autora koligilo", from the koligilo author), regardless of stars -- the general search
	// takes at most 300 results per query, and those with 0-2 stars fall out.
	galleryPromotedOwner = "sypianski"
)

// GalleryRepo -- one entry in the index (appstore.koplugin calls this a "cached plugin").
type GalleryRepo struct {
	Owner         string    `json:"owner"`
	Repo          string    `json:"repo"`
	FullName      string    `json:"full_name"`
	Description   string    `json:"description"`
	Stars         int       `json:"stars"`
	PushedAt      time.Time `json:"pushed_at"`
	DefaultBranch string    `json:"default_branch"`
	LatestRelease string    `json:"latest_release,omitempty"`
	HTMLURL       string    `json:"html_url,omitempty"`
	Promoted      bool      `json:"promoted,omitempty"`
}

type galleryCache struct {
	UpdatedAt time.Time     `json:"updated_at"`
	Repos     []GalleryRepo `json:"repos"`
}

// Gallery -- GitHub API client + on-disk cache. baseURL is configurable,
// so tests can substitute an httptest.Server for the real GitHub.
type Gallery struct {
	st      *Store
	baseURL string
	rawURL  string // raw.githubusercontent.com; empty = default (gallery_tree.go)
	token   string
	// promoted: the owner whose plugins go into the "Od autora
	// koligilo" section (empty = no section; tests do not set it).
	promoted string
	hc       *http.Client
	path     string

	mu         sync.Mutex
	cache      galleryCache
	refreshing bool      // RefreshIfStale in progress
	lastTry    time.Time // last RefreshIfStale attempt

	// TASK-12: updates cache, a separate file and a separate lock (refreshing
	// updates makes many more GitHub requests than reading from the
	// repository cache, so we do not want to block GET /api/admin/gallery for the duration of
	// a long check).
	updMu   sync.Mutex
	upd     updatesCache
	updPath string
}

// GalleryUpdate -- one entry in GET /api/admin/gallery/updates: a gallery
// repository from which at least one plugin version was installed, together with
// the result of comparing with the latest release (or, when the repo has no
// releases, with the latest commit of the default branch).
type GalleryUpdate struct {
	Repo            string    `json:"repo"`
	Dir             string    `json:"dir"` // *.koplugin directory (for the SetDevicePlugins update)
	Path            string    `json:"-"`   // path in the repo (monorepo), for reinstalling
	CurrentSHA      string    `json:"current_sha"`
	CurrentVersion  string    `json:"current_version,omitempty"`
	LatestSHA       string    `json:"latest_sha,omitempty"`
	LatestTag       string    `json:"latest_tag,omitempty"`
	PublishedAt     time.Time `json:"published_at,omitempty"`
	Changelog       string    `json:"changelog,omitempty"`
	HTMLURL         string    `json:"html_url,omitempty"`
	UpdateAvailable bool      `json:"update_available"`
	Error           string    `json:"error,omitempty"` // the repo was not checked (e.g. limit) -- the other fields are from the previous check
}

type updatesCache struct {
	UpdatedAt time.Time       `json:"updated_at"`
	Updates   []GalleryUpdate `json:"updates"`
}

func NewGallery(st *Store) *Gallery {
	g := &Gallery{
		st:       st,
		baseURL:  ghDefaultBase,
		promoted: galleryPromotedOwner,
		token:    os.Getenv("KOLIGILO_GITHUB_TOKEN"),
		hc:       &http.Client{Timeout: 20 * time.Second, CheckRedirect: ghCheckRedirect},
		path:     filepath.Join(filepath.Dir(st.path), "gallery.json"),
		updPath:  filepath.Join(filepath.Dir(st.path), "gallery-updates.json"),
	}
	g.loadCache()
	g.loadUpdatesCache()
	return g
}

func (g *Gallery) Cached() galleryCache {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cache
}

func (g *Gallery) CachedUpdates() updatesCache {
	g.updMu.Lock()
	defer g.updMu.Unlock()
	return g.upd
}

func (g *Gallery) loadUpdatesCache() {
	b, err := os.ReadFile(g.updPath)
	if err != nil {
		return
	}
	var c updatesCache
	if json.Unmarshal(b, &c) == nil {
		g.upd = c
	}
}

func (g *Gallery) saveUpdatesCache() error {
	b, err := json.MarshalIndent(&g.upd, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(g.updPath), 0o700); err != nil {
		return err
	}
	tmp := g.updPath + ".tmp" + randHex(4)
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, g.updPath)
}

func (g *Gallery) loadCache() {
	b, err := os.ReadFile(g.path)
	if err != nil {
		return
	}
	var c galleryCache
	if json.Unmarshal(b, &c) == nil {
		g.cache = c
	}
}

func (g *Gallery) saveCache() error {
	b, err := json.MarshalIndent(&g.cache, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(g.path), 0o700); err != nil {
		return err
	}
	tmp := g.path + ".tmp" + randHex(4)
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, g.path)
}

// --- request limit ---

var errGHNotFound = errors.New("nie ma takiego repozytorium, gałęzi ani commita na GitHubie")

type rateLimitError struct {
	resetAt  time.Time
	hasToken bool
}

func (e *rateLimitError) Error() string {
	hint := "bez tokena GitHuba limit to 60 zapytań/h — ustaw zmienną środowiskową KOLIGILO_GITHUB_TOKEN, żeby podnieść go do 5000/h"
	if e.hasToken {
		hint = "poczekaj na reset limitu"
	}
	return fmt.Sprintf("limit zapytań do GitHub API wyczerpany, reset o %s (%s)", e.resetAt.Local().Format("15:04:05"), hint)
}

func rateLimitErrorFrom(h http.Header, hasToken bool) error {
	resetAt := time.Now().Add(time.Minute)
	if v := h.Get("X-RateLimit-Reset"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			resetAt = time.Unix(n, 0)
		}
	}
	return &rateLimitError{resetAt: resetAt, hasToken: hasToken}
}

func galleryErrCode(err error) int {
	var rl *rateLimitError
	if errors.As(err, &rl) {
		return 429
	}
	if errors.Is(err, errGHNotFound) {
		return 404
	}
	return 502
}

// --- GitHub API client ---

// ghCheckRedirect (TASK-70): requests may carry the GitHub token (Authorization).
// Go itself strips this header when moving to a DIFFERENT domain, but not on a
// scheme change on the same host -- an https->http redirect would send the
// token in plain text. We reject any downgrade from the https scheme and an overly long chain.
func ghCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("za dużo przekierowań")
	}
	if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("GitHub przekierował na połączenie bez szyfrowania — odrzucone")
	}
	return nil
}

// doGet: GET to the GitHub API, decodes JSON into out (unless nil). Returns
// the response headers (even on error) -- the caller reads X-RateLimit-Remaining
// from them, to keep fetching data while the limit lasts.
func (g *Gallery) doGet(p string, out any) (http.Header, error) {
	req, err := http.NewRequest("GET", g.baseURL+p, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := g.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("żądanie do GitHub API nie powiodło się: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return resp.Header, err
	}
	switch {
	case resp.StatusCode == 429 || (resp.StatusCode == 403 && resp.Header.Get("X-RateLimit-Remaining") == "0"):
		return resp.Header, rateLimitErrorFrom(resp.Header, g.token != "")
	case resp.StatusCode == 404:
		return resp.Header, errGHNotFound
	case resp.StatusCode >= 300:
		var e struct {
			Message string `json:"message"`
		}
		json.Unmarshal(body, &e)
		if e.Message == "" {
			e.Message = resp.Status
		}
		return resp.Header, fmt.Errorf("GitHub API: %s", e.Message)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return resp.Header, fmt.Errorf("zła odpowiedź GitHub API: %w", err)
		}
	}
	return resp.Header, nil
}

func rateRemaining(h http.Header) int {
	if h == nil {
		return -1
	}
	if v := h.Get("X-RateLimit-Remaining"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return -1
}

type ghSearchResp struct {
	Items []ghRepoItem `json:"items"`
}

type ghRepoItem struct {
	FullName string `json:"full_name"`
	Name     string `json:"name"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
	Description     string    `json:"description"`
	StargazersCount int       `json:"stargazers_count"`
	PushedAt        time.Time `json:"pushed_at"`
	DefaultBranch   string    `json:"default_branch"`
	HTMLURL         string    `json:"html_url"`
}

// search: pages of repository search results (up to 3x100), stops
// early when a page returns fewer than a full hundred.
func (g *Gallery) search(query string, remaining *int) ([]GalleryRepo, error) {
	var out []GalleryRepo
	for pg := 1; pg <= 3; pg++ {
		p := fmt.Sprintf("/search/repositories?q=%s&sort=stars&order=desc&per_page=100&page=%d", url.QueryEscape(query), pg)
		var resp ghSearchResp
		hdr, err := g.doGet(p, &resp)
		if r := rateRemaining(hdr); r >= 0 {
			*remaining = r
		}
		if err != nil {
			return out, err
		}
		for _, it := range resp.Items {
			out = append(out, GalleryRepo{
				Owner: it.Owner.Login, Repo: it.Name, FullName: it.FullName,
				Description: clip(it.Description, 500), Stars: it.StargazersCount,
				PushedAt: it.PushedAt, DefaultBranch: it.DefaultBranch, HTMLURL: it.HTMLURL,
			})
		}
		if len(resp.Items) < 100 {
			break
		}
	}
	return out, nil
}

func (g *Gallery) latestReleaseTag(owner, repo string) (string, int, error) {
	var resp struct {
		TagName string `json:"tag_name"`
	}
	hdr, err := g.doGet(fmt.Sprintf("/repos/%s/%s/releases/latest", owner, repo), &resp)
	rem := rateRemaining(hdr)
	if errors.Is(err, errGHNotFound) {
		return "", rem, nil // no releases is not an error
	}
	if err != nil {
		return "", rem, err
	}
	return resp.TagName, rem, nil
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	PublishedAt time.Time `json:"published_at"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
}

// latestRelease (full data, TASK-12): like latestReleaseTag, but also returns
// the publication date and the release body (changelog) -- nil when the repo has
// no release at all (this is not an error).
func (g *Gallery) latestRelease(owner, repo string) (*ghRelease, int, error) {
	var resp ghRelease
	hdr, err := g.doGet(fmt.Sprintf("/repos/%s/%s/releases/latest", owner, repo), &resp)
	rem := rateRemaining(hdr)
	if errors.Is(err, errGHNotFound) {
		return nil, rem, nil
	}
	if err != nil {
		return nil, rem, err
	}
	return &resp, rem, nil
}

// updateTargets: for each gallery repository represented in the
// store, picks the "current" version (most recently added) -- it supplies
// current_sha/current_version/dir/path in the CheckUpdates result. A repo with
// several installed plugins (monorepo) gets one entry per
// repository, counted from its most recently added plugin -- a simplification,
// because the GitHub API gives no cheap way to compare several plugins from the
// same repo at once without extra requests for each one separately.
func updateTargets(versions []PluginVersion) map[string]PluginVersion {
	out := map[string]PluginVersion{}
	for _, v := range versions {
		if v.Source != SrcGallery {
			continue
		}
		at := strings.LastIndex(v.SourceRef, "@")
		if at <= 0 {
			continue
		}
		full := v.SourceRef[:at]
		sha := v.SourceRef[at+1:]
		if !gitShaRe.MatchString(sha) {
			continue
		}
		cur, ok := out[full]
		if !ok || v.Added.After(cur.Added) {
			out[full] = v
		}
	}
	return out
}

// CheckUpdates (TASK-12) checks, for each gallery repository used in the
// store, whether there is a newer release (or, when the repo has no releases,
// a newer commit of the default branch) than the sha pinned in the source_ref of the current
// version. It makes requests only for repos actually used (not the whole
// gallery) and stops when the GitHub API limit runs out -- the result (even a
// partial one) goes to the on-disk cache.
func (g *Gallery) CheckUpdates() (int, error) {
	targets := updateTargets(g.st.ListPlugins())
	repos := make([]string, 0, len(targets))
	for full := range targets {
		repos = append(repos, full)
	}
	sort.Strings(repos)

	prevByRepo := map[string]GalleryUpdate{}
	for _, u := range g.CachedUpdates().Updates {
		prevByRepo[u.Repo] = u
	}

	remaining := 1000
	fresh := map[string]GalleryUpdate{}
	var firstErr error
	for _, full := range repos {
		if remaining <= 2 {
			break
		}
		u, rem, err := g.checkOneRepo(full, targets[full])
		if rem >= 0 {
			remaining = rem
		} else {
			remaining -= 2
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			var rl *rateLimitError
			if errors.As(err, &rl) {
				break // limit exhausted -- the rest keep the last known value (if there was one)
			}
			continue // the repo was not checked (e.g. deleted) -- skip, the old value from the cache stays
		}
		fresh[full] = u
	}

	out := make([]GalleryUpdate, 0, len(repos))
	for _, full := range repos {
		if u, ok := fresh[full]; ok {
			out = append(out, u)
		} else if u, ok := prevByRepo[full]; ok {
			out = append(out, u) // not refreshed in this pass -- the last known value stays
		}
	}

	g.updMu.Lock()
	g.upd = updatesCache{UpdatedAt: time.Now(), Updates: out}
	err := g.saveUpdatesCache()
	g.updMu.Unlock()
	if err != nil {
		return len(out), err
	}
	if len(fresh) == 0 && firstErr != nil {
		return len(out), firstErr
	}
	return len(out), nil
}

// checkOneRepo checks one gallery repository (a release or, if there is
// none, the default branch commit) and returns a ready GalleryUpdate. Uses 1-2
// GitHub API requests.
func (g *Gallery) checkOneRepo(full string, cur PluginVersion) (GalleryUpdate, int, error) {
	parts := strings.SplitN(full, "/", 2)
	owner, repo := parts[0], parts[1]
	at := strings.LastIndex(cur.SourceRef, "@")
	curSHA := cur.SourceRef[at+1:]

	u := GalleryUpdate{
		Repo: full, Dir: cur.Dir, Path: cur.Path,
		CurrentSHA: curSHA, CurrentVersion: cur.Version,
		HTMLURL: "https://github.com/" + full,
	}
	rel, rem, err := g.latestRelease(owner, repo)
	if err != nil {
		return u, rem, err
	}
	var latestSHA string
	if rel != nil {
		u.LatestTag = rel.TagName
		u.PublishedAt = rel.PublishedAt
		u.Changelog = clip(rel.Body, 4000)
		if rel.HTMLURL != "" {
			u.HTMLURL = rel.HTMLURL
		}
		sha, err := g.ResolveSHA(owner, repo, rel.TagName)
		if err != nil {
			return u, -1, err
		}
		latestSHA = sha
	} else {
		sha, err := g.ResolveSHA(owner, repo, "")
		if err != nil {
			return u, -1, err
		}
		latestSHA = sha
	}
	u.LatestSHA = latestSHA
	u.UpdateAvailable = latestSHA != "" && latestSHA != curSHA
	if rem >= 0 {
		rem-- // the second round of requests (ResolveSHA) does not return the header here -- an approximation
	}
	return u, rem, nil
}

// RefreshIfStale refreshes the gallery catalog when the cache is older than
// galleryTTL. One attempt at a time, and after a failure the next one only after galleryRetry.
// No cache (zero UpdatedAt) also counts as stale.
func (g *Gallery) RefreshIfStale() {
	g.mu.Lock()
	if time.Since(g.cache.UpdatedAt) <= galleryTTL || g.refreshing || time.Since(g.lastTry) < galleryRetry {
		g.mu.Unlock()
		return
	}
	g.refreshing, g.lastTry = true, time.Now()
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.refreshing = false
		g.mu.Unlock()
	}()
	if n, err := g.Refresh(); err != nil {
		log.Printf("koligilo: odświeżenie katalogu galerii nie powiodło się (zapisano %d): %v", n, err)
	}
}

// Refresh queries the GitHub Search API (topic koreader-plugin + names
// *koplugin*), merges and deduplicates the results by full_name, then fetches
// the latest release for each repo while the request limit lasts. The result is
// written to the on-disk cache (even a partial one, if the limit ran out midway).
func (g *Gallery) Refresh() (int, error) {
	remaining := 1000
	var repos []GalleryRepo
	seen := map[string]bool{}
	queries := []string{"topic:koreader-plugin", "koplugin in:name"}
	if g.promoted != "" {
		u := "user:" + g.promoted + " fork:false "
		queries = append([]string{u + "topic:koreader-plugin", u + "koplugin in:name"}, queries...)
	}
	for _, q := range queries {
		items, err := g.search(q, &remaining)
		if err != nil {
			if len(repos) > 0 {
				break // partial results (e.g. the limit ran out on the second request) are better than none
			}
			return 0, err
		}
		for _, it := range items {
			if seen[strings.ToLower(it.FullName)] {
				continue
			}
			seen[strings.ToLower(it.FullName)] = true
			it.Promoted = g.promoted != "" && strings.EqualFold(it.Owner, g.promoted)
			repos = append(repos, it)
		}
	}
	// Featured first, so that they get the release tag when the API limit runs out.
	sort.Slice(repos, func(i, j int) bool {
		if repos[i].Promoted != repos[j].Promoted {
			return repos[i].Promoted
		}
		return repos[i].Stars > repos[j].Stars
	})
	for i := range repos {
		if remaining <= 2 {
			break
		}
		tag, rem, err := g.latestReleaseTag(repos[i].Owner, repos[i].Repo)
		if rem >= 0 {
			remaining = rem
		} else {
			remaining--
		}
		if err == nil {
			repos[i].LatestRelease = tag
		}
		var rl *rateLimitError
		if errors.As(err, &rl) {
			break
		}
	}
	g.mu.Lock()
	g.cache = galleryCache{UpdatedAt: time.Now(), Repos: repos}
	err := g.saveCache()
	g.mu.Unlock()
	return len(repos), err
}

// defaultBranch: a hint from the cache, so as not to pay for an extra request
// to /repos/{o}/{r} when the repo is already indexed.
func (g *Gallery) defaultBranch(owner, repo string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	full := owner + "/" + repo
	for _, r := range g.cache.Repos {
		if strings.EqualFold(r.FullName, full) {
			return r.DefaultBranch
		}
	}
	return ""
}

// ResolveSHA turns a ref (tag, branch, sha or empty = default branch) into
// the full commit SHA -- installation always pins a specific commit, never
// a moving branch.
func (g *Gallery) ResolveSHA(owner, repo, ref string) (string, error) {
	if ref == "" {
		ref = g.defaultBranch(owner, repo)
		if ref == "" {
			var info struct {
				DefaultBranch string `json:"default_branch"`
			}
			if _, err := g.doGet(fmt.Sprintf("/repos/%s/%s", owner, repo), &info); err != nil {
				return "", err
			}
			ref = info.DefaultBranch
			if ref == "" {
				ref = "HEAD"
			}
		}
	}
	var c struct {
		SHA string `json:"sha"`
	}
	if _, err := g.doGet(fmt.Sprintf("/repos/%s/%s/commits/%s", owner, repo, url.PathEscape(ref)), &c); err != nil {
		return "", err
	}
	if c.SHA == "" {
		return "", errors.New("GitHub nie zwrócił sha commita")
	}
	// the sha goes on into addresses (zipball/{sha}, raw/.../{sha}/...) and into SourceRef --
	// only full 40 hex characters are allowed, nothing that would change the path.
	if !fullGitShaRe.MatchString(c.SHA) {
		return "", errors.New("GitHub zwrócił niepoprawny sha commita")
	}
	return c.SHA, nil
}

// downloadZipball downloads the repository archive pinned to a specific sha
// (https://api.github.com/repos/{o}/{r}/zipball/{sha}) with a size limit.
func (g *Gallery) downloadZipball(owner, repo, sha string) ([]byte, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/repos/%s/%s/zipball/%s", g.baseURL, owner, repo, sha), nil)
	if err != nil {
		return nil, err
	}
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := g.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pobieranie zipballa nie powiodło się: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 || (resp.StatusCode == 403 && resp.Header.Get("X-RateLimit-Remaining") == "0") {
		return nil, rateLimitErrorFrom(resp.Header, g.token != "")
	}
	if resp.StatusCode == 404 {
		return nil, errGHNotFound
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub zwrócił %s przy pobieraniu zipballa", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, galleryMaxZip+1))
	if err != nil {
		return nil, err
	}
	if len(data) > galleryMaxZip {
		return nil, fmt.Errorf("zipball repozytorium większy niż %d MB", galleryMaxZip>>20)
	}
	return data, nil
}

// --- repacking the zipball into the store format (task-6) ---

// findKopluginCandidates looks for *.koplugin directories with _meta.lua inside,
// anywhere in the zipball (also in a monorepo, e.g. KoInsight:
// plugins/koinsight.koplugin). Returns the prefix of the zipball's root directory
// (always "owner-repo-sha") and a list of candidates: the full directory path, or
// "" as the marker of the special case "_meta.lua lies in the root of the
// repository" (the repo itself is the plugin).
func findKopluginCandidates(zr *zip.Reader) (topPrefix string, candidates []string, err error) {
	for _, f := range zr.File {
		name := strings.TrimSuffix(f.Name, "/")
		if name == "" {
			continue
		}
		topPrefix = strings.SplitN(name, "/", 2)[0]
		break
	}
	if topPrefix == "" {
		return "", nil, errors.New("pusty zipball repozytorium")
	}
	seen := map[string]bool{}
	for _, f := range zr.File {
		name := strings.TrimSuffix(f.Name, "/")
		if path.Base(name) != "_meta.lua" {
			continue
		}
		dir := path.Dir(name)
		if dir == topPrefix {
			if !seen[""] {
				seen[""] = true
				candidates = append(candidates, "")
			}
			continue
		}
		if strings.HasSuffix(dir, ".koplugin") && !seen[dir] {
			seen[dir] = true
			candidates = append(candidates, dir)
		}
	}
	sort.Strings(candidates)
	return topPrefix, candidates, nil
}

// candidateRel: the candidate's path relative to the repo root, to show to
// the user and to compare with the "path" parameter of the install request.
func candidateRel(c, topPrefix string) string {
	if c == "" {
		return ""
	}
	return strings.TrimPrefix(c, topPrefix+"/")
}

// needsDirName: the error returned when _meta.lua lies in the repository root
// whose name does not end in .koplugin, and the request gave no "dir". The directory
// name then cannot be determined from the repo or from _meta.lua (the "name" field is
// optional), so it asks the user; suggest is only a hint for the field.
type needsDirName struct{ repo, suggest string }

func (e *needsDirName) Error() string {
	return fmt.Sprintf("_meta.lua jest w korzeniu repozytorium, ale nazwa repo %q nie kończy się na .koplugin — podaj nazwę katalogu wtyczki", e.repo)
}

// suggestDirName: turns a repo name into a directory name hint (without .koplugin):
// strips the prefix "koreader-"/"koreader." and the suffix "-koreader"/
// "-koplugin". An empty result = no sensible hint.
func suggestDirName(repo string) string {
	n := strings.ToLower(repo)
	for _, p := range []string{"koreader-", "koreader.", "koreader_"} {
		n = strings.TrimPrefix(n, p)
	}
	for _, sfx := range []string{"-koreader", "-koplugin", ".koplugin"} {
		n = strings.TrimSuffix(n, sfx)
	}
	if !pluginDirRe.MatchString(n + ".koplugin") {
		return ""
	}
	return n
}

// cleanDirName checks a directory name given by the user (with .koplugin or
// without) and returns it with the .koplugin suffix. The same rule as for every
// plugin in the store (pluginDirRe), so nothing outside it passes.
func cleanDirName(in string) (string, error) {
	n := strings.TrimSpace(in)
	if len(n) > len(".koplugin") && strings.EqualFold(n[len(n)-len(".koplugin"):], ".koplugin") {
		n = n[:len(n)-len(".koplugin")]
	}
	dir := n + ".koplugin"
	if !pluginDirRe.MatchString(dir) {
		return "", errors.New(`nazwa katalogu wtyczki: litery, cyfry, kropka, myślnik i podkreślenie, najwyżej 62 znaki, zaczyna się od litery lub cyfry`)
	}
	return dir, nil
}

// pluginDirFor determines the target directory name of a plugin in the store. dirName
// (from the request's "dir" or from the already installed version on update) counts
// only when _meta.lua lies in the repo root without .koplugin in the name;
// a *.koplugin directory in the repo always takes precedence.
func pluginDirFor(chosen, repo, dirName string) (string, error) {
	if chosen == "" {
		if !strings.HasSuffix(strings.ToLower(repo), ".koplugin") {
			if strings.TrimSpace(dirName) == "" {
				return "", &needsDirName{repo: repo, suggest: suggestDirName(repo)}
			}
			return cleanDirName(dirName)
		}
		return repo, nil
	}
	return path.Base(chosen), nil
}

// repackPlugin repacks the files under a prefix (a *.koplugin directory in
// the zipball) into a new ZIP with a single top-level directory named
// pluginDir. The result goes on to AddPlugin/NormalizePluginZip -- that is what
// guards name safety (checkZipName) and plugin validity. Here, during
// unpacking, we guard the file count and total size (a zip bomb in the zipball
// would inflate the buffer before validation sees the result) and reject symlinks.
func repackPlugin(zr *zip.Reader, prefix, pluginDir string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	want := prefix + "/"
	files := 0
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !strings.HasPrefix(f.Name, want) {
			continue
		}
		rel := strings.TrimPrefix(f.Name, want)
		if rel == "" || strings.HasPrefix(rel, "__MACOSX/") || path.Base(rel) == ".DS_Store" {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("wtyczka zawiera dowiązanie symboliczne (%s)", rel)
		}
		if files++; files > pluginMaxFiles {
			return nil, fmt.Errorf("wtyczka ma więcej niż %d plików", pluginMaxFiles)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, pluginMaxUnpacked-total+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if total += int64(len(data)); total > pluginMaxUnpacked {
			return nil, fmt.Errorf("wtyczka większa niż %d MB", pluginMaxUnpacked>>20)
		}
		h := &zip.FileHeader{Name: pluginDir + "/" + rel, Method: zip.Deflate, Modified: time.Now()}
		h.SetMode(0o644)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// --- HTTP ---

func (s *Server) galleryRoutes(m *http.ServeMux) {
	if s.gal == nil {
		s.gal = NewGallery(s.st)
	}
	m.HandleFunc("GET /api/admin/gallery", s.admin(s.adminGalleryList))
	m.HandleFunc("POST /api/admin/gallery/refresh", s.admin(s.adminGalleryRefresh))
	m.HandleFunc("POST /api/admin/gallery/install", s.admin(s.adminGalleryInstall))
	m.HandleFunc("GET /api/admin/gallery/updates", s.admin(s.adminGalleryUpdatesList))
	m.HandleFunc("POST /api/admin/gallery/updates/check", s.admin(s.adminGalleryUpdatesCheck))
	m.HandleFunc("POST /api/admin/gallery/update", s.admin(s.adminGalleryUpdate))
}

// adminGalleryList: GET /api/admin/gallery?q=&sort=stars|updated&page= --
// reads solely from the cache. When the cache has never been refreshed, it does
// so once itself (because an empty gallery on first run is not
// useful); an error of that one-off refresh goes into the "note" field,
// it does not abort the response.
func (s *Server) adminGalleryList(w http.ResponseWriter, r *http.Request) {
	g := s.gal
	c := g.Cached()
	note := ""
	if len(c.Repos) == 0 && c.UpdatedAt.IsZero() {
		if _, err := g.Refresh(); err != nil {
			note = "galeria jest pusta, a automatyczne odświeżenie się nie powiodło: " + err.Error()
		}
		c = g.Cached()
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	filtered := make([]GalleryRepo, 0, len(c.Repos))
	promoted := []GalleryRepo{}
	for _, rp := range c.Repos {
		if q != "" && !strings.Contains(strings.ToLower(rp.FullName), q) && !strings.Contains(strings.ToLower(rp.Description), q) {
			continue
		}
		if rp.Promoted {
			promoted = append(promoted, rp)
			continue
		}
		filtered = append(filtered, rp)
	}
	sort.Slice(promoted, func(i, j int) bool { return promoted[i].PushedAt.After(promoted[j].PushedAt) })
	if r.URL.Query().Get("sort") == "updated" {
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].PushedAt.After(filtered[j].PushedAt) })
	} else {
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].Stars > filtered[j].Stars })
	}
	total := len(filtered)
	start := (page - 1) * galleryPageSz
	if start > total {
		start = total
	}
	end := start + galleryPageSz
	if end > total {
		end = total
	}
	out := map[string]any{
		"repos":      filtered[start:end],
		"promoted":   promoted, // a separate section above the list, outside pagination
		"total":      total,
		"page":       page,
		"updated_at": c.UpdatedAt,
	}
	switch {
	case note != "":
		out["note"] = note
	case c.UpdatedAt.IsZero():
		out["note"] = "galeria jeszcze nie odświeżona — wywołaj POST /api/admin/gallery/refresh"
	case time.Since(c.UpdatedAt) > galleryTTL:
		out["stale"] = true // the response comes from the stale cache; a fresh one will be there at the next GET
		go g.RefreshIfStale()
	}
	writeJSON(w, 200, out)
}

func (s *Server) adminGalleryRefresh(w http.ResponseWriter, r *http.Request) {
	n, err := s.gal.Refresh()
	if err != nil {
		writeJSON(w, galleryErrCode(err), map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"repos": n, "updated_at": s.gal.Cached().UpdatedAt})
}

var repoRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}$`)

// validRepo: "owner/name" as in repoRe, but without "." and ".." segments -- both parts
// go into GitHub API paths (/repos/{owner}/{repo}/...), and "../.." would change the address.
func validRepo(full string) bool {
	if !repoRe.MatchString(full) {
		return false
	}
	owner, repo, _ := strings.Cut(full, "/")
	return owner != "." && owner != ".." && repo != "." && repo != ".."
}

// fullGitShaRe -- a commit sha returned by ResolveSHA: always the full 40 characters.
var fullGitShaRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// gitShaRe -- a commit sha in SourceRef ("owner/repo@sha"); this is a sha from GitHub
// (git, usually 40 characters), not to be confused with shaRe in plugins.go (sha256 of the contents of
// the plugin ZIP in the store, always 64 characters).
var gitShaRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// ambiguousCandidates: the error returned instead of a file when the repo has more than
// one *.koplugin directory and "path" did not say unambiguously which one.
type ambiguousCandidates struct{ rels []string }

func (e *ambiguousCandidates) Error() string {
	return `wiele katalogów *.koplugin w repozytorium — podaj "path" z jednym z candidates`
}

// packGalleryPlugin (local, no network) finds *.koplugin candidates in the already
// downloaded zipball and repacks the chosen one (wantPath) into a ZIP ready for
// AddPlugin. Shared by POST /api/admin/gallery/install (task-9) and
// POST /api/admin/gallery/update (task-12) -- the same candidate selection
// logic, so that an update with a remembered Path works identically to the
// first installation.
func packGalleryPlugin(zr *zip.Reader, repoName, wantPath, dirName string) ([]byte, string, string, error) {
	if len(zr.File) > galleryMaxEntries {
		return nil, "", "", fmt.Errorf("zipball repozytorium ma więcej niż %d wpisów", galleryMaxEntries)
	}
	topPrefix, candidates, err := findKopluginCandidates(zr)
	if err != nil {
		return nil, "", "", err
	}
	if len(candidates) == 0 {
		return nil, "", "", errors.New("nie znaleziono katalogu *.koplugin z _meta.lua w repozytorium")
	}
	chosen := candidates[0]
	if len(candidates) > 1 {
		want := strings.Trim(strings.TrimSpace(wantPath), "/")
		found := false
		for _, c := range candidates {
			if candidateRel(c, topPrefix) == want {
				chosen, found = c, true
				break
			}
		}
		if !found {
			rels := make([]string, len(candidates))
			for i, c := range candidates {
				rel := candidateRel(c, topPrefix)
				if rel == "" {
					rel = "." // repository root
				}
				rels[i] = rel
			}
			return nil, "", "", &ambiguousCandidates{rels: rels}
		}
	}
	pluginDir, err := pluginDirFor(chosen, repoName, dirName)
	if err != nil {
		return nil, "", "", err
	}
	prefix := chosen
	if prefix == "" {
		prefix = topPrefix
	}
	repacked, err := repackPlugin(zr, prefix, pluginDir)
	if err != nil {
		return nil, "", "", err
	}
	return repacked, pluginDir, candidateRel(chosen, topPrefix), nil
}

// adminGalleryInstall: POST /api/admin/gallery/install
// {"repo":"owner/name","ref":"tag or sha (optional)","path":"to
// resolve several *.koplugin candidates (optional)"}.
func (s *Server) adminGalleryInstall(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Repo string `json:"repo"`
		Ref  string `json:"ref"`
		Path string `json:"path"`
		Dir  string `json:"dir"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Repo = strings.TrimSpace(in.Repo)
	if !validRepo(in.Repo) {
		writeJSON(w, 400, map[string]string{"error": `pole "repo" musi mieć postać owner/nazwa`})
		return
	}
	parts := strings.SplitN(in.Repo, "/", 2)
	owner, repo := parts[0], parts[1]

	g := s.gal
	sha, err := g.ResolveSHA(owner, repo, strings.TrimSpace(in.Ref))
	if err != nil {
		writeJSON(w, galleryErrCode(err), map[string]string{"error": err.Error()})
		return
	}
	zipb, err := g.fetchRepoZip(owner, repo, sha, in.Path)
	if err != nil {
		writeJSON(w, galleryErrCode(err), map[string]string{"error": err.Error()})
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "zipball z GitHuba nie jest poprawnym ZIP-em: " + err.Error()})
		return
	}
	repacked, _, rel, err := packGalleryPlugin(zr, repo, in.Path, in.Dir)
	var amb *ambiguousCandidates
	var nd *needsDirName
	switch {
	case errors.As(err, &amb):
		writeJSON(w, 400, map[string]any{"error": err.Error(), "candidates": amb.rels})
		return
	case errors.As(err, &nd):
		writeJSON(w, 400, map[string]any{"error": err.Error(), "needs_dir": true, "suggested_dir": nd.suggest})
		return
	case err != nil:
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	v, err := s.st.AddPlugin(repacked, SrcGallery, owner+"/"+repo+"@"+sha, rel)
	var bz *badZip
	switch {
	case errors.As(err, &bz):
		writeJSON(w, 400, map[string]string{"error": bz.Error()})
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, 200, map[string]any{"plugin": v})
	}
}

// adminGalleryUpdatesList: GET /api/admin/gallery/updates -- reads solely from
// the cache (like adminGalleryList), with a one-off auto-check when the cache
// has never been computed and there is something to check.
func (s *Server) adminGalleryUpdatesList(w http.ResponseWriter, r *http.Request) {
	g := s.gal
	c := g.CachedUpdates()
	note := ""
	if c.UpdatedAt.IsZero() && len(updateTargets(g.st.ListPlugins())) > 0 {
		if _, err := g.CheckUpdates(); err != nil {
			note = "sprawdzenie aktualizacji się nie powiodło: " + err.Error()
		}
		c = g.CachedUpdates()
	}
	out := map[string]any{"updates": c.Updates, "updated_at": c.UpdatedAt}
	if note != "" {
		out["note"] = note
	}
	writeJSON(w, 200, out)
}

func (s *Server) adminGalleryUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	n, err := s.gal.CheckUpdates()
	if err != nil && n == 0 {
		writeJSON(w, galleryErrCode(err), map[string]string{"error": err.Error()})
		return
	}
	out := map[string]any{"updates": s.gal.CachedUpdates().Updates, "updated_at": s.gal.CachedUpdates().UpdatedAt}
	if err != nil {
		out["note"] = "sprawdzenie części repozytoriów się nie powiodło: " + err.Error()
	}
	writeJSON(w, 200, out)
}

// adminGalleryUpdate: POST /api/admin/gallery/update {"repo":"owner/name"} --
// installs the latest sha from the most recently computed /api/admin/gallery/updates
// (the same Path as the previous version of this repo) and replaces the sha in the
// target state of every device that had the old version of this plugin.
// The reader will still ask for a separate installation confirmation.
func (s *Server) adminGalleryUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Repo string `json:"repo"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	full := strings.TrimSpace(in.Repo)
	if !validRepo(full) {
		writeJSON(w, 400, map[string]string{"error": `pole "repo" musi mieć postać owner/nazwa`})
		return
	}
	var upd *GalleryUpdate
	for _, u := range s.gal.CachedUpdates().Updates {
		if strings.EqualFold(u.Repo, full) {
			c := u
			upd = &c
			break
		}
	}
	if upd == nil {
		writeJSON(w, 400, map[string]string{"error": `brak danych o aktualizacji dla tego repozytorium — najpierw wywołaj POST /api/admin/gallery/updates/check`})
		return
	}
	if !upd.UpdateAvailable || upd.LatestSHA == "" {
		writeJSON(w, 400, map[string]string{"error": "brak dostępnej aktualizacji dla tego repozytorium"})
		return
	}
	parts := strings.SplitN(full, "/", 2)
	owner, repo := parts[0], parts[1]

	zipb, err := s.gal.fetchRepoZip(owner, repo, upd.LatestSHA, upd.Path)
	if err != nil {
		writeJSON(w, galleryErrCode(err), map[string]string{"error": err.Error()})
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "zipball z GitHuba nie jest poprawnym ZIP-em: " + err.Error()})
		return
	}
	// A plugin from the repo root without .koplugin in the name: the directory name is the one under which
	// the previous version was installed (upd.Dir), so the update asks about nothing.
	repacked, _, rel, err := packGalleryPlugin(zr, repo, upd.Path, upd.Dir)
	var amb *ambiguousCandidates
	switch {
	case errors.As(err, &amb):
		writeJSON(w, 400, map[string]any{"error": err.Error(), "candidates": amb.rels})
		return
	case err != nil:
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	v, err := s.st.AddPlugin(repacked, SrcGallery, full+"@"+upd.LatestSHA, rel)
	var bz *badZip
	switch {
	case errors.As(err, &bz):
		writeJSON(w, 400, map[string]string{"error": bz.Error()})
		return
	case err != nil:
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	devices, err := s.st.UpdateGalleryPluginSHA(v.Dir, full, v.SHA256)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"plugin": v, "devices": devices})
}
