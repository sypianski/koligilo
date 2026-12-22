package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// "Sprawdź połączenie" ("Check connection", TASK-31): the server logs in to an account the way a reader would, and returns
// the result. It tests ONLY saved accounts (address, login and password come from the server state, not from
// the form), so the panel cannot use the server to query an arbitrary address or extract a
// saved secret: the message contains only the result, without passwords or addresses with credentials.
//
// A failed test is a result (HTTP 200, ok=false), not a request error. Code 409 means that
// the account does not exist (not saved yet, or it vanished on the server side).
//
// The account address may, however, have come from a reader (group sync), so on the server
// (koligilo serve) connections go through connServePolicy from netguard.go: without loopback,
// link-local (cloud metadata), unspecified addresses, multicast and broadcast --
// checked AFTER DNS resolution. In desktop mode (trustAdmin) there is no blocking.
// Network error messages contain neither the address nor the port (netReason).

const defaultKosyncServer = "https://sync.koreader.rocks:443" // as in kosync.koplugin

// Rosetta plugin defaults (rosetta_config.lua) when the account has no address or model of its own.
const (
	defaultRosettaURL   = "https://openrouter.ai/api/v1/chat/completions"
	defaultRosettaModel = "google/gemini-2.5-flash"
)

// Variables only so that tests can shorten them.
var checkTimeout = 10 * time.Second

type checkResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func fail(format string, a ...any) checkResult { return checkResult{false, fmt.Sprintf(format, a...)} }
func passed(msg string) checkResult            { return checkResult{true, msg} }

func (s *Server) connRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/admin/accounts/kosync/test", s.admin(s.withConnPolicy(s.kosyncTest)))
	m.HandleFunc("POST /api/admin/accounts/wallabag/test", s.admin(s.withConnPolicy(s.wallabagTest)))
	m.HandleFunc("POST /api/admin/accounts/cloud/{i}/test", s.admin(s.withConnPolicy(s.cloudTest)))
	m.HandleFunc("POST /api/admin/accounts/rosetta/test", s.admin(s.withConnPolicy(s.rosettaTest)))
	m.HandleFunc("POST /api/admin/accounts/target/{which}/test", s.admin(s.withConnPolicy(s.targetTest)))
}

// connPolicy: desktop mode (local panel behind guard(), trustAdmin) connects to whatever it
// wants -- kosync on localhost is legitimate there; the server (koligilo serve) does not connect
// to its own addresses (connServePolicy + its interface addresses).
func (s *Server) connPolicy() dialPolicy {
	if s.trustAdmin {
		return nil
	}
	return connServePolicyNow()
}

// withConnPolicy puts the policy into the request context; checkClient and checkFTP take it from there.
func (s *Server) withConnPolicy(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h(w, r.WithContext(withDialPolicy(r.Context(), s.connPolicy())))
	}
}

func notSaved(w http.ResponseWriter, what string) {
	writeJSON(w, 409, map[string]string{"error": "najpierw zapisz " + what})
}

func (s *Server) kosyncTest(w http.ResponseWriter, r *http.Request) {
	user, key := s.getString(kosyncFile+"username"), s.getString(kosyncFile+"userkey")
	if user == "" || key == "" {
		notSaved(w, "konto kosync")
		return
	}
	srv := s.getString(kosyncFile + "custom_server")
	if srv == "" {
		srv = defaultKosyncServer
	}
	writeJSON(w, 200, checkKosync(r.Context(), srv, user, key))
}

func (s *Server) wallabagTest(w http.ResponseWriter, r *http.Request) {
	g := func(k string) string { return s.getString(wallabagFile + k) }
	if g("server_url") == "" || g("client_id") == "" || g("client_secret") == "" || g("username") == "" || g("password") == "" {
		notSaved(w, "konto Wallabag")
		return
	}
	writeJSON(w, 200, checkWallabag(r.Context(), g("server_url"), g("client_id"), g("client_secret"), g("username"), g("password")))
}

