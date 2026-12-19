package tcping

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestSplitTarget(t *testing.T) {
	tests := []struct {
		in   string
		host string
		port int
	}{
		{"example.com", "example.com", 443},
		{"example.com:22", "example.com", 22},
		{"[::1]:8080", "::1", 8080},
		{"::1", "::1", 443},
		{"[::1]", "::1", 443},
		{"http://user:pw@example.com/path", "example.com", 80},
		{"https://example.com:8443/x", "example.com", 8443},
		{"postgres://db.internal/app", "db.internal", 5432},
	}
	for _, tt := range tests {
		host, port, err := SplitTarget(tt.in, 443)
		if err != nil || host != tt.host || port != tt.port {
			t.Errorf("SplitTarget(%q) = %q, %d, %v; want %q, %d", tt.in, host, port, err, tt.host, tt.port)
		}
	}
	for _, bad := range []string{"", "example.com:0", "example.com:http", ":80", "https://"} {
		if _, _, err := SplitTarget(bad, 443); err == nil {
			t.Errorf("SplitTarget(%q) should fail", bad)
		}
	}
}

func TestRun(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	var probes []Probe
	s := Run(context.Background(), Options{Address: ln.Addr().String(), Count: 3, Timeout: time.Second}, func(p Probe) { probes = append(probes, p) })
	if s.Sent != 3 || s.Received != 3 || s.LossPct != 0 || s.AvgMS == nil || len(probes) != 3 || probes[2].Seq != 3 {
		t.Errorf("stats = %+v, probes = %+v", s, probes)
	}
}

func TestRunFailures(t *testing.T) {
	n := 0
	dial := func(context.Context, string, string) (net.Conn, error) {
		n++
		if n == 2 {
			c1, c2 := net.Pipe()
			c2.Close()
			return c1, nil
		}
		return nil, &net.OpError{Op: "dial", Err: errors.New("connection refused")}
	}
	var probes []Probe
	s := Run(context.Background(), Options{Address: "x:1", Count: 4, Timeout: time.Second, Dial: dial}, func(p Probe) { probes = append(probes, p) })
	if s.Sent != 4 || s.Received != 1 || s.LossPct != 75 || probes[0].Error != "connection refused" || !probes[1].OK {
		t.Errorf("stats = %+v, probes = %+v", s, probes)
	}
}

func TestRunStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dial := func(context.Context, string, string) (net.Conn, error) {
		c1, c2 := net.Pipe()
		c2.Close()
		return c1, nil
	}
	seen := 0
	s := Run(ctx, Options{Address: "x:1", Count: 0, Interval: time.Millisecond, Timeout: time.Second, Dial: dial}, func(Probe) {
		seen++
		if seen == 5 {
			cancel()
		}
	})
	if s.Sent != 5 || s.Received != 5 {
		t.Errorf("stats = %+v", s)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	s := summarize(2, nil)
	if s.LossPct != 100 || s.MinMS != nil {
		t.Errorf("%+v", s)
	}
}
