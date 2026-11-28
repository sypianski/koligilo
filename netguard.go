package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// Kontrola adresów połączeń wychodzących (TASK-68.3).
//
// Sprawdzamy adres, z którym gniazdo NAPRAWDĘ się łączy — w net.Dialer.Control,
// czyli PO rozwiązaniu DNS, osobno dla każdej próby (każdego adresu A/AAAA).
// Kontrola nazwy hosta przed połączeniem nie wystarcza: nazwa może przy drugim
// zapytaniu wskazać 127.0.0.1 (DNS rebinding), a przekierowania i Happy Eyeballs
// próbują kolejnych adresów.
//
// Każde miejsce, które łączy się z adresem spoza programu, ma własną politykę
// (listę zablokowanych zakresów): słowniki z katalogu (dictcatalog.go) blokują
// wszystko poza publicznym internetem, a „Sprawdź połączenie” (conncheck.go)
// tylko adresy samego serwera — patrz connServePolicy.

// dialPolicy: zablokowane zakresy adresów. nil = wolno wszystko.
type dialPolicy []netip.Prefix

func mustPolicy(cidrs ...string) dialPolicy {
	p := make(dialPolicy, 0, len(cidrs))
	for _, c := range cidrs {
		p = append(p, netip.MustParsePrefix(c))
	}
	return p
}

// errAddrBlocked: połączenie odrzucone przez politykę (bez adresu w treści —
// komunikat trafia do panelu, a adres zdradzałby, dokąd próbowano się dostać).
var errAddrBlocked = errors.New("adres niedozwolony")

// blocked mówi, czy z tym adresem nie wolno się łączyć. Adresy IPv4 zapisane
// jako IPv6 (::ffff:127.0.0.1) sprawdzamy jako IPv4, strefę (fe80::1%eth0) zdejmujemy.
func (p dialPolicy) blocked(a netip.Addr) bool {
	if p == nil {
		return false
	}
	if !a.IsValid() {
		return true
	}
	a = a.Unmap().WithZone("")
	for _, pf := range p {
		if pf.Contains(a) {
			return true
		}
	}
	return false
}

// control: net.Dialer.Control — address to już „ip:port” po rozwiązaniu DNS.
func (p dialPolicy) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || p.blocked(ap.Addr()) {
		return errAddrBlocked
	}
	return nil
}

// dialer zwraca net.Dialer z kontrolą adresu (dla nil — bez kontroli).
func (p dialPolicy) dialer(timeout time.Duration) *net.Dialer {
	d := &net.Dialer{Timeout: timeout}
	if p != nil {
		d.Control = p.control
	}
	return d
}

var (
	// dictDialPolicy: pobieranie słowników z katalogu łączy się WYŁĄCZNIE z publicznym
	// internetem — nawet gdy host z listy kiedyś wskaże sieć wewnętrzną, serwer nie
	// zrobi z tego sondy. Poza zakresami z net.IP (loopback, prywatne, link-local,
	// multicast, nieokreślony) także CGNAT/Tailscale, zarezerwowane i zakresy
	// tunelujące IPv4 w IPv6 (NAT64, 6to4, Teredo), którymi da się obejść listę IPv4.
	dictDialPolicy = mustPolicy(
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
		"172.16.0.0/12", "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15",
		"224.0.0.0/4", "240.0.0.0/4", "255.255.255.255/32",
		"::/128", "::1/128", "64:ff9b::/96", "2001::/32", "2002::/16",
		"fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
	)

	// connServePolicy: „Sprawdź połączenie” na serwerze (koligilo serve, VPS).
	// Adres konta (kosync, Wallabag, WebDAV/FTP, Rosetta) mógł przyjść z czytnika
	// przez synchronizację grup, więc nie wolno nim sięgnąć do samego serwera:
	// loopback (usługi nasłuchujące tylko na 127.0.0.1), link-local (metadane
	// chmury 169.254.169.254, fe80::/10; AWS ma też fd00:ec2::254), nieokreślony
	// (0.0.0.0 i :: na Linuksie trafiają w localhost), multicast i broadcast.
	//
	// Adresy prywatne (10/8, 172.16/12, 192.168/16, fc00::/7) i CGNAT/Tailscale
	// (100.64/10) ZOSTAJĄ dozwolone: kosync czy WebDAV w sieci domowej albo
	// w tailnecie to zwykły przypadek, a test i tak loguje się wyłącznie zapisanym
	// kontem i nie przepisuje odpowiedzi serwera do komunikatu.
	//
	// Tryb komputera (panel lokalny, Server.trustAdmin) nie ma żadnej blokady:
	// kosync na localhost jest tam legalny, a panel widzi tylko ta sama maszyna.
	connServePolicy = mustPolicy(
		"0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "255.255.255.255/32",
		"::/128", "::1/128", "fe80::/10", "ff00::/8", "fd00:ec2::254/128",
	)
)

// selfAddrs: adresy interfejsów tej maszyny. Zmienna, żeby test mógł podstawić własne.
var selfAddrs = func() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, a := range addrs {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if na, ok := netip.AddrFromSlice(ip); ok {
			out = append(out, na.Unmap().WithZone(""))
		}
	}
	return out
}

// connServePolicyNow (TASK-72): connServePolicy plus własne adresy interfejsów serwera
// (publiczny, prywatny, Tailscale). Usługi nasłuchujące na 0.0.0.0 są osiągalne pod
// własnym adresem tak samo jak pod loopbackiem, więc bez tego „Sprawdź połączenie”
// dałoby się skierować na usługi samego serwera. Liczone przy każdym użyciu — adresy
// interfejsów się zmieniają (DHCP, VPN). Skutek uboczny: kosync/WebDAV stojący na TEJ SAMEJ
// maszynie nie przejdzie testu pod jej własnym adresem (pod nazwą widoczną z zewnątrz też
// nie — adres ten sam); w trybie komputera polityki nie ma, więc tam to działa.
func connServePolicyNow() dialPolicy {
	p := append(dialPolicy(nil), connServePolicy...)
	for _, a := range selfAddrs() {
		p = append(p, netip.PrefixFrom(a, a.BitLen()))
	}
	return p
}

// Polityka „Sprawdź połączenie” jedzie w kontekście żądania. Brak wpisu
// w kontekście = polityka serwera (bezpieczniejsza), nigdy „wszystko wolno”.
type dialPolicyKey struct{}

type dialPolicyBox struct{ p dialPolicy }

func withDialPolicy(ctx context.Context, p dialPolicy) context.Context {
	return context.WithValue(ctx, dialPolicyKey{}, dialPolicyBox{p})
}

func dialPolicyFrom(ctx context.Context) dialPolicy {
	if b, ok := ctx.Value(dialPolicyKey{}).(dialPolicyBox); ok {
		return b.p
	}
	return connServePolicyNow()
}
