package cli

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/netutil/ipaddr"
)

func fakeInterfaces(h *harness, public string) {
	h.setup = func(a *app) {
		a.netHooks.interfaces = func() ([]ipaddr.Interface, error) {
			lo := &net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)}
			v4 := &net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)}
			v6 := &net.IPNet{IP: net.ParseIP("2001:db8::20"), Mask: net.CIDRMask(64, 128)}
			return []ipaddr.Interface{
				{Name: "lo", Up: true, Loopback: true, Addrs: []net.Addr{lo}},
				{Name: "eth0", Up: true, Addrs: []net.Addr{v4, v6}},
			}, nil
		}
		a.netHooks.primary = func() (netip.Addr, bool) { return netip.MustParseAddr("192.168.1.20"), true }
		if public != "" {
			a.netHooks.publicServices = []string{public}
		}
	}
}

func TestNetIP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "203.0.113.9") }))
	defer srv.Close()
	h := newHarness(t)
	fakeInterfaces(h, srv.URL)

	r := h.run("net", "ip")
	if r.code != 0 || !strings.Contains(r.stdout, "192.168.1.20/24  private  primary") || strings.Contains(r.stdout, "127.0.0.1") {
		t.Errorf("default: %d %q", r.code, r.stdout)
	}
	if r := h.run("net", "ip", "--all", "-4", "-q"); r.stdout != "192.168.1.20\n127.0.0.1\n" {
		t.Errorf("--all -4 -q: %q", r.stdout)
	}
	if r := h.run("net", "ip", "-6", "-q"); r.stdout != "2001:db8::20\n" {
		t.Errorf("-6 -q: %q", r.stdout)
	}
	m := decodeJSON(t, h.run("net", "ip", "--public", "--json").stdout)
	if m["public"] != "203.0.113.9" || len(m["addresses"].([]any)) != 2 {
		t.Errorf("json: %v", m)
	}
	if r := h.run("net", "ip", "--public", "-q"); r.stdout != "203.0.113.9\n" {
		t.Errorf("--public -q: %q", r.stdout)
	}
	if r := h.run("net", "ip", "-4", "-6"); r.code != clierr.ExitUsage {
		t.Errorf("-4 -6: exit %d", r.code)
	}
}

func TestNetIPPublicFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	h := newHarness(t)
	fakeInterfaces(h, srv.URL)
	if r := h.run("net", "ip", "--public"); r.code != clierr.ExitEnvironment {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
}

type fakeResolver struct{ fail bool }

var errNoHost = &net.DNSError{Err: "no such host", IsNotFound: true}

func (f fakeResolver) LookupIP(_ context.Context, network, host string) ([]net.IP, error) {
	if f.fail {
		return nil, &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	}
	if host == "example.test" && network == "ip4" {
		return []net.IP{net.ParseIP("192.0.2.1")}, nil
	}
	return nil, errNoHost
}
func (fakeResolver) LookupCNAME(_ context.Context, host string) (string, error) {
	return host + ".", nil
}
func (fakeResolver) LookupMX(_ context.Context, host string) ([]*net.MX, error) {
	if host == "example.test" {
		return []*net.MX{{Host: "mail.example.test.", Pref: 5}}, nil
	}
	return nil, errNoHost
}
func (fakeResolver) LookupTXT(context.Context, string) ([]string, error) { return nil, errNoHost }
func (fakeResolver) LookupNS(context.Context, string) ([]*net.NS, error) { return nil, errNoHost }
func (fakeResolver) LookupSRV(context.Context, string, string, string) (string, []*net.SRV, error) {
	return "", nil, errNoHost
}
func (fakeResolver) LookupAddr(context.Context, string) ([]string, error) {
	return []string{"one.example.test."}, nil
}

func TestNetDNS(t *testing.T) {
	h := newHarness(t)
	h.setup = func(a *app) { a.netHooks.resolver = fakeResolver{} }

	r := h.run("net", "dns", "example.test")
	if r.code != 0 || !strings.Contains(r.stdout, "A   192.0.2.1") || !strings.Contains(r.stdout, "MX  5 mail.example.test") {
		t.Errorf("human: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("net", "dns", "example.test", "-t", "mx", "-q"); r.stdout != "mail.example.test\n" {
		t.Errorf("-q: %q", r.stdout)
	}
	m := decodeJSON(t, h.run("net", "dns", "192.0.2.1", "--json").stdout)
	if recs := m["records"].([]any); len(recs) != 1 || recs[0].(map[string]any)["type"] != "PTR" {
		t.Errorf("reverse json: %v", m)
	}
	if r := h.run("net", "dns", "missing.test"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "no such name") {
		t.Errorf("missing: %d %q", r.code, r.stderr)
	}
	if r := h.run("net", "dns", "example.test", "-t", "soa"); r.code != clierr.ExitUsage {
		t.Errorf("bad type: exit %d", r.code)
	}
	if r := h.run("net", "dns"); r.code != clierr.ExitUsage {
		t.Errorf("no name: exit %d", r.code)
	}

	h.setup = func(a *app) { a.netHooks.resolver = fakeResolver{fail: true} }
	if r := h.run("net", "dns", "example.test", "-t", "a"); r.code != clierr.ExitEnvironment || !strings.Contains(r.stderr, "timed out") {
		t.Errorf("failure: %d %q", r.code, r.stderr)
	}
}

func TestNetDNSBadServer(t *testing.T) {
	if r := newHarness(t).run("net", "dns", "example.test", "--server", "a b"); r.code != clierr.ExitUsage {
		t.Errorf("exit %d", r.code)
	}
}

func listen(t *testing.T) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	return "127.0.0.1", ln.Addr().(*net.TCPAddr).Port
}

