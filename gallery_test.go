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

// galleryEnv: serwer koligilo + podstawiony fake GitHub (httptest.Server) w
// polu Gallery.baseURL, żeby testy nie dotykały sieci.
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

// ghSearchItem — pomocniczy budowniczy wpisu wyszukiwania GitHuba w testach.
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

// TASK-9 AC1: GET /api/admin/gallery zwraca wyniki z cache (z auto-odświeżeniem,
// gdy cache jest jeszcze pusty), posortowane malejąco po gwiazdkach.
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
	// Drugi GET czyta już tylko z cache — nie odpytuje GH ponownie
	// (handler zwróciłby t.Fatal przy nieoczekiwanym żądaniu, jeśli by trafiło).
	code, out = e.jsonDo("GET", "/api/admin/gallery?q=small", nil)
	if code != 200 {
		t.Fatalf("GET gallery q=: %d %v", code, out)
	}
	repos, _ = out["repos"].([]any)
	if len(repos) != 1 || repos[0].(map[string]any)["full_name"] != "alice/small.koplugin" {
		t.Errorf("filtr q=: %v", out)
	}
}

// TASK-9 AC4: bez tokena, przy wyczerpanym limicie GitHub API, odświeżenie
// zwraca 429 z czytelnym komunikatem po polsku zawierającym godzinę resetu.
func TestGalleryRefreshRateLimit(t *testing.T) {
	e := newGalleryEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "9999999999") // daleka przyszłość, stabilne w testach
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

// ghInstallHandler: fake GitHub obsługujący ścieżkę instalacji (commits,
// zipball) dla jednego repo z zadaną zawartością zipballa.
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

// TASK-9 AC2 + AC3: instalacja z galerii repozytorium typu monorepo (KoInsight),
// gdzie *.koplugin leży głębiej niż korzeń, tworzy wpis w magazynie z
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

// TASK-9 AC3: repozytorium, w którym samo repo (nazwa kończąca się na
// .koplugin) jest wtyczką — _meta.lua w korzeniu zipballa.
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

// Repo będące wtyczką w korzeniu, ale bez .koplugin w nazwie (np. koreader-tailscale,
// gdzie katalog tailscale.koplugin powstaje dopiero w paczce z wydania): serwer nie
// zgaduje nazwy, tylko prosi o "dir" i podaje podpowiedź; podana nazwa jest walidowana.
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
	// z .koplugin i bez, wielkość liter przyrostka nie gra roli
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
	// "dir" liczy się tylko dla _meta.lua w korzeniu repo bez .koplugin w nazwie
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

// TASK-9 AC3: dwaj kandydaci *.koplugin → 400 z listą, potem instalacja z
// jawnie podanym "path" rozstrzyga.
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

// ghUpdatesHandler: fake GitHub obsługujący zarówno instalację (task-9) jak i
// sprawdzanie/aplikowanie aktualizacji (task-12) dla jednego repo.
// releaseTag == "" → repo bez release'ów (porównanie po commitach gałęzi).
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

// TASK-12 AC1: release nowszy niż sha zainstalowanej wersji → update_available
// z datą i changelogiem; POST /api/admin/gallery/update instaluje nowy sha i
// podmienia go w stanie docelowym urządzenia, które miało starą wersję.
func TestGalleryUpdatesReleaseAvailable(t *testing.T) {
	const owner, repo, oldSha, newSha = "own", "plug.koplugin", "111111111111111111111111111111111111baaa", "222222222222222222222222222222222222dead"
	oldZip := mkZip(t,
		zent{name: owner + "-" + repo + "-" + oldSha[:7] + "/_meta.lua", body: testMeta},
		zent{name: owner + "-" + repo + "-" + oldSha[:7] + "/main.lua", body: "return {}"},
	)
	// treść inna niż oldZip (wersja 1.3), żeby dostać INNY sha256 wtyczki —
	// inaczej AddPlugin (adresowanie treścią) zwróciłoby istniejący wpis ze
	// starym source_ref zamiast utworzyć nowy.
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

	// urządzenie ma przypisaną starą wersję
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
	// stan docelowy urządzenia wskazuje teraz nowy sha
	got := e.s.st.S.Devices[d.ID].Plugins["plug.koplugin"]
	if got != np["sha256"] {
		t.Errorf("stan docelowy urządzenia nie podmieniony: %v != %v", got, np["sha256"])
	}
}

// TASK-12: repo bez release'ów porównuje commit domyślnej gałęzi; brak
// nowego commita → update_available=false.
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

// TASK-12 AC "429 czytelnie": limit GitHuba wyczerpany podczas sprawdzania
// aktualizacji zwraca 429 z czytelnym komunikatem (jak refresh galerii).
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

// Duże monorepo (readest/readest, ~300 MB): zamiast zipballa drzewo commita
// i pliki samej wtyczki z raw.githubusercontent.com (gallery_tree.go).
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

// Wtyczki autora koligilo (Gallery.promoted) idą osobną listą "promoted" nad
// stronicowaną listą społeczności — niezależnie od gwiazdek.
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

// Katalog starszy niż galleryTTL odświeża się sam (RefreshIfStale), ale
// świeży cache zostaje w spokoju, a po porażce nie ma ponowień przy każdym GET.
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
	g.RefreshIfStale() // świeży cache — bez zapytań
	if searches != before {
		t.Errorf("świeży cache odświeżony ponownie (%d → %d zapytań)", before, searches)
	}

	// porażka: kolejna próba dopiero po galleryRetry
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

// "owner/nazwa" bez segmentów "." i ".." — trafiają do ścieżek API GitHuba.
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

// ResolveSHA przyjmuje tylko pełne 40 znaków szesnastkowych — nic, co zmieniłoby ścieżkę.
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

// repackPlugin: dowiązania odrzucone, liczba plików i łączny rozmiar pilnowane w trakcie.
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
	// dowiązanie poza wybranym katalogiem nie przeszkadza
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
	// Dwa pliki, każdy poniżej limitu, razem ponad — stary kod liczył tylko pojedynczy plik.
	half := strings.Repeat("\x00", pluginMaxUnpacked/2+1)
	big := mkZip(t,
		zent{name: top + "/p.koplugin/a.bin", body: half},
		zent{name: top + "/p.koplugin/b.bin", body: half},
	)
	if _, err := repackPlugin(open(big), top+"/p.koplugin", "p.koplugin"); err == nil || !strings.Contains(err.Error(), "MB") {
		t.Errorf("za duża wtyczka: %v", err)
	}
}

// Drzewo commita: plik z raw.githubusercontent.com nie może być większy, niż zapowiada drzewo.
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
			w.Write([]byte(strings.Repeat("x", 4096))) // więcej niż 3 bajty z drzewa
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
