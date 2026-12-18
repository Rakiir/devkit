package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/clierr"
)

func TestDataUUID(t *testing.T) {
	h := newHarness(t)
	v4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	r := h.run("data", "uuid")
	if r.code != 0 || !v4.MatchString(strings.TrimSpace(r.stdout)) {
		t.Errorf("code=%d stdout=%q", r.code, r.stdout)
	}

	r = h.run("data", "uuid", "-n", "3", "--upper", "--no-hyphens")
	lines := strings.Fields(r.stdout)
	if len(lines) != 3 || !regexp.MustCompile(`^[0-9A-F]{32}$`).MatchString(lines[0]) {
		t.Errorf("got %q", r.stdout)
	}

	m := decodeJSON(t, h.run("data", "uuid", "--v7", "-n", "2", "--json").stdout)
	uuids := m["uuids"].([]any)
	if m["version"] != float64(7) || len(uuids) != 2 || uuids[0].(string)[14] != '7' || uuids[0].(string) >= uuids[1].(string) {
		t.Errorf("unexpected v7 output: %v", m)
	}

	for _, n := range []string{"0", "-1", "100001"} {
		if r := h.run("data", "uuid", "-n", n); r.code != clierr.ExitUsage {
			t.Errorf("-n %s: exit %d", n, r.code)
		}
	}
	if r := h.run("data", "uuid", "extra"); r.code != clierr.ExitUsage {
		t.Errorf("extra arg: exit %d", r.code)
	}
}

func TestDataUUIDConfigDefault(t *testing.T) {
	h := newHarness(t)
	h.writeConfig("commands:\n  data.uuid:\n    count: 4\n")
	if n := len(strings.Fields(h.run("data", "uuid").stdout)); n != 4 {
		t.Errorf("got %d UUIDs, want 4 from config", n)
	}
}

func TestDataTimestamp(t *testing.T) {
	h := newHarness(t)
	h.now = time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)

	r := h.run("data", "timestamp", "1700000000", "--tz", "UTC")
	for _, want := range []string{"2023-11-14T22:13:20Z", "1700000000000", "3 years ago", "input unit"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output missing %q:\n%s", want, r.stdout)
		}
	}

	m := decodeJSON(t, h.run("data", "timestamp", "1700000000123", "--tz", "Asia/Tokyo", "--json").stdout)
	if m["unix"] != float64(1700000000) || m["local"] != "2023-11-15T07:13:20.123+09:00" || m["input_unit"] != "ms" || m["timezone"] != "Asia/Tokyo" {
		t.Errorf("unexpected JSON: %v", m)
	}

	m = decodeJSON(t, h.run("data", "timestamp", "--json", "--tz", "UTC").stdout)
	if m["unix"] != float64(h.now.Unix()) || m["relative"] != "now" || m["input"] != "" {
		t.Errorf("now: %v", m)
	}
	if _, ok := m["input_unit"]; ok {
		t.Errorf("input_unit should be omitted for dates: %v", m)
	}

	quiet := []struct {
		args []string
		want string
	}{
		{[]string{"1700000000", "--tz", "UTC"}, "2023-11-14T22:13:20Z"},
		{[]string{"2026-01-02", "--tz", "UTC"}, "1767312000"},
		{[]string{"2026-01-02", "--tz", "UTC", "--unit", "ms"}, "1767312000000"},
		{[]string{"2026-01-02 09:00", "--tz", "America/New_York"}, "1767362400"},
	}
	for _, q := range quiet {
		args := append([]string{"data", "timestamp", "-q"}, q.args...)
		if got := strings.TrimSpace(h.run(args...).stdout); got != q.want {
			t.Errorf("%v = %q, want %q", q.args, got, q.want)
		}
	}

	h.stdin = "1700000000\n"
	if got := strings.TrimSpace(h.run("data", "timestamp", "-", "-q", "--tz", "UTC").stdout); got != "2023-11-14T22:13:20Z" {
		t.Errorf("stdin: %q", got)
	}

	for _, args := range [][]string{
		{"yesterday"},
		{"1", "--unit", "days"},
		{"1", "--tz", "Mars/Base"},
		{"1", "2"},
	} {
		if r := h.run(append([]string{"data", "timestamp"}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d (%s)", args, r.code, r.stderr)
		}
	}
}

func TestDataJSON(t *testing.T) {
	h := newHarness(t)
	h.stdin = `{"b":1,"a":"<x>"}`

	if r := h.run("data", "json"); r.stdout != "{\n  \"b\": 1,\n  \"a\": \"<x>\"\n}\n" {
		t.Errorf("default: %q", r.stdout)
	}
	if r := h.run("data", "json", "-c", "-s"); r.stdout != "{\"a\":\"<x>\",\"b\":1}\n" {
		t.Errorf("compact sorted: %q", r.stdout)
	}
	if r := h.run("data", "json", "--indent", "4"); !strings.Contains(r.stdout, "\n    \"b\"") {
		t.Errorf("indent 4: %q", r.stdout)
	}
	if r := h.run("data", "json", "--tab"); !strings.Contains(r.stdout, "\n\t\"b\"") {
		t.Errorf("tab: %q", r.stdout)
	}
	if r := h.run("data", "json", "--json"); r.stdout != h.run("data", "json").stdout {
		t.Errorf("--json should not change formatted output: %q", r.stdout)
	}

	if r := h.run("data", "json", "--check"); r.code != 0 || strings.TrimSpace(r.stdout) != "valid JSON" {
		t.Errorf("check: %d %q", r.code, r.stdout)
	}
	if r := h.run("data", "json", "--check", "-q"); r.code != 0 || r.stdout != "" {
		t.Errorf("quiet check: %d %q", r.code, r.stdout)
	}
	m := decodeJSON(t, h.run("data", "json", "--check", "--json").stdout)
	if m["valid"] != true || m["values"] != float64(1) {
		t.Errorf("check json: %v", m)
	}

	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{\n  \"a\": 1,\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := h.run("data", "json", path)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "bad.json: invalid JSON at line 3, column 1") {
		t.Errorf("invalid file: %d %q", r.code, r.stderr)
	}
	r = h.run("data", "json", "--check", "--json", path)
	if r.code != clierr.ExitGeneral || r.stdout != "" {
		t.Errorf("invalid check: %d %q", r.code, r.stdout)
	}
	decodeJSON(t, r.stderr)

	if r := h.run("data", "json", filepath.Join(t.TempDir(), "missing.json")); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "missing.json") {
		t.Errorf("missing file: %d %q", r.code, r.stderr)
	}
	h.stdin = "  "
	if r := h.run("data", "json"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "no JSON value") {
		t.Errorf("empty: %d %q", r.code, r.stderr)
	}
	for _, args := range [][]string{{"--indent", "-1"}, {"--indent", "17"}, {"-c", "--tab"}, {"-c", "--indent", "4"}} {
		if r := h.run(append([]string{"data", "json"}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d", args, r.code)
		}
	}
}

