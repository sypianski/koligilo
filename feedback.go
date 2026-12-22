package main

// Feedback form in the app (TASK-93; skill fidbek-wdroz, contract ~/konfig/dev/feedback/kontrakt.md).
//
// The panel does not send the report itself: fidbekilo allows CORS only from sypian.ski, and it also requires
// proof-of-work. The koligilo process on the desktop does it (a route only in the panel behind guard(), like
// updates): it fetches the challenge, computes SHA-256 and sends the report to a FIXED address
// https://sypian.ski/fidbek/api (the address cannot be supplied from the panel, so this is not an open proxy).
// Connections go through dictDialPolicy (public internet only), without an environment proxy and without
// redirects. Sending always results from a click on "Wyślij" (Send); nothing goes in the background.
//
// Privacy: the report contains only what the user sees in the form -- the text, the kind,
// an optional contact and (with consent) the app version, the system (name and architecture, without the system
// version, model and names) and the panel view name. A public report is a public issue on GitHub.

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
	fbApp        = "koligilo" // key in fidbekilo's routes.json
	fbMinText    = 3
	fbMaxText    = 4000
	fbMaxContact = 200
	fbMaxBits    = 26 // fidbekilo currently requires 18; above that we treat the response as suspicious
	fbTimeout    = 45 * time.Second
	fbGitHubURL  = "https://github.com/sypianski/"
)

var fbViewRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_./-]{0,63}$`)

// fbError carries the HTTP code of the response to the panel; Error() is a Polish message (translated in writeJSON).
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

// Feedback sends feedback to fidbekilo. Fields beyond it serve the tests.
type Feedback struct {
	base    string
	policy  dialPolicy
	version string
	goos    string
	goarch  string
	mu      sync.Mutex // one send at a time (PoW is CPU work, and the server has limits anyway)
}

func NewFeedback() *Feedback {
	return &Feedback{base: fbBase, policy: dictDialPolicy, version: Version, goos: goosNow, goarch: goarchNow}
}

// fbInput is what comes from the form in the panel.
type fbInput struct {
	Kind    string `json:"kind"`    // blad | pomysl | inne (bug | idea | other)
	Text    string `json:"text"`    // 3-4000 characters
	Contact string `json:"contact"` // optional; never into the public issue text (fidbekilo does that)
	Private bool   `json:"private"` // true: to the author only, no public issue
	Diag    bool   `json:"diag"`    // attach the app version, system and view name
	View    string `json:"view"`    // panel view id (e.g. "urzadzenia"); only together with Diag
	Lang    string `json:"-"`       // panel language (pl|en), from the X-Koligilo-Lang header
}

type fbResult struct {
	OK      bool   `json:"ok"`
	Private bool   `json:"private"`
	URL     string `json:"url,omitempty"` // public issue address (only github.com/sypianski/...)
}

// osLabel: system name and architecture, without the system version (does not identify the user).
func (f *Feedback) osLabel() string {
	name := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[f.goos]
	if name == "" {
		name = f.goos
	}
	return name + " " + f.goarch
}

// report assembles the report body per the contract (without pow).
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
		// A redirect is not a "success": the report content must not go to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Send sends the report: challenge -> PoW -> POST /uwagi.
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
	req.Header.Set("User-Agent", "koligilo/"+f.version) // nothing but the version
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

// fbChallengeOK: the challenge is a short ASCII string `<id>.<ts>.<bits>.<hmac>`; we append foreign characters to nothing.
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

// solvePoW looks for the smallest counter for which SHA-256(challenge + ":" + counter) has at least
// bits leading zero bits (the same algorithm as fidbekilo's web/pow-client.js).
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

// ---------- panel route (Desktop) ----------

func (dk *Desktop) feedbackRoutes(m *http.ServeMux) {
	// What exactly goes into the report with the consent "Dołącz wersję i system" (attach version and system) -- the panel shows this before sending.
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
