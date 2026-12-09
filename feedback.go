package main

// Formularz uwag w aplikacji (TASK-93; skill fidbek-wdroz, kontrakt ~/konfig/dev/feedback/kontrakt.md).
//
// Panel nie wysyła zgłoszenia sam: fidbekilo wpuszcza CORS tylko z sypian.ski, a poza tym wymaga
// proof-of-work. Robi to proces koligilo na komputerze (trasa tylko w panelu za guard(), jak
// aktualizacje): pobiera wyzwanie, liczy SHA-256 i wysyła zgłoszenie na STAŁY adres
// https://sypian.ski/fidbek/api (adresu nie da się podać z panelu, więc to nie jest otwarte proxy).
// Połączenia przechodzą dictDialPolicy (tylko publiczny internet), bez proxy z otoczenia i bez
// przekierowań. Wysyłka zawsze wynika z kliknięcia „Wyślij”; nic nie idzie w tle.
//
// Prywatność: do zgłoszenia trafia wyłącznie to, co użytkownik widzi w formularzu — treść, rodzaj,
// opcjonalny kontakt oraz (za zgodą) wersja aplikacji, system (nazwa i architektura, bez wersji
// systemu, modelu i nazw) i nazwa widoku panelu. Zgłoszenie publiczne to publiczne issue na GitHubie.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	fbBase       = "https://sypian.ski/fidbek/api"
	fbApp        = "koligilo" // klucz w routes.json fidbekilo
	fbMinText    = 3
	fbMaxText    = 4000
	fbMaxContact = 200
	fbMaxBits    = 26 // fidbekilo żąda dziś 18; wyżej uznajemy odpowiedź za podejrzaną
	fbTimeout    = 45 * time.Second
	fbGitHubURL  = "https://github.com/sypianski/"
)

var fbViewRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_./-]{0,63}$`)

// fbError niesie kod HTTP odpowiedzi panelowi; Error() to polski komunikat (tłumaczony w writeJSON).
type fbError struct {
	status int
	msg    string
}

func (e *fbError) Error() string { return e.msg }

var (
	errFbText     = &fbError{400, "napisz, co się stało albo co zmienić (co najmniej 3 znaki)"}
	errFbTooLong  = &fbError{400, "uwaga jest za długa (najwyżej 4000 znaków)"}
	errFbKind     = &fbError{400, "nieznany rodzaj uwagi"}
	errFbContact  = &fbError{400, "kontakt jest za długi (najwyżej 200 znaków)"}
	errFbBusy     = &fbError{429, "poprzednia uwaga jeszcze się wysyła"}
	errFbLimit    = &fbError{429, "z tego adresu wysłano już zbyt wiele uwag — spróbuj później"}
	errFbNet      = &fbError{502, "nie udało się połączyć z serwerem uwag (sypian.ski) — sprawdź połączenie z internetem"}
	errFbProto    = &fbError{502, "serwer uwag odpowiedział nieoczekiwanie"}
	errFbCaptcha  = &fbError{502, "serwer uwag nie przyjął potwierdzenia — spróbuj jeszcze raz"}
	errFbTooLarge = &fbError{413, "uwaga jest za duża, żeby ją wysłać — skróć ją"}
)

func errFbRejected(code int) *fbError {
	return &fbError{502, fmt.Sprintf("serwer uwag odrzucił zgłoszenie (HTTP %d)", code)}
}

// Feedback wysyła uwagi do fidbekilo. Pola poza mu służą testom.
type Feedback struct {
	base    string
	policy  dialPolicy
	version string
	goos    string
	goarch  string
	mu      sync.Mutex // jedna wysyłka naraz (PoW to praca procesora, a serwer i tak ma limity)
}

func NewFeedback() *Feedback {
	return &Feedback{base: fbBase, policy: dictDialPolicy, version: Version, goos: goosNow, goarch: goarchNow}
}

// fbInput to to, co przychodzi z formularza w panelu.
type fbInput struct {
	Kind    string `json:"kind"`    // blad | pomysl | inne
	Text    string `json:"text"`    // 3–4000 znaków
	Contact string `json:"contact"` // opcjonalny; nigdy do treści publicznego issue (to robi fidbekilo)
	Private bool   `json:"private"` // true: tylko do autora, bez publicznego issue
	Diag    bool   `json:"diag"`    // dołącz wersję aplikacji, system i nazwę widoku
	View    string `json:"view"`    // id widoku panelu (np. "urzadzenia"); tylko razem z Diag
	Lang    string `json:"-"`       // język panelu (pl|en), z nagłówka X-Koligilo-Lang
}

type fbResult struct {
	OK      bool   `json:"ok"`
	Private bool   `json:"private"`
	URL     string `json:"url,omitempty"` // adres publicznego issue (tylko github.com/sypianski/…)
}

// osLabel: nazwa systemu i architektura, bez wersji systemu (nie identyfikuje użytkownika).
func (f *Feedback) osLabel() string {
	name := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[f.goos]
	if name == "" {
		name = f.goos
	}
	return name + " " + f.goarch
}

// report składa treść zgłoszenia wg kontraktu (bez pow).
func (f *Feedback) report(in fbInput) (map[string]any, error) {
	text := strings.TrimSpace(in.Text)
	switch n := utf8.RuneCountInString(text); {
	case n < fbMinText:
		return nil, errFbText
	case n > fbMaxText:
		return nil, errFbTooLong
	}
	kind := in.Kind
	if kind == "" {
		kind = "inne"
	}
	if kind != "blad" && kind != "pomysl" && kind != "inne" {
		return nil, errFbKind
	}
	contact := strings.TrimSpace(in.Contact)
	if utf8.RuneCountInString(contact) > fbMaxContact || strings.ContainsAny(contact, "\r\n\x00") {
		return nil, errFbContact
	}
	lang := "pl"
	if in.Lang == "en" {
		lang = "en"
	}
	r := map[string]any{
		"app": fbApp, "kind": kind, "text": text, "lang": lang,
		"private": in.Private, "website": "",
	}
	if contact != "" {
		r["contact"] = contact
	}
	if in.Diag {
		ctx := map[string]string{"version": f.version, "os": f.osLabel()}
		if in.View != "" && fbViewRe.MatchString(in.View) {
			ctx["element"] = "panel/" + in.View
		}
		r["context"] = ctx
	}
	return r, nil
}

func (f *Feedback) client() *http.Client {
	tr := &http.Transport{
		DialContext:           f.policy.dialer(15 * time.Second).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DisableCompression:    true,
		DisableKeepAlives:     true,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   fbTimeout,
		// Przekierowanie nie jest „sukcesem”: treść zgłoszenia nie ma iść pod inny adres.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Send wysyła zgłoszenie: wyzwanie → PoW → POST /uwagi.
func (f *Feedback) Send(ctx context.Context, in fbInput) (fbResult, error) {
	rep, err := f.report(in)
	if err != nil {
		return fbResult{}, err
	}
	if !f.mu.TryLock() {
		return fbResult{}, errFbBusy
	}
	defer f.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, fbTimeout)
	defer cancel()
	cl := f.client()

	var ch struct {
		Challenge  string `json:"challenge"`
		Difficulty int    `json:"difficulty"`
	}
	code, body, err := f.do(ctx, cl, "GET", "/challenge", nil)
	if err != nil {
		return fbResult{}, err
	}
	if code == 429 {
		return fbResult{}, errFbLimit
	}
	if code != 200 || json.Unmarshal(body, &ch) != nil || !fbChallengeOK(ch.Challenge) || ch.Difficulty < 1 || ch.Difficulty > fbMaxBits {
		return fbResult{}, errFbProto
	}
	counter, err := solvePoW(ctx, ch.Challenge, ch.Difficulty)
	if err != nil {
		return fbResult{}, errFbNet
	}
	rep["pow"] = map[string]any{"challenge": ch.Challenge, "counter": counter}

	payload, _ := json.Marshal(rep)
	code, body, err = f.do(ctx, cl, "POST", "/uwagi", payload)
	if err != nil {
		return fbResult{}, err
	}
	switch {
	case code == 201:
	case code == 429:
		return fbResult{}, errFbLimit
	case code == 413:
		return fbResult{}, errFbTooLarge
	case code == 403:
		return fbResult{}, errFbCaptcha
	default:
		return fbResult{}, errFbRejected(code)
	}
	var ok struct {
		OK  bool   `json:"ok"`
		URL string `json:"url"`
	}
	if json.Unmarshal(body, &ok) != nil || !ok.OK {
		return fbResult{}, errFbProto
	}
	res := fbResult{OK: true, Private: in.Private}
	if strings.HasPrefix(ok.URL, fbGitHubURL) && !strings.ContainsAny(ok.URL, " \r\n\"<>") {
		res.URL = ok.URL
	}
	return res, nil
}

func (f *Feedback) do(ctx context.Context, cl *http.Client, method, path string, payload []byte) (int, []byte, error) {
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, f.base+path, rd)
	if err != nil {
		return 0, nil, errFbProto
	}
	req.Header.Set("User-Agent", "koligilo/"+f.version) // nic poza wersją
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := cl.Do(req)
	if err != nil {
		return 0, nil, errFbNet
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return 0, nil, errFbNet
	}
	return resp.StatusCode, b, nil
}

// fbChallengeOK: wyzwanie to krótki napis ASCII `<id>.<ts>.<bits>.<hmac>`; obcych znaków nie doklejamy do niczego.
func fbChallengeOK(c string) bool {
	if c == "" || len(c) > 512 {
		return false
	}
	for i := 0; i < len(c); i++ {
		if c[i] <= ' ' || c[i] >= 0x7f {
			return false
		}
	}
	return true
}

// solvePoW szuka najmniejszego counter, dla którego SHA-256(challenge + ":" + counter) ma co najmniej
// bits początkowych zerowych bitów (ten sam algorytm co web/pow-client.js fidbekilo).
func solvePoW(ctx context.Context, challenge string, bits int) (uint64, error) {
	prefix := []byte(challenge + ":")
	buf := make([]byte, 0, len(prefix)+20)
	for counter := uint64(0); ; counter++ {
		if counter&0xffff == 0 {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
		}
		buf = strconv.AppendUint(append(buf[:0], prefix...), counter, 10)
		sum := sha256.Sum256(buf)
		if leadingZeroBits(sum[:]) >= bits {
			return counter, nil
		}
	}
}

func leadingZeroBits(d []byte) int {
	n := 0
	for _, b := range d {
		if b == 0 {
			n += 8
			continue
		}
		for m := byte(0x80); m != 0 && b&m == 0; m >>= 1 {
			n++
		}
		break
	}
	return n
}

// ---------- trasa panelu (Desktop) ----------

func (dk *Desktop) feedbackRoutes(m *http.ServeMux) {
	// Co dokładnie pójdzie w zgłoszeniu za zgodą „Dołącz wersję i system” — panel pokazuje to przed wysłaniem.
	m.HandleFunc("GET /api/local/feedback", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"version": dk.fb.version, "system": dk.fb.osLabel()})
	})
	m.HandleFunc("POST /api/local/feedback", func(w http.ResponseWriter, r *http.Request) {
		var in fbInput
		if !readJSON(w, r, &in) {
			return
		}
		in.Lang = langOf(r)
		res, err := dk.fb.Send(r.Context(), in)
		if err != nil {
			var fe *fbError
			status := 502
			if errors.As(err, &fe) {
				status = fe.status
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})
}