func TestNetPing(t *testing.T) {
	h := newHarness(t)
	host, port := listen(t)
	target := net.JoinHostPort(host, strconv.Itoa(port))

	r := h.run("net", "ping", target, "-c", "2", "-i", "0s")
	if r.code != 0 || strings.Count(r.stdout, "connected to") != 2 || !strings.Contains(r.stdout, "2 sent, 2 connected, 0% loss") {
		t.Errorf("human: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("net", "ping", target, "-c", "3", "-i", "0s", "--json").stdout)
	if m["sent"] != float64(3) || m["received"] != float64(3) || len(m["probes"].([]any)) != 3 || m["port"] != float64(port) {
		t.Errorf("json: %v", m)
	}

	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := closed.Addr().(*net.TCPAddr).Port
	closed.Close()
	r = h.run("net", "ping", "127.0.0.1", "-p", strconv.Itoa(closedPort), "-c", "1", "--timeout", "1s")
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "100% loss") {
		t.Errorf("closed: %d %q %q", r.code, r.stdout, r.stderr)
	}

	h.setup = func(a *app) {
		a.netHooks.lookupHost = func(context.Context, string) ([]string, error) { return nil, errNoHost }
	}
	if r := h.run("net", "ping", "nowhere.test", "-c", "1"); r.code != clierr.ExitEnvironment || !strings.Contains(r.stderr, "no such host") {
		t.Errorf("unresolvable: %d %q", r.code, r.stderr)
	}
	h.setup = func(a *app) {
		a.netHooks.lookupHost = func(context.Context, string) ([]string, error) { return []string{"::1", host}, nil }
	}
	if r := h.run("net", "ping", "named.test", "-p", strconv.Itoa(port), "-c", "1", "-q"); r.code != 0 || !strings.Contains(r.stdout, "1 connected") || strings.Contains(r.stdout, "seq=") {
		t.Errorf("named, quiet: %d %q %q", r.code, r.stdout, r.stderr)
	}

	for _, args := range [][]string{{"x", "-c", "-1"}, {"x", "-p", "0"}, {"x:22", "-p", "80"}, {"x", "--timeout", "0s"}, {"x:http"}} {
		if r := h.run(append([]string{"net", "ping"}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d", args, r.code)
		}
	}
}

func TestNetSSL(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	target := strings.TrimPrefix(srv.URL, "https://")
	h := newHarness(t)
	h.setup = func(a *app) { a.netHooks.sslRoots = pool }

	r := h.run("net", "ssl", target, "--servername", "example.com")
	if r.code != 0 || !strings.Contains(r.stdout, "trusted   yes") || !strings.Contains(r.stdout, "example.com") {
		t.Errorf("trusted: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("net", "ssl", target, "--servername", "example.com", "--json", "--chain").stdout)
	if m["trusted"] != true || m["ok"] != true || len(m["chain"].([]any)) == 0 {
		t.Errorf("json: %v", m)
	}
	if r := h.run("net", "ssl", target, "--servername", "example.com", "--min-days", "100000"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "expires in") {
		t.Errorf("min-days: %d %q", r.code, r.stderr)
	}
	if r := h.run("net", "ssl", target, "--servername", "wrong.test"); r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "NO: certificate is not valid for wrong.test") {
		t.Errorf("wrong name: %d %q %q", r.code, r.stdout, r.stderr)
	}
	h.now = time.Now().AddDate(300, 0, 0)
	if r := h.run("net", "ssl", target, "--servername", "example.com"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "expired") {
		t.Errorf("expired: %d %q", r.code, r.stderr)
	}

	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer plain.Close()
	if r := h.run("net", "ssl", strings.TrimPrefix(plain.URL, "http://"), "--timeout", "2s"); r.code != clierr.ExitEnvironment {
		t.Errorf("plain HTTP: %d %q", r.code, r.stderr)
	}
	if r := h.run("net", "ssl", "x", "--min-days", "-1"); r.code != clierr.ExitUsage {
		t.Errorf("negative min-days: exit %d", r.code)
	}
}
