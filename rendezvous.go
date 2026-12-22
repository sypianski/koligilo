package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Rendezvous point - code pairing from any network, like
// pairing a TV: the reader shows a code (6 digits or, since TASK-71, 8 characters),
// the human types it in the panel on the computer, the reader gets the server address and key.
//
// The reader and the computer need not "see" each other (eduroam, hotel, VPN) - both
// talk to the rendezvous point at a fixed address built into the plugin.
// The rendezvous point keeps sessions in memory only (10 min) and knows no settings.
//
// Every koligilo server IS a rendezvous point; the panel of a server that is not one
// itself (--rendezvous points elsewhere) forwards the claim there.

const rvTTL = 10 * time.Minute

// All limits below are counted per ADDRESS KEY (addrKey), not per full
// IP: IPv4 = the address, IPv6 = the /64 prefix (TASK-68.2). A single IPv6 link usually gets
// a whole /64 and can change address within it at no cost.
const (
	// rvPerIP: this many open sessions at once from one address key. A global
	// limit (rvMaxSessions) without this could be filled up from a single link
	// and block pairing for everyone; 20 leaves headroom for a shared NAT
	// (eduroam, hotel).
	rvPerIP       = 20
	rvMaxSessions = 500

	// rvFailPerKey: this many failed lookup/claim from one key within
	// rvTTL = a block of that key (also for a correct code).
	rvFailPerKey = 10

	// rvGlobalFails / rvGlobalWindow: failed lookup/claim from ALL
	// addresses together. When exceeded, the rendezvous point answers 429 to everyone
	// (also for a correct code - otherwise 429 vs 200 would be an oracle), until the
	// oldest attempts leave the window, i.e. at most for rvGlobalWindow.
	//
	// Why: a per-key limit will not stop someone with many addresses (/48,
	// botnet). The global limit caps the guessing rate for ALL
	// attackers together at rvGlobalFails/rvGlobalWindow = 30/5 min = 360/h.
	// The code has 10^6 values, so with N active sessions a single attempt hits
	// with probability N/10^6:
	//   N = 1:  ~0.036%/h, ~0.86%/day (on average 10^6/360 h ~ 116 days
	//           of continuous attack to the first hit),
	//   N = 10: ~0.36%/h,  ~8.3%/day (1 - e^(-8640*10/10^6)).
	// (Each session's code is random, so systematic enumeration does not
	// help - every attempt is an independent N/10^6.)
	// In practice N is on average much smaller than 1 (a session lives 10 min and
	// there are a few pairings a day), and a continuous attack blocks
	// pairing for everyone the whole time, so it is visible. For comparison: before TASK-68.2
	// a single /64 had an unlimited rate.
	// An honest user errs 1-3 times; 30 errors in 5 min means >=3 people
	// exhausting their own limit at once - practically absent in
	// non-attack traffic, and on a false alarm the block lasts <=5 min.
	rvGlobalFails  = 30
	rvGlobalWindow = 5 * time.Minute

	// rvGlobalFailsLong (TASK-71): the same for guessing LONG codes (rvCodeLen characters
	// from rvAlphabet = 31^8 ~ 8.5*10^11 values, i.e. over 800 thousand times more than 10^6).
	// With a limit of 300/5 min (3600/h, 86,400/day) and N = 10 live sessions the chance of a hit
	// is about 1*10^-6 per day, so the global block almost never stops
	// honest users (no point tightening it), and it remains as a ceiling on the attack rate.
	// The counters are SEPARATE for the two formats (the class is chosen by the format of the guessed code):
	// long failures do not unblock short codes, and a flood of wrong short ones does not hold
	// pairing with a long code.
	rvGlobalFailsLong = 300

	// rvCodeLen / rvAlphabet: the long code - without 0, 1, I, L, O (confusable on a reader screen).
	rvCodeLen  = 8
	rvAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

	// rvMaxFailKeys: a hard ceiling on the failures map. Normally it will not grow
	// beyond rvGlobalFails live keys anyway (when the global limit is exceeded,
	// new failures are not recorded), and expireLocked cleans old entries -
	// the ceiling is only a safeguard in case those rules change.
	rvMaxFailKeys = 4096
)

type rvSession struct {
	id, code                     string
	ip                           string // reader address key (addrKey), not the full IP
	name, model, platform, kover string
	created                      time.Time
	server, token, deviceID      string // filled in after the claim
	claimed                      bool
}

type Rendezvous struct {
	mu       sync.Mutex
	byID     map[string]*rvSession
	byCode   map[string]*rvSession
	failures map[string][]time.Time // address key -> failed lookup/claim (guessing protection)
	global   []time.Time            // failed lookup/claim from all addresses, ascending in time (short codes)
	globalL  []time.Time            // like global, but for guessing long codes (TASK-71)
}

