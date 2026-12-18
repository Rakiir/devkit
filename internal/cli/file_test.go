package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
)

const helloSHA256 = "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03"

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileHash(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.txt")
	writeTestFile(t, hello, []byte("hello\n"))
	empty := filepath.Join(dir, "empty")
	writeTestFile(t, empty, nil)

	r := h.run("file", "hash", hello)
	if r.code != 0 || r.stdout != helloSHA256+"  "+hello+"\n" {
		t.Errorf("code=%d stdout=%q", r.code, r.stdout)
	}
	if r := h.run("file", "hash", "-a", "MD5", hello, "-q"); r.stdout != "b1946ac92492d2347c6235b4d2611184\n" {
		t.Errorf("md5 quiet: %q", r.stdout)
	}

	m := decodeJSON(t, h.run("file", "hash", hello, empty, "--json").stdout)
	files := m["files"].([]any)
	if m["algorithm"] != "sha256" || len(files) != 2 || files[0].(map[string]any)["hash"] != helloSHA256 {
		t.Errorf("json: %v", m)
	}

	h.stdin = "hello\n"
	if r := h.run("file", "hash"); r.stdout != helloSHA256+"  -\n" {
		t.Errorf("stdin: %q", r.stdout)
	}
	h.stdin = ""

	t.Run("verify", func(t *testing.T) {
		r := h.run("file", "hash", hello, "--verify", strings.ToUpper(helloSHA256))
		if r.code != 0 || r.stdout != hello+": OK\n" {
			t.Errorf("match: %d %q", r.code, r.stdout)
		}
		r = h.run("file", "hash", hello, "--verify", "abc123")
		if r.code != clierr.ExitGeneral || r.stdout != hello+": FAILED\n" || !strings.Contains(r.stderr, "mismatch") {
			t.Errorf("mismatch: %d %q %q", r.code, r.stdout, r.stderr)
		}
		m := decodeJSON(t, h.run("file", "hash", hello, "--verify", "abc123", "--json").stdout)
		if m["match"] != false || m["expected"] != "abc123" {
			t.Errorf("mismatch json: %v", m)
		}
		if r := h.run("file", "hash", hello, empty, "--verify", "x"); r.code != clierr.ExitUsage {
			t.Errorf("two files: %d", r.code)
		}
	})

	t.Run("errors", func(t *testing.T) {
		missing := filepath.Join(dir, "missing")
		r := h.run("file", "hash", hello, missing)
		if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, helloSHA256) || !strings.Contains(r.stderr, "1 of 2") {
			t.Errorf("partial failure: %d %q %q", r.code, r.stdout, r.stderr)
		}
		r = h.run("file", "hash", missing, "--json")
		m := decodeJSON(t, r.stdout)
		if r.code != clierr.ExitGeneral || m["files"].([]any)[0].(map[string]any)["error"] == nil {
			t.Errorf("missing json: %d %v", r.code, m)
		}
		if r := h.run("file", "hash", dir); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "is a directory") {
			t.Errorf("directory: %d %q", r.code, r.stderr)
		}
		if r := h.run("file", "hash", "-a", "crc32", hello); r.code != clierr.ExitUsage {
			t.Errorf("bad algorithm: %d", r.code)
		}
		if runtime.GOOS != "windows" && os.Geteuid() != 0 {
			locked := filepath.Join(dir, "locked")
			writeTestFile(t, locked, nil)
			if err := os.Chmod(locked, 0o000); err != nil {
				t.Fatal(err)
			}
			if r := h.run("file", "hash", locked); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "permission denied") {
				t.Errorf("unreadable: %d %q", r.code, r.stderr)
			}
		}
	})
}

func TestFileLarge(t *testing.T) {
	h := newHarness(t)
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "big.bin"), make([]byte, 3<<20))
	writeTestFile(t, filepath.Join(root, "sub", "mid.bin"), make([]byte, 2048))
	writeTestFile(t, filepath.Join(root, "small.txt"), []byte("x"))
	writeTestFile(t, filepath.Join(root, "node_modules", "dep.js"), make([]byte, 4096))

	r := h.run("file", "large", root, "-n", "2")
	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if r.code != 0 || len(lines) != 2 || !strings.HasPrefix(lines[0], "3.0 MiB  ") || !strings.HasSuffix(lines[1], "dep.js") {
		t.Errorf("code=%d stdout=%q", r.code, r.stdout)
	}
	if !strings.Contains(r.stderr, "showing 2 of 4") {
		t.Errorf("summary: %q", r.stderr)
	}

	m := decodeJSON(t, h.run("file", "large", root, "--min-size", "2K", "--exclude", "node_modules", "--json").stdout)
	files := m["files"].([]any)
	if len(files) != 2 || m["scanned"] != float64(3) || m["matched"] != float64(2) || m["min_size"] != float64(2048) {
		t.Errorf("json: %v", m)
	}
	if files[0].(map[string]any)["size"] != float64(3<<20) {
		t.Errorf("first file: %v", files[0])
	}

	m = decodeJSON(t, h.run("file", "large", root, "--min-size", "1G", "--json").stdout)
	if fs, ok := m["files"].([]any); !ok || len(fs) != 0 {
		t.Errorf("files should be an empty list: %v", m)
	}
	if r := h.run("file", "large", root, "--min-size", "1G"); !strings.Contains(r.stderr, "no files of 1.0 GiB") {
		t.Errorf("empty summary: %q", r.stderr)
	}

	h.writeConfig("commands:\n  file.large:\n    min-size: 1M\n    exclude: [node_modules]\n")
	if r := h.run("file", "large", root); strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("config defaults not applied: %q", r.stdout)
	}
	delete(h.env, "DEVKIT_CONFIG")

	for _, args := range [][]string{{"--min-size", "lots"}, {"-n", "-1"}, {"--exclude", "["}, {"a", "b"}} {
		if r := h.run(append([]string{"file", "large", root}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d (%s)", args, r.code, r.stderr)
		}
	}
	if r := h.run("file", "large", filepath.Join(root, "missing")); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "missing") {
		t.Errorf("missing root: %d %q", r.code, r.stderr)
	}
}

func TestFileLargeUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions not enforced")
	}
	h := newHarness(t)
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	writeTestFile(t, filepath.Join(locked, "f"), []byte("x"))
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	r := h.run("file", "large", root)
	if r.code != 0 || !strings.Contains(r.stderr, "1 entries could not be read") {
		t.Errorf("code=%d stderr=%q", r.code, r.stderr)
	}
}

func TestFileClean(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "web", "package.json"), []byte("{}"))
	writeTestFile(t, filepath.Join(dir, "web", ".next", "a.js"), []byte("12345"))
	writeTestFile(t, filepath.Join(dir, "web", "node_modules", "x", "index.js"), []byte("1"))
	writeTestFile(t, filepath.Join(dir, "docs", "build", "index.html"), []byte("keep"))
	next := filepath.Join(dir, "web", ".next")

	r := h.run("file", "clean", dir)
	if r.code != 0 || !strings.Contains(r.stdout, next) || !strings.Contains(r.stderr, "Nothing was removed") || strings.Contains(r.stdout, "node_modules") {
		t.Errorf("preview: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(next); err != nil {
		t.Fatal("preview removed files")
	}
	m := decodeJSON(t, h.run("file", "clean", dir, "--json", "--node").stdout)
	if m["dry_run"] != true || m["planned"] != float64(2) || m["total_size"] != float64(6) {
		t.Errorf("json preview: %v", m)
	}
	if r := h.run("file", "clean", dir, "-y", "--dry-run"); r.code != 0 {
		t.Errorf("dry run: %d", r.code)
	}
	if _, err := os.Stat(next); err != nil {
		t.Fatal("--dry-run removed files")
	}

	r = h.run("file", "clean", dir, "--yes")
	if r.code != 0 || !strings.Contains(r.stderr, "removed 1 item, freed 5 B") {
		t.Errorf("remove: %d %q %q", r.code, r.stdout, r.stderr)
	}
	for path, want := range map[string]bool{
		next: false,
		filepath.Join(dir, "web", "node_modules"): true,
		filepath.Join(dir, "docs", "build"):       true,
	} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s exists=%v, want %v", path, err == nil, want)
		}
	}
	m = decodeJSON(t, h.run("file", "clean", dir, "--node", "-y", "--json").stdout)
	if m["removed"] != float64(1) || m["dry_run"] != false {
		t.Errorf("--node: %v", m)
	}

	if runtime.GOOS != "windows" {
		if r := h.run("file", "clean", "/"); r.code != clierr.ExitUsage {
			t.Errorf("root: %d", r.code)
		}
	}
	if r := h.run("file", "clean", h.env["HOME"]); r.code != clierr.ExitUsage {
		t.Errorf("home: %d %q", r.code, r.stderr)
	}
	for _, args := range [][]string{
		{"file", "clean", dir, "--only", "cobol"},
		{"file", "clean", dir, "--exclude", "["},
		{"file", "clean", filepath.Join(dir, "web", "package.json")},
		{"file", "clean", dir, dir},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
	if r := h.run("file", "clean", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing: %d", r.code)
	}
}

func TestFileCleanAll(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "web", "package.json"), []byte("{}"))
	writeTestFile(t, filepath.Join(dir, "web", "dist", "app.js"), []byte("123"))
	writeTestFile(t, filepath.Join(dir, "web", "coverage", "lcov.info"), []byte("1"))
	writeTestFile(t, filepath.Join(dir, "site", "dist", "index.html"), []byte("keep"))

	if m := decodeJSON(t, h.run("file", "clean", dir, "--json").stdout); m["planned"] != float64(0) {
		t.Errorf("without --all: %v", m)
	}
	r := h.run("file", "clean", dir, "--all", "--yes")
	if r.code != 0 || !strings.Contains(r.stderr, "removed 2 items") {
		t.Errorf("--all: %d %q %q", r.code, r.stdout, r.stderr)
	}
	for path, want := range map[string]bool{
		filepath.Join(dir, "web", "dist"):     false,
		filepath.Join(dir, "web", "coverage"): false,
		filepath.Join(dir, "site", "dist"):    true,
	} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s exists=%v, want %v", path, err == nil, want)
		}
	}
}
