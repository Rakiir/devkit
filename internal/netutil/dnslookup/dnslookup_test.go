package dnslookup

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

type fake struct {
	ips   map[string][]net.IP
	cname string
	mx    []*net.MX
	txt   []string
	fail  error
}

var notFound = &net.DNSError{Err: "no such host", IsNotFound: true}

func (f fake) LookupIP(_ context.Context, network, _ string) ([]net.IP, error) {
	if ips, ok := f.ips[network]; ok {
		return ips, nil
	}
	return nil, notFound
}
func (f fake) LookupCNAME(context.Context, string) (string, error) { return f.cname, nil }
func (f fake) LookupMX(context.Context, string) ([]*net.MX, error) {
	if f.mx == nil {
		return nil, notFound
	}
	return f.mx, nil
}
func (f fake) LookupTXT(context.Context, string) ([]string, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	return f.txt, nil
}
func (f fake) LookupNS(context.Context, string) ([]*net.NS, error) { return nil, notFound }
func (f fake) LookupSRV(context.Context, string, string, string) (string, []*net.SRV, error) {
	return "", []*net.SRV{{Target: "sip.example.com.", Port: 5060, Priority: 10, Weight: 5}}, nil
}
func (f fake) LookupAddr(_ context.Context, addr string) ([]string, error) {
	if addr == "192.0.2.1" {
		return []string{"host.example.com."}, nil
	}
	return nil, notFound
}

func TestLookup(t *testing.T) {
	r := fake{
		ips:   map[string][]net.IP{"ip4": {net.ParseIP("192.0.2.2"), net.ParseIP("192.0.2.1")}},
		cname: "www.example.com.",
		mx:    []*net.MX{{Host: "mx.example.com.", Pref: 10}},
		txt:   []string{"v=spf1 -all"},
	}
	res := Lookup(context.Background(), r, "www.example.com.", nil, time.Second)
	if res.Name != "www.example.com" || res.NotFound || len(res.Failures) != 0 {
		t.Fatalf("res = %+v", res)
	}
	var types []string
	for _, rec := range res.Records {
		types = append(types, rec.Type+"="+rec.Value)
	}
	want := []string{"A=192.0.2.1", "A=192.0.2.2", "MX=mx.example.com", "TXT=v=spf1 -all"}
	if len(types) != len(want) {
		t.Fatalf("records = %v, want %v (CNAME equal to the name is left out)", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Errorf("record %d = %s, want %s", i, types[i], want[i])
		}
	}
	if *res.Records[2].Priority != 10 {
		t.Error("MX priority missing")
	}
}

func TestLookupReverseAndSRV(t *testing.T) {
	res := Lookup(context.Background(), fake{}, "192.0.2.1", []string{A}, time.Second)
	if len(res.Records) != 1 || res.Records[0].Type != PTR || res.Records[0].Value != "host.example.com" {
		t.Errorf("reverse = %+v", res)
	}
	res = Lookup(context.Background(), fake{}, "_sip._tcp.example.com", []string{SRV}, time.Second)
	if len(res.Records) != 1 || *res.Records[0].Port != 5060 {
		t.Errorf("srv = %+v", res)
	}
}

func TestLookupNotFoundAndFailure(t *testing.T) {
	res := Lookup(context.Background(), fake{}, "nope.example", []string{A, AAAA, MX}, time.Second)
	if !res.NotFound || len(res.Records) != 0 {
		t.Errorf("not found = %+v", res)
	}
	res = Lookup(context.Background(), fake{fail: &net.DNSError{Err: "server misbehaving"}}, "x.example", []string{TXT}, time.Second)
	if res.NotFound || len(res.Failures) != 1 || res.Failures[0].Error != "server misbehaving" {
		t.Errorf("failure = %+v", res)
	}
	res = Lookup(context.Background(), fake{fail: errors.Join(context.DeadlineExceeded)}, "x.example", []string{TXT}, time.Second)
	if len(res.Failures) != 1 || res.Failures[0].Error != "timed out" {
		t.Errorf("timeout = %+v", res)
	}
}

func TestParseTypes(t *testing.T) {
	got, err := ParseTypes([]string{"mx", "A", "a"})
	if err != nil || len(got) != 2 || got[0] != MX {
		t.Errorf("ParseTypes = %v, %v", got, err)
	}
	if got, _ := ParseTypes([]string{"any"}); len(got) != len(Types) {
		t.Errorf("any = %v", got)
	}
	if _, err := ParseTypes([]string{"SOA"}); err == nil {
		t.Error("want error for SOA")
	}
}

func TestServerAddress(t *testing.T) {
	for in, want := range map[string]string{"1.1.1.1": "1.1.1.1:53", "::1": "[::1]:53", "dns.example": "dns.example:53", "10.0.0.1:5353": "10.0.0.1:5353"} {
		if got, err := ServerAddress(in); err != nil || got != want {
			t.Errorf("ServerAddress(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "a b", ":53"} {
		if _, err := ServerAddress(bad); err == nil {
			t.Errorf("ServerAddress(%q) should fail", bad)
		}
	}
}
