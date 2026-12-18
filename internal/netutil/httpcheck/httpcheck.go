// Package httpcheck sends one HTTP request, follows redirects by hand, and
// reports the status, timings, redirect chain and TLS details.
package httpcheck

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// MaxRedirects is the most redirects followed before giving up.
const MaxRedirects = 10

// Request describes what to send.
type Request struct {
	URL       string
	Method    string
	Header    http.Header
	Host      string // overrides the Host header when set
	Body      []byte
	Follow    bool
	Insecure  bool
	ReadBody  bool  // keep the body (up to MaxBody bytes) in the result
	MaxBody   int64 // limit for a kept body
	UserAgent string
	Now       func() time.Time
}

// Timings are the phases of the final request, in milliseconds. A phase
// that did not happen (a reused connection, plain HTTP) is zero.
type Timings struct {
	DNS       float64 `json:"dns"`
	Connect   float64 `json:"connect"`
	TLS       float64 `json:"tls"`
	FirstByte float64 `json:"first_byte"`
	Total     float64 `json:"total"`
}

// Redirect is one hop that was followed.
type Redirect struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
}

// TLSInfo describes the connection and the server's certificate.
type TLSInfo struct {
	Version  string    `json:"version"`
	Cipher   string    `json:"cipher"`
	Subject  string    `json:"subject"`
	Issuer   string    `json:"issuer"`
	Expires  time.Time `json:"expires"`
	DaysLeft int       `json:"days_left"`
}

// Result is the outcome of Do.
type Result struct {
	URL           string
	Status        int
	StatusText    string
	Protocol      string
	Header        http.Header
	BodyBytes     int64
	Body          []byte
	BodyTruncated bool
	Timings       Timings
	Redirects     []Redirect
	TLS           *TLSInfo
}

// NoResponseError means no HTTP response arrived: DNS failure, refused
// connection, timeout or TLS failure.
type NoResponseError struct{ Err error }

func (e *NoResponseError) Error() string { return e.Err.Error() }
func (e *NoResponseError) Unwrap() error { return e.Err }

// Do sends req and returns the final response's details. The context's
// deadline bounds the whole exchange, redirects included.
func Do(ctx context.Context, req Request) (Result, error) {
	now := req.Now
	if now == nil {
		now = time.Now
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyFromEnvironment
	if req.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // asked for by --insecure
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	var res Result
	start := time.Now()
	method, body := req.Method, req.Body
	target, err := url.Parse(req.URL)
	if err != nil {
		return res, err
	}
	header := req.Header.Clone()
	if header == nil {
		header = http.Header{}
	}
	for hop := 0; ; hop++ {
		var t Timings
		hreq, err := newRequest(ctx, method, target, header, req, body, &t)
		if err != nil {
			return res, err
		}
		hopStart := time.Now()
		resp, err := client.Do(hreq)
		if err != nil {
			if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
				return res, ctx.Err()
			}
			return res, &NoResponseError{Err: cleanError(err)}
		}
		t.FirstByte = ms(time.Since(hopStart))
		loc := resp.Header.Get("Location")
		if req.Follow && isRedirect(resp.StatusCode) && loc != "" {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			next, err := target.Parse(loc)
			if err != nil {
				return res, &NoResponseError{Err: fmt.Errorf("bad redirect location %q", loc)}
			}
			if hop+1 > MaxRedirects {
				return res, &NoResponseError{Err: fmt.Errorf("stopped after %d redirects", MaxRedirects)}
			}
			res.Redirects = append(res.Redirects, Redirect{URL: RedactURL(target), Status: resp.StatusCode})
			method, body = redirectMethod(method, resp.StatusCode, body)
			if next.Host != target.Host || next.Scheme != target.Scheme {
				// Do not send credentials to another origin.
				header.Del("Authorization")
				header.Del("Cookie")
				header.Del("Proxy-Authorization")
			}
			target = next
			continue
		}
		err = readBody(resp, req, &res)
		resp.Body.Close()
		if err != nil {
			if ctx.Err() != nil {
				return res, &NoResponseError{Err: cleanError(err)}
			}
			return res, fmt.Errorf("reading the body: %w", err)
		}
		t.Total = ms(time.Since(start))
		res.URL = RedactURL(target)
		res.Status = resp.StatusCode
		res.StatusText = http.StatusText(resp.StatusCode)
		if s := strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode))); s != "" {
			res.StatusText = s
		}
		res.Protocol = resp.Proto
		res.Header = RedactHeader(resp.Header)
		res.Timings = t
		res.TLS = tlsInfo(resp.TLS, now())
		return res, nil
	}
}

