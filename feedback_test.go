package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeFidbek poses as fidbekilo: a PoW challenge and accepting a report.
type fakeFidbek struct {
	srv     *httptest.Server
	bits    int
	status  int    // response to POST /uwagi (default 201)
	url     string // issue address in the response
	got     map[string]any
	posts   atomic.Int32
	powGood bool
}

func newFakeFidbek(t *testing.T) *fakeFidbek {
	t.Helper()
	f := &fakeFidbek{bits: 10, status: 201, url: "https://github.com/sypianski/koligilo/issues/7"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /challenge", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"challenge": "id1.1700000000." + strconv.Itoa(f.bits) + ".abcd", "difficulty": f.bits})
	})
	mux.HandleFunc("POST /uwagi", func(w http.ResponseWriter, r *http.Request) {
		f.posts.Add(1)
		var rep map[string]any
		if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
			t.Errorf("zły JSON zgłoszenia: %v", err)
		}
		f.got = rep
		if p, ok := rep["pow"].(map[string]any); ok {
			ch, _ := p["challenge"].(string)
			n, _ := p["counter"].(float64)
			sum := sha256.Sum256([]byte(ch + ":" + strconv.FormatUint(uint64(n), 10)))
			f.powGood = leadingZeroBits(sum[:]) >= f.bits
		}
		if f.status == 302 {
			http.Redirect(w, r, "http://127.0.0.1:1/zle", 302)
			return
		}
		if f.status == 201 {
			writeJSON(w, 201, map[string]any{"ok": true, "url": f.url})
			return
		}
		w.WriteHeader(f.status)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeFidbek) feedback() *Feedback {
	return &Feedback{base: f.srv.URL, policy: nil, version: "9.9.9", goos: "darwin", goarch: "arm64"}
}

