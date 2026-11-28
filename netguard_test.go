package main

import (
	"errors"
	"net/netip"
	"testing"
)

// Obie polityki: serwerowa „Sprawdź połączenie” blokuje tylko adresy samego serwera
// (prywatne i Tailscale zostają), słownikowa — wszystko poza publicznym internetem.
func TestDialPolicies(t *testing.T) {
	type c struct {
		addr       string
		conn, dict bool // czy zablokowany
	}
	for _, x := range []c{
		{"127.0.0.1", true, true},
		{"127.8.9.10", true, true},
		{"::1", true, true},
		{"::ffff:127.0.0.1", true, true}, // IPv4 w zapisie IPv6
		{"169.254.169.254", true, true},  // metadane chmury
		{"fe80::1%eth0", true, true},
		{"fd00:ec2::254", true, true},
		{"0.0.0.0", true, true},
		{"0.1.2.3", true, true},
		{"::", true, true},
		{"224.0.0.1", true, true},
		{"ff02::1", true, true},
		{"255.255.255.255", true, true},
		{"10.0.0.5", false, true},
		{"172.16.3.4", false, true},
		{"192.168.1.20", false, true},
		{"100.101.102.103", false, true}, // CGNAT / Tailscale
		{"fd12:3456::1", false, true},
		{"192.0.0.8", false, true},
		{"198.18.0.1", false, true},
		{"240.0.0.1", false, true},
		{"64:ff9b::7f00:1", false, true},
		{"2002:7f00:1::1", false, true},
		{"2001:0:4136:e378::1", false, true},
		{"fec0::1", false, true},
		{"8.8.8.8", false, false},
		{"140.82.121.4", false, false},
		{"2606:4700::1111", false, false},
	} {
		a := netip.MustParseAddr(x.addr)
		if got := connServePolicy.blocked(a); got != x.conn {
			t.Errorf("connServePolicy %s: zablokowany=%v, chcę %v", x.addr, got, x.conn)
		}
		if got := dictDialPolicy.blocked(a); got != x.dict {
			t.Errorf("dictDialPolicy %s: zablokowany=%v, chcę %v", x.addr, got, x.dict)
		}
	}
	var none dialPolicy
	if none.blocked(netip.MustParseAddr("127.0.0.1")) || none.dialer(0).Control != nil {
		t.Error("polityka nil ma przepuszczać wszystko")
	}
	// Control dostaje „ip:port” po rozwiązaniu DNS; śmieci = odmowa.
	for addr, want := range map[string]error{"127.0.0.1:80": errAddrBlocked, "[::1]:443": errAddrBlocked, "8.8.8.8:53": nil, "nie-adres": errAddrBlocked} {
		if err := connServePolicy.control("tcp", addr, nil); !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("control(%s) = %v, chcę %v", addr, err, want)
		}
	}
}
