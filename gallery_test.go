package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// galleryEnv: a koligilo server + a substituted fake GitHub (httptest.Server) in
// the Gallery.baseURL field, so tests do not touch the network.
type galleryEnv struct {
	t     *testing.T
	s     *Server
	mux   http.Handler
	admin string
	gh    *httptest.Server
}

func newGalleryEnv(t *testing.T, ghHandler http.HandlerFunc) *galleryEnv {
	st, admin, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gh := httptest.NewServer(ghHandler)
	t.Cleanup(gh.Close)
	s := &Server{st: st}
	s.gal = &Gallery{
		st:      st,
		baseURL: gh.URL,
		hc:      http.DefaultClient,
		path:    filepath.Join(filepath.Dir(st.path), "gallery.json"),
		updPath: filepath.Join(filepath.Dir(st.path), "gallery-updates.json"),
	}
	return &galleryEnv{t: t, s: s, mux: s.Routes(), admin: admin, gh: gh}
}

func (e *galleryEnv) jsonDo(method, path string, in any) (int, map[string]any) {
	var body []byte
	if in != nil {
		body, _ = json.Marshal(in)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+e.admin)
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// ghSearchItem - helper builder of a GitHub search entry in tests.
func ghSearchItem(owner, repo string, stars int, defaultBranch string) map[string]any {
	return map[string]any{
		"full_name":        owner + "/" + repo,
		"name":             repo,
		"owner":            map[string]string{"login": owner},
		"description":      "opis " + repo,
		"stargazers_count": stars,
		"pushed_at":        "2026-01-01T00:00:00Z",
		"default_branch":   defaultBranch,
		"html_url":         "https://github.com/" + owner + "/" + repo,
	}
}

// TASK-9 AC1: GET /api/admin/gallery returns results from the cache (with auto-refresh
// when the cache is still empty), sorted descending by stars.
func TestGalleryListAutoRefreshAndSort(t *testing.T) {
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/repositories"):
			w.Header().Set("X-RateLimit-Remaining", "59")
			items := []map[string]any{
				ghSearchItem("alice", "small.koplugin", 3, "main"),
				ghSearchItem("bob", "big.koplugin", 100, "main"),
			}
			json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "items": items})
		case strings.Contains(r.URL.Path, "/releases/latest"):
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
		default:
			t.Fatalf("nieoczekiwane żądanie do GH: %s", r.URL.String())
		}
	})
	code, out := e.jsonDo("GET", "/api/admin/gallery", nil)
	if code != 200 {
		t.Fatalf("GET gallery: %d %v", code, out)
	}
	repos, _ := out["repos"].([]any)
	if len(repos) != 2 {
		t.Fatalf("repos = %v", out)
	}
	first := repos[0].(map[string]any)
	if first["full_name"] != "bob/big.koplugin" || first["stars"].(float64) != 100 {
		t.Errorf("sortowanie po stars: %v", first)
	}
	// The second GET reads only from the cache - it does not query GH again
	// (the handler would call t.Fatal on an unexpected request if it did).
	code, out = e.jsonDo("GET", "/api/admin/gallery?q=small", nil)
	if code != 200 {
		t.Fatalf("GET gallery q=: %d %v", code, out)
	}
	repos, _ = out["repos"].([]any)
	if len(repos) != 1 || repos[0].(map[string]any)["full_name"] != "alice/small.koplugin" {
		t.Errorf("filtr q=: %v", out)
	}
}

// TASK-9 AC4: without a token, with the GitHub API limit exhausted, a refresh
// returns 429 with a readable Polish message containing the reset time.
func TestGalleryRefreshRateLimit(t *testing.T) {
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "9999999999") // far future, stable in tests
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]string{"message": "API rate limit exceeded"})
	})
	code, out := e.jsonDo("POST", "/api/admin/gallery/refresh", nil)
	if code != 429 {
		t.Fatalf("refresh przy rate limit: %d %v", code, out)
	}
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "limit") || !strings.Contains(msg, "KOLIGILO_GITHUB_TOKEN") {
		t.Errorf("komunikat nie wygląda na czytelny po polsku: %q", msg)
	}
}