func NewRendezvous() *Rendezvous {
	return &Rendezvous{byID: map[string]*rvSession{}, byCode: map[string]*rvSession{}, failures: map[string][]time.Time{}}
}

// expireLocked: expires sessions and stale attempts. Without cleaning failures,
// address rotation (each with one failure) would eat memory endlessly.
func (rv *Rendezvous) expireLocked() {
	for id, s := range rv.byID {
		if time.Since(s.created) > rvTTL {
			delete(rv.byID, id)
			delete(rv.byCode, s.code)
		}
	}
	for k, ts := range rv.failures {
		if keep := recent(ts, rvTTL); len(keep) == 0 {
			delete(rv.failures, k)
		} else {
			rv.failures[k] = keep
		}
	}
	rv.global = recent(rv.global, rvGlobalWindow)
	rv.globalL = recent(rv.globalL, rvGlobalWindow)
}

// recent: timestamps younger than the window (ts grows over time - we trim from the front).
func recent(ts []time.Time, window time.Duration) []time.Time {
	i := 0
	for i < len(ts) && time.Since(ts[i]) >= window {
		i++
	}
	if i == len(ts) {
		return nil
	}
	return ts[i:]
}

// normCode: the code in canonical form - uppercase letters and digits, the rest (spaces, hyphens)
// is dropped. Applies to both formats: 6 digits (old) and rvCodeLen characters from rvAlphabet.
func normCode(c string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'A' && r <= 'Z':
			return r
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return -1
	}, c)
}

// isLongCode: a code in the new format (length rvCodeLen, only rvAlphabet).
func isLongCode(c string) bool {
	if len(c) != rvCodeLen {
		return false
	}
	for _, r := range c {
		if !strings.ContainsRune(rvAlphabet, r) {
			return false
		}
	}
	return true
}

func newLongCode() string {
	b := make([]byte, rvCodeLen)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(rvAlphabet))))
		b[i] = rvAlphabet[n.Int64()]
	}
	return string(b)
}

// clientIP: X-Forwarded-For only from a local reverse proxy (nginx) -
// otherwise a client could supply any header it likes and bypass the attempt limit.
//
// We take the LAST element: it is the one appended by our proxy. With
// `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for` the earlier
// elements come from the client, so the first element could be spoofed
// on every request. On the VPS nginx itself replaces CF-Connecting-IP with
// $remote_addr (real_ip_header + set_real_ip_from with Cloudflare ranges)
// and sets X-Forwarded-For = $remote_addr; CF-Connecting-IP is deliberately NOT
// read here - we trust only what the local proxy supplies, in one place.
func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		if vals := r.Header.Values("X-Forwarded-For"); len(vals) > 0 {
			parts := strings.Split(vals[len(vals)-1], ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	return h
}

// addrKey: the key by which limits are counted - IPv4 (also IPv4-mapped
// ::ffff:a.b.c.d) = the address, IPv6 = the /64 prefix. Something that is not an address
// (e.g. a broken header from the proxy) is left as is, trimmed.
func addrKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return clip(ip, 64)
	}
	a = a.Unmap().WithZone("")
	if a.Is4() {
		return a.String()
	}
	p, err := a.Prefix(64)
	if err != nil {
		return a.String()
	}
	return p.String()
}

const (
	rvMsgTooManyKey    = "za dużo błędnych kodów — odczekaj kilka minut"
	rvMsgUsed          = "ten kod został już użyty — jeśli czytnik nie jest połączony, poproś na nim o nowy kod"
	rvMsgTooManyGlobal = "punkt kontaktowy chwilowo wstrzymał sprawdzanie kodów (za dużo błędnych prób) — spróbuj za kilka minut"
)

// blocked: "" = checking a code is allowed; otherwise the message for 429. long = format
// of the code being checked (isLongCode) - selects the global counter and its threshold.
// Requires rv.mu and a fresh expireLocked.
func (rv *Rendezvous) blocked(key string, long bool) string {
	if len(rv.failures[key]) >= rvFailPerKey {
		return rvMsgTooManyKey
	}
	if long {
		if len(rv.globalL) >= rvGlobalFailsLong {
			return rvMsgTooManyGlobal
		}
	} else if len(rv.global) >= rvGlobalFails {
		return rvMsgTooManyGlobal
	}
	return ""
}

// tooMany: blocked() after cleanup, as a bool (TASK-52, hardening_test.go), for a short code.
// Requires rv.mu.
func (rv *Rendezvous) tooMany(key string) bool {
	rv.expireLocked()
	return rv.blocked(key, false) != ""
}

