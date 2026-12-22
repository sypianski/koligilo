package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// TASK-84: the server address for readers - one rule on both sides.

// readerURLCases: THE SAME cases are in tests/sync_test.lua (Sync.pairServerURL).
// Change one - change the other; "" = address rejected.
var readerURLCases = []struct{ in, want string }{
	{"https://koligilo.sypian.ski", "https://koligilo.sypian.ski"},
	{"https://koligilo.sypian.ski/", "https://koligilo.sypian.ski"},
	{"https://x.com:7210/sciezka/", "https://x.com:7210/sciezka"},
	{"https://x.com/koligilo", "https://x.com/koligilo"},
	{"https://x.com:443", "https://x.com:443"},
	{"https://xn--zdz-fxa.pl", "https://xn--zdz-fxa.pl"},
	{"http://192.168.1.5:7210", "http://192.168.1.5:7210"},
	{"http://10.0.0.2", "http://10.0.0.2"},
	{"http://172.16.0.1:7210", "http://172.16.0.1:7210"},
	{"http://172.32.0.1", ""},
	{"http://100.64.1.2:7210", "http://100.64.1.2:7210"},
	{"http://100.128.0.1", ""},
	{"http://127.0.0.1:7210", "http://127.0.0.1:7210"},
	{"http://localhost:7210", "http://localhost:7210"},
	{"http://mac.local:7210", "http://mac.local:7210"},
	{"http://Mac.LOCAL:7210", "http://Mac.LOCAL:7210"},
	{"http://box.tail0000.ts.net:7210", "http://box.tail0000.ts.net:7210"},
	{"http://example.com", ""},
	{"http://macbook:7210", ""},
	{"http://[fe80::1]:7210", ""},
	{"https://user:pw@x.com", ""},
	{"https://x.com/?a=1", ""},
	{"https://x.com#f", ""},
	{"https://x.com:0", ""},
	{"https://x.com:65536", ""},
	{"https://x.com:", ""},
	{"https://x.com/a b", ""},
	{"https://my_host.com", ""},
	{"ftp://x.com", ""},
	{"HTTPS://x.com", ""},
	{"", ""},
}

