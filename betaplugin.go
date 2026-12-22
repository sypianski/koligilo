package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Beta plugin for readers (TASK-98).
//
// A reader can choose the beta channel in its menu (consent only on the reader, like PC-004/PC-019) and reports this to the
// server with the parameter `update_channel=beta`. A server that is itself a stable release has no beta plugin
// in its binary, so it fetches it from GitHub: the same fixed release address, the same hosts and the same address check
// as the app update (Updater), the file `koligilo.koplugin.zip` from the latest release (including betas),
// the sha256 sum from the release (the digest field or SHA256SUMS; without a sum the file is rejected -- it is code, so no
// "download without verification" exception), size up to 2 MB and validation of the ZIP contents. Only then
// does the server serve it to the reader at /koligilo.koplugin.beta.zip. The installation is still confirmed solely by the reader,
// in a window with version numbers, and before replacing it checks the sum and structure on its own side.

const (
	betaAsset   = "koligilo.koplugin.zip"
	betaZipPath = "/koligilo.koplugin.beta.zip"
	betaMaxZip  = 2 << 20  // as Sync.SELF_MAX_ZIP in the plugin
	betaMaxUnz  = 16 << 20 // unpack limit (the plugin weighs a few hundred KB)
	betaMaxFile = 400
	betaPokeGap = time.Minute      // we start a check no more often than this
	betaWait    = 6 * time.Second  // how long the first sync waits when the server does not yet have a beta
	betaRunMax  = 10 * time.Minute // safeguard: a download does not last longer
)

var errBetaZip = errors.New("plik wtyczki z wydania ma nieoczekiwaną zawartość")

type betaPlugin struct {
	dir func() (string, error) // <data>/selfupdate
	up  *Updater               // release client on the beta channel

	mu        sync.Mutex
	zip       []byte
	sha       string
	version   string
	checkedAt time.Time
	lastErr   string
	lastPoke  time.Time
	running   chan struct{} // closed when the running check finishes; nil = nothing running
}

// newBetaPlugin: the working directory is <data>/selfupdate; the last downloaded file (if present and valid)
// comes back from disk, so a server restart does not wait for GitHub.
func newBetaPlugin(dataDir string) *betaPlugin {
	up := NewUpdater()
	up.managed = "" // the server does not know Sparkle; the plugin beta does not depend on the app
	up.channel = ChannelBeta
	bp := &betaPlugin{up: up}
	dir := filepath.Join(dataDir, "selfupdate")
	bp.dir = func() (string, error) { return dir, os.MkdirAll(dir, 0o755) }
	up.dirFn = bp.dir
	bp.loadDisk(dir)
	return bp
}