// ghInstallHandler: a fake GitHub serving the install path (commits,
// zipball) for one repo with the given zipball contents.
func ghInstallHandler(t *testing.T, owner, repo, sha string, zipb []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == fmt.Sprintf("/repos/%s/%s", owner, repo):
			json.NewEncoder(w).Encode(map[string]string{"default_branch": "main"})
		case strings.HasSuffix(p, "/commits/main"):
			json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case p == fmt.Sprintf("/repos/%s/%s/zipball/%s", owner, repo, sha):
			w.Header().Set("Content-Type", "application/zip")
			w.Write(zipb)
		default:
			t.Fatalf("nieoczekiwane żądanie do GH: %s", p)
		}
	}
}

// TASK-9 AC2 + AC3: installing from the gallery a monorepo-type repository (KoInsight),
// where *.koplugin lies deeper than the root, creates a store entry with
// owner/repo@sha.
func TestGalleryInstallMonorepo(t *testing.T) {
	const owner, repo, sha = "kolodz", "koinsight", "deadbeef1234567890deadbeef1234567890dead"
	top := owner + "-" + repo + "-" + sha[:7]
	zipb := mkZip(t,
		zent{name: top + "/plugins/koinsight.koplugin/_meta.lua", body: testMeta},
		zent{name: top + "/plugins/koinsight.koplugin/main.lua", body: "return {}"},
		zent{name: top + "/README.md", body: "readme"},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, sha, zipb))
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("install monorepo: %d %v", code, out)
	}
	p, _ := out["plugin"].(map[string]any)
	if p["dir"] != "koinsight.koplugin" {
		t.Errorf("dir = %v", p["dir"])
	}
	if p["source"] != SrcGallery || p["source_ref"] != owner+"/"+repo+"@"+sha {
		t.Errorf("source/source_ref = %v / %v", p["source"], p["source_ref"])
	}
}

// TASK-9 AC3: a repository in which the repo itself (a name ending in
// .koplugin) is the plugin - _meta.lua in the zipball root.
func TestGalleryInstallRootPlugin(t *testing.T) {
	const owner, repo, sha = "someone", "foo.koplugin", "cafebabe1234567890cafebabe1234567890cafe"
	top := owner + "-" + repo + "-" + sha[:7]
	zipb := mkZip(t,
		zent{name: top + "/_meta.lua", body: testMeta},
		zent{name: top + "/main.lua", body: "return {}"},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, sha, zipb))
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("install root plugin: %d %v", code, out)
	}
	p, _ := out["plugin"].(map[string]any)
	if p["dir"] != "foo.koplugin" {
		t.Errorf("dir = %v", p["dir"])
	}
}

// A repo that is a plugin in the root but without .koplugin in its name (e.g. koreader-tailscale,
// where the tailscale.koplugin directory only appears in the release package): the server does not
// guess the name, it asks for "dir" and gives a hint; the given name is validated.
func TestGalleryInstallRootPluginNeedsDir(t *testing.T) {
	const owner, repo, sha = "victoria", "koreader-tailscale", "feedface1234567890feedface1234567890feed"
	top := owner + "-" + repo + "-" + sha[:7]
	zipb := mkZip(t,
		zent{name: top + "/_meta.lua", body: testMeta},
		zent{name: top + "/main.lua", body: "return {}"},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, sha, zipb))

	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 400 || out["needs_dir"] != true || out["suggested_dir"] != "tailscale" {
		t.Fatalf("bez dir: %d %v", code, out)
	}
	for _, bad := range []string{"../x", "a/b", "Ta ilscale", ".ukryta", "x\ny"} {
		code, out = e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo, "dir": bad})
		if code != 400 || out["needs_dir"] == true {
			t.Errorf("zła nazwa %q przeszła: %d %v", bad, code, out)
		}
	}
	// with and without .koplugin, the letter case of the suffix does not matter
	code, out = e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo, "dir": " tailscale.KOPLUGIN "})
	if code != 200 {
		t.Fatalf("z dir: %d %v", code, out)
	}
	p, _ := out["plugin"].(map[string]any)
	if p["dir"] != "tailscale.koplugin" {
		t.Errorf("dir = %v", p["dir"])
	}
}

