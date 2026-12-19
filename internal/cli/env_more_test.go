package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/env/doctor"
)

func TestEnvVersions(t *testing.T) {
	sys := doctor.System{
		LookPath: func(name string) (string, error) {
			if name == "go" || name == "mytool" {
				return "/bin/" + name, nil
			}
			return "", exec.ErrNotFound
		},
		Run: func(_ context.Context, _, name string, args ...string) (string, error) {
			switch filepath.Base(name) + " " + strings.Join(args, " ") {
			case "go version":
				return "go version go1.26.0 linux/amd64", nil
			}
			return "", errors.New("exit status 2")
		},
		Getenv: func(string) string { return "" },
		GOOS:   "linux",
	}
	h := newHarness(t)
	h.setup = func(a *app) { a.doctorSystem = &sys }

	r := h.run("env", "versions")
	if r.code != 0 || !strings.Contains(r.stdout, "go  1.26.0  /bin/go") || strings.Contains(r.stdout, "node") {
		t.Errorf("default: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("env", "versions", "--all"); !strings.Contains(r.stdout, "node") || !strings.Contains(r.stdout, "not installed") {
		t.Errorf("--all: %q", r.stdout)
	}
	r = h.run("env", "versions", "go", "mytool", "nope")
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "mytool  does not run") || !strings.Contains(r.stdout, "nope    not installed") || !strings.Contains(r.stderr, "2 of 3 tools") {
		t.Errorf("named: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("env", "versions", "go", "--json").stdout)
	if tools := m["tools"].([]any); len(tools) != 1 || tools[0].(map[string]any)["version"] != "1.26.0" {
		t.Errorf("json: %v", m)
	}
	if r := h.run("env", "versions", "../x"); r.code != clierr.ExitUsage {
		t.Errorf("bad name: %d", r.code)
	}
}

func TestEnvPath(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	name := "devkit-test-tool"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, d := range []string{a, b} {
		if err := os.WriteFile(filepath.Join(d, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sep := string(os.PathListSeparator)
	h := newHarness(t)
	h.env["PATH"] = strings.Join([]string{a, filepath.Join(a, "missing"), b, a}, sep)

	r := h.run("env", "path")
	if r.code != 0 || !strings.Contains(r.stdout, "missing") || !strings.Contains(r.stdout, "duplicate of 1") || !strings.Contains(r.stderr, "2 of 4 entries") {
		t.Errorf("list: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("env", "path", "-q"); strings.Count(r.stdout, "\n") != 2 {
		t.Errorf("quiet: %q", r.stdout)
	}
	r = h.run("env", "path", "--which", "devkit-test-tool")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "runs      "+filepath.Join(a, name)) || !strings.Contains(r.stdout, "shadowed  "+filepath.Join(b, name)) {
		t.Errorf("which: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("env", "path", "--json").stdout)
	if m["problems"] != float64(2) || len(m["entries"].([]any)) != 4 {
		t.Errorf("json: %v", m)
	}
	if r := h.run("env", "path", "--which", "no-such-tool-here"); r.code != clierr.ExitGeneral {
		t.Errorf("not found: %d", r.code)
	}
	if r := h.run("env", "path", "--which", "a/b"); r.code != clierr.ExitUsage {
		t.Errorf("path given: %d", r.code)
	}
}

func TestEnvDiff(t *testing.T) {
	dir := t.TempDir()
	envFile, example := filepath.Join(dir, ".env"), filepath.Join(dir, ".env.example")
	writeTestFile(t, envFile, []byte("DB_URL=postgres://secret@db/app\nTOKEN=abc123\nDEBUG=\nLOCAL_ONLY=1\n"))
	writeTestFile(t, example, []byte("DB_URL=postgres://user@host/db\nTOKEN=abc123\nDEBUG=true\nSENTRY_DSN=\n"))
	h := newHarness(t)

	r := h.run("env", "diff", envFile, example)
	if r.code != clierr.ExitGeneral || strings.Contains(r.stdout, "secret") || strings.Contains(r.stdout, "abc123") {
		t.Fatalf("values leaked or wrong code: %d %q", r.code, r.stdout)
	}
	for _, want := range []string{"differs", "DB_URL", "DEBUG", "(empty in " + envFile + ")", "only in " + envFile, "LOCAL_ONLY", "only in " + example, "SENTRY_DSN"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "TOKEN") {
		t.Errorf("same variable listed without --all:\n%s", r.stdout)
	}
	m := decodeJSON(t, h.run("env", "diff", envFile, example, "--keys-only", "--json", "--all").stdout)
	if m["differ"] != float64(2) || m["same"] != float64(3) || len(m["changes"].([]any)) != 5 {
		t.Errorf("keys only json: %v", m)
	}

	h.env["DB_URL"] = "postgres://secret@db/app"
	h.env["TOKEN"] = "different"
	r = h.run("env", "diff", envFile)
	if !strings.Contains(r.stdout, "not set in environment") || !strings.Contains(r.stdout, "TOKEN") || strings.Contains(r.stdout, "HOME") {
		t.Errorf("against environment: %q", r.stdout)
	}
	if r := h.run("env", "diff", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "file not found") {
		t.Errorf("missing: %d %q", r.code, r.stderr)
	}
	if r := h.run("env", "diff"); r.code != clierr.ExitUsage {
		t.Errorf("no args: %d", r.code)
	}
}
