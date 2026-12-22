package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The header that web/app.js attaches to every /api/* request in the
// desktop panel - enforced by guard() as CSRF defense (simple
// cross-site requests cannot set non-standard headers without
// a CORS preflight, and the desktop never answers Access-Control-Allow-*,
// so the browser will not get consent). Must be identical to HDR in app.js.
const guardHeader = "X-Koligilo"

// Desktop mode (TASK-15): one process, two modes.
//   - "local" (default): this computer IS the server - an embedded Store in
//     the user's configuration directory, the reader API on a separate listener
//     (0.0.0.0:7210, only /api/v1/*), the panel on 127.0.0.1 behind guard()
//     serves /api/admin/* locally, without a token.
//   - "remote" ("Mój serwer", my server): the panel + a /api/admin/* proxy to an external
//     server with the administrator token attached (the former behavior).
// UDP discovery answers readers with the server address in both modes.

const (
	DiscoveryPort     = 47470
	DesktopPort       = 47471
	DevicePort        = 7210
	DefaultRendezvous = "https://koligilo.sypian.ski" // like DEFAULT_RENDEZVOUS in main.lua
	discoveryAsk      = "koligilo?"
	ModeLocal         = "local"
	ModeRemote        = "remote"
)

type LocalConfig struct {
	Mode       string `json:"mode,omitempty"`   // "local" | "remote"
	Chosen     bool   `json:"chosen,omitempty"` // the user went through the wizard
	Server     string `json:"server"`
	AdminToken string `json:"admin_token"`
	PublicURL  string `json:"public_url,omitempty"` // desktop mode: the address for readers overridden in the panel
	// TASK-76: the user turned off checking for new app versions (on by default).
	NoUpdateCheck bool `json:"no_update_check,omitempty"`
	// TASK-98: the update channel for the app and (through it) the plugins on readers: "" / "stable" or "beta".
	// Also read by koligilo.app (Sparkle: the allowed "beta" channel), so the field name is part of the contract.
	UpdateChannel string `json:"update_channel,omitempty"`
}

type Desktop struct {
	mu   sync.Mutex
	cfg  LocalConfig
	path string

	// embedded server - always open, so the mode can be switched without a restart
	st       *Store
	gal      *Gallery
	adminMux http.Handler // Server with trustAdmin - ONLY behind guard() on 127.0.0.1
	devMux   http.Handler // a separate Server without admin trust, filtered down to /api/v1/*
	devAddr  string
	devPort  int
	devUp    bool
	devErr   string
	beta     *betaPlugin // the beta plugin for readers on the beta channel (TASK-98)
	upd      *Updater    // checking and downloading new app versions (TASK-76)
	fb       *Feedback   // the feedback form in the panel (TASK-93)
	moving   bool        // migration in progress - readers get 503 instead of a write that would be lost
	// the last reader query through LAN discovery (UDP) - for a firewall hint:
	// UDP gets through, but sync (TCP) does not.
	discAt   time.Time
	discPeer string
	// public_url of the external server in "Mój serwer" mode (TASK-84), remembered for
	// the needs of answering LAN discovery (the UDP loop cannot wait for the network)
	remPub     string
	remPubFor  string
	remPubAt   time.Time
	remPubBusy bool
}

func configPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "koligilo", "config.json")
}

// defaultDataDir: the embedded server's data next to config.json, in the serve --data format.
func defaultDataDir() string { return filepath.Join(filepath.Dir(configPath()), "dane") }

// load reads config.json and migrates the old configuration: whoever had an
// external server set stays in "Mój serwer" mode (nothing switches by itself).
func (dk *Desktop) load() {
	dk.path = configPath()
	if b, err := os.ReadFile(dk.path); err == nil {
		json.Unmarshal(b, &dk.cfg)
	}
	if dk.cfg.Mode == "" {
		if dk.cfg.Server != "" {
			dk.cfg.Mode, dk.cfg.Chosen = ModeRemote, true
		} else {
			dk.cfg.Mode = ModeLocal
		}
	}
	if dk.cfg.Mode == ModeRemote && dk.cfg.Server == "" {
		dk.cfg.Mode = ModeLocal
	}
}

func (dk *Desktop) save() error {
	os.MkdirAll(filepath.Dir(dk.path), 0o700)
	b, _ := json.MarshalIndent(dk.cfg, "", "  ")
	return os.WriteFile(dk.path, b, 0o600)
}

func (dk *Desktop) get() LocalConfig {
	dk.mu.Lock()
	defer dk.mu.Unlock()
	return dk.cfg
}

func (dk *Desktop) update(f func(c *LocalConfig)) error {
	dk.mu.Lock()
	defer dk.mu.Unlock()
	f(&dk.cfg)
	return dk.save()
}

func (dk *Desktop) mode() string { return dk.get().Mode }

// NewDesktop opens the embedded server in the data directory and builds both routers.
// devListen is the reader API listen address (e.g. ":7210"); the listener itself
// starts in startDevices().
func NewDesktop(data, devListen, rendezvous string) (*Desktop, error) {
	dk := &Desktop{devAddr: devListen, upd: NewUpdater(), fb: NewFeedback()}
	dk.load()
	st, _, err := OpenStore(data) // admin token unnecessary: the local panel is trusted
	if err != nil {
		return nil, err
	}
	dk.st, dk.gal = st, NewGallery(st)
	rv := NewRendezvous()
	if rendezvous == "" {
		rendezvous = DefaultRendezvous // readers open code-pairing sessions there
	}
	rvc := rvClient{self: rv, remote: strings.TrimRight(rendezvous, "/")}
	dk.beta = newBetaPlugin(data)
	local := &Server{st: st, rv: rv, rvc: rvc, gal: dk.gal, pubFn: dk.publicURL, pubErr: dk.readerListenErr, trustAdmin: true, beta: dk.beta}
	dev := &Server{st: st, rv: rv, rvc: rvc, gal: dk.gal, pubFn: dk.publicURL, pubErr: dk.readerListenErr, beta: dk.beta}
	dk.adminMux = local.Routes()
	dk.devMux = dk.deviceOnly(dev.Routes())
	if _, p, err := net.SplitHostPort(devListen); err == nil {
		dk.devPort, _ = strconv.Atoi(p)
	}
	return dk, nil
}

// deviceOnly: the network listener lets through ONLY the reader API. The panel,
// static files and /api/admin/* are 404 here (AC4) - regardless of the fact that this
// Server instance requires an administrator token anyway.
func (dk *Desktop) deviceOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/v1/") && p != "/koligilo.koplugin.zip" && p != betaZipPath {
			http.NotFound(w, r)
			return
		}
		dk.mu.Lock()
		mode, moving := dk.cfg.Mode, dk.moving
		dk.mu.Unlock()
		if p == "/api/v1/ping" {
			h.ServeHTTP(w, r)
			return
		}
		if moving {
			writeJSON(w, 503, map[string]string{"error": "koligilo przenosi dane — spróbuj za chwilę"})
			return
		}
		// "Mój serwer": the local store does not accept sync (readers
		// must not diverge into two places). After migration we let through
		// only what goes through Server.device - and it will answer 410 with the new address.
		if mode != ModeLocal {
			viaDevice := p == "/api/v1/sync" || strings.HasPrefix(p, "/api/v1/plugins")
			if dk.st.MovedTo() == "" || !viaDevice {
				writeJSON(w, 503, map[string]string{"error": "ten komputer nie jest teraz serwerem koligilo (panel wskazuje własny serwer)"})
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

// startDevices starts the reader API listener if it is not running yet.
// Once started it stays - behavior is decided by the mode (deviceOnly).
func (dk *Desktop) startDevices() {
	dk.mu.Lock()
	defer dk.mu.Unlock()
	if dk.devUp {
		return
	}
	ln, err := net.Listen("tcp", dk.devAddr)
	if err != nil {
		dk.devErr = fmt.Sprintf("nie mogę nasłuchiwać na %s: %v (czy działa tu jeszcze osobny koligilo serve?)", dk.devAddr, err)
		log.Print(dk.devErr)
		return
	}
	dk.devUp, dk.devErr = true, ""
	dk.devPort = ln.Addr().(*net.TCPAddr).Port
	log.Printf("koligilo: API czytników na %s", ln.Addr())
	go newHTTPServer(dk.devMux).Serve(ln)
}

// readerListenErr (TASK-84): the reader listener tried to start and did not come up
// (port in use etc.). The address from publicURL would then point at a port where
// someone else is listening - and a foreign koligilo will answer 401 and the reader will delete its token.
func (dk *Desktop) readerListenErr() error {
	dk.mu.Lock()
	defer dk.mu.Unlock()
	if dk.cfg.Mode != ModeLocal || dk.devUp || dk.devErr == "" {
		return nil
	}
	return errors.New("nasłuch dla czytników nie działa: " + dk.devErr)
}

// remoteReaderURL ("Mój serwer" mode, TASK-84): the server address for the reader. The reader
// should get the server's public_url - the address under which the server sees itself - and not
// the address the panel uses to reach it (Tailscale, tunnel, localhost); c.Server only
// when the server does not know public_url. fresh=true asks the server immediately (cable); otherwise
// it takes the cache and refreshes it in the background (LAN discovery).
func (dk *Desktop) remoteReaderURL(c LocalConfig, fresh bool) (string, error) {
	dk.mu.Lock()
	same := dk.remPubFor == c.Server
	pub, known := dk.remPub, same && time.Since(dk.remPubAt) < remotePublicCacheTTL
	busy := dk.remPubBusy
	dk.mu.Unlock()
	if !same {
		pub = "" // the cache concerns a different server
	}
	switch {
	case fresh:
		if p, ok := dk.refreshRemotePublic(c); ok {
			pub = p
		}
	case !known && !busy:
		go dk.refreshRemotePublic(c) // until the response: the last known value or c.Server
	}
	cand := pub
	if cand == "" {
		cand = c.Server
	}
	u, err := readerURLOK(cand)
	if err != nil {
		return "", readerURLErr(cand, err)
	}
	return u, nil
}

// refreshRemotePublic fetches public_url from the external server's /api/admin/state
// (short timeout, no redirects - it carries the admin token) and remembers it.
func (dk *Desktop) refreshRemotePublic(c LocalConfig) (string, bool) {
	dk.mu.Lock()
	dk.remPubBusy = true
	dk.mu.Unlock()
	pub := ""
	ok := false
	if req, err := http.NewRequest("GET", c.Server+"/api/admin/state", nil); err == nil {
		req.Header.Set("Authorization", "Bearer "+c.AdminToken)
		if resp, err := adminHTTPClient(10 * time.Second).Do(req); err == nil {
			var st struct {
				PublicURL string `json:"public_url"`
			}
			if resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&st) == nil {
				pub, ok = strings.TrimSpace(st.PublicURL), true
			}
			resp.Body.Close()
		}
	}
	dk.mu.Lock()
	dk.remPubBusy = false
	if ok {
		dk.remPub, dk.remPubFor, dk.remPubAt = pub, c.Server, time.Now()
	}
	dk.mu.Unlock()
	return pub, ok
}

// publicURL: the embedded server's address for readers - overridden in the panel
// or detected (the private address of a LAN card, then Tailscale 100.x).
func (dk *Desktop) publicURL() string {
	if c := dk.get(); c.PublicURL != "" {
		return c.PublicURL
	}
	return dk.urlFor(lanIP(nil))
}

func (dk *Desktop) urlFor(ip string) string {
	if ip == "" {
		return ""
	}
	dk.mu.Lock()
	port := dk.devPort
	dk.mu.Unlock()
	return "http://" + net.JoinHostPort(ip, strconv.Itoa(port))
}

var tailscaleNet = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// ifAddr: an interface's IPv4 address together with its name (for filtering out virtual cards).
type ifAddr struct {
	net  *net.IPNet
	name string
}

// virtualIfaceMarks: fragments of card names that are not the network the
// reader is on (WSL/Hyper-V "vEthernet", VirtualBox, VMware, Docker, libvirt bridges...).
// A card with such a private address is a last resort, not the first choice.
var virtualIfaceMarks = []string{
	"vethernet", "hyper-v", "virtualbox", "vbox", "vmware", "vmnet", "wsl",
	"docker", "veth", "br-", "virbr", "podman", "pseudo", "isatap", "teredo",
}

func virtualIface(name string) bool {
	n := strings.ToLower(name)
	for _, m := range virtualIfaceMarks {
		if strings.Contains(n, m) {
			return true
		}
	}
	return false
}

// localIPv4s collects the IPv4 addresses of running interfaces (without loopback).
func localIPv4s() []ifAddr {
	var out []ifAddr
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				out = append(out, ifAddr{net: n, name: ifc.Name})
			}
		}
	}
	return out
}

// routeIP: the address the system would use to reach the world (the card with the default route).
// UDP "connect" sends no packet - it only queries the routing table.
func routeIP() net.IP {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer c.Close()
	if ua, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return ua.IP
	}
	return nil
}

// lanIP picks this computer's IPv4 address for the reader: first from the subnet of
// the asking reader (discovery), then the private address of a real LAN card
// (preferably the one with the default route), only then Tailscale, and last
// the private address of a virtual card. A reader on a home network usually has no
// Tailscale, so a 100.x address would be unreachable for it; whoever reads through
// Tailscale types the address in the panel ("Adres dla czytników", the address for readers).
func lanIP(peer net.IP) string {
	return pickIP(localIPv4s(), peer, routeIP())
}

func pickIP(addrs []ifAddr, peer, route net.IP) string {
	var lan, ts, virt string
	for _, a := range addrs {
		ip := a.net.IP
		if peer != nil && a.net.Contains(peer) && !tailscaleNet.Contains(ip) {
			return ip.String()
		}
		switch {
		case tailscaleNet.Contains(ip):
			if ts == "" {
				ts = ip.String()
			}
		case ip.IsPrivate() && virtualIface(a.name):
			if virt == "" {
				virt = ip.String()
			}
		case ip.IsPrivate():
			if route != nil && ip.Equal(route) {
				return ip.String()
			}
			if lan == "" {
				lan = ip.String()
			}
		}
	}
	for _, s := range []string{lan, ts, virt} {
		if s != "" {
			return s
		}
	}
	return ""
}

func normalizeServer(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return "", errors.New("podaj adres serwera")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", errors.New("to nie wygląda na adres serwera")
	}
	return s, nil
}

// adminHTTPClient (TASK-68.4): the client for requests that carry the
// administrator token. It does not follow redirects: Go strips Authorization
// only when the host changes, so an https->http redirect to the same host
// would send the token in clear text. A 3xx response goes back to the caller, who
// turns it into a message (redirectError).
func adminHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func redirectStatus(code int) bool { return code >= 300 && code <= 399 }

// redirectError: the server answered with a redirect (e.g. nginx http->https) -
// we say where to, and ask to enter that address instead of silently following it.
// path is the request path; we cut it off the target address to suggest
// just the server address.
func redirectError(resp *http.Response, path string) error {
	loc := resp.Header.Get("Location")
	if loc == "" {
		return fmt.Errorf("serwer odpowiada przekierowaniem (HTTP %d) bez adresu — sprawdź adres serwera", resp.StatusCode)
	}
	target := loc
	if resp.Request != nil && resp.Request.URL != nil {
		if u, err := resp.Request.URL.Parse(loc); err == nil {
			u.User, u.RawQuery, u.ForceQuery, u.Fragment = nil, "", false, ""
			p, _, _ := strings.Cut(path, "?")
			target = strings.TrimRight(strings.TrimSuffix(u.String(), p), "/")
		}
	}
	return fmt.Errorf("serwer przekierowuje na %s — wpisz w panelu ten adres serwera", clip(target, 200))
}

// checkServer checks the address and token, returning a human-readable message.
func checkServer(server, token string) error {
	c := adminHTTPClient(8 * time.Second)
	resp, err := c.Get(server + "/api/v1/ping")
	if err != nil {
		return fmt.Errorf("nie mogę połączyć się z %s — sprawdź adres i internet (%v)", server, err)
	}
	resp.Body.Close()
	if redirectStatus(resp.StatusCode) {
		return redirectError(resp, "/api/v1/ping")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("pod %s odpowiada coś, co nie jest serwerem koligilo (HTTP %d)", server, resp.StatusCode)
	}
	req, _ := http.NewRequest("GET", server+"/api/admin/state", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if redirectStatus(resp.StatusCode) {
		return redirectError(resp, "/api/admin/state")
	}
	if resp.StatusCode == 401 {
		return errors.New("serwer działa, ale token administratora jest niepoprawny")
	}
	return nil
}

// remoteDo: a request to the external server with the administrator token.
// A redirect is not followed (adminHTTPClient) - it comes back as an error.
func remoteDo(method, server, token, path, ctype string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(method, server+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := adminHTTPClient(5 * time.Minute).Do(req)
	if err != nil {
		return nil, fmt.Errorf("serwer nie odpowiada: %w", err)
	}
	if redirectStatus(resp.StatusCode) {
		resp.Body.Close()
		return nil, redirectError(resp, path)
	}
	return resp, nil
}

func (dk *Desktop) configView() map[string]any {
	c := dk.get()
	dk.mu.Lock()
	up, derr, port := dk.devUp, dk.devErr, dk.devPort
	discAt, discPeer := dk.discAt, dk.discPeer
	dk.mu.Unlock()
	var disc any
	if !discAt.IsZero() {
		disc = map[string]any{"at": discAt, "peer": discPeer}
	}
	return map[string]any{
		"configured":      c.Mode == ModeLocal || c.Server != "",
		"chosen":          c.Chosen,
		"mode":            c.Mode,
		"server":          c.Server,
		"public_url":      dk.publicURL(),
		"public_override": c.PublicURL != "",
		"device_port":     port,
		"os":              runtime.GOOS,
		"last_discovery":  disc,
		"device_up":       up,
		"device_error":    derr,
		"moved_to":        dk.st.MovedTo(),
		"data_dir":        dk.st.Dir(),
		"local":           dk.st.summary(),
	}
}

func (dk *Desktop) Routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/local/config", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, dk.configView())
	})
	// "Mój serwer": check the address and token, switch the panel to proxy.
	m.HandleFunc("POST /api/local/config", func(w http.ResponseWriter, r *http.Request) {
		var in LocalConfig
		if !readJSON(w, r, &in) {
			return
		}
		srv, err := normalizeServer(in.Server)
		if err == nil {
			err = checkServer(srv, strings.TrimSpace(in.AdminToken))
		}
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := dk.update(func(c *LocalConfig) {
			c.Mode, c.Chosen, c.Server, c.AdminToken = ModeRemote, true, srv, strings.TrimSpace(in.AdminToken)
		}); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// Switching the mode without a restart and without touching local data.
	m.HandleFunc("POST /api/local/mode", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode string `json:"mode"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		switch {
		case in.Mode == ModeRemote && dk.get().Server == "":
			writeJSON(w, 400, map[string]string{"error": "najpierw podaj adres i token swojego serwera"})
			return
		case in.Mode != ModeLocal && in.Mode != ModeRemote:
			writeJSON(w, 400, map[string]string{"error": "nieznany tryb"})
			return
		}
		if err := dk.update(func(c *LocalConfig) { c.Mode, c.Chosen = in.Mode, true }); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if in.Mode == ModeLocal {
			dk.startDevices()
		}
		writeJSON(w, 200, dk.configView())
	})
	// the former "Zmień serwer" (change server): forget the external server, return to desktop mode
	m.HandleFunc("POST /api/local/disconnect", func(w http.ResponseWriter, r *http.Request) {
		dk.update(func(c *LocalConfig) {
			*c = LocalConfig{Mode: ModeLocal, Chosen: true, PublicURL: c.PublicURL, NoUpdateCheck: c.NoUpdateCheck, UpdateChannel: c.UpdateChannel}
		})
		dk.startDevices()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	m.HandleFunc("POST /api/local/public-url", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			URL string `json:"url"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		u := ""
		if strings.TrimSpace(in.URL) != "" {
			var err error
			// the same rule as in the plugin (TASK-84): an address the reader will not accept
			// is not saved - otherwise pairing would end in an orphan
			if u, err = readerURLOK(in.URL); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
		}
		dk.update(func(c *LocalConfig) { c.PublicURL = u })
		writeJSON(w, 200, dk.configView())
	})
	// a copy of this computer's data (regardless of mode)
	m.HandleFunc("GET /api/local/export", func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		if err := ExportArchive(dk.st, &buf); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", `attachment; filename="koligilo-komputer-`+time.Now().Format("2006-01-02")+`.tar.gz"`)
		w.Write(buf.Bytes())
	})
	m.HandleFunc("POST /api/local/move", dk.handleMoveOut)
	m.HandleFunc("POST /api/local/move-here", dk.handleMoveHere)
	dk.usbRoutes(m)
	dk.updateRoutes(m)
	dk.feedbackRoutes(m)
	// /api/admin/*: in desktop mode the embedded server handles it, in "Mój serwer"
	// mode a proxy - the browser does not know the token, this process attaches it.
	m.HandleFunc("/api/admin/", func(w http.ResponseWriter, r *http.Request) {
		c := dk.get()
		if c.Mode == ModeLocal {
			dk.adminMux.ServeHTTP(w, r)
			return
		}
		if c.Server == "" {
			writeJSON(w, 409, map[string]string{"error": "nie wybrano jeszcze serwera"})
			return
		}
		target, _ := url.Parse(c.Server)
		p := httputil.NewSingleHostReverseProxy(target)
		orig := p.Director
		p.Director = func(req *http.Request) {
			orig(req)
			req.Host = target.Host
			req.Header.Set("Authorization", "Bearer "+c.AdminToken)
			// Our defense header and the browser's cookies are a matter
			// of this proxy side only - the server does not need them.
			req.Header.Del(guardHeader)
			req.Header.Del("Cookie")
		}
		// Security headers are set by this process (withSecurityHeaders) -
		// the same ones from the server would be duplicated in the response.
		p.ModifyResponse = func(res *http.Response) error {
			for k := range securityHeaders {
				res.Header.Del(k)
			}
			return nil
		}
		p.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
			writeJSON(w, 502, map[string]string{"error": "serwer nie odpowiada: " + err.Error()})
		}
		p.ServeHTTP(w, r)
	})
	sub, _ := fs.Sub(webFS, "web")
	// "/" without a method: "GET /" collides in ServeMux (Go 1.22+) with "/api/admin/"
	m.Handle("/", http.FileServerFS(sub))
	return m
}

func (dk *Desktop) setMoving(v bool) {
	dk.mu.Lock()
	dk.moving = v
	dk.mu.Unlock()
}

// moveOut: the computer -> your own server. Export the local state, import on
// the server, then the local store answers readers with 410 {moved_to}.
// During migration the reader API gives 503 - a write in that window would be lost,
// and a premature 410 would send the reader to a server that does not know it yet
// (401 = the plugin deletes its token).
func (dk *Desktop) moveOut(server, token string, replace bool) (ImportSummary, int, error) {
	srv, err := normalizeServer(server)
	if err == nil {
		err = checkServer(srv, token)
	}
	if err != nil {
		return ImportSummary{}, 400, err
	}
	dk.setMoving(true)
	defer dk.setMoving(false)
	var buf bytes.Buffer
	if err := ExportArchive(dk.st, &buf); err != nil {
		return ImportSummary{}, 500, err
	}
	q := ""
	if replace {
		q = "?replace=1"
	}
	resp, err := remoteDo("POST", srv, token, "/api/admin/import"+q, "application/gzip", &buf)
	if err != nil {
		return ImportSummary{}, 502, err
	}
	var out struct {
		Error    string        `json:"error"`
		Imported ImportSummary `json:"imported"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		if out.Error == "" {
			out.Error = fmt.Sprintf("serwer odrzucił import (HTTP %d) — czy działa na nim koligilo ≥ 0.4?", resp.StatusCode)
		}
		return ImportSummary{}, resp.StatusCode, errors.New(out.Error)
	}
	// We direct readers to the address under which the server sees itself (public_url),
	// and when it does not know it - to the address given in the panel.
	moved := srv
	if resp, err := remoteDo("GET", srv, token, "/api/admin/state", "", nil); err == nil {
		var st struct {
			PublicURL string `json:"public_url"`
		}
		json.NewDecoder(resp.Body).Decode(&st)
		resp.Body.Close()
		if u, err := checkMoveURL(st.PublicURL); err == nil {
			moved = u
		}
	}
	if err := dk.st.SetMovedTo(moved); err != nil {
		return ImportSummary{}, 500, err
	}
	dk.update(func(c *LocalConfig) { c.Mode, c.Chosen, c.Server, c.AdminToken = ModeRemote, true, srv, token })
	dk.startDevices() // someone has to issue the 410 redirects
	return out.Imported, 200, nil
}

// moveHere: your own server -> the computer. Import the export from the server into the local
// store, then the server redirects readers to this computer's address.
func (dk *Desktop) moveHere(replace bool) (ImportSummary, int, error) {
	c := dk.get()
	if c.Mode != ModeRemote || c.Server == "" {
		return ImportSummary{}, 409, errors.New("panel nie jest połączony z własnym serwerem")
	}
	if !replace && !dk.st.Empty() && dk.st.MovedTo() == "" {
		return ImportSummary{}, 409, &errNotEmpty{dk.st.summary()}
	}
	dk.startDevices()
	pub := dk.publicURL()
	if _, err := checkMoveURL(pub); err != nil {
		return ImportSummary{}, 409, errors.New("nie znam adresu tego komputera w sieci — wpisz go w polu „Adres dla czytników”")
	}
	// During the export the server answers readers with 503 (TASK-70) - a write in that
	// window would not get into the export and would be lost after readers are redirected.
	// An older server does not know this route (404/405): we migrate as before.
	remoteMoving(c.Server, c.AdminToken, true)
	defer func() {
		if dk.get().Mode != ModeLocal { // migration did not finish: the server works again
			remoteMoving(c.Server, c.AdminToken, false)
		}
	}()
	resp, err := remoteDo("GET", c.Server, c.AdminToken, "/api/admin/export", "", nil)
	if err != nil {
		return ImportSummary{}, 502, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ImportSummary{}, 502, fmt.Errorf("serwer nie oddał eksportu (HTTP %d) — czy działa na nim koligilo ≥ 0.4?", resp.StatusCode)
	}
	sum, err := ImportArchive(dk.st, dk.gal, resp.Body, true)
	if err != nil {
		return ImportSummary{}, 500, err
	}
	b, _ := json.Marshal(map[string]string{"moved_to": pub})
	mr, err := remoteDo("POST", c.Server, c.AdminToken, "/api/admin/moved", "application/json", bytes.NewReader(b))
	if err == nil {
		mr.Body.Close()
		if mr.StatusCode != 200 {
			err = fmt.Errorf("HTTP %d", mr.StatusCode)
		}
	}
	if err != nil {
		return sum, 502, fmt.Errorf("dane skopiowane, ale serwer nie przyjął przekierowania czytników (%v) — panel zostaje przy serwerze", err)
	}
	dk.update(func(c *LocalConfig) { c.Mode, c.Chosen = ModeLocal, true })
	return sum, 200, nil
}

// remoteMoving turns the "migrating" state on/off on the server (best
// effort: an error does not abort the migration, the server expires it itself anyway).
func remoteMoving(server, token string, on bool) {
	b, _ := json.Marshal(map[string]bool{"on": on})
	if resp, err := remoteDo("POST", server, token, "/api/admin/moving", "application/json", bytes.NewReader(b)); err == nil {
		resp.Body.Close()
	}
}

func (dk *Desktop) handleMoveOut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Server     string `json:"server"`
		AdminToken string `json:"admin_token"`
		Replace    bool   `json:"replace"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	sum, code, err := dk.moveOut(in.Server, strings.TrimSpace(in.AdminToken), in.Replace)
	moveReply(w, sum, code, err)
}

func (dk *Desktop) handleMoveHere(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Replace bool `json:"replace"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	sum, code, err := dk.moveHere(in.Replace)
	moveReply(w, sum, code, err)
}

func moveReply(w http.ResponseWriter, sum ImportSummary, code int, err error) {
	if err != nil {
		var ne *errNotEmpty
		writeJSON(w, code, map[string]any{"error": err.Error(), "needs_replace": errors.As(err, &ne) || code == 409})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "imported": sum})
}

// discovery: the reader broadcasts "koligilo?" on DiscoveryPort, we answer
// "koligilo;<server address>" - in desktop mode with this computer's address
// from the reader's subnet, in "Mój serwer" mode with the external server's address.
func (dk *Desktop) discovery() {
	pc, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", DiscoveryPort))
	if err != nil {
		log.Printf("discovery UDP niedostępne (%v) — czytniki poproszą o ręczny adres", err)
		return
	}
	buf := make([]byte, 64)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(200 * time.Millisecond) // a persistent socket error must not spin the loop at 100% CPU
			continue
		}
		if strings.TrimSpace(string(buf[:n])) != discoveryAsk {
			continue
		}
		dk.noteDiscovery(addr)
		if u := dk.discoveryAnswer(addr); u != "" {
			pc.WriteTo([]byte("koligilo;"+u), addr)
			log.Printf("czytnik %s pyta o serwer → %s", addr, u)
		}
	}
}

func (dk *Desktop) noteDiscovery(addr net.Addr) {
	peer := ""
	if ua, ok := addr.(*net.UDPAddr); ok {
		peer = ua.IP.String()
	}
	dk.mu.Lock()
	dk.discAt, dk.discPeer = time.Now(), peer
	dk.mu.Unlock()
}

// discoveryAnswer: the address to answer LAN discovery with, or "" (no answer -
// the reader will fall back to a code). We answer only with an address the plugin will accept
// (readerURLOK), and we do not answer when the reader listener is not running (TASK-84).
func (dk *Desktop) discoveryAnswer(addr net.Addr) string {
	c := dk.get()
	var u string
	switch {
	case c.Mode == ModeRemote:
		r, err := dk.remoteReaderURL(c, false)
		if err != nil {
			log.Printf("wykrywanie w LAN: bez odpowiedzi — %v", err)
			return ""
		}
		return r
	case dk.st.MovedTo() != "":
		u = dk.st.MovedTo()
	default:
		if err := dk.readerListenErr(); err != nil {
			log.Printf("wykrywanie w LAN: bez odpowiedzi — %v", err)
			return ""
		}
		if c.PublicURL != "" {
			u = c.PublicURL
		} else {
			var peer net.IP
			if ua, ok := addr.(*net.UDPAddr); ok {
				peer = ua.IP
			}
			u = dk.urlFor(lanIP(peer))
		}
	}
	if u == "" {
		return ""
	}
	r, err := readerURLOK(u)
	if err != nil {
		log.Printf("wykrywanie w LAN: bez odpowiedzi — %v", readerURLErr(u, err))
		return ""
	}
	return r
}

type desktopOpts struct {
	port       int    // panel (127.0.0.1)
	devListen  string // reader API (e.g. ":7210")
	data       string // the embedded server's data
	rendezvous string
	open       bool
}

func runDesktop(o desktopOpts) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", o.port))
	if err != nil {
		// already running (second launch) - just open the browser
		if o.open {
			openURL(fmt.Sprintf("http://127.0.0.1:%d/", o.port))
		}
		return fmt.Errorf("port %d zajęty — koligilo już działa? (%w)", o.port, err)
	}
	dk, err := NewDesktop(o.data, o.devListen, o.rendezvous)
	if err != nil {
		return err
	}
	if dk.mode() == ModeLocal || dk.st.MovedTo() != "" {
		dk.startDevices()
	}
	go dk.discovery()
	startGalleryTicker(dk.gal, func() bool { return dk.mode() == ModeLocal })
	u := fmt.Sprintf("http://127.0.0.1:%d/", o.port)
	if dk.mode() == ModeLocal {
		fmt.Printf("koligilo %s — ten komputer jest serwerem (czytniki: %s, dane: %s)\n", Version, dk.publicURL(), o.data)
	} else {
		fmt.Printf("koligilo %s — panel własnego serwera %s\n", Version, dk.get().Server)
	}
	fmt.Printf("panel: %s  (Ctrl+C kończy)\n", u)
	if o.open {
		openURL(u)
	}
	return newHTTPServer(guard(o.port, dk.Routes())).Serve(ln)
}

// guard wraps the desktop panel's mux with CSRF and DNS-rebinding defense.
// We listen only on 127.0.0.1, but that is not enough: any page in the same
// browser can send a request to 127.0.0.1:<port>, and DNS rebinding
// (a domain whose A record changes to 127.0.0.1 after the first resolution)
// bypasses even the same-origin CORS restriction for reads. So we check:
//   - Host: must literally point at this port on loopback - a foreign Host (rebinding)
//     is rejected even for GET;
//   - for /api/*: the guardHeader header must be present - simple cross-site requests
//     (form, <img>, <script src>) cannot set it without a CORS preflight,
//     and we never answer Access-Control-Allow-*, so the browser will not
//     let such a request through from another page;
//   - for methods other than GET/HEAD: a matching Origin header must be present -
//     this also blocks simple POST requests (multipart/form-urlencoded) that
//     need no preflight.
func guard(port int, h http.Handler) http.Handler {
	p := strconv.Itoa(port)
	hosts := map[string]bool{
		"127.0.0.1:" + p: true,
		"localhost:" + p: true,
		"[::1]:" + p:     true,
	}
	origins := map[string]bool{
		"http://127.0.0.1:" + p: true,
		"http://localhost:" + p: true,
		"http://[::1]:" + p:     true,
	}
	forbid := func(w http.ResponseWriter) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "żądanie spoza panelu koligilo odrzucone"})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[r.Host] {
			forbid(w)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get(guardHeader) == "" {
			forbid(w)
			return
		}
		// TASK-68.4: the panel never loads /api/* in a frame or as an embedded
		// object (preview frames are srcdoc), so such navigation is somebody else's page.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			switch r.Header.Get("Sec-Fetch-Dest") {
			case "iframe", "frame", "embed", "object":
				forbid(w)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin == "" || !origins[origin] {
				forbid(w)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

func openURL(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	cmd.Start()
}
