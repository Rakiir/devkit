// Package tcping measures how long a TCP connection to a host takes, a
// "ping" that needs no special privileges and passes most firewalls.
package tcping

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Probe is one connection attempt.
type Probe struct {
	Seq   int      `json:"seq"`
	OK    bool     `json:"ok"`
	RTTMS *float64 `json:"rtt_ms"`
	Error string   `json:"error,omitempty"`
}

// Stats summarize the probes.
type Stats struct {
	Sent     int      `json:"sent"`
	Received int      `json:"received"`
	LossPct  float64  `json:"loss_pct"`
	MinMS    *float64 `json:"min_ms"`
	AvgMS    *float64 `json:"avg_ms"`
	MaxMS    *float64 `json:"max_ms"`
	StdDevMS *float64 `json:"stddev_ms"`
}

// Dialer opens a connection; tests replace it.
type Dialer func(ctx context.Context, network, address string) (net.Conn, error)

// Options control Run.
type Options struct {
	Address  string        // ip:port
	Count    int           // 0 means until ctx is done
	Interval time.Duration // between the start of one probe and the next
	Timeout  time.Duration // per probe
	Dial     Dialer        // net.Dialer.DialContext when nil
}

// SplitTarget reads "host", "host:port", "[v6]:port" or a URL such as
// https://example.com and returns the host and port, using defPort when
// none is given.
func SplitTarget(target string, defPort int) (string, int, error) {
	t := strings.TrimSpace(target)
	if i := strings.Index(t, "://"); i >= 0 {
		scheme := strings.ToLower(t[:i])
		t = t[i+3:]
		if j := strings.IndexAny(t, "/?#"); j >= 0 {
			t = t[:j]
		}
		if k := strings.LastIndexByte(t, '@'); k >= 0 {
			t = t[k+1:]
		}
		if p, ok := schemePorts[scheme]; ok && !hasPort(t) {
			defPort = p
		}
	}
	if t == "" {
		return "", 0, errors.New("no host given")
	}
	if ip, err := netip.ParseAddr(t); err == nil { // bare IPv6 such as ::1
		return ip.String(), defPort, nil
	}
	if !hasPort(t) {
		return strings.Trim(t, "[]"), defPort, nil
	}
	host, ps, err := net.SplitHostPort(t)
	if err != nil {
		return "", 0, fmt.Errorf("invalid address %q", target)
	}
	port, err := strconv.Atoi(ps)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port %q", ps)
	}
	if host == "" {
		return "", 0, errors.New("no host given")
	}
	return host, port, nil
}

var schemePorts = map[string]int{"http": 80, "https": 443, "ssh": 22, "ftp": 21, "postgres": 5432, "postgresql": 5432, "mysql": 3306, "redis": 6379, "mongodb": 27017}

func hasPort(s string) bool {
	if strings.HasPrefix(s, "[") {
		return strings.Contains(s, "]:")
	}
	return strings.Count(s, ":") == 1
}

// Run probes opts.Address and calls onProbe after each attempt. It stops
// after opts.Count probes or when ctx is done, and returns the statistics.
func Run(ctx context.Context, opts Options, onProbe func(Probe)) Stats {
	dial := opts.Dial
	if dial == nil {
		var d net.Dialer
		dial = d.DialContext
	}
	var rtts []float64
	sent := 0
	for seq := 1; opts.Count == 0 || seq <= opts.Count; seq++ {
		if ctx.Err() != nil {
			break
		}
		start := time.Now()
		pctx, cancel := context.WithTimeout(ctx, opts.Timeout)
		conn, err := dial(pctx, "tcp", opts.Address)
		elapsed := time.Since(start)
		cancel()
		if ctx.Err() != nil { // interrupted mid-probe: do not count it
			if conn != nil {
				conn.Close()
			}
			break
		}
		sent++
		p := Probe{Seq: seq}
		if err != nil {
			p.Error = Describe(err)
		} else {
			conn.Close()
			ms := round(float64(elapsed) / float64(time.Millisecond))
			p.OK, p.RTTMS = true, &ms
			rtts = append(rtts, ms)
		}
		onProbe(p)
		if opts.Count != 0 && seq == opts.Count {
			break
		}
		if wait := opts.Interval - time.Since(start); wait > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}
	return summarize(sent, rtts)
}

func summarize(sent int, rtts []float64) Stats {
	s := Stats{Sent: sent, Received: len(rtts)}
	if sent > 0 {
		s.LossPct = round(100 * float64(sent-len(rtts)) / float64(sent))
	}
	if len(rtts) == 0 {
		return s
	}
	lo, hi, sum := rtts[0], rtts[0], 0.0
	for _, v := range rtts {
		lo, hi, sum = min(lo, v), max(hi, v), sum+v
	}
	avg := sum / float64(len(rtts))
	variance := 0.0
	for _, v := range rtts {
		variance += (v - avg) * (v - avg)
	}
	sd := round(math.Sqrt(variance / float64(len(rtts))))
	avg = round(avg)
	s.MinMS, s.AvgMS, s.MaxMS, s.StdDevMS = &lo, &avg, &hi, &sd
	return s
}

func round(v float64) float64 { return math.Round(v*100) / 100 }

// Describe turns a dial error into a short reason.
func Describe(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "timed out"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.EHOSTUNREACH):
		return "host unreachable"
	case errors.Is(err, syscall.ENETUNREACH):
		return "network unreachable"
	}
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Err != nil {
		return oe.Err.Error()
	}
	return err.Error()
}
