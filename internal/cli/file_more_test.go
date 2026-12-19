package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileSize(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "big", "a"), strings.Repeat("x", 2048))
	writeFile(t, filepath.Join(dir, "small"), "abc")
	h := newHarness(t)

	r := h.run("file", "size", dir)
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if r.code != 0 || len(lines) != 3 || !strings.Contains(lines[0], "2.0 KiB") || !strings.HasSuffix(lines[0], "big"+string(filepath.Separator)) || !strings.HasSuffix(lines[2], "total") {
		t.Errorf("breakdown: %d %q", r.code, r.stdout)
	}
	if r := h.run("file", "size", dir, "-s", "-b"); !strings.HasPrefix(r.stdout, "2051  2 files  ") {
		t.Errorf("summarize: %q", r.stdout)
	}
	if r := h.run("file", "size", dir, "--top", "1"); strings.Count(r.stdout, "\n") != 2 {
		t.Errorf("--top 1: %q", r.stdout)
	}
	m := decodeJSON(t, h.run("file", "size", filepath.Join(dir, "big"), filepath.Join(dir, "small"), "--json").stdout)
	if m["total"] != float64(2051) || len(m["paths"].([]any)) != 2 {
		t.Errorf("json: %v", m)
	}
	if r := h.run("file", "size", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing: %d", r.code)
	}
	if r := h.run("file", "size", "--top", "-1"); r.code != clierr.ExitUsage {
		t.Errorf("--top -1: %d", r.code)
	}
}

func TestFileDuplicates(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "same content")
	writeFile(t, filepath.Join(dir, "sub", "b.txt"), "same content")
	writeFile(t, filepath.Join(dir, "c.txt"), "other")
	h := newHarness(t)

	r := h.run("file", "duplicates", dir)
	if r.code != 0 || !strings.Contains(r.stdout, "12 B × 2 (12 B wasted)") || !strings.Contains(r.stdout, "b.txt") || !strings.Contains(r.stderr, "1 duplicate copy in 1 group") {
		t.Errorf("human: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("file", "dupes", dir, "--json").stdout)
	if m["duplicates"] != float64(1) || m["wasted"] != float64(12) || m["scanned"] != float64(3) {
		t.Errorf("json: %v", m)
	}
	if r := h.run("file", "duplicates", dir, "--min-size", "1K"); !strings.Contains(r.stderr, "no duplicates") {
		t.Errorf("min-size: %q", r.stderr)
	}
	if r := h.run("file", "duplicates", dir, "--min-size", "huge"); r.code != clierr.ExitUsage {
		t.Errorf("bad size: %d", r.code)
	}
}

func TestFileDiff(t *testing.T) {
	dir := t.TempDir()
	a, b, same := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"), filepath.Join(dir, "same.txt")
	writeFile(t, a, "one\ntwo\nthree\n")
	writeFile(t, b, "one\n2\nthree\n")
	writeFile(t, same, "one\ntwo\nthree\n")
	h := newHarness(t)

	r := h.run("file", "diff", a, b)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "@@ -1,3 +1,3 @@\n one\n-two\n+2\n three\n") || !strings.Contains(r.stderr, "differ") {
		t.Errorf("files: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("file", "diff", a, same); r.code != 0 || r.stdout != "" {
		t.Errorf("identical: %d %q", r.code, r.stdout)
	}
	if r := h.run("file", "diff", a, b, "-q"); r.code != clierr.ExitGeneral || r.stdout != "" {
		t.Errorf("quiet: %d %q", r.code, r.stdout)
	}
	h.stdin = "one\n  two \nthree\n"
	if r := h.run("file", "diff", a, "-", "-w"); r.code != 0 {
		t.Errorf("-w with stdin: %d %q", r.code, r.stdout)
	}
	h.stdin = ""
	m := decodeJSON(t, h.run("file", "diff", a, b, "--json", "-U", "0").stdout)
	hunks := m["hunks"].([]any)
	if m["identical"] != false || m["deleted"] != float64(1) || len(hunks) != 1 || hunks[0].(map[string]any)["a_start"] != float64(2) {
		t.Errorf("json: %v", m)
	}
	bin := filepath.Join(dir, "bin")
	writeFile(t, bin, "x\x00y")
	if r := h.run("file", "diff", a, bin); r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "Binary files") {
		t.Errorf("binary: %d %q", r.code, r.stdout)
	}

	da, db := filepath.Join(dir, "da"), filepath.Join(dir, "db")
	writeFile(t, filepath.Join(da, "x"), "1")
	writeFile(t, filepath.Join(db, "x"), "2")
	writeFile(t, filepath.Join(da, "same"), "s")
	writeFile(t, filepath.Join(db, "same"), "s")
	writeFile(t, filepath.Join(db, "new", "y"), "y")
	r = h.run("file", "diff", da, db)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "differs") || !strings.Contains(r.stdout, "only in "+db) {
		t.Errorf("dirs: %d %q", r.code, r.stdout)
	}
	m = decodeJSON(t, h.run("file", "diff", da, db, "--json", "--exclude", "x,new").stdout)
	if m["identical"] != true || m["same"] != float64(1) {
		t.Errorf("dirs json: %v", m)
	}
	for _, args := range [][]string{{a, da}, {"-", "-"}, {a}, {a, b, "-U", "-1"}} {
		if r := h.run(append([]string{"file", "diff"}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d", args, r.code)
		}
	}
	if r := h.run("file", "diff", a, filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "missing") {
		t.Errorf("missing: %d %q", r.code, r.stderr)
	}
}
