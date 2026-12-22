package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// One address cannot clog the rendezvous point: after rvPerIP sessions
// it gets 429, and another address can still open sessions.
func TestRendezvousPerIPLimit(t *testing.T) {
	mux := http.NewServeMux()
	NewRendezvous().Routes(mux)
	open := func(addr string) int {
		req := httptest.NewRequest("POST", "/api/v1/rv", strings.NewReader(`{"name":"Kobo"}`))
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < rvPerIP; i++ {
		if c := open("203.0.113.7:1234"); c != 200 {
			t.Fatalf("sesja %d: kod %d", i+1, c)
		}
	}
	if c := open("203.0.113.7:1234"); c != 429 {
		t.Fatalf("ponad limit: kod %d, chcę 429", c)
	}
	if c := open("198.51.100.9:1234"); c != 200 {
		t.Fatalf("inny adres: kod %d, chcę 200", c)
	}
}

// --- TASK-68.2: address key, global limit, cleanup, XFF, per-address limits ---

func TestAddrKey(t *testing.T) {
	for in, want := range map[string]string{
		"198.51.100.7":            "198.51.100.7",
		"::ffff:198.51.100.7":     "198.51.100.7", // IPv4-mapped = IPv4
		"2001:db8:1:2::1":         "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:1:2:3": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":         "2001:db8:1:3::/64",
		"fe80::1%eth0":            "fe80::/64",
		"nie-adres":               "nie-adres",
		"":                        "",
	} {
		if got := addrKey(in); got != want {
			t.Errorf("addrKey(%q) = %q, chcę %q", in, got, want)
		}
	}
	if got := addrKey(strings.Repeat("x", 500)); len(got) > 64 {
		t.Errorf("klucz ze śmieci nie jest przycięty: %d znaków", len(got))
	}
}

// Addresses from one /64 share the failed-attempts limit; neighboring /64s do not.
func TestRendezvousIPv6Slash64SharesFailLimit(t *testing.T) {
	e := newPairEnv(t, "")
	_, code := e.readerStartsRV("Kobo")
	wrong := wrongCode(code)
	for i := 1; i <= rvFailPerKey; i++ {
		addr := fmt.Sprintf("[2001:db8:1:2::%x]:4000", i)
		if c, _ := e.do("GET", "/api/v1/rv/code/"+wrong, nil, "", addr); c != 404 {
			t.Fatalf("błędna próba %d: %d, chcę 404", i, c)
		}
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+code, nil, "", "[2001:db8:1:2:dead:beef::1]:4000"); c != 429 {
		t.Errorf("nowy adres w tym samym /64: %d, chcę 429", c)
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+code, nil, "", "[2001:db8:1:3::1]:4000"); c != 200 {
		t.Errorf("inne /64: %d, chcę 200", c)
	}
}

// IPv4-mapped IPv6 is the same key as a plain IPv4.
func TestRendezvousIPv4MappedSharesFailLimit(t *testing.T) {
	e := newPairEnv(t, "")
	_, code := e.readerStartsRV("Kobo")
	wrong := wrongCode(code)
	for i := 0; i < rvFailPerKey; i++ {
		e.do("GET", "/api/v1/rv/code/"+wrong, nil, "", "[::ffff:203.0.113.5]:4000")
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+code, nil, "", "203.0.113.5:4000"); c != 429 {
		t.Errorf("ten sam IPv4 bez mapowania: %d, chcę 429", c)
	}
}

// Many addresses, each below its own limit, together exhaust the global
// limit: then everyone gets 429, also with a correct code; once the
// attempts leave the window, pairing returns.
func TestRendezvousGlobalFailLimit(t *testing.T) {
	e := newPairEnv(t, "")
	id, code := e.readerStartsRV("Kobo")
	wrong := wrongCode(code)
	for i := 0; i < rvGlobalFails; i++ {
		addr := fmt.Sprintf("203.0.%d.%d:4000", i/200, i%200+1)
		if c, _ := e.do("GET", "/api/v1/rv/code/"+wrong, nil, "", addr); c != 404 {
			t.Fatalf("błędna próba %d: %d, chcę 404", i+1, c)
		}
	}
	c, out := e.do("GET", "/api/v1/rv/code/"+code, nil, "", "192.0.2.77:4000")
	if c != 429 || out["error"] != rvMsgTooManyGlobal {
		t.Fatalf("po %d błędach z różnych adresów: %d %v, chcę 429 z komunikatem globalnym", rvGlobalFails, c, out)
	}
	claim := map[string]string{"server": "https://s.test", "token": "t"}
	if c, _ := e.do("POST", "/api/v1/rv/code/"+code+"/claim", claim, "", "192.0.2.78:4000"); c != 429 {
		t.Errorf("claim przy blokadzie globalnej: %d, chcę 429", c)
	}
	if _, out := e.do("GET", "/api/v1/rv/"+id, nil, "", ""); out["status"] != "waiting" {
		t.Errorf("zablokowany claim zajął sesję: %v", out)
	}
	// attempts during a block are not recorded - the counter does not grow above the limit
	e.s.rv.mu.Lock()
	n := len(e.s.rv.global)
	old := time.Now().Add(-2 * rvGlobalWindow)
	for i := range e.s.rv.global {
		e.s.rv.global[i] = old
	}
	e.s.rv.mu.Unlock()
	if n != rvGlobalFails {
		t.Errorf("licznik globalny = %d, chcę %d", n, rvGlobalFails)
	}
	if c, _ := e.do("GET", "/api/v1/rv/code/"+code, nil, "", "192.0.2.77:4000"); c != 200 {
		t.Errorf("po wyjściu prób z okna: %d, chcę 200", c)
	}
}

// Old failures entries disappear on the next request, and the map has a hard ceiling.
func TestRendezvousFailuresMapCleanup(t *testing.T) {
	e := newPairEnv(t, "")
	_, code := e.readerStartsRV("Kobo")
	wrong := wrongCode(code)
	for i := 0; i < 20; i++ {
		e.do("GET", "/api/v1/rv/code/"+wrong, nil, "", fmt.Sprintf("203.0.113.%d:4000", i+1))
	}
	e.s.rv.mu.Lock()
	if n := len(e.s.rv.failures); n != 20 {
		e.s.rv.mu.Unlock()
		t.Fatalf("failures ma %d kluczy, chcę 20", n)
	}
	old := time.Now().Add(-2 * rvTTL)
	for k := range e.s.rv.failures {
		e.s.rv.failures[k] = []time.Time{old}
	}
	e.s.rv.mu.Unlock()
	// any request that calls expireLocked
	e.do("GET", "/api/v1/rv/nie-ma", nil, "", "")
	e.s.rv.mu.Lock()
	n := len(e.s.rv.failures)
	// ceiling: a map full of fresh keys accepts no new ones, the global counter still counts
	for i := 0; i < rvMaxFailKeys; i++ {
		e.s.rv.failures[fmt.Sprintf("k%d", i)] = []time.Time{time.Now()}
	}
	g := len(e.s.rv.global)
	e.s.rv.mu.Unlock()
	if n != 0 {
		t.Errorf("po przedawnieniu failures ma %d kluczy, chcę 0", n)
	}
	e.do("GET", "/api/v1/rv/code/"+wrong, nil, "", "198.51.100.200:4000")
	e.s.rv.mu.Lock()
	defer e.s.rv.mu.Unlock()
	if n := len(e.s.rv.failures); n > rvMaxFailKeys {
		t.Errorf("failures ma %d kluczy, sufit %d", n, rvMaxFailKeys)
	}
	if len(e.s.rv.global) != g+1 {
		t.Errorf("licznik globalny %d → %d, chcę +1", g, len(e.s.rv.global))
	}
}

// Behind a local proxy the LAST element of X-Forwarded-For counts: a client
// that prepends its own addresses does not bypass the block.
func TestRendezvousForwardedForLastElement(t *testing.T) {
	e := newPairEnv(t, "")
	_, code := e.readerStartsRV("Kobo")
	wrong := wrongCode(code)
	viaProxy := func(path, xff string) int {
		r := e.req("GET", path, nil)
		r.RemoteAddr = "127.0.0.1:5555"
		r.Header.Set("X-Forwarded-For", xff)
		c, _ := e.serve(r)
		return c
	}
	for i := 0; i < rvFailPerKey; i++ {
		viaProxy("/api/v1/rv/code/"+wrong, fmt.Sprintf("10.9.9.%d, 198.51.100.77", i+1))
	}
	if c := viaProxy("/api/v1/rv/code/"+code, "10.9.9.200, 198.51.100.77"); c != 429 {
		t.Errorf("podmiana pierwszego elementu XFF ominęła blokadę: %d, chcę 429", c)
	}
	if c := viaProxy("/api/v1/rv/code/"+code, "198.51.100.77, 198.51.100.78"); c != 200 {
		t.Errorf("inny adres dopisany przez proxy: %d, chcę 200", c)
	}
}

// The open-session limit is counted per /64, not per full IPv6 address.
func TestRendezvousPerSlash64SessionLimit(t *testing.T) {
	e := newPairEnv(t, "")
	for i := 1; i <= rvPerIP; i++ {
		addr := fmt.Sprintf("[2001:db8:5:6::%x]:4000", i)
		if c, out := e.do("POST", "/api/v1/rv", map[string]string{"name": "K"}, "", addr); c != 200 {
			t.Fatalf("sesja %d: %d %v", i, c, out)
		}
	}
	if c, _ := e.do("POST", "/api/v1/rv", map[string]string{"name": "K"}, "", "[2001:db8:5:6:1::1]:4000"); c != 429 {
		t.Errorf("kolejny adres z tego samego /64: %d, chcę 429", c)
	}
	if c, _ := e.do("POST", "/api/v1/rv", map[string]string{"name": "K"}, "", "[2001:db8:5:7::1]:4000"); c != 200 {
		t.Errorf("inne /64: %d, chcę 200", c)
	}
}

// /api/v1/pair: one address occupies at most pairPerAddr of pairMaxPending
// slots; another address can still ask. Since TASK-83 the next request from the same
// address replaces the oldest (instead of 429), so the limit still holds, and abandoned
// attempts do not block pairing.
func TestPairPerAddrLimit(t *testing.T) {
	e := newPairEnv(t, "")
	var first string
	for i := 0; i < pairPerAddr; i++ {
		addr := fmt.Sprintf("[2001:db8:9:9::%x]:4000", i+1)
		c, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "K"}, "", addr)
		if c != 200 {
			t.Fatalf("prośba %d: %d %v", i+1, c, out)
		}
		if i == 0 {
			first = out["id"].(string)
		}
	}
	// the oldest must be clearly older (order by Created)
	e.s.st.mu.Lock()
	e.s.st.S.pending[first].Created = time.Now().Add(-time.Minute)
	e.s.st.mu.Unlock()
	c, out := e.do("POST", "/api/v1/pair", map[string]string{"name": "K"}, "", "[2001:db8:9:9:abcd::1]:4000")
	if c != 200 {
		t.Fatalf("trzecia z tego samego /64: %d %v, chcę 200 (zastępuje najstarszą)", c, out)
	}
	mine := 0
	for _, p := range e.s.st.Pending() {
		if p.ID == first {
			t.Error("najstarsza prośba z tego adresu nie została zastąpiona")
		}
		mine++
	}
	if mine != pairPerAddr {
		t.Errorf("oczekujących z tego adresu: %d, chcę %d", mine, pairPerAddr)
	}
	if c, _ := e.adm("POST", "/api/admin/pair/"+first, map[string]bool{"approve": true}); c != 409 {
		t.Errorf("zatwierdzenie zastąpionej: %d, chcę 409", c)
	}
	if c, _ := e.do("POST", "/api/v1/pair", map[string]string{"name": "K"}, "", "198.51.100.30:4000"); c != 200 {
		t.Errorf("inny adres: %d, chcę 200", c)
	}
}
