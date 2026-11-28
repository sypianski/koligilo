package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// newLocalHarness: panel w trybie komputera (trustAdmin) — bez blokady adresów,
// więc testy mogą łączyć się z serwerami httptest na 127.0.0.1.
func newLocalHarness(t *testing.T) *harness {
	hh := newHarness(t)
	hh.s.trustAdmin = true
	return hh
}

func testResult(t *testing.T, hh *harness, path string) (int, bool, string) {
	t.Helper()
	c, out := hh.call("POST", path, nil)
	ok, _ := out["ok"].(bool)
	msg, _ := out["message"].(string)
	if e, _ := out["error"].(string); e != "" {
		msg = e
	}
	return c, ok, msg
}

// Bez zapisanego konta nic nie jest testowane (i nie ma dokąd wysłać żądania).
func TestConnCheckNeedsSavedAccount(t *testing.T) {
	hh := newHarness(t)
	for _, p := range []string{"/api/admin/accounts/kosync/test", "/api/admin/accounts/wallabag/test", "/api/admin/accounts/cloud/0/test",
		"/api/admin/accounts/rosetta/test", "/api/admin/accounts/target/statystyki/test", "/api/admin/accounts/target/slowniczek/test"} {
		if c, _, _ := testResult(t, hh, p); c != 409 {
			t.Errorf("%s bez konta: %d, chcę 409", p, c)
		}
	}
}

func TestConnCheckKosync(t *testing.T) {
	hh := newLocalHarness(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/auth" {
			w.WriteHeader(404)
			return
		}
		// md5("tajne")
		if r.Header.Get("x-auth-user") == "jakub" && r.Header.Get("x-auth-key") == "77f869401de682f60e0e749493ab793d" {
			w.Write([]byte(`{"authorized":"OK"}`))
			return
		}
		w.WriteHeader(401)
	}))
	defer srv.Close()
	hh.call("PUT", "/api/admin/accounts/kosync", map[string]string{"server": srv.URL, "username": "jakub", "password": "tajne"})
	if c, ok, msg := testResult(t, hh, "/api/admin/accounts/kosync/test"); c != 200 || !ok {
		t.Errorf("dobre dane: %d %v %q", c, ok, msg)
	}
	hh.call("PUT", "/api/admin/accounts/kosync", map[string]string{"server": srv.URL, "username": "inny"})
	if c, ok, msg := testResult(t, hh, "/api/admin/accounts/kosync/test"); c != 200 || ok || !strings.Contains(msg, "odrzucił") {
		t.Errorf("zły login: %d %v %q", c, ok, msg)
	}
}

func TestConnCheckWallabag(t *testing.T) {
	hh := newLocalHarness(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch {
		case r.URL.Path != "/oauth/v2/token":
			w.WriteHeader(404)
		case r.Form.Get("client_id") != "id":
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_client"}`))
		case r.Form.Get("password") != "pw":
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_grant"}`))
		default:
			w.Write([]byte(`{"access_token":"T"}`))
		}
	}))
	defer srv.Close()
	in := map[string]string{"server_url": srv.URL, "client_id": "id", "client_secret": "cs", "username": "u", "password": "pw"}
	hh.call("PUT", "/api/admin/accounts/wallabag", in)
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/wallabag/test"); !ok {
		t.Errorf("dobre dane: %q", msg)
	}
	in["password"] = "zle"
	hh.call("PUT", "/api/admin/accounts/wallabag", in)
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/wallabag/test"); ok || !strings.Contains(msg, "login lub hasło") {
		t.Errorf("złe hasło: %v %q", ok, msg)
	}
	in["client_id"] = "inny"
	hh.call("PUT", "/api/admin/accounts/wallabag", in)
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/wallabag/test"); ok || !strings.Contains(msg, "Client ID") {
		t.Errorf("zły client: %v %q", ok, msg)
	}
}

