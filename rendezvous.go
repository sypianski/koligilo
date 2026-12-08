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

// Punkt kontaktowy (rendezvous) — parowanie kodem z dowolnej sieci, jak
// parowanie telewizora: czytnik pokazuje kod (6 cyfr albo, od TASK-71, 8 znaków),
// człowiek wpisuje go w panelu na komputerze, czytnik dostaje adres serwera i klucz.
//
// Czytnik i komputer nie muszą się „widzieć” (eduroam, hotel, VPN) — oba
// rozmawiają z punktem kontaktowym pod stałym adresem wbudowanym w plugin.
// Punkt kontaktowy trzyma sesje tylko w pamięci (10 min) i nie zna ustawień.
//
// Każdy serwer koligilo JEST punktem kontaktowym; panel serwera, który sam
// nim nie jest (--rendezvous wskazuje gdzie indziej), przekazuje tam claim.

const rvTTL = 10 * time.Minute

// Wszystkie limity poniżej liczą się per KLUCZ ADRESU (addrKey), nie per pełny
// IP: IPv4 = adres, IPv6 = prefiks /64 (TASK-68.2). Jedno łącze IPv6 dostaje
// zwykle całe /64 i może bez kosztów zmieniać adres w jego obrębie.
const (
	// rvPerIP: tyle naraz otwartych sesji z jednego klucza adresu. Globalny
	// limit (rvMaxSessions) bez tego dawał się zapchać z jednego łącza
	// i blokował parowanie wszystkim; 20 zostawia zapas na wspólny NAT
	// (eduroam, hotel).
	rvPerIP       = 20
	rvMaxSessions = 500

	// rvFailPerKey: tyle nieudanych lookup/claim z jednego klucza w ciągu
	// rvTTL = blokada tego klucza (także dla poprawnego kodu).
	rvFailPerKey = 10

	// rvGlobalFails / rvGlobalWindow: nieudane lookup/claim ze WSZYSTKICH
	// adresów razem. Po przekroczeniu punkt kontaktowy odpowiada 429 każdemu
	// (także na poprawny kod — inaczej 429 vs 200 byłoby wyrocznią), aż
	// najstarsze próby wyjdą z okna, czyli najwyżej na rvGlobalWindow.
	//
	// Po co: limit per klucz nie zatrzyma kogoś z wieloma adresami (/48,
	// botnet). Limit globalny ogranicza tempo zgadywania dla WSZYSTKICH
	// atakujących razem do rvGlobalFails/rvGlobalWindow = 30/5 min = 360/h.
	// Kod ma 10^6 wartości, więc przy N aktywnych sesjach jedna próba trafia
	// z szansą N/10^6:
	//   N = 1:  ~0,036%/h, ~0,86%/dobę (średnio 10^6/360 h ≈ 116 dni
	//           ciągłego ataku do pierwszego trafienia),
	//   N = 10: ~0,36%/h,  ~8,3%/dobę (1 − e^(−8640·10/10^6)).
	// (Kod każdej sesji jest losowy, więc systematyczne przeszukiwanie nie
	// pomaga — każda próba to niezależne N/10^6.)
	// W praktyce N jest średnio dużo mniejsze od 1 (sesja żyje 10 min, a
	// parowań jest kilka dziennie), a ciągły atak przez cały czas blokuje
	// parowanie wszystkim, więc jest widoczny. Dla porównania: przed TASK-68.2
	// jedno /64 miało nieograniczone tempo.
	// Uczciwy użytkownik myli się 1–3 razy; 30 błędów w 5 min to ≥3 osoby
	// wyczerpujące naraz własny limit — w ruchu bez ataku praktycznie nie
	// występuje, a przy fałszywym alarmie blokada trwa ≤5 min.
	rvGlobalFails  = 30
	rvGlobalWindow = 5 * time.Minute

	// rvGlobalFailsLong (TASK-71): to samo dla zgadywania DŁUGICH kodów (rvCodeLen znaków
	// z rvAlphabet = 31^8 ≈ 8,5·10^11 wartości, czyli ponad 800 tys. razy więcej niż 10^6).
	// Przy limicie 300/5 min (3600/h, 86 400/dobę) i N = 10 żywych sesjach szansa trafienia
	// to ok. 1·10^-6 na dobę, więc blokada globalna prawie nigdy nie zatrzymuje
	// uczciwych (nie ma co jej zaostrzać), a zostaje jako sufit tempa ataku.
	// Liczniki są OSOBNE dla obu formatów (klasa liczy się z formatu zgadywanego kodu):
	// długie błędy nie odblokowują krótkich kodów, a zalew błędnych krótkich nie wstrzymuje
	// parowania długim kodem.
	rvGlobalFailsLong = 300

	// rvCodeLen / rvAlphabet: długi kod — bez 0, 1, I, L, O (mylone na ekranie czytnika).
	rvCodeLen  = 8
	rvAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

	// rvMaxFailKeys: twardy sufit mapy failures. Normalnie i tak nie urośnie
	// ponad rvGlobalFails żywych kluczy (gdy limit globalny jest przekroczony,
	// nowych błędów nie zapisujemy), a stare wpisy czyści expireLocked —
	// sufit to tylko bezpiecznik na wypadek zmiany tamtych reguł.
	rvMaxFailKeys = 4096
)

