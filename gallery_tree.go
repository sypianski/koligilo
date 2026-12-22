package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

// Large repositories (an app monorepo with the plugin in a subdirectory, e.g.
// readest/readest -> apps/readest.koplugin) have zipballs of several hundred MB --
// above galleryMaxZip. For those, instead of the zipball we fetch the commit tree
// (one API request) and only the files of the chosen *.koplugin directory
// from raw.githubusercontent.com (no API limit). The result is a synthetic ZIP
// with the same layout as the zipball ("owner-repo-sha7/..."), so it goes on
// through packGalleryPlugin and NormalizePluginZip with no exceptions.

const (
	ghDefaultRaw        = "https://raw.githubusercontent.com"
	galleryTreeRepoKB   = 20 << 10 // repo larger than 20 MB -> tree instead of zipball
	galleryTreeParallel = 8
)

type ghTree struct {
	Truncated bool `json:"truncated"`
	Tree      []struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
		Type string `json:"type"`
		Size int64  `json:"size"`
	} `json:"tree"`
}

// fetchRepoZip returns the repository archive pinned to sha: a plain zipball
// for small repos, and for large ones a synthetic ZIP with only the plugin.
func (g *Gallery) fetchRepoZip(owner, repo, sha, wantPath string) ([]byte, error) {
	var info struct {
		Size int64 `json:"size"` // KB
	}
	if _, err := g.doGet(fmt.Sprintf("/repos/%s/%s", owner, repo), &info); err == nil && info.Size > galleryTreeRepoKB {
		return g.pluginZipFromTree(owner, repo, sha, wantPath)
	}
	return g.downloadZipball(owner, repo, sha)
}

func (g *Gallery) pluginZipFromTree(owner, repo, sha, wantPath string) ([]byte, error) {
	var t ghTree
	if _, err := g.doGet(fmt.Sprintf("/repos/%s/%s/git/trees/%s?recursive=1", owner, repo, sha), &t); err != nil {
		return nil, err
	}
	if t.Truncated {
		return nil, fmt.Errorf("repozytorium %s/%s jest za duże nawet na listę plików GitHuba", owner, repo)
	}
	// Candidates as in findKopluginCandidates: a *.koplugin directory with _meta.lua
	// or _meta.lua in the root ("").
	var cands []string
	for _, e := range t.Tree {
		if e.Type != "blob" || path.Base(e.Path) != "_meta.lua" {
			continue
		}
		if dir := path.Dir(e.Path); dir == "." {
			cands = append(cands, "")
		} else if strings.HasSuffix(dir, ".koplugin") {
			cands = append(cands, dir)
		}
	}
	chosen, ok := "", false
	if len(cands) == 1 {
		chosen, ok = cands[0], true
	} else {
		want := strings.Trim(strings.TrimSpace(wantPath), "/")
		for _, c := range cands {
			if c == want {
				chosen, ok = c, true
			}
		}
	}

	type file struct {
		path string
		size int64 // blob size per the tree -- the download must not exceed it
		data []byte
	}
	var files []*file
	var total int64
	for _, e := range t.Tree {
		inChosen := ok && (chosen == "" || strings.HasPrefix(e.Path, chosen+"/"))
		switch {
		case e.Type == "commit" && inChosen:
			return nil, fmt.Errorf("wtyczka zawiera submoduł git (%s) — nie da się jej zainstalować z galerii", e.Path)
		case e.Type != "blob":
			continue
		case e.Mode == "120000" && inChosen:
			return nil, fmt.Errorf("wtyczka zawiera dowiązanie symboliczne (%s)", e.Path)
		case inChosen:
			if e.Size < 0 || e.Size > pluginMaxUnpacked-total {
				return nil, fmt.Errorf("wtyczka większa niż %d MB", pluginMaxUnpacked>>20)
			}
			total += e.Size
			files = append(files, &file{path: e.Path, size: e.Size})
		case path.Base(e.Path) == "_meta.lua" && (path.Dir(e.Path) == "." || strings.HasSuffix(path.Dir(e.Path), ".koplugin")):
			// Remaining candidates: the name alone is enough for packGalleryPlugin
			// to return the same candidates list as with a zipball.
			files = append(files, &file{path: e.Path, data: []byte{}})
		default:
			continue
		}
		if len(files) > pluginMaxFiles {
			return nil, fmt.Errorf("wtyczka ma więcej niż %d plików", pluginMaxFiles)
		}
	}

	// Downloads in parallel; the first error aborts everything.
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		sem      = make(chan struct{}, galleryTreeParallel)
	)
	for _, f := range files {
		if f.data != nil {
			continue
		}
		wg.Add(1)
		go func(f *file) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// Each file at most as much as the tree announces (the sum is checked above),
			// so in total we will not download more than pluginMaxUnpacked.
			data, err := g.rawFile(owner, repo, sha, f.path, f.size)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			f.data = data
		}(f)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	top := owner + "-" + repo + "-" + sha[:min(7, len(sha))]
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: top + "/" + f.path, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rawFile downloads one file; max is the blob size from the tree (more = error).
func (g *Gallery) rawFile(owner, repo, sha, p string, max int64) ([]byte, error) {
	base := g.rawURL
	if base == "" {
		base = ghDefaultRaw
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/%s/%s/%s/%s", base, owner, repo, sha, strings.Join(segs, "/")), nil)
	if err != nil {
		return nil, err
	}
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := g.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pobieranie %s nie powiodło się: %w", p, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub zwrócił %s przy pobieraniu %s", resp.Status, p)
	}
	max = min(max, pluginMaxUnpacked)
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("plik %s jest większy, niż zapowiada lista plików GitHuba", p)
	}
	return data, nil
}
