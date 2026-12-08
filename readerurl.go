package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Adres serwera, który dostaje czytnik (TASK-84). Wtyczka przyjmuje go wyłącznie
// przez Sync.pairServerURL (= Sync.movedURL bez starego adresu, sync.lua); Go
// musi stosować DOKŁADNIE tę samą regułę przy zapisie „Adresu dla czytników”,
// przed założeniem urządzenia (kod, kabel) i w odpowiedzi na wykrywanie w LAN.
// Inaczej panel mówi „Połączono”, a czytnik odrzuca adres i zostaje urządzenie-
// sierota. Zgodność obu stron pilnują te same przypadki w readerurl_test.go
// i w tests/sync_test.lua.

var (
	readerURLRe  = regexp.MustCompile(`^(https?)://([A-Za-z0-9.\-]+)(.*)$`)
	readerPortRe = regexp.MustCompile(`^:([0-9]+)(.*)$`)
	readerPathRe = regexp.MustCompile(`^/[A-Za-z0-9\-._~/]*$`)
	readerIPv4Re = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.[0-9]+\.[0-9]+$`)
)

// readerPrivateHost: lustro private_host z sync.lua (host małymi literami) —
// tam http jest dopuszczalne, bo token nie wychodzi otwartym tekstem do internetu.
func readerPrivateHost(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".ts.net") {
		return true
	}
	m := readerIPv4Re.FindStringSubmatch(host)
	if m == nil {
		return false
	}
	a, err1 := strconv.Atoi(m[1])
	b, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return false
	}
	return a == 10 || a == 127 || (a == 192 && b == 168) || (a == 172 && b >= 16 && b <= 31) ||
		(a == 100 && b >= 64 && b <= 127)
}

var errReaderURL = errors.New("czytnik przyjmuje tylko adres https://host[:port][/ścieżka] (http:// tylko w sieci domowej, Tailscale albo .local), bez loginu, zapytania i znaków spoza ASCII")

// readerURLOK zwraca adres w postaci, którą zapisze czytnik (bez końcowych „/”),
// albo błąd, gdy wtyczka by go odrzuciła.
func readerURLOK(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if len(s) > 300 {
		return "", errReaderURL
	}
	m := readerURLRe.FindStringSubmatch(s)
	if m == nil {
		return "", errReaderURL
	}
	scheme, host, rest := m[1], m[2], m[3]
	path := rest
	if p := readerPortRe.FindStringSubmatch(rest); p != nil {
		port, err := strconv.Atoi(p[1])
		if err != nil || port < 1 || port > 65535 {
			return "", errReaderURL
		}
		path = p[2]
	}
	if path != "" && !readerPathRe.MatchString(path) {
		return "", errReaderURL
	}
	if scheme == "http" && !readerPrivateHost(host) {
		return "", errReaderURL
	}
	return s, nil
}

// readerURLErr: komunikat dla panelu, gdy skonfigurowany adres nie nadaje się dla czytników.
func readerURLErr(pub string, err error) error {
	return fmt.Errorf("adres dla czytników %s nie nadaje się: %w", pub, err)
}

// readerURL: adres serwera dla czytników albo błąd mówiący, co poprawić. Tryb
// komputera (pubFn) zgłasza też niedziałający nasłuch czytników (pubErr): adres
// wskazywałby port, pod którym słucha ktoś inny.
func (s *Server) readerURL() (string, error) {
	if s.pubErr != nil {
		if err := s.pubErr(); err != nil {
			return "", err
		}
	}
	pub := s.public()
	if pub == "" {
		if s.pubFn != nil {
			return "", errors.New("nie znam adresu tego komputera w sieci — wpisz go w ustawieniach serwera („Adres dla czytników”)")
		}
		return "", errors.New("serwer nie zna swojego publicznego adresu — uruchom go z --public-url")
	}
	u, err := readerURLOK(pub)
	if err != nil {
		return "", readerURLErr(pub, err)
	}
	return u, nil
}

// serveRendezvous: punkt kontaktowy dla `koligilo serve` (TASK-84). Wtyczka
// domyślnie otwiera sesję kodu w DefaultRendezvous, więc serwer też musi tam
// szukać kodów — chyba że sam jest tym punktem (public-url na jego hoście) albo
// podano --rendezvous self. "" = ten serwer.
func serveRendezvous(flagVal, public string) string {
	f := strings.TrimRight(strings.TrimSpace(flagVal), "/")
	switch {
	case f == "self":
		return ""
	case f != "":
		return f
	case sameHost(public, DefaultRendezvous):
		return ""
	}
	return DefaultRendezvous
}

func sameHost(a, b string) bool {
	ua, err1 := url.Parse(strings.TrimSpace(a))
	ub, err2 := url.Parse(strings.TrimSpace(b))
	if err1 != nil || err2 != nil || ua.Hostname() == "" {
		return false
	}
	return strings.EqualFold(ua.Hostname(), ub.Hostname())
}

// remotePublicCacheTTL: jak długo pamiętamy public_url zewnętrznego serwera
// (tryb „Mój serwer”) na potrzeby odpowiedzi na wykrywanie w LAN.
const remotePublicCacheTTL = time.Minute