type rvSession struct {
	id, code                     string
	ip                           string // klucz adresu czytnika (addrKey), nie pełny IP
	name, model, platform, kover string
	created                      time.Time
	server, token, deviceID      string // wypełnione po claim
	claimed                      bool
}

type Rendezvous struct {
	mu       sync.Mutex
	byID     map[string]*rvSession
	byCode   map[string]*rvSession
	failures map[string][]time.Time // klucz adresu → nieudane lookup/claim (ochrona przed zgadywaniem)
	global   []time.Time            // nieudane lookup/claim ze wszystkich adresów, rosnąco w czasie (kody krótkie)
	globalL  []time.Time            // jak global, ale dla zgadywania kodów długich (TASK-71)
}

func NewRendezvous() *Rendezvous {
	return &Rendezvous{byID: map[string]*rvSession{}, byCode: map[string]*rvSession{}, failures: map[string][]time.Time{}}
}

// expireLocked: wygasza sesje i przedawnione próby. Bez sprzątania failures
// rotacja adresów (każdy z jednym błędem) zjadałaby pamięć bez końca.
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

// recent: znaczniki młodsze niż okno (ts rośnie w czasie — tniemy z przodu).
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

// normCode: kod do postaci kanonicznej — wielkie litery i cyfry, reszta (spacje, myślniki)
// znika. Dotyczy obu formatów: 6 cyfr (stary) i rvCodeLen znaków z rvAlphabet.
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

// isLongCode: kod w nowym formacie (długość rvCodeLen, wyłącznie rvAlphabet).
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

// clientIP: X-Forwarded-For tylko od lokalnego reverse proxy (nginx) —
// inaczej klient podałby sobie dowolny nagłówek i omijał limit prób.
//
// Bierzemy OSTATNI element: to ten, który dopisało nasze proxy. Przy
// `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for` wcześniejsze
// elementy pochodzą od klienta, więc pierwszy element dawałby się podmieniać
// przy każdym żądaniu. Na VPS nginx sam zamienia CF-Connecting-IP na
// $remote_addr (real_ip_header + set_real_ip_from z zakresami Cloudflare)
// i ustawia X-Forwarded-For = $remote_addr; CF-Connecting-IP celowo NIE jest
// czytany tutaj — ufamy tylko temu, co poda lokalne proxy, w jednym miejscu.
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

// addrKey: klucz, po którym liczą się limity — IPv4 (także IPv4-mapped
// ::ffff:a.b.c.d) = adres, IPv6 = prefiks /64. Coś, co nie jest adresem
// (np. zepsuty nagłówek od proxy), zostaje jak jest, przycięte.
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

// blocked: "" = wolno sprawdzać kod; inaczej komunikat do 429. long = format
// sprawdzanego kodu (isLongCode) — wybiera licznik globalny i jego próg.
// Wymaga rv.mu i świeżego expireLocked.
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

// tooMany: blocked() po sprzątaniu, jako bool (TASK-52, hardening_test.go), dla kodu krótkiego.
// Wymaga rv.mu.
func (rv *Rendezvous) tooMany(key string) bool {
	rv.expireLocked()
	return rv.blocked(key, false) != ""
}