func (bp *betaPlugin) loadDisk(dir string) {
	ents, _ := os.ReadDir(dir)
	best := ""
	var bestB []byte
	for _, e := range ents {
		n := e.Name()
		ver, ok := strings.CutPrefix(n, "koligilo.koplugin-")
		if !ok || !strings.HasSuffix(ver, ".zip") {
			continue
		}
		ver = strings.TrimSuffix(ver, ".zip")
		if _, ok := updParseVersion(ver); !ok {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || len(b) > betaMaxZip || checkPluginZip(b, ver) != nil {
			continue
		}
		if best == "" || versionNewer(ver, best) {
			best, bestB = ver, b
		}
	}
	if best != "" {
		sum := sha256.Sum256(bestB)
		bp.zip, bp.sha, bp.version = bestB, hex.EncodeToString(sum[:]), best
	}
}

// betaStatus: what the panel sees (the server's state, not the reader's).
type betaStatus struct {
	Version   string `json:"version,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Status: nil when the server never tried to fetch the beta (no reader wanted it).
func (bp *betaPlugin) Status() *betaStatus {
	if bp == nil {
		return nil
	}
	bp.mu.Lock()
	defer bp.mu.Unlock()
	if bp.version == "" && bp.lastErr == "" && bp.checkedAt.IsZero() {
		return nil
	}
	st := &betaStatus{Version: bp.version, Error: bp.lastErr}
	if !bp.checkedAt.IsZero() {
		st.CheckedAt = bp.checkedAt.UTC().Format(time.RFC3339)
	}
	return st
}

// Info is the pointer for the reader in the `self_update` format (like selfUpdateInfo), nil when the beta is not downloaded.
func (bp *betaPlugin) Info() map[string]any {
	if bp == nil {
		return nil
	}
	bp.mu.Lock()
	defer bp.mu.Unlock()
	if bp.version == "" {
		return nil
	}
	return map[string]any{"version": bp.version, "sha256": bp.sha, "size": len(bp.zip), "url": betaZipPath}
}

func (bp *betaPlugin) bytes() []byte {
	if bp == nil {
		return nil
	}
	bp.mu.Lock()
	defer bp.mu.Unlock()
	return bp.zip
}

// Poke starts a check for a new beta in the background (at most once per betaPokeGap, one at a time; the
// release check itself also has the Updater's own cache: 6 h, 30 min after an error). Returns a channel that
// closes when the running check finishes (nil when nothing is running).
func (bp *betaPlugin) Poke() <-chan struct{} {
	if bp == nil {
		return nil
	}
	bp.mu.Lock()
	defer bp.mu.Unlock()
	if bp.running != nil {
		return bp.running
	}
	if !bp.lastPoke.IsZero() && time.Since(bp.lastPoke) < betaPokeGap {
		return nil
	}
	bp.lastPoke = time.Now()
	done := make(chan struct{})
	bp.running = done
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), betaRunMax)
		defer cancel()
		bp.refresh(ctx)
		bp.mu.Lock()
		bp.running = nil
		bp.mu.Unlock()
		close(done)
	}()
	return done
}

// WaitFirst: the first request for the beta waits briefly for the first download (later syncs do not wait).
func (bp *betaPlugin) WaitFirst(done <-chan struct{}) {
	if bp == nil || done == nil || bp.Info() != nil {
		return
	}
	select {
	case <-done:
	case <-time.After(betaWait):
	}
}

// refresh: one check and possibly a download. Errors stay in the state (the panel shows them),
// and the previous valid beta keeps being served.
func (bp *betaPlugin) refresh(ctx context.Context) {
	fail := func(err error) {
		bp.mu.Lock()
		bp.lastErr = err.Error()
		bp.checkedAt = time.Now()
		bp.mu.Unlock()
	}
	rel, _, err := bp.up.Check(ctx, false)
	if err != nil {
		fail(err)
		return
	}
	if rel == nil {
		return
	}
	bp.mu.Lock()
	have := bp.version
	bp.mu.Unlock()
	if have == rel.Version {
		bp.mu.Lock()
		bp.lastErr, bp.checkedAt = "", time.Now()
		bp.mu.Unlock()
		return
	}
	// we do not go back to an older version than the one we already have (e.g. GitHub briefly lacking the latest release)
	if have != "" && !versionNewer(rel.Version, have) {
		return
	}
	asset, ok := rel.Assets[betaAsset]
	if !ok {
		fail(fmt.Errorf("wydanie %s nie zawiera pliku wtyczki (%s)", rel.Version, betaAsset))
		return
	}
	if asset.Size <= 0 || asset.Size > betaMaxZip {
		fail(errBetaZip)
		return
	}
	// this is code that runs on the reader: without a sum from the release we do not download (no "without verification")
	want, err := bp.up.wantSum(ctx, *rel, asset)
	if err != nil {
		fail(err)
		return
	}
	if want == "" {
		fail(errUpdNoSum)
		return
	}
	saveAs := "koligilo.koplugin-" + rel.Version + ".zip"
	file, err := bp.up.download(ctx, *rel, asset, saveAs)
	if err != nil {
		fail(err)
		return
	}
	b, err := os.ReadFile(file)
	if err != nil || len(b) > betaMaxZip {
		os.Remove(file)
		fail(errBetaZip)
		return
	}
	sum := sha256.Sum256(b)
	got := hex.EncodeToString(sum[:])
	if got != want {
		os.Remove(file)
		fail(errUpdSumBad)
		return
	}
	if err := checkPluginZip(b, rel.Version); err != nil {
		os.Remove(file)
		fail(err)
		return
	}
	bp.mu.Lock()
	bp.zip, bp.sha, bp.version = b, got, rel.Version
	bp.lastErr, bp.checkedAt = "", time.Now()
	bp.mu.Unlock()
	// only this version stays
	if dir, derr := bp.dir(); derr == nil {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if n := e.Name(); n != saveAs && strings.HasPrefix(n, "koligilo.koplugin-") {
				os.Remove(filepath.Join(dir, n))
			}
		}
	}
}

// checkPluginZip: a ZIP with one koligilo.koplugin directory, the complete set of plugin files and the version from _meta.lua
// equal to the release version. Rejects zip-slip, symlinks, absolute paths and decompression bombs.
// The reader repeats these checks on its own side (Sync.selfUpdateInfo and the installer).
func checkPluginZip(b []byte, wantVersion string) error {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) == 0 || len(zr.File) > betaMaxFile {
		return errBetaZip
	}
	need := map[string]bool{"koligilo.koplugin/main.lua": false, "koligilo.koplugin/_meta.lua": false, "koligilo.koplugin/sync.lua": false}
	var total uint64
	meta := ""
	for _, f := range zr.File {
		name := f.Name
		clean := path.Clean(name)
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") ||
			f.Mode()&os.ModeSymlink != 0 || (clean != "koligilo.koplugin" && !strings.HasPrefix(clean, "koligilo.koplugin/")) {
			return errBetaZip
		}
		if total += f.UncompressedSize64; total > betaMaxUnz {
			return errBetaZip
		}
		if _, ok := need[clean]; ok {
			need[clean] = true
			if clean == "koligilo.koplugin/_meta.lua" {
				rc, err := f.Open()
				if err != nil {
					return errBetaZip
				}
				raw, err := io.ReadAll(io.LimitReader(rc, 65536))
				rc.Close()
				if err != nil {
					return errBetaZip
				}
				meta = string(raw)
			}
		}
	}
	for _, ok := range need {
		if !ok {
			return errBetaZip
		}
	}
	if parsePluginMeta(meta).Version != wantVersion {
		return errBetaZip
	}
	return nil
}

// selfUpdateFor picks the pointer for a reader according to its channel.
//   - stable channel: only the plugin from the server binary; if that is itself a beta (a beta-version server),
//     a reader on stable gets nothing -- its choice is to be respected;
//   - beta channel: the newer of the two -- the built-in one and the one downloaded from releases (built-in on a tie).
func (s *Server) selfUpdateFor(beta bool) map[string]any {
	emb := selfUpdateInfo()
	embVer, _ := emb["version"].(string)
	if !beta {
		if emb != nil && updIsBetaVersion(embVer) {
			return nil
		}
		return emb
	}
	if b := s.beta.Info(); b != nil {
		if bv, _ := b["version"].(string); emb == nil || versionNewer(bv, embVer) {
			return b
		}
	}
	return emb
}

func (s *Server) serveBetaZip(w http.ResponseWriter, r *http.Request) {
	b := s.beta.bytes()
	if b == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="koligilo.koplugin-beta.zip"`)
	w.Write(b)
}
