package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// Control of outgoing connection addresses (TASK-68.3).
//
// We check the address the socket REALLY connects to -- in net.Dialer.Control,
// i.e. AFTER DNS resolution, separately for each attempt (each A/AAAA address).
// Checking the host name before connecting is not enough: on a second
// lookup the name may point to 127.0.0.1 (DNS rebinding), and redirects and Happy Eyeballs
// try further addresses.
//
// Every place that connects to an address from outside the program has its own policy
// (a list of blocked ranges): dictionaries from the catalog (dictcatalog.go) block
// everything except the public internet, and "Sprawdź połączenie" (conncheck.go, "Check connection")
// blocks only the server's own addresses -- see connServePolicy.

// dialPolicy: blocked address ranges. nil = everything allowed.
type dialPolicy []netip.Prefix

func mustPolicy(cidrs ...string) dialPolicy {
	p := make(dialPolicy, 0, len(cidrs))
	for _, c := range cidrs {
		p = append(p, netip.MustParsePrefix(c))
	}
	return p
}

// errAddrBlocked: connection rejected by the policy (no address in the text --
// the message goes to the panel, and an address would reveal where it tried to reach).
var errAddrBlocked = errors.New("adres niedozwolony")

// blocked says whether connecting to this address is forbidden. IPv4 addresses written
// as IPv6 (::ffff:127.0.0.1) are checked as IPv4, the zone (fe80::1%eth0) is stripped.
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

// control: net.Dialer.Control -- address is already "ip:port" after DNS resolution.
func (p dialPolicy) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || p.blocked(ap.Addr()) {
		return errAddrBlocked
	}
	return nil
}

// dialer returns a net.Dialer with address control (for nil -- no control).
func (p dialPolicy) dialer(timeout time.Duration) *net.Dialer {
	d := &net.Dialer{Timeout: timeout}
	if p != nil {
		d.Control = p.control
	}
	return d
}

var (
	// dictDialPolicy: downloading dictionaries from the catalog connects ONLY to the public
	// internet -- even if a host from the list ever points to the internal network, the server will not
	// turn that into a probe. Besides the net.IP ranges (loopback, private, link-local,
	// multicast, unspecified) also CGNAT/Tailscale, reserved ranges and ranges
	// tunneling IPv4 in IPv6 (NAT64, 6to4, Teredo) that could be used to bypass the IPv4 list.
	dictDialPolicy = mustPolicy(
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
		"172.16.0.0/12", "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15",
		"224.0.0.0/4", "240.0.0.0/4", "255.255.255.255/32",
		"::/128", "::1/128", "64:ff9b::/96", "2001::/32", "2002::/16",
		"fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
	)

	// connServePolicy: "Sprawdź połączenie" ("Check connection") on the server (koligilo serve, VPS).
	// An account address (kosync, Wallabag, WebDAV/FTP, Rosetta) may have come from a reader
	// through reader-group sync, so it must not be used to reach the server itself:
	// loopback (services listening only on 127.0.0.1), link-local (cloud
	// metadata 169.254.169.254, fe80::/10; AWS also has fd00:ec2::254), unspecified
	// (0.0.0.0 and :: on Linux hit localhost), multicast and broadcast.
	//
	// Private addresses (10/8, 172.16/12, 192.168/16, fc00::/7) and CGNAT/Tailscale
	// (100.64/10) STAY allowed: kosync or WebDAV on a home network or
	// in a tailnet is an ordinary case, and the test logs in only with the saved
	// account and does not copy the server's response into the message.
	//
	// Desktop mode (local panel, Server.trustAdmin) has no blocking at all:
	// kosync on localhost is legitimate there, and the panel is seen only by the same machine.
	connServePolicy = mustPolicy(
		"0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "255.255.255.255/32",
		"::/128", "::1/128", "fe80::/10", "ff00::/8", "fd00:ec2::254/128",
	)
)

// selfAddrs: this machine's interface addresses. A variable so a test can substitute its own.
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

// connServePolicyNow (TASK-72): connServePolicy plus the server's own interface addresses
// (public, private, Tailscale). Services listening on 0.0.0.0 are reachable at
// their own address just as at loopback, so without this "Sprawdź połączenie"
// could be pointed at the server's own services. Computed on every use -- interface
// addresses change (DHCP, VPN). Side effect: a kosync/WebDAV on the SAME
// machine will not pass the test at its own address (nor under the externally visible name --
// same address); in desktop mode there is no policy, so it works there.
func connServePolicyNow() dialPolicy {
	p := append(dialPolicy(nil), connServePolicy...)
	for _, a := range selfAddrs() {
		p = append(p, netip.PrefixFrom(a, a.BitLen()))
	}
	return p
}

// The "Sprawdź połączenie" policy travels in the request context. A missing entry
// in the context = the server policy (safer), never "everything allowed".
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