func TestReaderURLMatchesPlugin(t *testing.T) {
	for _, c := range readerURLCases {
		got, err := readerURLOK(c.in)
		if c.want == "" {
			if err == nil {
				t.Errorf("readerURLOK(%q) = %q, chcę odrzucenia", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("readerURLOK(%q) = %q, %v; chcę %q", c.in, got, err, c.want)
		}
	}
}

func TestServeRendezvous(t *testing.T) {
	for _, c := range []struct{ flag, public, want string }{
		{"", "", DefaultRendezvous},
		{"", "https://koligilo.example.org", DefaultRendezvous},
		{"", "https://koligilo.sypian.ski", ""}, // the author's own rendezvous point only
		{"", "https://KOLIGILO.sypian.ski/", ""},
		{"self", "https://koligilo.example.org", ""},
		{"https://rv.example.org/", "https://koligilo.sypian.ski", "https://rv.example.org"},
	} {
		if got := serveRendezvous(c.flag, c.public); got != c.want {
			t.Errorf("serveRendezvous(%q, %q) = %q, chcę %q", c.flag, c.public, got, c.want)
		}
	}
}

// An address the reader will not accept: code claiming refuses BEFORE creating the device.
func TestAdminRVClaimRejectsBadReaderURL(t *testing.T) {
	e := newPairEnv(t, "http://koligilo.example.org") // http on a public host
	_, code := e.readerStartsRV("Kobo")
	c, out := e.adm("POST", "/api/admin/rv/"+code+"/claim", nil)
	if c != 409 || !strings.Contains(out["error"].(string), "nie nadaje się") {
		t.Fatalf("claim z adresem http na hoście publicznym: %d %v", c, out)
	}
	if n := len(e.s.st.S.Devices); n != 0 {
		t.Errorf("powstało %d urządzeń mimo złego adresu", n)
	}
}

// adminState tells the panel where the code goes.
func TestAdminStateRendezvous(t *testing.T) {
	e := newPairEnv(t, "https://s.test")
	if _, out := e.adm("GET", "/api/admin/state", nil); out["rendezvous"] != "" {
		t.Errorf("rendezvous przy własnym punkcie: %v", out["rendezvous"])
	}
	e.s.rvc.remote = DefaultRendezvous
	if _, out := e.adm("GET", "/api/admin/state", nil); out["rendezvous"] != DefaultRendezvous {
		t.Errorf("rendezvous: %v", out["rendezvous"])
	}
}

// "Adres dla czytników" accepts only an address consistent with the plugin rule.
func TestDesktopPublicURLUsesReaderRule(t *testing.T) {
	dk := newTestDesktop(t)
	dk.update(func(c *LocalConfig) { c.Mode, c.Chosen = ModeLocal, true })
	for _, bad := range []string{"http://macbook:7210", "http://koligilo.example.org", "http://[fe80::1]:7210"} {
		if c, _ := panelDo(t, dk, "POST", "/api/local/public-url", map[string]string{"url": bad}); c != 400 {
			t.Errorf("adres %q → %d, chcę 400", bad, c)
		}
	}
	if c, out := panelDo(t, dk, "POST", "/api/local/public-url", map[string]string{"url": "http://mac.local:7210/"}); c != 200 || out["public_url"] != "http://mac.local:7210" {
		t.Errorf("poprawny adres → %d %v", c, out["public_url"])
	}
}

// The reader listener did not come up (port in use): cable, code and discovery refuse.
func TestDesktopRefusesWhenDeviceListenerDown(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	dk, err := NewDesktop(t.TempDir(), busy.Addr().String(), "")
	if err != nil {
		t.Fatal(err)
	}
	dk.update(func(c *LocalConfig) { c.Mode, c.Chosen, c.PublicURL = ModeLocal, true, "http://192.168.1.5:7210" })
	dk.startDevices()
	if dk.devUp {
		t.Fatal("nasłuch wstał na zajętym porcie")
	}
	if _, err := dk.usbTarget(); err == nil || !strings.Contains(err.Error(), "nasłuch dla czytników nie działa") {
		t.Errorf("kabel przy zajętym porcie: %v", err)
	}
	if u := dk.discoveryAnswer(&net.UDPAddr{IP: net.IPv4(192, 168, 1, 9)}); u != "" {
		t.Errorf("wykrywanie przy zajętym porcie odpowiedziało %q", u)
	}
	c, out := panelDo(t, dk, "POST", "/api/admin/rv/ABCD2345/claim", nil)
	if c != 409 || !strings.Contains(out["error"].(string), "nasłuch dla czytników nie działa") {
		t.Errorf("kod przy zajętym porcie: %d %v", c, out)
	}
}

// LAN discovery does not answer with an address the plugin will not accept.
func TestDiscoveryAnswerValidates(t *testing.T) {
	dk := newTestDesktop(t)
	dk.update(func(c *LocalConfig) { c.Mode, c.Chosen, c.PublicURL = ModeLocal, true, "http://192.168.1.5:7210" })
	peer := &net.UDPAddr{IP: net.IPv4(192, 168, 1, 9)}
	if u := dk.discoveryAnswer(peer); u != "http://192.168.1.5:7210" {
		t.Errorf("poprawny adres: %q", u)
	}
	dk.st.SetMovedTo("http://koligilo.example.org") // http on a public host
	if u := dk.discoveryAnswer(peer); u != "" {
		t.Errorf("zły adres po przenosinach: %q, chcę braku odpowiedzi", u)
	}
}

// Cable in "Mój serwer" mode: the reader gets the server's public_url, not the panel address.
func TestUSBTargetRemoteUsesServerPublicURL(t *testing.T) {
	var mu sync.Mutex
	pub := "https://koligilo.example.org"
	setPub := func(v string) { mu.Lock(); pub = v; mu.Unlock() }
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/admin/state" && r.Header.Get("Authorization") == "Bearer adm" {
			mu.Lock()
			v := pub
			mu.Unlock()
			writeJSON(w, 200, map[string]any{"public_url": v})
			return
		}
		http.NotFound(w, r)
	}))
	defer remote.Close()
	dk := newTestDesktop(t)
	dk.update(func(c *LocalConfig) { c.Mode, c.Chosen, c.Server, c.AdminToken = ModeRemote, true, remote.URL, "adm" })
	want := "https://koligilo.example.org"
	tg, err := dk.usbTarget()
	if err != nil || tg.server != want {
		t.Fatalf("kabel: %q %v, chcę %q", tg.server, err, want)
	}
	// discovery takes the same value from memory
	if u := dk.discoveryAnswer(&net.UDPAddr{IP: net.IPv4(192, 168, 1, 9)}); u != want {
		t.Errorf("wykrywanie w trybie „Mój serwer”: %q", u)
	}
	// a server with a public_url the reader will not accept -> refusal, not a silent fallback
	setPub("http://koligilo.example.org")
	if _, err := dk.usbTarget(); err == nil {
		t.Errorf("zły public_url serwera przeszedł")
	}
	// a server without public_url -> panel address (127.0.0.1 passes the rule)
	setPub("")
	if tg, err := dk.usbTarget(); err != nil || tg.server != remote.URL {
		t.Errorf("bez public_url: %q %v", tg.server, err)
	}
}
