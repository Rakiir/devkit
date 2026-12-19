package cli

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
)

func TestNetPort(t *testing.T) {
	h := newHarness(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)

	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := strconv.Itoa(free.Addr().(*net.TCPAddr).Port)
	free.Close()

	r := h.run("net", "port", p, freePort)
	if r.code != 0 || !strings.Contains(r.stdout, strconv.Itoa(os.Getpid())) || !strings.Contains(r.stdout, freePort+" is free") {
		t.Errorf("human: %d %q %q", r.code, r.stdout, r.stderr)
	}

	m := decodeJSON(t, h.run("net", "port", p+","+freePort, "--json").stdout)
	ports := m["ports"].([]any)
	if len(ports) != 1 {
		t.Fatalf("json ports: %v", m)
	}
	s := ports[0].(map[string]any)
	if s["pid"] != float64(os.Getpid()) || s["protocol"] != "tcp" || s["state"] != "listen" || s["address"] != "127.0.0.1" {
		t.Errorf("json socket: %v", s)
	}
	if f := m["free"].([]any); len(f) != 1 || f[0] != float64(l.Addr().(*net.TCPAddr).Port) && f[0] == nil {
		t.Errorf("json free: %v", m["free"])
	}

	// --kill never stops this process, even with --yes.
	r = h.run("net", "port", p, "--kill", "--yes")
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "could not stop") || !strings.Contains(r.stdout, "refusing") {
		t.Errorf("kill self: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m = decodeJSON(t, h.run("net", "port", freePort, "--kill", "--json").stdout)
	if k := m["kill"].(map[string]any); k["dry_run"] != true || len(k["processes"].([]any)) != 0 {
		t.Errorf("kill json: %v", m)
	}

	for _, args := range [][]string{
		{"net", "port", "0"},
		{"net", "port", "70000"},
		{"net", "port", "10-5"},
		{"net", "port", "--kill"},
		{"net", "port", "3000", "--yes"},
		{"net", "port", "3000", "--force"},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
}

func TestNoConfigFlags(t *testing.T) {
	h := newHarness(t)
	h.writeConfig("commands:\n  file.clean:\n    yes: true\n")
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Cargo.toml"), nil)
	writeTestFile(t, filepath.Join(dir, "target", "a"), []byte("x"))
	r := h.run("file", "clean", dir)
	if r.code != 0 || !strings.Contains(r.stderr, "only be given on the command line") {
		t.Errorf("warning missing: %d %q", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "target")); err != nil {
		t.Error("config file must not enable --yes")
	}
}

func TestNetHTTP(t *testing.T) {
	h := newHarness(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "sid=s3cr3t")
		w.Header().Set("X-Agent", r.UserAgent())
		io.WriteString(w, "hello")
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Method", r.Method)
		w.Header().Set("X-Custom", r.Header.Get("X-Custom"))
		w.Write(b)
	})
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte{0xff, 0x00, 0xfe}) })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "gone", http.StatusGone) })
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", http.StatusFound) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	r := h.run("net", "http", host+"/ok") // no scheme: loopback gets http
	if r.code != 0 || !strings.HasPrefix(r.stdout, "200 OK  HTTP/1.1  5 B") {
		t.Errorf("human: %d %q %q", r.code, r.stdout, r.stderr)
	}

	m := decodeJSON(t, h.run("net", "http", srv.URL+"/moved", "--json", "-i").stdout)
	if m["status"] != float64(200) || m["ok"] != true || len(m["redirects"].([]any)) != 1 || m["tls"] != nil {
		t.Errorf("json: %v", m)
	}
	hdr := m["headers"].(map[string]any)
	if c := hdr["set-cookie"].([]any)[0]; c != "sid=[redacted]" {
		t.Errorf("cookie: %v", c)
	}
	if ua := hdr["x-agent"].([]any)[0].(string); !strings.HasPrefix(ua, "devkit/") {
		t.Errorf("user agent: %q", ua)
	}

	r = h.run("net", "http", srv.URL+"/ok", "--body")
	if r.stdout != "hello" || !strings.Contains(r.stderr, "200 OK") {
		t.Errorf("--body: %q %q", r.stdout, r.stderr)
	}
	m = decodeJSON(t, h.run("net", "http", srv.URL+"/bin", "--body", "--json").stdout)
	if m["body"] != "/wD+" || m["body_encoding"] != "base64" {
		t.Errorf("binary body: %v", m)
	}

	body := filepath.Join(t.TempDir(), "body.json")
	writeTestFile(t, body, []byte(`{"a":1}`))
	r = h.run("net", "http", srv.URL+"/echo", "-d", "@"+body, "-H", "X-Custom: yes", "--body")
	if r.stdout != `{"a":1}` {
		t.Errorf("post file: %q %q", r.stdout, r.stderr)
	}
	m = decodeJSON(t, h.run("net", "http", srv.URL+"/echo", "-X", "put", "-d", "x", "-i", "--json").stdout)
	if m["method"] != "PUT" || m["headers"].(map[string]any)["x-method"].([]any)[0] != "PUT" {
		t.Errorf("method: %v", m)
	}
	h.stdin = "from stdin"
	if r := h.run("net", "http", srv.URL+"/echo", "-d", "-", "--body"); r.stdout != "from stdin" {
		t.Errorf("stdin body: %q", r.stdout)
	}
	h.stdin = ""

	r = h.run("net", "http", srv.URL+"/gone")
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "410 Gone") || !strings.Contains(r.stderr, "unexpected status 410") {
		t.Errorf("410: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("net", "http", srv.URL+"/gone", "--expect", "410"); r.code != 0 {
		t.Errorf("--expect 410: %d", r.code)
	}
	if r := h.run("net", "http", srv.URL+"/moved", "--no-follow", "--expect", "2xx"); r.code != clierr.ExitGeneral {
		t.Errorf("--no-follow: %d %q", r.code, r.stdout)
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	r = h.run("net", "http", "http://user:pw@"+addr+"/?token=abc", "--json")
	if r.code != clierr.ExitEnvironment || strings.Contains(r.stderr, "pw") || strings.Contains(r.stderr, "abc") {
		t.Errorf("refused: %d %q", r.code, r.stderr)
	}

	for _, args := range [][]string{
		{"net", "http"},
		{"net", "http", "ftp://example.com"},
		{"net", "http", "example.com", "-H", "bad"},
		{"net", "http", "example.com", "--expect", "7xx"},
		{"net", "http", "example.com", "--timeout", "0s"},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d, want 2 (%s)", args, r.code, r.stderr)
		}
	}
}
