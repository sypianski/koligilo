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

// The server address that a reader receives (TASK-84). The plugin accepts it only
// through Sync.pairServerURL (= Sync.movedURL without the old address, sync.lua); Go
// must apply EXACTLY the same rule when saving the "Adres dla czytników" (address for readers),
// before creating a device (code, cable) and in the response to LAN discovery.
// Otherwise the panel says "Połączono" (connected) while the reader rejects the address and an orphan
// device remains. Consistency of both sides is guarded by the same cases in readerurl_test.go
// and tests/sync_test.lua.

var (
	readerURLRe  = regexp.MustCompile(`^(https?)://([A-Za-z0-9.\-]+)(.*)$`)
	readerPortRe = regexp.MustCompile(`^:([0-9]+)(.*)$`)
	readerPathRe = regexp.MustCompile(`^/[A-Za-z0-9\-._~/]*$`)
	readerIPv4Re = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.[0-9]+\.[0-9]+$`)
)

// readerPrivateHost: a mirror of private_host from sync.lua (host in lowercase) --
// http is acceptable there because the token does not go in clear text to the internet.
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

// readerURLOK returns the address in the form the reader will store (without trailing "/"),
// or an error when the plugin would reject it.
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

// readerURLErr: a message for the panel when the configured address is unsuitable for readers.
func readerURLErr(pub string, err error) error {
	return fmt.Errorf("adres dla czytników %s nie nadaje się: %w", pub, err)
}

// readerURL: the server address for readers or an error saying what to fix. Desktop
// mode (pubFn) also reports a non-working reader listener (pubErr): the address
// would point to a port where someone else is listening.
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

// serveRendezvous: the rendezvous point for `koligilo serve` (TASK-84). The plugin
// by default opens a code session at DefaultRendezvous, so the server must also
// look for codes there -- unless it is that point itself (public-url on its host) or
// --rendezvous self was given. "" = this server.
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

// remotePublicCacheTTL: how long we remember the external server's public_url
// ("Mój serwer" mode) for answering LAN discovery.
const remotePublicCacheTTL = time.Minute
