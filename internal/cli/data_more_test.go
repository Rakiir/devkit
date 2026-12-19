package cli

import (
	"crypto"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/clierr"
)

func TestDataYAML(t *testing.T) {
	h := newHarness(t)
	h.stdin = "# c\nb:    1\na: [x, y]\n"
	if r := h.run("data", "yaml"); r.code != 0 || r.stdout != "# c\nb: 1\na: [x, y]\n" {
		t.Errorf("format: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("data", "yaml", "--to-json", "-c", "-s"); r.stdout != `{"a":["x","y"],"b":1}`+"\n" {
		t.Errorf("to json: %q", r.stdout)
	}
	h.stdin = `{"name": "app", "tags": ["a"]}`
	if r := h.run("data", "yml", "-"); r.stdout != "name: app\ntags:\n  - a\n" {
		t.Errorf("from json: %q", r.stdout)
	}
	m := decodeJSON(t, h.run("data", "yaml", "--check", "--json").stdout)
	if m["valid"] != true || m["documents"] != float64(1) {
		t.Errorf("check json: %v", m)
	}
	h.stdin = "a: [1\n"
	if r := h.run("data", "yaml"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "stdin: invalid YAML") {
		t.Errorf("invalid: %d %q", r.code, r.stderr)
	}
	if r := h.run("data", "yaml", "--compact"); r.code != clierr.ExitUsage {
		t.Errorf("--compact alone: %d", r.code)
	}
	if r := h.run("data", "yaml", filepath.Join(t.TempDir(), "missing.yaml")); r.code != clierr.ExitGeneral {
		t.Errorf("missing file: %d", r.code)
	}
}

func TestDataXML(t *testing.T) {
	h := newHarness(t)
	h.stdin = `<a><b x="1">t</b><c/></a>`
	if r := h.run("data", "xml"); r.code != 0 || r.stdout != "<a>\n  <b x=\"1\">t</b>\n  <c/>\n</a>\n" {
		t.Errorf("format: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("data", "xml", "--tab"); !strings.Contains(r.stdout, "\n\t<c/>") {
		t.Errorf("tab: %q", r.stdout)
	}
	if r := h.run("data", "xml", "--check"); r.stdout != "valid XML\n" {
		t.Errorf("check: %q", r.stdout)
	}
	h.stdin = "<a><b></a>"
	if r := h.run("data", "xml"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "invalid XML at line 1") {
		t.Errorf("invalid: %d %q", r.code, r.stderr)
	}
	if r := h.run("data", "xml", "--compact", "--tab"); r.code != clierr.ExitUsage {
		t.Errorf("compact+tab: %d", r.code)
	}
}

func hsToken(t *testing.T, secret string, claims map[string]any) string {
	t.Helper()
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	in := enc(map[string]string{"alg": "HS256", "typ": "JWT"}) + "." + enc(claims)
	m := hmac.New(crypto.SHA256.New, []byte(secret))
	m.Write([]byte(in))
	return in + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func TestDataJWT(t *testing.T) {
	h := newHarness(t)
	h.now = time.Unix(1_700_000_000, 0)
	valid := hsToken(t, "s3cret", map[string]any{"sub": "42", "iat": 1_699_990_000, "exp": 1_700_003_600})
	expired := hsToken(t, "s3cret", map[string]any{"sub": "42", "exp": 1_699_999_000})
	dir := t.TempDir()
	key := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(key, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wrong := filepath.Join(dir, "wrong.txt")
	if err := os.WriteFile(wrong, []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}

	h.stdin = "Bearer " + valid + "\n"
	r := h.run("data", "jwt")
	for _, want := range []string{`"sub": "42"`, `"alg": "HS256"`, "in 1 hour", "status     valid", "NOT VERIFIED"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q:\n%s", want, r.stdout)
		}
	}
	if r := h.run("data", "jwt", "--key", key); r.code != 0 || !strings.Contains(r.stdout, "verified (HS256)") {
		t.Errorf("verified: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("data", "jwt", "--key", wrong); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "signature does not match") {
		t.Errorf("wrong key: %d %q", r.code, r.stderr)
	}
	m := decodeJSON(t, h.run("data", "jwt", valid, "--json").stdout)
	if m["algorithm"] != "HS256" || m["verified"] != nil || m["validity"] != "valid" || m["payload"].(map[string]any)["sub"] != "42" || m["not_before"] != nil {
		t.Errorf("json: %v", m)
	}

	h.stdin = expired
	if r := h.run("data", "jwt"); r.code != 0 || !strings.Contains(r.stdout, "EXPIRED") {
		t.Errorf("expired without key: %d %q", r.code, r.stdout)
	}
	if r := h.run("data", "jwt", "--key", key); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "expired") {
		t.Errorf("expired with key: %d %q", r.code, r.stderr)
	}
	if r := h.run("data", "jwt", "--key", key, "--leeway", "1h"); r.code != 0 {
		t.Errorf("leeway: %d %q", r.code, r.stderr)
	}
	if r := h.run("data", "jwt", "not.a-token"); r.code != clierr.ExitUsage {
		t.Errorf("bad token: %d", r.code)
	}
	if r := h.run("data", "jwt", valid, "--key", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing key: %d", r.code)
	}
}