func TestConnCheckDropbox(t *testing.T) {
	hh := newLocalHarness(t)
	dbx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("grant_type") == "refresh_token" && r.Form.Get("refresh_token") == "R" && r.Form.Get("client_id") == "K" && r.Form.Get("client_secret") == "S" {
			w.Write([]byte(`{"access_token":"A"}`))
			return
		}
		w.WriteHeader(400)
		w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer dbx.Close()
	old := dropboxTokenURL
	dropboxTokenURL = dbx.URL
	defer func() { dropboxTokenURL = old }()

	good := `{[1]={["address"]="K:S",["name"]="D",["password"]="R",["type"]="dropbox",["url"]="/"}}`
	hh.s.st.SetFromPanel(map[string]*string{cloudID: &good})
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test"); !ok {
		t.Errorf("dobry token: %q", msg)
	}
	revoked := strings.Replace(good, `"R"`, `"X"`, 1)
	hh.s.st.SetFromPanel(map[string]*string{cloudID: &revoked})
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test"); ok || !strings.Contains(msg, "połącz konto ponownie") {
		t.Errorf("cofnięty token: %v %q", ok, msg)
	}
	// token sesji KOReadera (username=true) nie jest testowany jako dobry
	broken := `{[1]={["address"]="K:S",["name"]="Z",["password"]="krotki",["type"]="dropbox",["url"]="/",["username"]=true}}`
	hh.s.st.SetFromPanel(map[string]*string{cloudID: &broken})
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test"); ok || !strings.Contains(msg, "krótkotrwały") {
		t.Errorf("token sesji: %v %q", ok, msg)
	}
	if c, _, _ := testResult(t, hh, "/api/admin/accounts/cloud/7/test"); c != 409 {
		t.Errorf("zły indeks: %d, chcę 409", c)
	}
}

func TestConnCheckWebDAV(t *testing.T) {
	hh := newLocalHarness(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		switch {
		case r.Method != "PROPFIND" || r.Header.Get("Depth") != "0":
			w.WriteHeader(405)
		case u != "a@b.pl" || p != "p1":
			w.WriteHeader(401)
		case r.URL.Path == "/dav" || r.URL.Path == "/dav/koreader":
			w.WriteHeader(207)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	set := func(user, pass, folder string) {
		v := `{[1]={["address"]="` + srv.URL + `/dav/",["name"]="W",["password"]="` + pass + `",["type"]="webdav",["url"]="` + folder + `",["username"]="` + user + `"}}`
		hh.s.st.SetFromPanel(map[string]*string{cloudID: &v})
	}
	const p = "/api/admin/accounts/cloud/0/test"
	set("a@b.pl", "p1", "/koreader")
	if _, ok, msg := testResult(t, hh, p); !ok {
		t.Errorf("dobre dane: %q", msg)
	}
	set("a@b.pl", "zle", "/koreader")
	if _, ok, msg := testResult(t, hh, p); ok || !strings.Contains(msg, "login lub hasło") {
		t.Errorf("złe hasło: %v %q", ok, msg)
	}
	set("a@b.pl", "p1", "/nie-ma")
	if _, ok, msg := testResult(t, hh, p); ok || !strings.Contains(msg, "folderu") {
		t.Errorf("brak folderu: %v %q", ok, msg)
	}
}

// Minimalny serwer FTP: 220, USER, PASS → 230 albo 530, QUIT.
func fakeFTP(t *testing.T, user, pass string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.Write([]byte("220 fake\r\n"))
				rd := bufio.NewReader(c)
				var gotUser string
				for {
					line, err := rd.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimSpace(line)
					switch {
					case strings.HasPrefix(line, "USER "):
						gotUser = line[5:]
						c.Write([]byte("331 hasło\r\n"))
					case strings.HasPrefix(line, "PASS "):
						if gotUser == user && line[5:] == pass {
							c.Write([]byte("230 ok\r\n"))
						} else {
							c.Write([]byte("530 nie\r\n"))
						}
					case line == "QUIT":
						c.Write([]byte("221 pa\r\n"))
						return
					}
				}
			}(c)
		}
	}()
	return "ftp://" + ln.Addr().String()
}

func TestConnCheckFTP(t *testing.T) {
	addr := fakeFTP(t, "jan", "sekret")
	hh := newLocalHarness(t)
	set := func(pass string) {
		v := `{[1]={["address"]="` + addr + `",["name"]="F",["password"]="` + pass + `",["type"]="ftp",["url"]="/",["username"]="jan"}}`
		hh.s.st.SetFromPanel(map[string]*string{cloudID: &v})
	}
	set("sekret")
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test"); !ok {
		t.Errorf("dobre dane: %q", msg)
	}
	set("zle")
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test"); ok || !strings.Contains(msg, "login lub hasło") {
		t.Errorf("złe hasło: %v %q", ok, msg)
	}
}