func (s *Server) cloudTest(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("i"))
	list, lerr := s.cloudList()
	if lerr != nil {
		writeJSON(w, 409, map[string]string{"error": lerr.Error()})
		return
	}
	if err != nil || i < 0 || i >= len(list) {
		writeJSON(w, 409, map[string]string{"error": "tego konta już nie ma — odśwież panel"})
		return
	}
	acc := list[i]
	switch str(acc, "type") {
	case "dropbox":
		if sessionToken(acc) {
			writeJSON(w, 200, fail("Zapisany jest tylko krótkotrwały token Dropboxa — połącz konto ponownie (Edytuj)."))
			return
		}
		key, secret, _ := strings.Cut(str(acc, "address"), ":")
		writeJSON(w, 200, checkDropbox(r.Context(), key, secret, str(acc, "password")))
	case "webdav":
		writeJSON(w, 200, checkWebDAV(r.Context(), str(acc, "address"), str(acc, "url"), str(acc, "username"), str(acc, "password")))
	case "ftp":
		writeJSON(w, 200, checkFTP(r.Context(), str(acc, "address"), str(acc, "username"), str(acc, "password")))
	default:
		writeJSON(w, 200, fail("Nieznany rodzaj konta."))
	}
}

// Rosetta (TASK-51): address, model and key only from the saved state (as the plugin reads them:
// ai_api_key, and api_key in older versions; empty address/model = the plugin defaults).
func (s *Server) rosettaTest(w http.ResponseWriter, r *http.Request) {
	key := s.getString(rosettaFile + "ai_api_key")
	if key == "" {
		key = s.getString(rosettaFile + "api_key")
	}
	if key == "" {
		notSaved(w, "klucz API Rosetty")
		return
	}
	base, model := s.getString(rosettaFile+"ai_base_url"), s.getString(rosettaFile+"ai_model")
	if base == "" {
		base = defaultRosettaURL
	}
	if model == "" {
		model = defaultRosettaModel
	}
	writeJSON(w, 200, checkRosetta(r.Context(), base, model, key))
}

// Statistics/vocabulary-builder target (TASK-51): the account and folder from the saved target in settings.reader.lua.
func (s *Server) targetTest(w http.ResponseWriter, r *http.Request) {
	which := r.PathValue("which")
	if _, ok := syncTargets[which]; !ok {
		writeJSON(w, 404, map[string]string{"error": "nieznany cel synchronizacji"})
		return
	}
	t := s.target(which)
	if t == nil {
		notSaved(w, "ten cel (statystyki albo słowniczek)")
		return
	}
	switch str(t, "type") {
	case "webdav":
		writeJSON(w, 200, checkWebDAVFolder(r.Context(), str(t, "address"), str(t, "url"), str(t, "username"), str(t, "password")))
	case "dropbox", "ftp":
		writeJSON(w, 200, fail("Sprawdzanie folderu nie jest dla tego typu konta (%s) dostępne. Sprawdź samo konto w „Konta w chmurze” → „Sprawdź połączenie”, a folder upewnij się, że istnieje na koncie.", str(t, "type")))
	default:
		writeJSON(w, 200, fail("Nieznany rodzaj konta."))
	}
}

// --- shared ---

