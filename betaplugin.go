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

// Wtyczka beta dla czytników (TASK-98).
//
// Czytnik może wybrać kanał beta w swoim menu (zgoda tylko na czytniku, jak PC-004/PC-019) i zgłasza to
// serwerowi parametrem `update_channel=beta`. Serwer, który sam jest wydaniem stabilnym, nie ma betaplugin
// w binarce, więc pobiera go z GitHuba: ten sam stały adres wydań, te same hosty i ta sama kontrola adresu
// co aktualizacja aplikacji (Updater), plik `koligilo.koplugin.zip` z najnowszego wydania (z betami),
// suma sha256 z wydania (pole digest albo SHA256SUMS; bez sumy plik jest odrzucany — to kod, więc bez
// wyjątku „pobierz bez weryfikacji”), rozmiar do 2 MB i walidacja zawartości ZIP-a. Dopiero potem
// serwer podaje go czytnikowi pod /koligilo.koplugin.beta.zip. Instalację nadal potwierdza wyłącznie czytnik,
// w oknie z numerami wersji, a przed podmianą sprawdza sumę i strukturę po swojej stronie.

const (
	betaAsset   = "koligilo.koplugin.zip"
	betaZipPath = "/koligilo.koplugin.beta.zip"
	betaMaxZip  = 2 << 20  // jak Sync.SELF_MAX_ZIP we wtyczce
	betaMaxUnz  = 16 << 20 // limit rozpakowania (wtyczka waży kilkaset KB)
	betaMaxFile = 400
	betaPokeGap = time.Minute      // nie częściej niż co tyle uruchamiamy sprawdzanie
	betaWait    = 6 * time.Second  // tyle czeka pierwsza synchronizacja, gdy serwer nie ma jeszcze bety
	betaRunMax  = 10 * time.Minute // zabezpieczenie: pobieranie nie trwa dłużej
)

var errBetaZip = errors.New("plik wtyczki z wydania ma nieoczekiwaną zawartość")

type betaPlugin struct {
	dir func() (string, error) // <dane>/selfupdate
	up  *Updater               // klient wydań na kanale beta

	mu        sync.Mutex
	zip       []byte
	sha       string
	version   string
	checkedAt time.Time
	lastErr   string
	lastPoke  time.Time
	running   chan struct{} // zamykany po zakończeniu trwającego sprawdzania; nil = nic nie trwa
}

// newBetaPlugin: katalog roboczy to <dane>/selfupdate; ostatnio pobrany plik (jeśli jest i jest poprawny)
// wraca z dysku, żeby restart serwera nie czekał na GitHub.
func newBetaPlugin(dataDir string) *betaPlugin {
	up := NewUpdater()
	up.managed = "" // serwer nie zna Sparkle; beta wtyczki nie zależy od aplikacji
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

// betaStatus: to, co widzi panel (stan serwera, nie czytnika).
type betaStatus struct {
	Version   string `json:"version,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Status: nil, gdy serwer nigdy nie próbował pobrać bety (żaden czytnik jej nie chciał).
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

// Info to wskazanie dla czytnika w formacie `self_update` (jak selfUpdateInfo), nil gdy beta nie jest pobrana.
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

// Poke uruchamia w tle sprawdzenie nowej bety (najwyżej raz na betaPokeGap, jedno naraz; samo
// sprawdzanie wydań ma jeszcze własny cache Updatera: 6 h, po błędzie 30 min). Zwraca kanał, który
// zamyka się po zakończeniu trwającego sprawdzania (nil, gdy nic nie trwa).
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

// WaitFirst: pierwsza prośba o betę czeka chwilę na pierwsze pobranie (potem synchronizacje nie czekają).
func (bp *betaPlugin) WaitFirst(done <-chan struct{}) {
	if bp == nil || done == nil || bp.Info() != nil {
		return
	}
	select {
	case <-done:
	case <-time.After(betaWait):
	}
}

// refresh: jedno sprawdzenie i ewentualne pobranie. Błędy zostają w stanie (panel je pokazuje),
// a poprzednia, poprawna beta dalej jest podawana.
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
	// nie cofamy się do starszej wersji niż ta, którą już mamy (np. GitHub chwilowo bez najnowszego wydania)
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
	// to kod uruchamiany na czytniku: bez sumy z wydania nie pobieramy (żadnego „bez weryfikacji”)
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
	// zostaje tylko ta wersja
	if dir, derr := bp.dir(); derr == nil {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			if n := e.Name(); n != saveAs && strings.HasPrefix(n, "koligilo.koplugin-") {
				os.Remove(filepath.Join(dir, n))
			}
		}
	}
}

// checkPluginZip: ZIP z jednym katalogiem koligilo.koplugin, kompletem plików wtyczki i wersją z _meta.lua
// równą wersji wydania. Odrzuca zip-slip, dowiązania, ścieżki bezwzględne i bomby rozpakowania.
// Czytnik robi te kontrole jeszcze raz po swojej stronie (Sync.selfUpdateInfo i instalator).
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

// selfUpdateFor wybiera wskazanie dla czytnika wg jego kanału.
//   - kanał stabilny: wyłącznie wtyczka z binarki serwera; jeśli sama jest betą (serwer w wersji beta),
//     czytnik na stabilnym nie dostaje nic — jego wybór ma być uszanowany;
//   - kanał beta: nowsza z dwóch — wbudowanej i pobranej z wydań (przy remisie wbudowana).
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