func TestPluginDirForDirName(t *testing.T) {
	// "dir" counts only for _meta.lua in the root of a repo without .koplugin in its name
	if d, err := pluginDirFor("a/plugins/x.koplugin", "repo", "inna"); err != nil || d != "x.koplugin" {
		t.Errorf("katalog z repo ma pierwszeństwo: %q %v", d, err)
	}
	if d, err := pluginDirFor("", "foo.koplugin", "inna"); err != nil || d != "foo.koplugin" {
		t.Errorf("nazwa repo ma pierwszeństwo: %q %v", d, err)
	}
	var nd *needsDirName
	if _, err := pluginDirFor("", "repo", ""); !errors.As(err, &nd) {
		t.Errorf("brak dir: %v", err)
	}
	for in, want := range map[string]string{
		"koreader-tailscale": "tailscale", "KOReader-Foo": "foo", "bar-koreader": "bar",
		"zwykle": "zwykle", "koreader-": "", "---": "",
	} {
		if got := suggestDirName(in); got != want {
			t.Errorf("suggestDirName(%q) = %q, chce %q", in, got, want)
		}
	}
}

// TASK-9 AC3: two *.koplugin candidates -> 400 with a list, then installing with an
// explicitly given "path" resolves it.
func TestGalleryInstallAmbiguous(t *testing.T) {
	const owner, repo, sha = "multi", "repo", "1234567890abcdef1234567890abcdef12345678"
	top := owner + "-" + repo + "-" + sha[:7]
	zipb := mkZip(t,
		zent{name: top + "/plugins/a.koplugin/_meta.lua", body: testMeta},
		zent{name: top + "/plugins/a.koplugin/main.lua", body: ""},
		zent{name: top + "/plugins/b.koplugin/_meta.lua", body: testMeta},
		zent{name: top + "/plugins/b.koplugin/main.lua", body: ""},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, sha, zipb))
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 400 {
		t.Fatalf("install wieloznaczny: %d %v", code, out)
	}
	cands, _ := out["candidates"].([]any)
	if len(cands) != 2 {
		t.Fatalf("candidates = %v", out)
	}
	code, out = e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{
		"repo": owner + "/" + repo, "path": "plugins/b.koplugin",
	})
	if code != 200 {
		t.Fatalf("install z path: %d %v", code, out)
	}
	p, _ := out["plugin"].(map[string]any)
	if p["dir"] != "b.koplugin" {
		t.Errorf("dir = %v", p["dir"])
	}
}

// ghUpdatesHandler: a fake GitHub serving both install (task-9) and
// checking/applying updates (task-12) for one repo.
// releaseTag == "" -> a repo without releases (comparison by branch commits).
func ghUpdatesHandler(t *testing.T, owner, repo, oldSha, newSha, releaseTag string, oldZip, newZip []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == fmt.Sprintf("/repos/%s/%s", owner, repo):
			json.NewEncoder(w).Encode(map[string]string{"default_branch": "main"})
		case strings.HasSuffix(p, "/releases/latest"):
			if releaseTag == "" {
				w.WriteHeader(404)
				json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": releaseTag, "published_at": "2026-05-01T12:00:00Z",
				"body": "## Changelog\n- coś naprawiono", "html_url": "https://github.com/" + owner + "/" + repo + "/releases/" + releaseTag,
			})
		case strings.HasSuffix(p, "/commits/"+releaseTag) && releaseTag != "":
			json.NewEncoder(w).Encode(map[string]string{"sha": newSha})
		case strings.HasSuffix(p, "/commits/main"):
			json.NewEncoder(w).Encode(map[string]string{"sha": newSha})
		case p == fmt.Sprintf("/repos/%s/%s/zipball/%s", owner, repo, oldSha):
			w.Write(oldZip)
		case p == fmt.Sprintf("/repos/%s/%s/zipball/%s", owner, repo, newSha):
			w.Write(newZip)
		default:
			t.Fatalf("nieoczekiwane żądanie do GH: %s", p)
		}
	}
}