// The test client does NOT follow redirects: headers (x-auth-key) and the POST body (client_secret,
// password) could end up on another host. A redirect is a test result, not a reason to go further.
// The connection address is checked by the policy from the context (dialPolicyFrom; none = server policy).
func checkClient(ctx context.Context) *http.Client {
	p := dialPolicyFrom(ctx)
	tr := &http.Transport{}
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = dt.Clone()
	}
	tr.DialContext = p.dialer(checkTimeout).DialContext
	tr.DisableKeepAlives = true // the client is single-use -- we leave no open connections behind
	if p != nil {
		// Through an environment proxy, Control would see the proxy address, not the target.
		tr.Proxy = nil
	}
	return &http.Client{
		Timeout:       checkTimeout,
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func isRedirect(code int) bool { return code >= 300 && code < 400 }

func redirected(code int) checkResult {
	return fail("Serwer przekierował żądanie (HTTP %d) — nie idę za przekierowaniami, żeby nie wysłać haseł na inny adres. Podaj adres docelowy (np. https zamiast http albo ścieżkę z końcowym „/”).", code)
}

// netReason: the cause of a network error as one of a few fixed strings -- without the address, port and
// credentials from the URL. err.Error() would reveal e.g. "dial tcp 10.0.0.5:22: connection refused",
// and the panel would turn such responses into a port scanner of the server's network.
func netReason(err error) string {
	var (
		ne   net.Error
		rh   tls.RecordHeaderError
		cv   *tls.CertificateVerificationError
		ua   x509.UnknownAuthorityError
		hn   x509.HostnameError
		inv  x509.CertificateInvalidError
		dnsE *net.DNSError
	)
	switch {
	case errors.Is(err, errAddrBlocked):
		return "adres niedozwolony (sieć wewnętrzna serwera)"
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "serwer nie odpowiada (przekroczono czas)"
	case errors.As(err, &dnsE):
		return "nie znaleziono takiego adresu"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "odmowa połączenia"
	case errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH):
		return "serwer jest nieosiągalny"
	case errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return "połączenie zostało przerwane"
	case errors.As(err, &cv) || errors.As(err, &ua) || errors.As(err, &hn) || errors.As(err, &inv):
		return "certyfikat TLS serwera jest nieprawidłowy"
	case errors.As(err, &rh):
		return "serwer nie odpowiada po TLS (może adres ma zaczynać się od http://)"
	case errors.Is(err, context.Canceled):
		return "przerwano"
	}
	return "błąd sieci"
}

func unreachable(err error) checkResult {
	return fail("Nie mogę połączyć się z serwerem: %s.", netReason(err))
}

func readBody(resp *http.Response) []byte {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return b
}

// --- kosync ---

// GET /users/auth with the login and the md5 of the password (as kosync.koplugin does): 200 = credentials accepted, 401 = rejected.
func checkKosync(ctx context.Context, server, user, key string) checkResult {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(server, "/")+"/users/auth", nil)
	if err != nil {
		return fail("Adres serwera jest nieprawidłowy.")
	}
	req.Header.Set("Accept", "application/vnd.koreader.v1+json")
	req.Header.Set("x-auth-user", user)
	req.Header.Set("x-auth-key", key)
	resp, err := checkClient(ctx).Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()
	readBody(resp)
	switch {
	case resp.StatusCode == 200:
		return passed("Serwer przyjął login i hasło.")
	case resp.StatusCode == 401:
		return fail("Serwer odrzucił login lub hasło.")
	case isRedirect(resp.StatusCode):
		return redirected(resp.StatusCode)
	}
	return fail("Serwer odpowiedział HTTP %d — to nie wygląda na serwer synchronizacji postępu.", resp.StatusCode)
}

// --- Wallabag ---

// OAuth token (password grant): the same request the Wallabag plugin starts with.
func checkWallabag(ctx context.Context, server, clientID, clientSecret, user, pass string) checkResult {
	form := url.Values{"grant_type": {"password"}, "client_id": {clientID}, "client_secret": {clientSecret},
		"username": {user}, "password": {pass}}
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(server, "/")+"/oauth/v2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return fail("Adres serwera jest nieprawidłowy.")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := checkClient(ctx).Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	json.Unmarshal(readBody(resp), &out)
	switch {
	case resp.StatusCode == 200 && out.AccessToken != "":
		return passed("Wallabag wydał token: login, hasło i klucze działają.")
	case out.Error == "invalid_client":
		return fail("Wallabag nie zna tego Client ID lub secretu.")
	case out.Error == "invalid_grant":
		return fail("Wallabag odrzucił login lub hasło.")
	case out.Error != "":
		return fail("Wallabag odmówił (%s).", out.Error)
	case isRedirect(resp.StatusCode):
		return redirected(resp.StatusCode)
	}
	return fail("Serwer odpowiedział HTTP %d — to nie wygląda na Wallabag.", resp.StatusCode)
}

// --- Dropbox ---