// fail: zapisuje nieudaną próbę w liczniku klucza i w globalnym (krótkim albo długim,
// wg formatu zgadywanego kodu). Wołane tylko po blocked() == "", więc w oknie jest
// najwyżej rvGlobalFails (rvGlobalFailsLong) wpisów.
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
	// czytnik: nowa sesja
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
		// Dłuższy kod tylko dla czytnika, który o niego prosi (code_len=8, od TASK-71): starszy
		// plugin go nie zna, a starszy panel nie umie wpisać liter, więc dostaje 6 cyfr jak dotąd.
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
	// czytnik: wycofanie sesji, która jeszcze czeka (TASK-83; zamknięte okno z kodem).
	// Przejętej nie rusza — adres i klucz czekają na odbiór. Zawsze 200.
	m.HandleFunc("DELETE /api/v1/rv/{id}", func(w http.ResponseWriter, r *http.Request) {
		rv.mu.Lock()
		defer rv.mu.Unlock()
		if s := rv.byID[r.PathValue("id")]; s != nil && !s.claimed {
			delete(rv.byID, s.id)
			delete(rv.byCode, s.code)
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// czytnik: odpytywanie. Adres i klucz wydawane przy każdym odpytaniu do końca terminu
	// (TASK-83, jak Store.PollPair): zgubiona odpowiedź (zerwane Wi-Fi) nie zostawia
	// urządzenia bez właściciela. `id` zna tylko czytnik.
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
	// panel: co to za czytnik pod tym kodem?
	m.HandleFunc("GET /api/v1/rv/code/{code}", func(w http.ResponseWriter, r *http.Request) {
		info, status := rv.lookup(clientIP(r), r.PathValue("code"))
		writeJSON(w, status, info)
	})
	// panel: przekaż czytnikowi adres serwera i klucz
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
		// Kod trafiony, tylko już użyty (podwójne kliknięcie, drugi panel): to nie
		// zgadywanie, więc bez fail() (TASK-83). Przejęcia i tak już nie ma.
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
	s.created = time.Now() // termin odbioru od przejęcia kodu (TASK-81), jak w Store.Decide
	return 200, ""
}

// --- panel serwera: lookup/claim lokalnie albo w zdalnym punkcie kontaktowym ---

// rvHTTP: klient do zdalnego punktu kontaktowego. Domyślny http.Client nie ma
// limitu czasu, więc zawieszony punkt (--rendezvous) wieszałby żądanie panelu.
// Zmienna, żeby test mógł skrócić limit.
var rvHTTP = &http.Client{Timeout: 15 * time.Second}

// rvDo: żądanie do zdalnego punktu kontaktowego BEZ chodzenia za przekierowaniami
// (TASK-81) — ciało claim niesie token urządzenia, a 307/308 wysłałoby je na inny
// host (także z https na http). 3xx to po prostu błędna odpowiedź.
func rvDo(req *http.Request) (*http.Response, error) {
	c := *rvHTTP
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c.Do(req)
}

// rvReply: odpowiedź punktu kontaktowego jako obiekt JSON; ok=false, gdy to nie
// jest obiekt JSON (strona portalu Wi-Fi, błąd z CDN).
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

// rvMaxReply: odpowiedź punktu kontaktowego to krótki JSON; reszty nie czytamy.
const rvMaxReply = 64 << 10

type rvClient struct {
	self   *Rendezvous
	remote string // "" = ten serwer jest punktem kontaktowym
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
	// 200 bez obiektu JSON (zły adres, portal) dawało „sukces” z pustymi polami,
	// a potem urządzenie bez nazwy; błąd bez treści dawał panelowi pusty komunikat.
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
	// Sukces to wyłącznie 200 z {"ok": true}: sama „dwusetka” (portal, zły adres)
	// zostawiała w panelu „Połączono”, choć czytnik niczego nie dostał.
	if okv, _ := out["ok"].(bool); resp.StatusCode == 200 && okv {
		return 200, ""
	}
	if resp.StatusCode == 200 || msg == "" {
		return 502, rvBadReply(resp.StatusCode)
	}
	return resp.StatusCode, msg
}