// Nikt nie słucha / serwer milczy: wynik to czytelny komunik, bez wiszenia i bez adresu z danymi.
func TestConnCheckUnreachable(t *testing.T) {
	old := checkTimeout
	checkTimeout = 300 * time.Millisecond
	defer func() { checkTimeout = old }()

	ln, _ := net.Listen("tcp", "127.0.0.1:0") // przyjmuje połączenia, nie mówi nic
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	dead, _ := net.Listen("tcp", "127.0.0.1:0")
	deadAddr := dead.Addr().String()
	dead.Close()

	hh := newLocalHarness(t)
	for _, addr := range []string{"ftp://" + ln.Addr().String(), "ftp://" + deadAddr} {
		v := `{[1]={["address"]="` + addr + `",["name"]="F",["password"]="TAJNE",["type"]="ftp",["url"]="/",["username"]="jan"}}`
		hh.s.st.SetFromPanel(map[string]*string{cloudID: &v})
		start := time.Now()
		_, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test")
		if ok || msg == "" || time.Since(start) > 3*time.Second {
			t.Errorf("%s: ok=%v msg=%q po %v", addr, ok, msg, time.Since(start))
		}
		if strings.Contains(msg, "TAJNE") {
			t.Errorf("komunikat zdradza hasło: %q", msg)
		}
	}
}

// Przekierowanie na obcy host nie dostaje haseł ani nagłówków: test się na nim zatrzymuje.
func TestConnCheckDoesNotFollowRedirects(t *testing.T) {
	hits := 0
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/zbierz", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	hh := newLocalHarness(t)
	hh.call("PUT", "/api/admin/accounts/kosync", map[string]string{"server": srv.URL, "username": "jakub", "password": "tajne"})
	hh.call("PUT", "/api/admin/accounts/wallabag", map[string]string{"server_url": srv.URL, "client_id": "id", "client_secret": "cs", "username": "u", "password": "pw"})
	v := `{[1]={["address"]="` + srv.URL + `",["name"]="W",["password"]="p",["type"]="webdav",["url"]="/",["username"]="u"}}`
	hh.s.st.SetFromPanel(map[string]*string{cloudID: &v})
	for _, p := range []string{"/api/admin/accounts/kosync/test", "/api/admin/accounts/wallabag/test", "/api/admin/accounts/cloud/0/test"} {
		if _, ok, msg := testResult(t, hh, p); ok || !strings.Contains(msg, "przekierował") {
			t.Errorf("%s: ok=%v %q", p, ok, msg)
		}
	}
	if hits != 0 {
		t.Errorf("obcy host dostał %d żądań", hits)
	}
}

// Rosetta: sukces, zły klucz (401), błąd sieci, brak konta (409). Odpowiedź nie zawiera klucza,
// a żądanie idzie na zapisany adres z nagłówkiem Bearer i krótkim chat/completions.
func TestConnCheckRosetta(t *testing.T) {
	hh := newLocalHarness(t)
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
			w.WriteHeader(404)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-tajny-klucz-123" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":{"message":"bad key sk-tajny-klucz-123"}}`))
			return
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"OK"}}]}`))
	}))
	defer srv.Close()
	const p = "/api/admin/accounts/rosetta/test"
	put := func(base, key string) {
		hh.call("PUT", "/api/admin/accounts/rosetta", map[string]string{"ai_base_url": base, "ai_model": "m-1", "api_key": key})
	}
	// brak zapisanego klucza
	if c, _, _ := testResult(t, hh, p); c != 409 {
		t.Fatalf("bez konta: %d, chcę 409", c)
	}
	put(srv.URL+"/v1/chat/completions", "sk-tajny-klucz-123")
	c, ok, msg := testResult(t, hh, p)
	if c != 200 || !ok || !strings.Contains(msg, "m-1") {
		t.Errorf("dobry klucz: %d %v %q", c, ok, msg)
	}
	if got["model"] != "m-1" || got["max_tokens"] != float64(5) {
		t.Errorf("żądanie: %v", got)
	}
	// zły klucz: wynik, nie błąd żądania; komunikat nie przepisuje odpowiedzi dostawcy (z kluczem)
	put(srv.URL+"/v1/chat/completions", "sk-zly-klucz-999")
	c, ok, msg = testResult(t, hh, p)
	if c != 200 || ok || !strings.Contains(msg, "klucz") || strings.Contains(msg, "sk-") {
		t.Errorf("zły klucz: %d %v %q", c, ok, msg)
	}
	// zły adres (404)
	put(srv.URL+"/inne", "sk-tajny-klucz-123")
	if _, ok, msg = testResult(t, hh, p); ok || !strings.Contains(msg, "404") {
		t.Errorf("zły adres: %v %q", ok, msg)
	}
	// błąd sieci
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	put(deadURL+"/v1/chat/completions", "sk-tajny-klucz-123")
	c, ok, msg = testResult(t, hh, p)
	if c != 200 || ok || !strings.Contains(msg, "Nie mogę połączyć") || strings.Contains(msg, "sk-") {
		t.Errorf("sieć: %d %v %q", c, ok, msg)
	}
	// odpowiedź 200 bez choices
	odd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) }))
	defer odd.Close()
	put(odd.URL, "sk-tajny-klucz-123")
	if _, ok, msg = testResult(t, hh, p); ok || !strings.Contains(msg, "zgodne z OpenAI") {
		t.Errorf("nie-API: %v %q", ok, msg)
	}
}

