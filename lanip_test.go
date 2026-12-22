package main

import (
	"net"
	"testing"
)

func ifa(name, cidr string) ifAddr {
	ip, n, _ := net.ParseCIDR(cidr)
	n.IP = ip // keep the interface address, not just the network
	return ifAddr{net: n, name: name}
}

func TestPickIP(t *testing.T) {
	ts := ifa("Tailscale", "100.101.102.103/32")
	wifi := ifa("Wi-Fi", "192.168.1.20/24")
	wsl := ifa("vEthernet (WSL)", "172.20.0.1/20")
	vbox := ifa("VirtualBox Host-Only", "192.168.56.1/24")
	eth := ifa("Ethernet", "10.0.0.5/24")

	cases := []struct {
		name  string
		addrs []ifAddr
		peer  net.IP
		route net.IP
		want  string
	}{
		{"LAN przed Tailscale (kolejność Tailscale pierwszy)", []ifAddr{ts, wifi}, nil, nil, "192.168.1.20"},
		{"karta wirtualna nie wygrywa z LAN", []ifAddr{wsl, vbox, wifi}, nil, nil, "192.168.1.20"},
		{"trasa domyślna rozstrzyga między LAN-ami", []ifAddr{wifi, eth}, nil, net.ParseIP("10.0.0.5"), "10.0.0.5"},
		{"czytnik z podsieci pytającego", []ifAddr{wifi, eth}, net.ParseIP("10.0.0.77"), nil, "10.0.0.5"},
		{"peer nie wybiera Tailscale", []ifAddr{ts, wifi}, net.ParseIP("100.101.102.103"), nil, "192.168.1.20"},
		{"sam Tailscale, gdy nie ma LAN", []ifAddr{ts, wsl}, nil, nil, "100.101.102.103"},
		{"sama karta wirtualna to ostateczność", []ifAddr{wsl}, nil, nil, "172.20.0.1"},
		{"nic", nil, nil, nil, ""},
	}
	for _, c := range cases {
		if got := pickIP(c.addrs, c.peer, c.route); got != c.want {
			t.Errorf("%s: pickIP = %q, chcę %q", c.name, got, c.want)
		}
	}
}

func TestSeenHostTracksReaderAddress(t *testing.T) {
	st, _, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d, _, err := st.Provision("Kobo", "Kobo", "Kobo", "")
	if err != nil {
		t.Fatal(err)
	}
	st.SetSeenHost(d.ID, hostOfURL("http://100.101.102.103:7210"))
	if got := st.S.Devices[d.ID].SeenHost; got != "100.101.102.103:7210" {
		t.Fatalf("po parowaniu SeenHost = %q", got)
	}
	st.SetSeenHost(d.ID, "192.168.1.20:7210") // the reader has already arrived by another address
	if got := st.S.Devices[d.ID].SeenHost; got != "192.168.1.20:7210" {
		t.Fatalf("po synchronizacji SeenHost = %q", got)
	}
	st.SetSeenHost(d.ID, "") // an empty host clears nothing
	st.SetSeenHost("nie-ma", "x:1")
	if got := st.S.Devices[d.ID].SeenHost; got != "192.168.1.20:7210" {
		t.Fatalf("pusty host nadpisał adres: %q", got)
	}
}