func TestDataBase64(t *testing.T) {
	h := newHarness(t)

	if r := h.run("data", "base64", "hello"); r.stdout != "aGVsbG8=\n" {
		t.Errorf("encode: %q", r.stdout)
	}
	if r := h.run("data", "base64", "--url", "--no-padding", "\xfb\xff"); r.stdout != "-_8\n" {
		t.Errorf("url encode: %q", r.stdout)
	}
	if r := h.run("data", "base64", "-d", "aGVsbG8"); r.stdout != "hello" {
		t.Errorf("decode: %q", r.stdout)
	}

	h.stdin = "hi\n"
	if r := h.run("data", "base64"); r.stdout != "aGkK\n" {
		t.Errorf("stdin is encoded byte for byte: %q", r.stdout)
	}
	h.stdin = "aGVs\nbG8=\n"
	if r := h.run("data", "base64", "-d", "-"); r.stdout != "hello" {
		t.Errorf("decode stdin: %q", r.stdout)
	}

	// Decoded bytes are written exactly, even escape sequences.
	h.stdin = ""
	h.env["NO_COLOR"] = "1"
	if r := h.run("data", "base64", "-d", "G1szMW0="); r.stdout != "\x1b[31m" {
		t.Errorf("raw output altered: %q", r.stdout)
	}

	path := filepath.Join(t.TempDir(), "bin")
	if err := os.WriteFile(path, []byte{0, 1, 2, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	m := decodeJSON(t, h.run("data", "base64", "--file", path, "--json").stdout)
	if m["result"] != "AAEC/w==" || m["mode"] != "encode" {
		t.Errorf("file encode: %v", m)
	}
	m = decodeJSON(t, h.run("data", "base64", "-d", "aGk=", "--json").stdout)
	if m["result"] != "hi" || m["mode"] != "decode" {
		t.Errorf("decode json: %v", m)
	}

	if r := h.run("data", "base64", "-d", "AAEC/w==", "--json"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "binary") {
		t.Errorf("binary json: %d %q", r.code, r.stderr)
	}
	if r := h.run("data", "base64", "-d", "aGk*"); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "position 4") {
		t.Errorf("invalid: %d %q", r.code, r.stderr)
	}
	if r := h.run("data", "base64", "x", "--file", path); r.code != clierr.ExitUsage {
		t.Errorf("value and file: %d", r.code)
	}
	if r := h.run("data", "base64", "--file", filepath.Join(t.TempDir(), "nope")); r.code != clierr.ExitGeneral {
		t.Errorf("missing file: %d", r.code)
	}
}

func TestDataURL(t *testing.T) {
	h := newHarness(t)
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"a b&c=é"}, "a%20b%26c%3D%C3%A9"},
		{[]string{"--mode", "form", "a b"}, "a+b"},
		{[]string{"--mode", "path", "a b/c"}, "a%20b%2Fc"},
		{[]string{"-d", "caf%C3%A9%20au+lait"}, "café au+lait"},
		{[]string{"-d", "--mode", "form", "a+b"}, "a b"},
	}
	for _, tt := range tests {
		if got := h.run(append([]string{"data", "url"}, tt.args...)...).stdout; got != tt.want+"\n" {
			t.Errorf("%v = %q, want %q", tt.args, got, tt.want)
		}
	}

	h.stdin = "a b\n"
	if got := h.run("data", "url").stdout; got != "a%20b\n" {
		t.Errorf("stdin newline should be trimmed: %q", got)
	}

	m := decodeJSON(t, h.run("data", "url", "-d", "%41", "--json").stdout)
	if m["result"] != "A" || m["mode"] != "decode" {
		t.Errorf("json: %v", m)
	}
	if r := h.run("data", "url", "-d", "%zz"); r.code != clierr.ExitGeneral {
		t.Errorf("invalid: %d", r.code)
	}
	if r := h.run("data", "url", "--mode", "query", "x"); r.code != clierr.ExitUsage {
		t.Errorf("bad mode: %d", r.code)
	}
}

func TestStdinTerminalRefused(t *testing.T) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		t.Skip("no terminal available")
	}
	defer tty.Close()
	a := newApp(Env{Stdin: tty})
	if _, err := a.readInput(nil, false); clierr.ExitCode(err) != clierr.ExitUsage {
		t.Errorf("expected usage error, got %v", err)
	}
}