// Token refresh: if Dropbox issues an access token, the app key, secret and refresh token are good.
func checkDropbox(ctx context.Context, key, secret, refresh string) checkResult {
	if key == "" || secret == "" || refresh == "" {
		return fail("Konto Dropbox jest niekompletne — połącz je ponownie (Edytuj).")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {key}, "client_secret": {secret}}
	req, err := http.NewRequestWithContext(ctx, "POST", dropboxTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fail("Nie mogę zbudować żądania do Dropboxa.")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := checkClient(ctx).Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	json.Unmarshal(readBody(resp), &out)
	switch {
	case resp.StatusCode == 200 && out.AccessToken != "":
		return passed("Dropbox przyjął token: App key, secret i połączenie działają (folderu startowego nie sprawdzam).")
	case out.Error == "invalid_grant":
		return fail("Dropbox odrzucił token (połączenie cofnięte albo token unieważniony) — połącz konto ponownie.")
	case out.Error == "invalid_client":
		return fail("Dropbox nie zna tego App key lub secretu.")
	case out.Error != "":
		return fail("Dropbox odmówił (%s).", out.Error)
	}
	if isRedirect(resp.StatusCode) {
		return redirected(resp.StatusCode)
	}
	return fail("Dropbox odpowiedział HTTP %d.", resp.StatusCode)
}

// --- WebDAV ---

func propfind(ctx context.Context, target, user, pass string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", target, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Depth", "0")
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := checkClient(ctx).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	readBody(resp)
	return resp.StatusCode, nil
}

// PROPFIND (Depth 0) on the account address, and when the account has a start folder, on it too: 207 = exists.
func checkWebDAV(ctx context.Context, address, folder, user, pass string) checkResult {
	if address == "" {
		return fail("Konto nie ma adresu serwera.")
	}
	base := strings.TrimRight(address, "/")
	target := base
	folder = strings.Trim(folder, "/")
	if folder != "" {
		target = base + "/" + folder
	}
	code, err := propfind(ctx, target, user, pass)
	if err != nil {
		return unreachable(err)
	}
	switch {
	case code == 207 || code == 200:
		return passed("Serwer WebDAV przyjął login.")
	case code == 401 || code == 403:
		return fail("Serwer odrzucił login lub hasło (HTTP %d).", code)
	case isRedirect(code):
		return redirected(code)
	case code == 404 && folder != "":
		// the address may be fine while the folder itself is missing -- we tell them apart so as not to blame the password
		if c2, err := propfind(ctx, base, user, pass); err == nil && (c2 == 207 || c2 == 200) {
			return fail("Logowanie działa, ale folderu „/%s” nie ma na serwerze.", folder)
		}
	}
	return fail("Serwer odpowiedział HTTP %d — sprawdź adres (WebDAV zwykle kończy się ścieżką, np. /dav/Koofr).", code)
}

// Target folder (statistics/vocabulary builder): PROPFIND Depth 0 directly on the folder. Distinguishes a wrong login, a missing
// folder and a wrong server address. An empty folder means the account root.
func checkWebDAVFolder(ctx context.Context, address, folder, user, pass string) checkResult {
	if address == "" {
		return fail("Konto nie ma adresu serwera.")
	}
	base := strings.TrimRight(address, "/")
	folder = strings.Trim(folder, "/")
	target, shown := base, "główny folder konta"
	if folder != "" {
		target, shown = base+"/"+folder, "folder „/"+folder+"”"
	}
	code, err := propfind(ctx, target, user, pass)
	if err != nil {
		return unreachable(err)
	}
	switch {
	case code == 207 || code == 200:
		return passed("Jest " + shown + ", a login działa (uprawnień zapisu nie sprawdzam).")
	case code == 401 || code == 403:
		return fail("Serwer odrzucił login lub hasło (HTTP %d).", code)
	case isRedirect(code):
		return redirected(code)
	case code == 404 && folder != "":
		if c2, err := propfind(ctx, base, user, pass); err == nil && (c2 == 207 || c2 == 200) {
			return fail("Logowanie działa, ale folderu „/%s” nie ma na koncie. Utwórz go (np. w przeglądarce plików konta) albo wpisz inny.", folder)
		}
	}
	return fail("Serwer odpowiedział HTTP %d — sprawdź adres konta (WebDAV zwykle kończy się ścieżką, np. /dav/Koofr).", code)
}

// --- Rosetta (OpenAI-compatible API) ---