// fail: records a failed attempt in the key's counter and the global one (short or long,
// according to the format of the guessed code). Called only after blocked() == "", so the window holds
// at most rvGlobalFails (rvGlobalFailsLong) entries.
func (rv *Rendezvous) fail(key string, long bool) {
	now := time.Now()
	if long {
		rv.globalL = append(rv.globalL, now)
	} else {
		rv.global = append(rv.global, now)
	}
	if _, ok := rv.failures[key]; ok || len(rv.failures) < rvMaxFailKeys {
		rv.failures[key] = append(rv.failures[key], now)
	}
}

func (rv *Rendezvous) Routes(m *http.ServeMux) {
	// reader: new session
	m.HandleFunc("POST /api/v1/rv", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		rv.mu.Lock()
		defer rv.mu.Unlock()
		rv.expireLocked()
		if len(rv.byID) >= rvMaxSessions {
			writeJSON(w, 429, map[string]string{"error": "punkt kontaktowy przeciążony — spróbuj za chwilę"})
			return
		}
		ip, open := addrKey(clientIP(r)), 0
		for _, s := range rv.byID {
			if s.ip == ip {
				open++
			}
		}
		if open >= rvPerIP {
			writeJSON(w, 429, map[string]string{"error": "za dużo kodów z tego adresu — odczekaj kilka minut"})
			return
		}
		// A longer code only for a reader that asks for it (code_len=8, since TASK-71): an older
		// plugin does not know it, and an older panel cannot type letters, so it gets 6 digits as before.
		long := in["code_len"] == strconv.Itoa(rvCodeLen)
		var code string
		for {
			if long {
				code = newLongCode()
			} else {
				n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
				code = fmt.Sprintf("%06d", n.Int64())
			}
			if rv.byCode[code] == nil {
				break
			}
		}
		s := &rvSession{id: randHex(16), code: code, ip: ip, created: time.Now(),
			name: clip(in["name"], 60), model: clip(in["model"], 60),
			platform: clip(in["platform"], 30), kover: clip(in["ko_version"], 40)}
		rv.byID[s.id], rv.byCode[code] = s, s
		writeJSON(w, 200, map[string]any{"id": s.id, "code": code, "expires_in": int(rvTTL.Seconds())})
	})
	// reader: withdrawing a session that is still waiting (TASK-83; the code window was closed).
	// A claimed one is left alone - the address and key wait to be collected. Always 200.
	m.HandleFunc("DELETE /api/v1/rv/{id}", func(w http.ResponseWriter, r *http.Request) {
		rv.mu.Lock()
		defer rv.mu.Unlock()
		if s := rv.byID[r.PathValue("id")]; s != nil && !s.claimed {
			delete(rv.byID, s.id)
			delete(rv.byCode, s.code)
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// reader: polling. The address and key are issued on every poll until the deadline
	// (TASK-83, like Store.PollPair): a lost response (dropped Wi-Fi) does not leave a
	// device without an owner. Only the reader knows `id`.
	m.HandleFunc("GET /api/v1/rv/{id}", func(w http.ResponseWriter, r *http.Request) {
		rv.mu.Lock()
		defer rv.mu.Unlock()
		rv.expireLocked()
		s := rv.byID[r.PathValue("id")]
		if s == nil {
			writeJSON(w, 404, map[string]string{"status": "expired"})
			return
		}
		if !s.claimed {
			writeJSON(w, 200, map[string]string{"status": "waiting"})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ready", "server": s.server, "token": s.token, "device_id": s.deviceID})
	})
	// panel: what reader is behind this code?
	m.HandleFunc("GET /api/v1/rv/code/{code}", func(w http.ResponseWriter, r *http.Request) {
		info, status := rv.lookup(clientIP(r), r.PathValue("code"))
		writeJSON(w, status, info)
	})
	// panel: hand the reader the server address and key
	m.HandleFunc("POST /api/v1/rv/code/{code}/claim", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
		status, err := rv.claim(clientIP(r), r.PathValue("code"), in["server"], in["token"], in["device_id"])
		if err != "" {
			writeJSON(w, status, map[string]string{"error": err})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

func (rv *Rendezvous) lookup(ip, code string) (map[string]string, int) {
	rv.mu.Lock()
	defer rv.mu.Unlock()
	rv.expireLocked()
	key := addrKey(ip)
	nc := normCode(code)
	long := isLongCode(nc)
	if msg := rv.blocked(key, long); msg != "" {
		return map[string]string{"error": msg}, 429
	}
	s := rv.byCode[nc]
	if s != nil && s.claimed {
		// The code was hit, but already used (double click, a second panel): that is not
		// guessing, so no fail() (TASK-83). There is no claim anymore anyway.
		return map[string]string{"error": rvMsgUsed}, 409
	}
	if s == nil {
		rv.fail(key, long)
		return map[string]string{"error": "nie ma czytnika z takim kodem — sprawdź znaki albo odśwież kod na czytniku"}, 404
	}
	return map[string]string{"name": s.name, "model": s.model, "platform": s.platform, "ko_version": s.kover}, 200
}

func (rv *Rendezvous) claim(ip, code, server, token, devID string) (int, string) {
	rv.mu.Lock()
	defer rv.mu.Unlock()
	rv.expireLocked()
	key := addrKey(ip)
	nc := normCode(code)
	long := isLongCode(nc)
	if msg := rv.blocked(key, long); msg != "" {
		return 429, msg
	}
	s := rv.byCode[nc]
	if s != nil && s.claimed {
		return 409, rvMsgUsed
	}
	if s == nil {
		rv.fail(key, long)
		return 404, "nie ma czytnika z takim kodem"
	}
	if !strings.HasPrefix(server, "http") || token == "" {
		return 400, "brak adresu serwera albo klucza"
	}
	s.server, s.token, s.deviceID, s.claimed = server, token, devID, true
	s.created = time.Now() // collection deadline counted from the code claim (TASK-81), as in Store.Decide
	return 200, ""
}

// --- server panel: lookup/claim locally or at a remote rendezvous point ---

// rvHTTP: client for a remote rendezvous point. The default http.Client has no
// timeout, so a hung point (--rendezvous) would hang the panel request.
// A variable so a test can shorten the limit.
var rvHTTP = &http.Client{Timeout: 15 * time.Second}

// rvDo: a request to a remote rendezvous point WITHOUT following redirects
// (TASK-81) - the claim body carries the device token, and a 307/308 would send it to another
// host (also from https to http). A 3xx is simply a bad response.
func rvDo(req *http.Request) (*http.Response, error) {
	c := *rvHTTP
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c.Do(req)
}

// rvReply: the rendezvous point's response as a JSON object; ok=false when it is not
// a JSON object (a Wi-Fi portal page, an error from a CDN).
func rvReply(resp *http.Response) (map[string]any, bool) {
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, rvMaxReply)).Decode(&out); err != nil || out == nil {
		return nil, false
	}
	return out, true
}

func rvBadReply(status int) string {
	return fmt.Sprintf("punkt kontaktowy odpowiedział nie tak, jak powinien (HTTP %d) — sprawdź jego adres", status)
}

// rvMaxReply: the rendezvous point's response is short JSON; we do not read the rest.
const rvMaxReply = 64 << 10

type rvClient struct {
	self   *Rendezvous
	remote string // "" = this server is the rendezvous point
}

func (c rvClient) lookup(ip, code string) (map[string]string, int) {
	if c.remote == "" {
		return c.self.lookup(ip, code)
	}
	req, err := http.NewRequest("GET", c.remote+"/api/v1/rv/code/"+normCode(code), nil)
	if err != nil {
		return map[string]string{"error": "punkt kontaktowy nie odpowiada: " + err.Error()}, 502
	}
	resp, err := rvDo(req)
	if err != nil {
		return map[string]string{"error": "punkt kontaktowy nie odpowiada: " + err.Error()}, 502
	}
	defer resp.Body.Close()
	raw, ok := rvReply(resp)
	out := map[string]string{}
	for k, v := range raw {
		if s, isStr := v.(string); isStr {
			out[k] = s
		}
	}
	// 200 without a JSON object (bad address, portal) used to give "success" with empty fields,
	// and then a device without a name; an error without a body gave the panel an empty message.
	if (resp.StatusCode == 200 && !ok) || (resp.StatusCode != 200 && out["error"] == "") {
		return map[string]string{"error": rvBadReply(resp.StatusCode)}, 502
	}
	return out, resp.StatusCode
}

func (c rvClient) claim(ip, code, server, token, devID string) (int, string) {
	if c.remote == "" {
		return c.self.claim(ip, code, server, token, devID)
	}
	b, _ := json.Marshal(map[string]string{"server": server, "token": token, "device_id": devID})
	req, err := http.NewRequest("POST", c.remote+"/api/v1/rv/code/"+normCode(code)+"/claim", bytes.NewReader(b))
	if err != nil {
		return 502, "punkt kontaktowy nie odpowiada: " + err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := rvDo(req)
	if err != nil {
		return 502, "punkt kontaktowy nie odpowiada: " + err.Error()
	}
	defer resp.Body.Close()
	out, _ := rvReply(resp)
	msg, _ := out["error"].(string)
	// Success is only 200 with {"ok": true}: a bare "200" (portal, bad address)
	// left "Connected" in the panel although the reader received nothing.
	if okv, _ := out["ok"].(bool); resp.StatusCode == 200 && okv {
		return 200, ""
	}
	if resp.StatusCode == 200 || msg == "" {
		return 502, rvBadReply(resp.StatusCode)
	}
	return resp.StatusCode, msg
}