// TASK-12 AC1: a release newer than the sha of the installed version -> update_available
// with date and changelog; POST /api/admin/gallery/update installs the new sha and
// substitutes it in the target state of the device that had the old version.
func TestGalleryUpdatesReleaseAvailable(t *testing.T) {
	const owner, repo, oldSha, newSha = "own", "plug.koplugin", "111111111111111111111111111111111111baaa", "222222222222222222222222222222222222dead"
	oldZip := mkZip(t,
		zent{name: owner + "-" + repo + "-" + oldSha[:7] + "/_meta.lua", body: testMeta},
		zent{name: owner + "-" + repo + "-" + oldSha[:7] + "/main.lua", body: "return {}"},
	)
	// content different from oldZip (version 1.3), to get a DIFFERENT plugin sha256 -
	// otherwise AddPlugin (content addressing) would return the existing entry with the
	// old source_ref instead of creating a new one.
	newMeta := strings.Replace(testMeta, "version = 1.2,", "version = 1.3,", 1)
	newZip := mkZip(t,
		zent{name: owner + "-" + repo + "-" + newSha[:7] + "/_meta.lua", body: newMeta},
		zent{name: owner + "-" + repo + "-" + newSha[:7] + "/main.lua", body: "return {}"},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, oldSha, oldZip))
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("install: %d %v", code, out)
	}
	p, _ := out["plugin"].(map[string]any)
	oldPluginSHA := p["sha256"].(string)

	// the device has the old version assigned
	d, _, err := e.s.st.Provision("czytnik", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.st.SetDevicePlugins(d.ID, map[string]string{"plug.koplugin": oldPluginSHA}); err != nil {
		t.Fatalf("przypisanie starej wersji: %v", err)
	}

	e.gh.Config.Handler = ghUpdatesHandler(t, owner, repo, oldSha, newSha, "v1.3", oldZip, newZip)

	code, out = e.jsonDo("POST", "/api/admin/gallery/updates/check", nil)
	if code != 200 {
		t.Fatalf("updates/check: %d %v", code, out)
	}
	ups, _ := out["updates"].([]any)
	if len(ups) != 1 {
		t.Fatalf("updates = %v", out)
	}
	u := ups[0].(map[string]any)
	if u["repo"] != owner+"/"+repo || u["update_available"] != true {
		t.Fatalf("update entry: %v", u)
	}
	if u["latest_tag"] != "v1.3" || u["published_at"] == nil || u["changelog"] == "" {
		t.Errorf("brak daty/changelogu release'u: %v", u)
	}

	code, out = e.jsonDo("GET", "/api/admin/gallery/updates", nil)
	if code != 200 {
		t.Fatalf("GET updates: %d %v", code, out)
	}
	ups2, _ := out["updates"].([]any)
	if len(ups2) != 1 {
		t.Fatalf("GET updates cache: %v", out)
	}

	code, out = e.jsonDo("POST", "/api/admin/gallery/update", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("update: %d %v", code, out)
	}
	np, _ := out["plugin"].(map[string]any)
	if np["source_ref"] != owner+"/"+repo+"@"+newSha {
		t.Errorf("nowa wersja source_ref = %v", np["source_ref"])
	}
	devs, _ := out["devices"].([]any)
	if len(devs) != 1 || devs[0] != d.Name {
		t.Errorf("zmienione urządzenia = %v", out["devices"])
	}
	// the device's target state now points to the new sha
	got := e.s.st.S.Devices[d.ID].Plugins["plug.koplugin"]
	if got != np["sha256"] {
		t.Errorf("stan docelowy urządzenia nie podmieniony: %v != %v", got, np["sha256"])
	}
}

// TASK-12: a repo without releases compares the default branch commit; no
// new commit -> update_available=false.
func TestGalleryUpdatesNoReleaseComparesCommits(t *testing.T) {
	const owner, repo, sha = "noreleases", "plug.koplugin", "333333333333333333333333333333333333cafe"
	zipb := mkZip(t,
		zent{name: owner + "-" + repo + "-" + sha[:7] + "/_meta.lua", body: testMeta},
		zent{name: owner + "-" + repo + "-" + sha[:7] + "/main.lua", body: "return {}"},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, sha, zipb))
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("install: %d %v", code, out)
	}
	e.gh.Config.Handler = ghUpdatesHandler(t, owner, repo, sha, sha, "", zipb, zipb)
	code, out = e.jsonDo("POST", "/api/admin/gallery/updates/check", nil)
	if code != 200 {
		t.Fatalf("updates/check: %d %v", code, out)
	}
	ups, _ := out["updates"].([]any)
	if len(ups) != 1 {
		t.Fatalf("updates = %v", out)
	}
	u := ups[0].(map[string]any)
	if u["update_available"] != false {
		t.Errorf("update_available powinno być false: %v", u)
	}
}

