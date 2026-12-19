package httpcheck

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "session=abc123; HttpOnly")
		w.Header().Set("X-Seen-Auth", r.Header.Get("Authorization"))
		io.WriteString(w, "hello")
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Method", r.Method)
		w.Write(b)
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/r1", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/r2", http.StatusMovedPermanently) })
	mux.HandleFunc("/r2", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", http.StatusFound) })
	mux.HandleFunc("/post303", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/echo", http.StatusSeeOther) })
	mux.HandleFunc("/post307", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/echo", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, strings.Repeat("x", 100)) })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func do(t *testing.T, req Request) (Result, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return Do(ctx, req)
}

func TestDo(t *testing.T) {
	s := newServer(t)

	res, err := do(t, Request{URL: s.URL + "/ok", Method: "GET", Follow: true, ReadBody: true,
		Header: http.Header{"Authorization": {"Bearer secret"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || res.StatusText != "OK" || string(res.Body) != "hello" || res.BodyBytes != 5 || res.TLS != nil {
		t.Errorf("ok: %+v", res)
	}
	if got := res.Header.Get("Set-Cookie"); got != "session=[redacted]" {
		t.Errorf("cookie not redacted: %q", got)
	}
	if res.Timings.Total <= 0 {
		t.Errorf("timings: %+v", res.Timings)
	}

	res, err = do(t, Request{URL: s.URL + "/r1", Method: "GET", Follow: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || len(res.Redirects) != 2 || res.Redirects[0].Status != 301 || !strings.HasSuffix(res.URL, "/ok") || res.BodyBytes != 5 || res.Body != nil {
		t.Errorf("redirects: %+v", res)
	}

	res, err = do(t, Request{URL: s.URL + "/r1", Method: "GET"})
	if err != nil || res.Status != 301 || len(res.Redirects) != 0 {
		t.Errorf("no follow: %+v %v", res, err)
	}

	res, err = do(t, Request{URL: s.URL + "/post303", Method: "POST", Body: []byte("data"), Follow: true, ReadBody: true})
	if err != nil || res.Header.Get("X-Method") != "GET" || len(res.Body) != 0 {
		t.Errorf("303: %+v %v", res, err)
	}
	res, err = do(t, Request{URL: s.URL + "/post307", Method: "POST", Body: []byte("data"), Follow: true, ReadBody: true})
	if err != nil || res.Header.Get("X-Method") != "POST" || string(res.Body) != "data" {
		t.Errorf("307: %+v %v", res, err)
	}

	_, err = do(t, Request{URL: s.URL + "/loop", Method: "GET", Follow: true})
	var nr *NoResponseError
	if !errors.As(err, &nr) || !strings.Contains(err.Error(), "redirects") {
		t.Errorf("loop: %v", err)
	}

	res, err = do(t, Request{URL: s.URL + "/big", Method: "GET", ReadBody: true, MaxBody: 10})
	if err != nil || !res.BodyTruncated || len(res.Body) != 10 || res.BodyBytes != 100 {
		t.Errorf("truncate: %+v %v", res, err)
	}

	res, err = do(t, Request{URL: s.URL + "/missing", Method: "GET"})
	if err != nil || res.Status != 404 {
		t.Errorf("404: %+v %v", res, err)
	}
}

func TestDoNoResponse(t *testing.T) {
	s := newServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := Do(ctx, Request{URL: s.URL + "/slow", Method: "GET"})
	var nr *NoResponseError
	if !errors.As(err, &nr) || err.Error() != "timed out" {
		t.Errorf("timeout: %v", err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	_, err = do(t, Request{URL: "http://" + addr + "/", Method: "GET"})
	if !errors.As(err, &nr) {
		t.Errorf("refused: %v", err)
	}
}

func TestDoTLS(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer s.Close()

	_, err := do(t, Request{URL: s.URL, Method: "GET"})
	var nr *NoResponseError
	if !errors.As(err, &nr) {
		t.Errorf("untrusted certificate should fail: %v", err)
	}
	res, err := do(t, Request{URL: s.URL, Method: "GET", Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.TLS == nil || res.TLS.Version == "" || res.TLS.Cipher == "" || res.TLS.Expires.IsZero() || res.Timings.TLS <= 0 {
		t.Errorf("tls: %+v %+v", res.TLS, res.Timings)
	}
}

func TestNormalizeURL(t *testing.T) {
	tests := map[string]string{
		"example.com":               "https://example.com",
		"example.com/health":        "https://example.com/health",
		"localhost:3000/x":          "http://localhost:3000/x",
		"127.0.0.1:8080":            "http://127.0.0.1:8080",
		"[::1]:8080/":               "http://[::1]:8080/",
		"api.localhost":             "http://api.localhost",
		"http://example.com":        "http://example.com",
		"HTTPS://Example.com/a?b=c": "https://Example.com/a?b=c",
	}
	for in, want := range tests {
		u, err := NormalizeURL(in)
		if err != nil || u.String() != want {
			t.Errorf("%q: got %v, %v; want %q", in, u, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x", "http://", "https:///path"} {
		if _, err := NormalizeURL(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestParseHeaderAndExpect(t *testing.T) {
	n, v, err := ParseHeader("content-type:  application/json ")
	if err != nil || n != "Content-Type" || v != "application/json" {
		t.Errorf("header: %q %q %v", n, v, err)
	}
	for _, bad := range []string{"novalue", ": x", "a b: c"} {
		if _, _, err := ParseHeader(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
	e, err := ParseExpect("2xx, 304,404")
	if err != nil {
		t.Fatal(err)
	}
	for code, want := range map[int]bool{200: true, 204: true, 304: true, 404: true, 301: false, 500: false} {
		if e.Match(code) != want {
			t.Errorf("match %d", code)
		}
	}
	for _, bad := range []string{"", "6xx", "99", "abc", "2x"} {
		if _, err := ParseExpect(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestRedactURL(t *testing.T) {
	u, _ := url.Parse("https://user:pw@example.com/p?api_key=1&token=2&page=3&X-Amz-Signature=4")
	got := RedactURL(u)
	for _, leak := range []string{"user", "pw", "=1", "=2", "=4"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q leaks %q", got, leak)
		}
	}
	if !strings.Contains(got, "page=3") {
		t.Errorf("%q dropped a safe parameter", got)
	}
	h := RedactHeader(http.Header{"Authorization": {"Bearer x"}, "Content-Type": {"text/plain"}})
	if h.Get("Authorization") != "[redacted]" || h.Get("Content-Type") != "text/plain" {
		t.Errorf("header: %v", h)
	}
}
