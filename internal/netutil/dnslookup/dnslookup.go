// Package dnslookup queries DNS records of a name, or the names of an IP
// address, through Go's resolver.
package dnslookup

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"
)

// Record types.
const (
	A     = "A"
	AAAA  = "AAAA"
	CNAME = "CNAME"
	MX    = "MX"
	TXT   = "TXT"
	NS    = "NS"
	SRV   = "SRV"
	PTR   = "PTR"
)

// Types are the record types that can be asked for, in display order.
var Types = []string{A, AAAA, CNAME, MX, TXT, NS, SRV, PTR}

// DefaultTypes are looked up for a name when no type is given.
var DefaultTypes = []string{A, AAAA, CNAME, MX, TXT, NS}

// Record is one answer.
type Record struct {
	Type     string `json:"type"`
	Value    string `json:"value"`
	Priority *int   `json:"priority,omitempty"` // MX preference, SRV priority
	Weight   *int   `json:"weight,omitempty"`   // SRV
	Port     *int   `json:"port,omitempty"`     // SRV
}

// Failure is a record type whose lookup failed for a reason other than
// "no such record".
type Failure struct {
	Type  string `json:"type"`
	Error string `json:"error"`
}

// Resolver is the part of *net.Resolver used here.
type Resolver interface {
	LookupIP(ctx context.Context, network, host string) ([]net.IP, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupNS(ctx context.Context, name string) ([]*net.NS, error)
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// NewResolver returns the system resolver, or one that sends every query to
// server (host or host:port, port 53 by default).
func NewResolver(server string) (*net.Resolver, error) {
	if server == "" {
		return net.DefaultResolver, nil
	}
	addr, err := ServerAddress(server)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, addr)
		},
	}, nil
}

// ServerAddress adds port 53 to a DNS server given without one.
func ServerAddress(server string) (string, error) {
	if ip, err := netip.ParseAddr(server); err == nil {
		return net.JoinHostPort(ip.String(), "53"), nil
	}
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		if strings.ContainsAny(server, " /") || server == "" {
			return "", fmt.Errorf("invalid DNS server %q", server)
		}
		return net.JoinHostPort(server, "53"), nil
	}
	if host == "" || port == "" {
		return "", fmt.Errorf("invalid DNS server %q", server)
	}
	return server, nil
}

// ParseTypes validates record types given by the user (any case).
func ParseTypes(in []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToUpper(strings.TrimSpace(t))
		if t == "ANY" || t == "ALL" {
			return Types, nil
		}
		ok := false
		for _, k := range Types {
			ok = ok || k == t
		}
		if !ok {
			return nil, fmt.Errorf("unknown record type %q (use %s)", t, strings.Join(Types, ", "))
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// Result is the outcome of Lookup.
type Result struct {
	Name     string    `json:"name"`
	Records  []Record  `json:"records"`
	Failures []Failure `json:"failures"`
	NotFound bool      `json:"not_found"` // the name does not exist
}

// Lookup asks r for each record type of name. An IP address is looked up
// in reverse (PTR) whatever the types. timeout limits each query.
func Lookup(ctx context.Context, r Resolver, name string, types []string, timeout time.Duration) Result {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".")
	res := Result{Name: name, Records: []Record{}, Failures: []Failure{}}
	if _, err := netip.ParseAddr(name); err == nil {
		types = []string{PTR}
	} else if len(types) == 0 {
		types = DefaultTypes
	}
	notFound := 0
	for _, t := range types {
		qctx, cancel := context.WithTimeout(ctx, timeout)
		recs, err := lookupType(qctx, r, name, t)
		cancel()
		if ctx.Err() != nil {
			res.Failures = append(res.Failures, Failure{Type: t, Error: "interrupted"})
			break
		}
		var de *net.DNSError
		switch {
		case err == nil:
			res.Records = append(res.Records, recs...)
		case errors.As(err, &de) && de.IsNotFound:
			notFound++
		default:
			res.Failures = append(res.Failures, Failure{Type: t, Error: describe(err)})
		}
	}
	res.NotFound = len(res.Records) == 0 && len(res.Failures) == 0 && notFound > 0
	return res
}

func describe(err error) string {
	var de *net.DNSError
	if errors.As(err, &de) {
		switch {
		case de.IsTimeout:
			return "timed out"
		case de.Err != "":
			return de.Err
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	return err.Error()
}

func intp(v int) *int { return &v }

func lookupType(ctx context.Context, r Resolver, name, t string) ([]Record, error) {
	var out []Record
	switch t {
	case A, AAAA:
		network := "ip4"
		if t == AAAA {
			network = "ip6"
		}
		ips, err := r.LookupIP(ctx, network, name)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			out = append(out, Record{Type: t, Value: ip.String()})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	case CNAME:
		c, err := r.LookupCNAME(ctx, name)
		if err != nil {
			return nil, err
		}
		if c = strings.TrimSuffix(c, "."); c != "" && !strings.EqualFold(c, name) {
			out = append(out, Record{Type: t, Value: c})
		}
	case MX:
		mxs, err := r.LookupMX(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, mx := range mxs {
			out = append(out, Record{Type: t, Value: strings.TrimSuffix(mx.Host, "."), Priority: intp(int(mx.Pref))})
		}
	case TXT:
		txts, err := r.LookupTXT(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, s := range txts {
			out = append(out, Record{Type: t, Value: s})
		}
	case NS:
		nss, err := r.LookupNS(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, ns := range nss {
			out = append(out, Record{Type: t, Value: strings.TrimSuffix(ns.Host, ".")})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	case SRV:
		// The name is given in full, such as _sip._tcp.example.com.
		_, srvs, err := r.LookupSRV(ctx, "", "", name)
		if err != nil {
			return nil, err
		}
		for _, s := range srvs {
			out = append(out, Record{Type: t, Value: strings.TrimSuffix(s.Target, "."), Priority: intp(int(s.Priority)), Weight: intp(int(s.Weight)), Port: intp(int(s.Port))})
		}
	case PTR:
		names, err := r.LookupAddr(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			out = append(out, Record{Type: t, Value: strings.TrimSuffix(n, ".")})
		}
	}
	return out, nil
}