func TestFeedbackSendPublic(t *testing.T) {
	f := newFakeFidbek(t)
	res, err := f.feedback().Send(t.Context(), fbInput{Kind: "blad", Text: "  Panel mruga przy odświeżaniu  ", Contact: "ja@example.org", Diag: true, View: "urzadzenia", Lang: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Private || res.URL != f.url {
		t.Errorf("wynik: %+v", res)
	}
	if !f.powGood {
		t.Error("PoW nie spełnia wymaganej trudności")
	}
	g := f.got
	if g["app"] != "koligilo" || g["kind"] != "blad" || g["text"] != "Panel mruga przy odświeżaniu" || g["lang"] != "en" ||
		g["private"] != false || g["website"] != "" || g["contact"] != "ja@example.org" {
		t.Errorf("zgłoszenie: %v", g)
	}
	ctx, _ := g["context"].(map[string]any)
	if ctx["version"] != "9.9.9" || ctx["os"] != "macOS arm64" || ctx["element"] != "panel/urzadzenia" || len(ctx) != 3 {
		t.Errorf("kontekst: %v", ctx)
	}
}

func TestFeedbackPrivateWithoutDiag(t *testing.T) {
	f := newFakeFidbek(t)
	res, err := f.feedback().Send(t.Context(), fbInput{Text: "Brakuje opcji X", Private: true, View: "konta"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.Private {
		t.Errorf("wynik: %+v", res)
	}
	if _, has := f.got["context"]; has {
		t.Errorf("bez zgody nie wolno wysyłać kontekstu: %v", f.got["context"])
	}
	if _, has := f.got["contact"]; has {
		t.Error("pusty kontakt nie powinien iść w zgłoszeniu")
	}
	if f.got["kind"] != "inne" || f.got["lang"] != "pl" || f.got["private"] != true {
		t.Errorf("zgłoszenie: %v", f.got)
	}
}

func TestFeedbackValidation(t *testing.T) {
	f := newFakeFidbek(t)
	fb := f.feedback()
	for _, c := range []struct {
		name string
		in   fbInput
		want *fbError
	}{
		{"za krótkie", fbInput{Text: " a "}, errFbText},
		{"za długie", fbInput{Text: strings.Repeat("ż", fbMaxText+1)}, errFbTooLong},
		{"rodzaj", fbInput{Text: "abc", Kind: "x"}, errFbKind},
		{"kontakt", fbInput{Text: "abc", Contact: strings.Repeat("a", fbMaxContact+1)}, errFbContact},
		{"kontakt z nową linią", fbInput{Text: "abc", Contact: "a\nb"}, errFbContact},
	} {
		if _, err := fb.Send(t.Context(), c.in); err != c.want {
			t.Errorf("%s: błąd %v, chcę %v", c.name, err, c.want)
		}
	}
	if f.posts.Load() != 0 {
		t.Error("niepoprawne zgłoszenie nie powinno dojść do serwera")
	}
	// Exactly fbMaxText (multibyte) characters is allowed.
	if _, err := fb.Send(t.Context(), fbInput{Text: strings.Repeat("ż", fbMaxText)}); err != nil {
		t.Errorf("4000 znaków: %v", err)
	}
	// A view name outside the format is skipped, not sent.
	if _, err := fb.Send(t.Context(), fbInput{Text: "abc", Diag: true, View: "../../etc/passwd"}); err != nil {
		t.Fatal(err)
	}
	if ctx, _ := f.got["context"].(map[string]any); ctx["element"] != nil {
		t.Errorf("zły view poszedł w zgłoszeniu: %v", ctx)
	}
}

func TestFeedbackServerErrors(t *testing.T) {
	for status, want := range map[int]string{
		429: errFbLimit.msg, 413: errFbTooLarge.msg, 403: errFbCaptcha.msg,
		502: errFbRejected(502).msg, 404: errFbRejected(404).msg, 302: errFbRejected(302).msg,
	} {
		f := newFakeFidbek(t)
		f.status = status
		_, err := f.feedback().Send(t.Context(), fbInput{Text: "abc"})
		if err == nil || err.Error() != want {
			t.Errorf("status %d: błąd %v, chcę %q", status, err, want)
		}
	}
}

func TestFeedbackIssueURLOnlyGitHub(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/sypianski/koligilo/issues/9": "https://github.com/sypianski/koligilo/issues/9",
		"https://evil.example/phish":                     "",
		"javascript:alert(1)":                            "",
		"https://github.com/sypianski/x\" onclick=\"y":   "",
	} {
		f := newFakeFidbek(t)
		f.url = url
		res, err := f.feedback().Send(t.Context(), fbInput{Text: "abc"})
		if err != nil || res.URL != want {
			t.Errorf("%q: URL %q (%v), chcę %q", url, res.URL, err, want)
		}
	}
}

func TestFeedbackRejectsSuspiciousChallenge(t *testing.T) {
	for _, bits := range []int{0, fbMaxBits + 1, 200} {
		f := newFakeFidbek(t)
		f.bits = bits
		if _, err := f.feedback().Send(t.Context(), fbInput{Text: "abc"}); err != errFbProto {
			t.Errorf("trudność %d: błąd %v", bits, err)
		}
		if f.posts.Load() != 0 {
			t.Errorf("trudność %d: zgłoszenie nie powinno być wysłane", bits)
		}
	}
	if fbChallengeOK("a b") || fbChallengeOK("") || fbChallengeOK(strings.Repeat("a", 513)) || fbChallengeOK("ą") {
		t.Error("fbChallengeOK przepuszcza zły napis")
	}
}

// The default policy (dictDialPolicy) does not allow connecting to loopback, so the feedback address
// will not turn the app into an internal-network probe.
func TestFeedbackBlocksNonPublicAddress(t *testing.T) {
	f := newFakeFidbek(t)
	fb := f.feedback()
	fb.policy = dictDialPolicy
	if _, err := fb.Send(t.Context(), fbInput{Text: "abc"}); err != errFbNet {
		t.Errorf("błąd: %v", err)
	}
}

func TestSolvePoW(t *testing.T) {
	c, err := solvePoW(t.Context(), "id.1.12.x", 12)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("id.1.12.x:" + strconv.FormatUint(c, 10)))
	if leadingZeroBits(sum[:]) < 12 {
		t.Errorf("counter %d nie spełnia trudności", c)
	}
	if leadingZeroBits([]byte{0, 0x1f}) != 11 || leadingZeroBits([]byte{0x80}) != 0 || leadingZeroBits([]byte{0, 0}) != 16 {
		t.Error("leadingZeroBits")
	}
}

// Panel route: through guard (Host, X-Koligilo, Origin), a validation error = 400 with a Polish message.
func TestFeedbackRoute(t *testing.T) {
	dk := newTestDesktop(t)
	f := newFakeFidbek(t)
	dk.fb = f.feedback()
	code, out := panelDo(t, dk, "POST", "/api/local/feedback", map[string]any{"kind": "pomysl", "text": "Chcę ciemny motyw", "diag": true, "view": "aplikacja"})
	if code != 200 || out["ok"] != true || out["url"] != f.url {
		t.Fatalf("odpowiedź %d: %v", code, out)
	}
	code, out = panelDo(t, dk, "POST", "/api/local/feedback", map[string]any{"text": ""})
	if code != 400 || out["error"] != errFbText.msg {
		t.Errorf("walidacja: %d %v", code, out)
	}
	f.status = 429
	code, out = panelDo(t, dk, "POST", "/api/local/feedback", map[string]any{"text": "abc"})
	if code != 429 || out["error"] != errFbLimit.msg {
		t.Errorf("limit: %d %v", code, out)
	}
}