// One short chat/completions request with a Bearer header, as in rosetta_ai.lua. We do not copy the
// provider's response into the message (it could contain part of the key) -- only the code and the conclusion.
func checkRosetta(ctx context.Context, endpoint, model, key string) checkResult {
	if u, err := url.Parse(endpoint); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fail("Adres API jest nieprawidłowy (oczekiwany https://…/chat/completions).")
	}
	body, _ := json.Marshal(map[string]any{
		"model":      model,
		"max_tokens": 5,
		"messages":   []map[string]string{{"role": "user", "content": "Say OK."}},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(string(body)))
	if err != nil {
		return fail("Adres API jest nieprawidłowy.")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := checkClient(ctx).Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()
	var out struct {
		Choices []json.RawMessage `json:"choices"`
	}
	json.Unmarshal(readBody(resp), &out)
	switch c := resp.StatusCode; {
	case c == 200 && len(out.Choices) > 0:
		return passed("Model „" + model + "” odpowiedział: adres, model i klucz działają.")
	case c == 200:
		return fail("Serwer odpowiedział HTTP 200, ale bez odpowiedzi modelu — to nie wygląda na API zgodne z OpenAI.")
	case c == 401 || c == 403:
		return fail("Dostawca odrzucił klucz API (HTTP %d).", c)
	case c == 402:
		return fail("Dostawca odmówił (HTTP 402) — zwykle brakuje środków na koncie.")
	case c == 404:
		return fail("Pod tym adresem nic nie ma (HTTP 404) — adres ma kończyć się na /chat/completions, a model musi istnieć u dostawcy.")
	case c == 400 || c == 422:
		return fail("Dostawca odrzucił żądanie (HTTP %d) — sprawdź nazwę modelu „%s”.", c, model)
	case c == 429:
		return fail("Dostawca ogranicza liczbę zapytań (HTTP 429) — klucz jest przyjęty, ale limit wyczerpany.")
	case isRedirect(c):
		return redirected(c)
	}
	return fail("Dostawca odpowiedział HTTP %d.", resp.StatusCode)
}

// --- FTP ---

// Plain FTP (FTPS and SFTP are not supported, as in KOReader): connect, USER, PASS, QUIT. No listing and no folder check.
func checkFTP(ctx context.Context, address, user, pass string) checkResult {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return fail("Adres FTP jest nieprawidłowy (oczekiwany ftp://serwer).")
	}
	if ftpBadText(user) || ftpBadText(pass) {
		// PrintfLine does not filter CR/LF: a login "jan\r\nDELE x" would send the server a second command.
		return fail("Login lub hasło FTP zawiera znak nowej linii albo bajt zerowy — popraw konto (Edytuj).")
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "21")
	}
	conn, err := dialPolicyFrom(ctx).dialer(checkTimeout).DialContext(ctx, "tcp", host)
	if err != nil {
		return unreachable(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(checkTimeout))
	tp := textproto.NewConn(conn)
	if _, _, err := tp.ReadResponse(220); err != nil {
		return fail("To nie wygląda na serwer FTP: %s.", ftpErr(err))
	}
	if user == "" {
		user, pass = "anonymous", "anonymous@"
	}
	if err := tp.PrintfLine("USER %s", user); err != nil {
		return unreachable(err)
	}
	code, _, err := tp.ReadResponse(0)
	if err != nil {
		return fail("Serwer FTP nie odpowiedział na login: %s.", ftpErr(err))
	}
	if code == 331 {
		if err := tp.PrintfLine("PASS %s", pass); err != nil {
			return unreachable(err)
		}
		if code, _, err = tp.ReadResponse(0); err != nil {
			return fail("Serwer FTP nie odpowiedział na hasło: %s.", ftpErr(err))
		}
	}
	tp.PrintfLine("QUIT")
	switch {
	case code == 230:
		return passed("Serwer FTP przyjął login (folderu startowego i uprawnień zapisu nie sprawdzam).")
	case code == 530 || code == 331 || code == 332:
		return fail("Serwer FTP odrzucił login lub hasło.")
	}
	return fail("Serwer FTP odpowiedział kodem %d.", code)
}

// ftpBadText: characters that end or cut off a command in an FTP command line.
func ftpBadText(s string) bool { return strings.ContainsAny(s, "\r\n\x00") }

func ftpErr(err error) string {
	var pe *textproto.Error
	if errors.As(err, &pe) {
		return "kod " + strconv.Itoa(pe.Code)
	}
	return netReason(err)
}