// TASK-12 AC "429 readable": GitHub limit exhausted while checking
// for updates returns 429 with a readable message (like a gallery refresh).
func TestGalleryUpdatesCheckRateLimit(t *testing.T) {
	const owner, repo, sha = "limited", "plug.koplugin", "444444444444444444444444444444444444beef"
	zipb := mkZip(t,
		zent{name: owner + "-" + repo + "-" + sha[:7] + "/_meta.lua", body: testMeta},
		zent{name: owner + "-" + repo + "-" + sha[:7] + "/main.lua", body: "return {}"},
	)
	e := newGalleryEnv(t, ghInstallHandler(t, owner, repo, sha, zipb))
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("install: %d %v", code, out)
	}
	e.gh.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "9999999999")
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]string{"message": "API rate limit exceeded"})
	})
	code, out = e.jsonDo("POST", "/api/admin/gallery/updates/check", nil)
	if code != 429 {
		t.Fatalf("updates/check przy rate limit: %d %v", code, out)
	}
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "limit") {
		t.Errorf("komunikat nie wygląda na czytelny: %q", msg)
	}
}

// A large monorepo (readest/readest, ~300 MB): instead of the zipball, the commit tree
// and the plugin's own files from raw.githubusercontent.com (gallery_tree.go).
func TestGalleryInstallLargeRepoViaTree(t *testing.T) {
	const owner, repo, sha = "readest", "readest", "abcdef1234567890abcdef1234567890abcdef12"
	raw := map[string]string{
		"apps/readest.koplugin/_meta.lua":       testMeta,
		"apps/readest.koplugin/main.lua":        "return {}",
		"apps/readest.koplugin/library/a b.lua": "return 1",
	}
	var e *galleryEnv
	e = newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == fmt.Sprintf("/repos/%s/%s", owner, repo):
			json.NewEncoder(w).Encode(map[string]any{"default_branch": "main", "size": 300000})
		case strings.HasSuffix(p, "/commits/main"):
			json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case p == fmt.Sprintf("/repos/%s/%s/git/trees/%s", owner, repo, sha):
			tree := []map[string]any{
				{"path": "apps", "type": "tree", "mode": "040000"},
				{"path": "README.md", "type": "blob", "mode": "100644", "size": 10},
				{"path": "apps/web/huge.bin", "type": "blob", "mode": "100644", "size": 900 << 20},
			}
			for fp, body := range raw {
				tree = append(tree, map[string]any{"path": fp, "type": "blob", "mode": "100644", "size": len(body)})
			}
			json.NewEncoder(w).Encode(map[string]any{"tree": tree})
		case strings.HasPrefix(p, fmt.Sprintf("/raw/%s/%s/%s/", owner, repo, sha)):
			fp := strings.TrimPrefix(p, fmt.Sprintf("/raw/%s/%s/%s/", owner, repo, sha))
			body, ok := raw[fp]
			if !ok {
				t.Errorf("pobrano plik spoza wtyczki: %s", fp)
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(body))
		default:
			t.Errorf("nieoczekiwane żądanie do GH: %s", p)
			http.NotFound(w, r)
		}
	})
	e.s.gal.rawURL = e.gh.URL + "/raw"
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if code != 200 {
		t.Fatalf("install dużego repo: %d %v", code, out)
	}
	p, _ := out["plugin"].(map[string]any)
	if p["dir"] != "readest.koplugin" || p["source_ref"] != owner+"/"+repo+"@"+sha {
		t.Errorf("dir/source_ref = %v / %v", p["dir"], p["source_ref"])
	}
}