func newRequest(ctx context.Context, method string, target *url.URL, header http.Header, req Request, body []byte, t *Timings) (*http.Request, error) {
	var dnsStart, connStart, tlsStart time.Time
	trace := &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone:           func(httptrace.DNSDoneInfo) { t.DNS = ms(time.Since(dnsStart)) },
		ConnectStart:      func(string, string) { connStart = time.Now() },
		ConnectDone:       func(string, string, error) { t.Connect = ms(time.Since(connStart)) },
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { t.TLS = ms(time.Since(tlsStart)) },
	}
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	hreq, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, target.String(), r)
	if err != nil {
		return nil, err
	}
	hreq.Header = header.Clone()
	if hreq.Header.Get("User-Agent") == "" && req.UserAgent != "" {
		hreq.Header.Set("User-Agent", req.UserAgent)
	}
	if req.Host != "" {
		hreq.Host = req.Host
	}
	return hreq, nil
}

func readBody(resp *http.Response, req Request, res *Result) error {
	if !req.ReadBody {
		n, err := io.Copy(io.Discard, resp.Body)
		res.BodyBytes = n
		return err
	}
	limit := req.MaxBody
	if limit <= 0 {
		limit = 10 << 20
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(b)) > limit {
		res.BodyTruncated = true
		b = b[:limit]
		n, err := io.Copy(io.Discard, resp.Body)
		res.BodyBytes = limit + 1 + n
		res.Body = b
		return err
	}
	res.Body, res.BodyBytes = b, int64(len(b))
	return nil
}

func isRedirect(code int) bool {
	switch code {
	case 301, 302, 303, 307, 308:
		return true
	}
	return false
}

// redirectMethod returns the method and body for the next hop, as browsers
// do: 307 and 308 repeat the request, 303 (and 301/302 after a POST)
// switch to GET without a body.
func redirectMethod(method string, code int, body []byte) (string, []byte) {
	switch {
	case code == 307 || code == 308:
		return method, body
	case code == 303 && method != http.MethodHead:
		return http.MethodGet, nil
	case method == http.MethodPost:
		return http.MethodGet, nil
	}
	return method, body
}

func tlsInfo(cs *tls.ConnectionState, now time.Time) *TLSInfo {
	if cs == nil {
		return nil
	}
	info := &TLSInfo{
		Version: strings.TrimPrefix(tls.VersionName(cs.Version), "TLS "),
		Cipher:  tls.CipherSuiteName(cs.CipherSuite),
	}
	if len(cs.PeerCertificates) > 0 {
		c := cs.PeerCertificates[0]
		info.Subject = c.Subject.CommonName
		if info.Subject == "" && len(c.DNSNames) > 0 {
			info.Subject = c.DNSNames[0]
		}
		info.Issuer = c.Issuer.CommonName
		if info.Issuer == "" && len(c.Issuer.Organization) > 0 {
			info.Issuer = c.Issuer.Organization[0]
		}
		info.Expires = c.NotAfter.UTC()
		info.DaysLeft = int(c.NotAfter.Sub(now).Hours() / 24)
	}
	return info
}

func ms(d time.Duration) float64 {
	return float64(d.Round(100*time.Microsecond)) / float64(time.Millisecond)
}

// cleanError removes the "Get \"url\": " prefix that net/http adds, since
// the URL may hold secrets and is shown elsewhere.
func cleanError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return errors.New("timed out")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("timed out")
	}
	return err
}
