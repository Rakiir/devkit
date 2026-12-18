package httpcheck

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// NormalizeURL adds a scheme when there is none: http for localhost and
// loopback addresses, https otherwise. Only http and https are accepted.
func NormalizeURL(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty URL")
	}
	if !strings.Contains(s, "://") {
		scheme := "https://"
		host := s
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if ip := net.ParseIP(host); host == "localhost" || strings.HasSuffix(host, ".localhost") || ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
			scheme = "http://"
		}
		s = scheme + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("invalid URL %q", RedactString(s))
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme %q (use http or https)", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("URL %q has no host", RedactString(s))
	}
	return u, nil
}

// ParseHeader splits "Name: value".
func ParseHeader(s string) (string, string, error) {
	name, value, ok := strings.Cut(s, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" || strings.ContainsAny(name, " \t") {
		return "", "", fmt.Errorf("invalid header %q (use \"Name: value\")", headerNameOnly(s))
	}
	return http.CanonicalHeaderKey(name), strings.TrimSpace(value), nil
}

func headerNameOnly(s string) string {
	name, _, _ := strings.Cut(s, ":")
	if len(name) > 40 {
		name = name[:40] + "..."
	}
	return name
}

// Expect is the set of status codes that count as success.
type Expect struct {
	codes   map[int]bool
	classes map[int]bool // 2 for 2xx
	text    string
}

// String returns the expectation as written.
func (e Expect) String() string { return e.text }

// Match reports whether code is expected.
func (e Expect) Match(code int) bool { return e.codes[code] || e.classes[code/100] }

// ParseExpect parses "200", "2xx" or a comma-separated list of either.
func ParseExpect(s string) (Expect, error) {
	e := Expect{codes: map[int]bool{}, classes: map[int]bool{}, text: s}
	for _, part := range strings.Split(s, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if len(part) == 3 && strings.HasSuffix(part, "xx") && part[0] >= '1' && part[0] <= '5' {
			e.classes[int(part[0]-'0')] = true
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 100 || n > 599 {
			return e, fmt.Errorf("invalid status %q (use a code such as 200 or a class such as 2xx)", part)
		}
		e.codes[n] = true
	}
	return e, nil
}

// sensitiveHeaders are shown as [redacted].
var sensitiveHeaders = []string{"Authorization", "Proxy-Authorization", "Cookie", "X-Api-Key", "X-Auth-Token", "X-Amz-Security-Token"}

// RedactHeader returns a copy of h with credentials hidden. Set-Cookie keeps
// the cookie name.
func RedactHeader(h http.Header) http.Header {
	out := h.Clone()
	for _, k := range sensitiveHeaders {
		if vs, ok := out[k]; ok {
			for i := range vs {
				vs[i] = "[redacted]"
			}
		}
	}
	if vs, ok := out["Set-Cookie"]; ok {
		for i, v := range vs {
			name, _, _ := strings.Cut(v, "=")
			vs[i] = strings.TrimSpace(name) + "=[redacted]"
		}
	}
	return out
}

// sensitiveParams are query parameter name fragments whose values are hidden.
var sensitiveParams = []string{"token", "key", "secret", "pass", "signature", "auth", "credential", "session"}

// RedactURL returns u as text without user info and with the values of
// sensitive query parameters hidden.
func RedactURL(u *url.URL) string {
	c := *u
	c.User = nil
	if c.RawQuery != "" {
		q := c.Query()
		changed := false
		for k := range q {
			lk := strings.ToLower(k)
			for _, s := range sensitiveParams {
				if strings.Contains(lk, s) || lk == "sig" || lk == "code" {
					for i := range q[k] {
						q[k][i] = "redacted"
					}
					changed = true
					break
				}
			}
		}
		if changed {
			c.RawQuery = q.Encode()
		}
	}
	return c.String()
}

// RedactString redacts a URL given as text, or returns a placeholder when
// it cannot be parsed.
func RedactString(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return "(unparseable URL)"
	}
	return RedactURL(u)
}