// Plugins by the koligilo author (Gallery.promoted) go in a separate "promoted" list above
// the paginated community list - regardless of stars.
func TestGalleryPromotedOwner(t *testing.T) {
	var queries []string
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/repositories"):
			q := r.URL.Query().Get("q")
			queries = append(queries, q)
			items := []map[string]any{ghSearchItem("bob", "big.koplugin", 100, "main")}
			if strings.HasPrefix(q, "user:me ") {
				items = []map[string]any{ghSearchItem("me", "mine.koplugin", 0, "main")}
			}
			json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "items": items})
		case strings.Contains(r.URL.Path, "/releases/latest"):
			w.WriteHeader(404)
		default:
			t.Fatalf("nieoczekiwane żądanie do GH: %s", r.URL.String())
		}
	})
	e.s.gal.promoted = "me"
	code, out := e.jsonDo("GET", "/api/admin/gallery", nil)
	if code != 200 {
		t.Fatalf("GET gallery: %d %v", code, out)
	}
	if len(queries) < 3 || !strings.HasPrefix(queries[0], "user:me ") {
		t.Errorf("zapytania: %q", queries)
	}
	prom, _ := out["promoted"].([]any)
	if len(prom) != 1 || prom[0].(map[string]any)["full_name"] != "me/mine.koplugin" {
		t.Fatalf("promoted = %v", out["promoted"])
	}
	repos, _ := out["repos"].([]any)
	if len(repos) != 1 || repos[0].(map[string]any)["full_name"] != "bob/big.koplugin" {
		t.Errorf("repos (bez polecanych) = %v", repos)
	}
	_, out = e.jsonDo("GET", "/api/admin/gallery?q=big", nil)
	if prom, _ := out["promoted"].([]any); len(prom) != 0 {
		t.Errorf("filtr q= nie objął polecanych: %v", prom)
	}
}

// A catalog older than galleryTTL refreshes itself (RefreshIfStale), but
// a fresh cache is left alone, and after a failure there are no retries on every GET.
func TestGalleryRefreshIfStale(t *testing.T) {
	searches := 0
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/repositories"):
			searches++
			items := []map[string]any{ghSearchItem("alice", "nowa.koplugin", 1, "main")}
			json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "items": items})
		default:
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(map[string]string{"message": "Not Found"})
		}
	})
	g := e.s.gal
	g.cache = galleryCache{UpdatedAt: time.Now().Add(-48 * time.Hour), Repos: []GalleryRepo{{Owner: "x", Repo: "stara", FullName: "x/stara"}}}

	g.RefreshIfStale()
	if searches == 0 {
		t.Fatal("przeterminowany cache nie został odświeżony")
	}
	if c := g.Cached(); len(c.Repos) != 1 || c.Repos[0].FullName != "alice/nowa.koplugin" || time.Since(c.UpdatedAt) > time.Minute {
		t.Fatalf("cache po odświeżeniu: %+v", c)
	}
	before := searches
	g.RefreshIfStale() // fresh cache - no requests
	if searches != before {
		t.Errorf("świeży cache odświeżony ponownie (%d → %d zapytań)", before, searches)
	}

	// failure: the next attempt only after galleryRetry
	g.mu.Lock()
	g.cache.UpdatedAt = time.Now().Add(-48 * time.Hour)
	g.lastTry = time.Now()
	g.mu.Unlock()
	before = searches
	g.RefreshIfStale()
	if searches != before {
		t.Errorf("próba przed upływem galleryRetry")
	}
}

// --- TASK-68.3 ---

// "owner/name" without "." and ".." segments - they end up in GitHub API paths.
func TestGalleryRepoValidation(t *testing.T) {
	for in, want := range map[string]bool{
		"alice/foo.koplugin": true, "a-b/c_d.e": true, "a/...": true, "...b/c": true,
		"../x": false, "x/..": false, "./x": false, "x/.": false, "../..": false,
		"a/b/c": false, "a": false, "": false, "a/b c": false,
	} {
		if got := validRepo(in); got != want {
			t.Errorf("validRepo(%q) = %v, chcę %v", in, got, want)
		}
	}
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("żądanie do GH przy złym repo: %s", r.URL.Path)
		w.WriteHeader(404)
	})
	for _, repo := range []string{"../x", "x/..", "./foo"} {
		if code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": repo}); code != 400 {
			t.Errorf("install %q: %d %v", repo, code, out)
		}
		if code, out := e.jsonDo("POST", "/api/admin/gallery/update", map[string]string{"repo": repo}); code != 400 {
			t.Errorf("update %q: %d %v", repo, code, out)
		}
	}
}

// ResolveSHA accepts only the full 40 hex characters - nothing that would change the path.
func TestGalleryResolveSHAStrict(t *testing.T) {
	for _, bad := range []string{"abc123", "../../x", strings.Repeat("A", 40), strings.Repeat("a", 39) + "/"} {
		e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/commits/main"):
				json.NewEncoder(w).Encode(map[string]string{"sha": bad})
			case r.URL.Path == "/repos/o/r.koplugin":
				json.NewEncoder(w).Encode(map[string]string{"default_branch": "main"})
			default:
				t.Errorf("nieoczekiwane żądanie do GH: %s", r.URL.Path)
				w.WriteHeader(404)
			}
		})
		code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": "o/r.koplugin"})
		if msg, _ := out["error"].(string); code == 200 || !strings.Contains(msg, "niepoprawny sha") {
			t.Errorf("sha %q: %d %v", bad, code, out)
		}
	}
}