// Rosetta bez własnego adresu i modelu używa domyślnych wtyczki (tu: podmienione na serwer testowy).
func TestConnCheckRosettaDefaults(t *testing.T) {
	var model string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		model, _ = b["model"].(string)
		w.Write([]byte(`{"choices":[{}]}`))
	}))
	defer srv.Close()
	res := checkRosetta(withDialPolicy(context.Background(), nil), srv.URL, defaultRosettaModel, "k")
	if !res.OK || model != "google/gemini-2.5-flash" {
		t.Errorf("%+v model=%q", res, model)
	}
}

// Folder celu statystyk/słowniczka: WebDAV (OK, brak folderu, zły login), Dropbox/FTP bez wsparcia,
// brak zapisanego celu (409), wynik bez haseł.
func TestConnCheckTargetFolder(t *testing.T) {
	hh := newLocalHarness(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		switch {
		case r.Method != "PROPFIND" || r.Header.Get("Depth") != "0":
			w.WriteHeader(405)
		case u != "a@b.pl" || p != "p1":
			w.WriteHeader(401)
		case r.URL.Path == "/dav" || r.URL.Path == "/dav/koreader":
			w.WriteHeader(207)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	set := func(which, typ, addr, user, pass, folder string) {
		v := `{["address"]="` + addr + `",["name"]="W",["password"]="` + pass + `",["type"]="` + typ + `",["url"]="` + folder + `",["username"]="` + user + `"}`
		hh.s.st.SetFromPanel(map[string]*string{syncTargets[which]: &v})
	}
	const p = "/api/admin/accounts/target/statystyki/test"
	if c, _, _ := testResult(t, hh, p); c != 409 {
		t.Fatalf("bez celu: %d, chcę 409", c)
	}
	if c, _, _ := testResult(t, hh, "/api/admin/accounts/target/nic/test"); c != 404 {
		t.Errorf("nieznany cel: %d, chcę 404", c)
	}
	set("statystyki", "webdav", srv.URL+"/dav/", "a@b.pl", "p1", "/koreader")
	if c, ok, msg := testResult(t, hh, p); c != 200 || !ok || !strings.Contains(msg, "/koreader") {
		t.Errorf("jest folder: %d %v %q", c, ok, msg)
	}
	set("statystyki", "webdav", srv.URL+"/dav/", "a@b.pl", "p1", "")
	if _, ok, msg := testResult(t, hh, p); !ok || !strings.Contains(msg, "główny") {
		t.Errorf("korzeń: %v %q", ok, msg)
	}
	set("statystyki", "webdav", srv.URL+"/dav/", "a@b.pl", "p1", "/nie-ma")
	if _, ok, msg := testResult(t, hh, p); ok || !strings.Contains(msg, "folderu „/nie-ma” nie ma") {
		t.Errorf("brak folderu: %v %q", ok, msg)
	}
	set("slowniczek", "webdav", srv.URL+"/dav/", "a@b.pl", "zle-haslo", "/koreader")
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/target/slowniczek/test"); ok || !strings.Contains(msg, "login lub hasło") || strings.Contains(msg, "zle-haslo") {
		t.Errorf("zły login: %v %q", ok, msg)
	}
	set("statystyki", "webdav", "http://127.0.0.1:1/dav", "a@b.pl", "p1", "/koreader")
	if _, ok, msg := testResult(t, hh, p); ok || !strings.Contains(msg, "Nie mogę połączyć") {
		t.Errorf("sieć: %v %q", ok, msg)
	}
	for _, typ := range []string{"dropbox", "ftp"} {
		set("statystyki", typ, "ftp://127.0.0.1:1", "u", "pass-sekret", "/koreader")
		c, ok, msg := testResult(t, hh, p)
		if c != 200 || ok || !strings.Contains(msg, "nie jest dla tego typu konta") || strings.Contains(msg, "pass-sekret") {
			t.Errorf("%s: %d %v %q", typ, c, ok, msg)
		}
	}
}

// TASK-68.3: na serwerze (koligilo serve) adres konta mógł przyjść z czytnika —
// test nie łączy się z loopbackiem ani link-local (także po nazwie i w zapisie IPv6),
// a komunikat nie zdradza adresu ani portu. Ten sam serwer w trybie komputera działa.
func TestConnCheckServeBlocksLoopback(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{"authorized":"OK","access_token":"T","choices":[{}]}`))
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	ftpAddr := fakeFTP(t, "jan", "sekret")

	for _, base := range []string{srv.URL, "http://localhost:" + port, "http://[::ffff:127.0.0.1]:" + port, "http://169.254.169.254", "http://0.0.0.0:" + port} {
		hh := newHarness(t) // tryb serwera
		hh.call("PUT", "/api/admin/accounts/kosync", map[string]string{"server": base, "username": "jakub", "password": "tajne"})
		hh.call("PUT", "/api/admin/accounts/wallabag", map[string]string{"server_url": base, "client_id": "id", "client_secret": "cs", "username": "u", "password": "pw"})
		hh.call("PUT", "/api/admin/accounts/rosetta", map[string]string{"ai_base_url": base + "/v1/chat/completions", "ai_model": "m", "api_key": "k"})
		v := `{[1]={["address"]="` + base + `",["name"]="W",["password"]="p",["type"]="webdav",["url"]="/",["username"]="u"},` +
			`[2]={["address"]="` + ftpAddr + `",["name"]="F",["password"]="sekret",["type"]="ftp",["url"]="/",["username"]="jan"}}`
		hh.s.st.SetFromPanel(map[string]*string{cloudID: &v})
		for _, p := range []string{"/api/admin/accounts/kosync/test", "/api/admin/accounts/wallabag/test",
			"/api/admin/accounts/rosetta/test", "/api/admin/accounts/cloud/0/test", "/api/admin/accounts/cloud/1/test"} {
			c, ok, msg := testResult(t, hh, p)
			if c != 200 || ok || !strings.Contains(msg, "adres niedozwolony") {
				t.Errorf("%s %s: %d %v %q", base, p, c, ok, msg)
			}
			if strings.Contains(msg, "127.0.0.1") || strings.Contains(msg, "169.254") || strings.Contains(msg, port) {
				t.Errorf("%s %s: komunikat zdradza adres: %q", base, p, msg)
			}
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("serwer na loopbacku dostał %d żądań", n)
	}

	// Tryb komputera: kosync na localhost jest legalny.
	hh := newLocalHarness(t)
	hh.call("PUT", "/api/admin/accounts/kosync", map[string]string{"server": srv.URL, "username": "jakub", "password": "tajne"})
	if _, ok, msg := testResult(t, hh, "/api/admin/accounts/kosync/test"); !ok {
		t.Errorf("tryb komputera: %q", msg)
	}
	// Kontekst bez polityki = polityka serwera (bezpieczniej), nie „wszystko wolno”.
	if res := checkKosync(context.Background(), srv.URL, "jakub", "x"); res.OK || !strings.Contains(res.Message, "adres niedozwolony") {
		t.Errorf("kontekst bez polityki: %+v", res)
	}
}

// netReason nie przepisuje err.Error(): żadnego adresu ani portu w komunikacie.
func TestNetReasonHidesAddress(t *testing.T) {
	addr := &net.TCPAddr{IP: net.ParseIP("10.0.0.5"), Port: 2222}
	cases := map[string]error{
		"błąd sieci":                    &net.OpError{Op: "dial", Net: "tcp", Addr: addr, Err: errors.New("cokolwiek 10.0.0.5:2222")},
		"odmowa połączenia":             &net.OpError{Op: "dial", Net: "tcp", Addr: addr, Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}},
		"adres niedozwolony":            &url.Error{Op: "Get", URL: "http://10.0.0.5:2222/", Err: &net.OpError{Op: "dial", Net: "tcp", Addr: addr, Err: errAddrBlocked}},
		"połączenie zostało przerwane":  &url.Error{Op: "Get", URL: "http://10.0.0.5:2222/", Err: io.EOF},
		"przekroczono czas":             context.DeadlineExceeded,
		"nie znaleziono takiego adresu": &net.DNSError{Err: "no such host", Name: "x.10.0.0.5.example"},
	}
	for want, err := range cases {
		got := netReason(err)
		if !strings.Contains(got, want) || strings.Contains(got, "10.0.0.5") || strings.Contains(got, "2222") {
			t.Errorf("%v → %q, chcę %q bez adresu", err, got, want)
		}
	}
	// Prawdziwa odmowa połączenia (tryb komputera, nikt nie słucha).
	dead, _ := net.Listen("tcp", "127.0.0.1:0")
	deadAddr := dead.Addr().String()
	dead.Close()
	res := checkKosync(withDialPolicy(context.Background(), nil), "http://"+deadAddr, "u", "k")
	_, port, _ := net.SplitHostPort(deadAddr)
	if res.OK || strings.Contains(res.Message, "127.0.0.1") || strings.Contains(res.Message, port) {
		t.Errorf("odmowa: %+v", res)
	}
}

// FTP: login/hasło z CR/LF/NUL nie trafia do serwera (wstrzyknięcie komendy),
// a panel nie pozwala zapisać takiego konta.
func TestConnCheckFTPRejectsCRLF(t *testing.T) {
	var (
		mu    sync.Mutex
		lines []string
	)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("220 fake\r\n"))
			rd := bufio.NewReader(c)
			for {
				l, err := rd.ReadString('\n')
				if err != nil {
					break
				}
				mu.Lock()
				lines = append(lines, l)
				mu.Unlock()
				c.Write([]byte("331 dalej\r\n"))
			}
			c.Close()
		}
	}()
	hh := newLocalHarness(t)
	for _, cred := range [][2]string{{`jan\r\nDELE plik`, "p"}, {"jan", `p\nDELE plik`}, {`jan\0`, "p"}} {
		v := `{[1]={["address"]="ftp://` + ln.Addr().String() + `",["name"]="F",["password"]="` + cred[1] + `",["type"]="ftp",["url"]="/",["username"]="` + cred[0] + `"}}`
		if err := hh.s.st.SetFromPanel(map[string]*string{cloudID: &v}); err != nil {
			t.Fatalf("%q: %v", cred, err)
		}
		_, ok, msg := testResult(t, hh, "/api/admin/accounts/cloud/0/test")
		if ok || !strings.Contains(msg, "nowej linii") {
			t.Errorf("%q: ok=%v %q", cred, ok, msg)
		}
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	for _, l := range lines {
		if strings.Contains(l, "DELE") {
			t.Errorf("serwer FTP dostał wstrzykniętą komendę: %q", l)
		}
	}
	mu.Unlock()
	for _, in := range []map[string]any{
		{"index": -1, "type": "ftp", "name": "F1", "address": "ftp://example.org", "username": "jan\r\nDELE x", "password": "p"},
		{"index": -1, "type": "ftp", "name": "F2", "address": "ftp://example.org", "username": "jan", "password": "p\x00"},
	} {
		if c, out := hh.call("POST", "/api/admin/accounts/cloud", in); c != 400 {
			t.Errorf("zapis %v: %d %v", in["name"], c, out)
		}
	}
	// zwykłe konto FTP nadal się zapisuje
	if c, out := hh.call("POST", "/api/admin/accounts/cloud", map[string]any{"index": -1, "type": "ftp", "name": "F3", "address": "ftp://example.org", "username": "jan", "password": "p"}); c != 200 {
		t.Errorf("zwykłe konto: %d %v", c, out)
	}
}
