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
	"strings"
	"sync"
	"time"
)

// Punkt kontaktowy (rendezvous) — parowanie kodem z dowolnej sieci, jak
// parowanie telewizora: czytnik pokazuje 6-cyfrowy kod, człowiek wpisuje go
// w panelu na komputerze, czytnik dostaje adres serwera i klucz.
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
	global   []time.Time            // nieudane lookup/claim ze wszystkich adresów, rosnąco w czasie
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

func normCode(c string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, c)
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
	rvMsgTooManyGlobal = "punkt kontaktowy chwilowo wstrzymał sprawdzanie kodów (za dużo błędnych prób) — spróbuj za kilka minut"
)

// blocked: "" = wolno sprawdzać kod; inaczej komunikat do 429.
// Wymaga rv.mu i świeżego expireLocked.
func (rv *Rendezvous) blocked(key string) string {
	if len(rv.failures[key]) >= rvFailPerKey {
		return rvMsgTooManyKey
	}
	if len(rv.global) >= rvGlobalFails {
		return rvMsgTooManyGlobal
	}
	return ""
}

// tooMany: blocked() po sprzątaniu, jako bool (TASK-52, hardening_test.go).
// Wymaga rv.mu.
func (rv *Rendezvous) tooMany(key string) bool {
	rv.expireLocked()
	return rv.blocked(key) != ""
}

// fail: zapisuje nieudaną próbę w liczniku klucza i w globalnym. Wołane tylko
// po blocked() == "", więc w oknie jest najwyżej rvGlobalFails wpisów.
func (rv *Rendezvous) fail(key string) {
	now := time.Now()
	rv.global = append(rv.global, now)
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
		if len(rv.byID) > rvMaxSessions {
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
		var code string
		for {
			n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
			code = fmt.Sprintf("%06d", n.Int64())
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
	// czytnik: odpytywanie; adres i klucz wydawane jeden raz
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
		delete(rv.byID, s.id)
		delete(rv.byCode, s.code)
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
	if msg := rv.blocked(key); msg != "" {
		return map[string]string{"error": msg}, 429
	}
	s := rv.byCode[normCode(code)]
	if s == nil || s.claimed {
		rv.fail(key)
		return map[string]string{"error": "nie ma czytnika z takim kodem — sprawdź cyfry albo odśwież kod na czytniku"}, 404
	}
	return map[string]string{"name": s.name, "model": s.model, "platform": s.platform, "ko_version": s.kover}, 200
}

func (rv *Rendezvous) claim(ip, code, server, token, devID string) (int, string) {
	rv.mu.Lock()
	defer rv.mu.Unlock()
	rv.expireLocked()
	key := addrKey(ip)
	if msg := rv.blocked(key); msg != "" {
		return 429, msg
	}
	s := rv.byCode[normCode(code)]
	if s == nil || s.claimed {
		rv.fail(key)
		return 404, "nie ma czytnika z takim kodem"
	}
	if !strings.HasPrefix(server, "http") || token == "" {
		return 400, "brak adresu serwera albo klucza"
	}
	s.server, s.token, s.deviceID, s.claimed = server, token, devID, true
	return 200, ""
}

// --- panel serwera: lookup/claim lokalnie albo w zdalnym punkcie kontaktowym ---

// rvHTTP: klient do zdalnego punktu kontaktowego. Domyślny http.Client nie ma
// limitu czasu, więc zawieszony punkt (--rendezvous) wieszałby żądanie panelu.
// Zmienna, żeby test mógł skrócić limit.
var rvHTTP = &http.Client{Timeout: 15 * time.Second}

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
	resp, err := rvHTTP.Get(c.remote + "/api/v1/rv/code/" + normCode(code))
	if err != nil {
		return map[string]string{"error": "punkt kontaktowy nie odpowiada: " + err.Error()}, 502
	}
	defer resp.Body.Close()
	var out map[string]string
	json.NewDecoder(io.LimitReader(resp.Body, rvMaxReply)).Decode(&out)
	return out, resp.StatusCode
}

func (c rvClient) claim(ip, code, server, token, devID string) (int, string) {
	if c.remote == "" {
		return c.self.claim(ip, code, server, token, devID)
	}
	b, _ := json.Marshal(map[string]string{"server": server, "token": token, "device_id": devID})
	resp, err := rvHTTP.Post(c.remote+"/api/v1/rv/code/"+normCode(code)+"/claim", "application/json", bytes.NewReader(b))
	if err != nil {
		return 502, "punkt kontaktowy nie odpowiada: " + err.Error()
	}
	defer resp.Body.Close()
	var out map[string]string
	json.NewDecoder(io.LimitReader(resp.Body, rvMaxReply)).Decode(&out)
	return resp.StatusCode, out["error"]
}