// repackPlugin: symlinks rejected, file count and total size enforced during the process.
func TestRepackPluginLimits(t *testing.T) {
	const top = "o-r-1234567"
	open := func(b []byte) *zip.Reader {
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		return zr
	}
	link := mkZip(t,
		zent{name: top + "/p.koplugin/_meta.lua", body: testMeta},
		zent{name: top + "/p.koplugin/evil", body: "/etc/passwd", mode: os.ModeSymlink | 0o777},
	)
	if _, err := repackPlugin(open(link), top+"/p.koplugin", "p.koplugin"); err == nil || !strings.Contains(err.Error(), "dowiązanie") {
		t.Errorf("symlink: %v", err)
	}
	// a symlink outside the selected directory does not interfere
	if _, err := repackPlugin(open(mkZip(t,
		zent{name: top + "/p.koplugin/_meta.lua", body: testMeta},
		zent{name: top + "/docs/link", body: "x", mode: os.ModeSymlink | 0o777},
	)), top+"/p.koplugin", "p.koplugin"); err != nil {
		t.Errorf("symlink poza wtyczką: %v", err)
	}
	ents := []zent{{name: top + "/p.koplugin/_meta.lua", body: testMeta}}
	for i := 0; i < pluginMaxFiles; i++ {
		ents = append(ents, zent{name: fmt.Sprintf("%s/p.koplugin/f%d.lua", top, i)})
	}
	if _, err := repackPlugin(open(mkZip(t, ents...)), top+"/p.koplugin", "p.koplugin"); err == nil || !strings.Contains(err.Error(), "plików") {
		t.Errorf("za dużo plików: %v", err)
	}
	// Two files, each below the limit, together above it - the old code counted only a single file.
	half := strings.Repeat("\x00", pluginMaxUnpacked/2+1)
	big := mkZip(t,
		zent{name: top + "/p.koplugin/a.bin", body: half},
		zent{name: top + "/p.koplugin/b.bin", body: half},
	)
	if _, err := repackPlugin(open(big), top+"/p.koplugin", "p.koplugin"); err == nil || !strings.Contains(err.Error(), "MB") {
		t.Errorf("za duża wtyczka: %v", err)
	}
}

// Commit tree: a file from raw.githubusercontent.com cannot be larger than the tree announces.
func TestGalleryTreeRawSizeChecked(t *testing.T) {
	const owner, repo, sha = "big", "mono", "abcdef1234567890abcdef1234567890abcdef12"
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == "/repos/big/mono":
			json.NewEncoder(w).Encode(map[string]any{"default_branch": "main", "size": 300000})
		case strings.HasSuffix(p, "/commits/main"):
			json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case strings.HasSuffix(p, "/git/trees/"+sha):
			json.NewEncoder(w).Encode(map[string]any{"tree": []map[string]any{
				{"path": "x.koplugin/_meta.lua", "type": "blob", "mode": "100644", "size": len(testMeta)},
				{"path": "x.koplugin/main.lua", "type": "blob", "mode": "100644", "size": 3},
			}})
		case strings.HasSuffix(p, "/x.koplugin/_meta.lua"):
			w.Write([]byte(testMeta))
		case strings.HasSuffix(p, "/x.koplugin/main.lua"):
			w.Write([]byte(strings.Repeat("x", 4096))) // more than the 3 bytes from the tree
		default:
			t.Errorf("nieoczekiwane żądanie do GH: %s", p)
			w.WriteHeader(404)
		}
	})
	e.s.gal.rawURL = e.gh.URL + "/raw"
	code, out := e.jsonDo("POST", "/api/admin/gallery/install", map[string]string{"repo": owner + "/" + repo})
	if msg, _ := out["error"].(string); code == 200 || !strings.Contains(msg, "zapowiada") {
		t.Errorf("za duży plik z raw: %d %v", code, out)
	}
}
