package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/buildinfo"
	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/file/large"
	"github.com/Rakiir/devkit/internal/netutil/httpcheck"
)

type httpResult struct {
	URL           string               `json:"url"`
	Method        string               `json:"method"`
	Status        int                  `json:"status"`
	StatusText    string               `json:"status_text"`
	Protocol      string               `json:"protocol"`
	OK            bool                 `json:"ok"`
	Expect        string               `json:"expect"`
	TimingsMS     httpcheck.Timings    `json:"timings_ms"`
	Redirects     []httpcheck.Redirect `json:"redirects"`
	Headers       map[string][]string  `json:"headers,omitempty"`
	BodyBytes     int64                `json:"body_bytes"`
	Body          *string              `json:"body,omitempty"`
	BodyEncoding  string               `json:"body_encoding,omitempty"`
	BodyTruncated bool                 `json:"body_truncated,omitempty"`
	TLS           *httpcheck.TLSInfo   `json:"tls"`
}

func (a *app) netHTTPCommand() *cobra.Command {
	var (
		method, data, expect string
		headers              []string
		timeout              time.Duration
		noFollow, include    bool
		showBody, insecure   bool
	)
	cmd := &cobra.Command{
		Use:   "http <url>",
		Short: "Test an HTTP endpoint",
		Long: `Send one HTTP request and report the status, timings, redirects and TLS
certificate.

A URL without a scheme gets https://, except localhost and loopback
addresses, which get http://. Redirects are followed (up to 10) unless
--no-follow is given; credentials are not sent on to another host.

The command exits with code 0 when the final status matches --expect
(default 2xx,3xx), 1 when it does not, and 3 when no response arrived at
all (DNS failure, refused connection, timeout or TLS error).

--body writes the response body to stdout and moves the summary to stderr,
so the body can be piped. Credentials are never printed: Set-Cookie and
authorization headers are redacted, and user info and secret-looking query
parameters are removed from URLs. HTTP_PROXY, HTTPS_PROXY and NO_PROXY are
honored.`,
		Example: a.examples(
			"net http example.com",
			"net http localhost:3000/health --expect 200",
			"net http https://api.example.com/items -H 'Accept: application/json' --body",
			`net http https://api.example.com/items -X POST -d '{"name":"x"}' -H 'Content-Type: application/json'`,
			"net http https://example.com -d @payload.json",
			"net http example.com --json",
		),
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			u, err := httpcheck.NormalizeURL(args[0])
			if err != nil {
				return clierr.Usage("%s", err)
			}
			exp, err := httpcheck.ParseExpect(expect)
			if err != nil {
				return clierr.Usage("--expect: %s", err)
			}
			if timeout <= 0 {
				return clierr.Usage("--timeout must be positive")
			}
			req := httpcheck.Request{
				URL:       u.String(),
				Header:    http.Header{},
				Follow:    !noFollow,
				Insecure:  insecure,
				ReadBody:  showBody,
				UserAgent: a.name + "/" + buildinfo.Get().Version,
				Now:       a.env.Now,
			}
			for _, h := range headers {
				name, value, err := httpcheck.ParseHeader(h)
				if err != nil {
					return clierr.Usage("--header: %s", err)
				}
				if name == "Host" {
					req.Host = value
					continue
				}
				req.Header.Add(name, value)
			}
			if cmd.Flags().Changed("data") {
				if req.Body, err = a.requestBody(data); err != nil {
					return err
				}
			}
			req.Method = strings.ToUpper(method)
			if req.Method == "" {
				req.Method = http.MethodGet
				if req.Body != nil {
					req.Method = http.MethodPost
				}
			}
			if strings.ContainsAny(req.Method, " \t/") {
				return clierr.Usage("invalid method %q", method)
			}
			if insecure {
				a.printer.Warnf("TLS certificate checks are disabled (--insecure)")
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
			defer cancel()
			r, err := httpcheck.Do(ctx, req)
			if err != nil {
				var nr *httpcheck.NoResponseError
				if errors.As(err, &nr) {
					return clierr.Environment(nil, "no response from %s: %s", httpcheck.RedactURL(u), nr.Err)
				}
				return err
			}
			res := httpResult{
				URL: r.URL, Method: req.Method, Status: r.Status, StatusText: r.StatusText, Protocol: r.Protocol,
				OK: exp.Match(r.Status), Expect: exp.String(), TimingsMS: r.Timings, Redirects: r.Redirects,
				BodyBytes: r.BodyBytes, BodyTruncated: r.BodyTruncated, TLS: r.TLS,
			}
			if res.Redirects == nil {
				res.Redirects = []httpcheck.Redirect{}
			}
			if include {
				res.Headers = lowerHeaders(r.Header)
			}
			if showBody && a.printer.JSON() {
				s := string(r.Body)
				if !utf8.Valid(r.Body) {
					s = base64.StdEncoding.EncodeToString(r.Body)
					res.BodyEncoding = "base64"
				}
				res.Body = &s
			}
			if err := a.printer.Result(res, func(w io.Writer) error {
				if showBody {
					a.writeHTTPSummary(a.env.Stderr, res, true)
					if r.BodyTruncated {
						a.printer.Warnf("body cut at %s", large.FormatSize(int64(len(r.Body))))
					}
					_, err := a.printer.RawStdout().Write(r.Body)
					return err
				}
				return a.writeHTTPSummary(w, res, false)
			}); err != nil {
				return err
			}
			if !res.OK {
				return fmt.Errorf("unexpected status %d (expected %s)", res.Status, res.Expect)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&method, "method", "X", "", "HTTP method (default GET, or POST with --data)")
	f.StringArrayVarP(&headers, "header", "H", nil, `request header "Name: value"; repeatable`)
	f.StringVarP(&data, "data", "d", "", "request body: a string, @file, or - for stdin")
	f.DurationVar(&timeout, "timeout", 10*time.Second, "limit for the whole request, redirects included")
	f.StringVar(&expect, "expect", "2xx,3xx", "status codes that count as success, such as 200 or 2xx,404")
	f.BoolVar(&noFollow, "no-follow", false, "do not follow redirects")
	f.BoolVarP(&include, "include", "i", false, "show response headers")
	f.BoolVar(&showBody, "body", false, "write the response body to stdout (the summary goes to stderr)")
	f.BoolVar(&insecure, "insecure", false, "skip TLS certificate verification")
	return cmd
}

// requestBody reads --data: a literal, @file, or - for stdin.
func (a *app) requestBody(data string) ([]byte, error) {
	switch {
	case data == "-":
		return a.readInput(nil, false)
	case strings.HasPrefix(data, "@"):
		b, err := os.ReadFile(data[1:])
		if err != nil {
			return nil, fileError(err)
		}
		return b, nil
	}
	return []byte(data), nil
}

func lowerHeaders(h http.Header) map[string][]string {
	out := make(map[string][]string, len(h))
	for k, v := range h {
		out[strings.ToLower(k)] = v
	}
	return out
}

func (a *app) writeHTTPSummary(w io.Writer, res httpResult, toStderr bool) error {
	if toStderr && (a.printer.Quiet() || a.printer.JSON()) {
		return nil
	}
	size := large.FormatSize(res.BodyBytes)
	lines := []string{fmt.Sprintf("%d %s  %s  %s  in %s", res.Status, res.StatusText, res.Protocol, size, fmtMS(res.TimingsMS.Total))}
	if !a.printer.Quiet() {
		t := res.TimingsMS
		var parts []string
		for _, p := range []struct {
			name string
			v    float64
		}{{"dns", t.DNS}, {"connect", t.Connect}, {"tls", t.TLS}, {"first byte", t.FirstByte}} {
			if p.v > 0 {
				parts = append(parts, p.name+" "+fmtMS(p.v))
			}
		}
		if len(parts) > 0 {
			lines = append(lines, "  "+strings.Join(parts, " · "))
		}
		if res.TLS != nil {
			l := "  tls " + res.TLS.Version
			if !res.TLS.Expires.IsZero() {
				l += fmt.Sprintf(", certificate for %s expires %s (%d days)", res.TLS.Subject, res.TLS.Expires.Format("2006-01-02"), res.TLS.DaysLeft)
			}
			lines = append(lines, l)
		}
		if len(res.Redirects) > 0 {
			chain := make([]string, 0, len(res.Redirects)+1)
			for _, r := range res.Redirects {
				chain = append(chain, fmt.Sprintf("%s (%d)", r.URL, r.Status))
			}
			chain = append(chain, res.URL)
			lines = append(lines, "  redirected: "+strings.Join(chain, " → "))
		}
		if res.Headers != nil {
			keys := make([]string, 0, len(res.Headers))
			for k := range res.Headers {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				for _, v := range res.Headers[k] {
					lines = append(lines, "  "+k+": "+v)
				}
			}
		}
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n")+"\n")
	return err
}

func fmtMS(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.2f s", v/1000)
	}
	if v >= 10 {
		return fmt.Sprintf("%.0f ms", v)
	}
	return fmt.Sprintf("%.1f ms", v)
}
