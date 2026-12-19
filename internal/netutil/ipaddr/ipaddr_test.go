package ipaddr

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func ipnet(s string) *net.IPNet {
	ip, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	n.IP = ip
	return n
}

func TestAddresses(t *testing.T) {
	ifaces := []Interface{
		{Name: "lo", Up: true, Loopback: true, Addrs: []net.Addr{ipnet("127.0.0.1/8"), ipnet("::1/128")}},
		{Name: "eth0", Up: true, MAC: "aa:bb:cc:dd:ee:ff", Addrs: []net.Addr{ipnet("fe80::1/64"), ipnet("192.168.1.20/24"), &net.IPAddr{IP: net.ParseIP("8.8.8.8")}}},
		{Name: "wlan0", Up: false, Addrs: []net.Addr{ipnet("10.0.0.5/8")}},
	}
	got := Addresses(ifaces, false, netip.MustParseAddr("192.168.1.20"))
	if len(got) != 3 {
		t.Fatalf("got %d addresses: %+v", len(got), got)
	}
	if got[0].Address != "192.168.1.20" || got[0].Prefix != 24 || got[0].Scope != ScopePrivate || !got[0].Primary || got[0].MAC == "" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Family != "ipv4" || got[1].Scope != ScopeGlobal || got[1].Prefix != 32 {
		t.Errorf("second = %+v", got[1])
	}
	if got[2].Family != "ipv6" || got[2].Scope != ScopeLinkLocal || got[2].Primary {
		t.Errorf("third = %+v", got[2])
	}
	all := Addresses(ifaces, true, netip.Addr{})
	if len(all) != 6 {
		t.Errorf("with all: %d addresses", len(all))
	}
}

func TestScope(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1": ScopeLoopback, "::1": ScopeLoopback, "10.1.2.3": ScopePrivate, "172.16.0.1": ScopePrivate,
		"100.64.1.1": ScopePrivate, "fd00::1": ScopePrivate, "169.254.1.1": ScopeLinkLocal, "1.1.1.1": ScopeGlobal,
		"2606:4700::1111": ScopeGlobal, "::ffff:10.0.0.1": ScopePrivate,
	} {
		if got := Scope(netip.MustParseAddr(in)); got != want {
			t.Errorf("Scope(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestPublic(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") }))
	defer bad.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	defer down.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "203.0.113.7\n") }))
	defer good.Close()

	ip, svc, err := Public(context.Background(), http.DefaultClient, []string{bad.URL, down.URL, good.URL})
	if err != nil || ip != "203.0.113.7" || svc != good.URL {
		t.Errorf("Public = %q, %q, %v", ip, svc, err)
	}
	if _, _, err := Public(context.Background(), http.DefaultClient, []string{bad.URL, down.URL}); err == nil {
		t.Error("want an error when no service answers")
	}
}
