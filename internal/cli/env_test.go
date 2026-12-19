package cli

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/env/doctor"
)

func TestEnvCheck(t *testing.T) {
	h := newHarness(t)
	h.env["DATABASE_URL"] = "postgres://user:hunter2@db/app"
	h.env["EMPTY_ONE"] = ""
	dir := t.TempDir()
	tmpl := filepath.Join(dir, ".env.example")
	writeTestFile(t, tmpl, []byte("DATABASE_URL=postgres://localhost/app\nAPI_KEY=\nEMPTY_ONE=\nSENTRY_DSN= # optional\n"))
	envFile := filepath.Join(dir, ".env")
	writeTestFile(t, envFile, []byte("API_KEY=sk-live-123\n"))

	r := h.run("env", "check", "--from", tmpl, "--env-file", envFile)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "1 required variable is missing or empty") {
		t.Errorf("exit %d %q", r.code, r.stderr)
	}
	for _, secret := range []string{"hunter2", "sk-live-123", "postgres"} {
		if strings.Contains(r.stdout+r.stderr, secret) {
			t.Errorf("output leaks %q:\n%s%s", secret, r.stdout, r.stderr)
		}
	}
	for _, want := range []string{"set      DATABASE_URL  (environment)", "set      API_KEY       (" + envFile + ")", "empty    EMPTY_ONE", "missing  SENTRY_DSN    optional"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, r.stdout)
		}
	}
	if r := h.run("env", "check", "--from", tmpl, "--env-file", envFile, "--allow-empty"); r.code != 0 {
		t.Errorf("--allow-empty: %d %q", r.code, r.stderr)
	}

	m := decodeJSON(t, h.run("env", "check", "DATABASE_URL", "NOPE", "--json").stdout)
	vars := m["variables"].([]any)
	if m["missing"] != float64(1) || vars[1].(map[string]any)["status"] != "missing" || vars[1].(map[string]any)["from"] != nil {
		t.Errorf("json: %v", m)
	}

	for _, args := range [][]string{
		{"env", "check"}, // no names and no template here
		{"env", "check", "1BAD"},
		{"env", "check", "A", "--from", tmpl},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
	if r := h.run("env", "check", "--from", filepath.Join(dir, "nope")); r.code != clierr.ExitGeneral {
		t.Errorf("missing template: %d", r.code)
	}
	bad := filepath.Join(dir, "bad")
	writeTestFile(t, bad, []byte("A=\"open\n"))
	if r := h.run("env", "check", "--from", bad); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "line 1") {
		t.Errorf("bad template: %d %q", r.code, r.stderr)
	}
}

func TestEnvDoctor(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.30\n"))
	bin := t.TempDir()
	sys := doctor.System{
		LookPath: func(name string) (string, error) {
			if name == "go" || name == "git" {
				return "/bin/" + name, nil
			}
			return "", exec.ErrNotFound
		},
		Run: func(_ context.Context, _, name string, args ...string) (string, error) {
			switch filepath.Base(name) + " " + strings.Join(args, " ") {
			case "go version":
				return "go version go1.26.0 linux/amd64", nil
			case "git --version":
				return "git version 2.43.0", nil
			}
			return "", errors.New("exit status 1")
		},
		Getenv: func(k string) string {
			if k == "PATH" {
				return bin
			}
			if k == "GOTOOLCHAIN" {
				return "local"
			}
			return ""
		},
		GOOS: "linux",
	}
	h.setup = func(a *app) { a.doctorSystem = &sys }

	r := h.run("env", "doctor", dir)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "fail  project  go.mod needs go 1.30, found 1.26.0") ||
		!strings.Contains(r.stderr, "1 check failed") || strings.Contains(r.stdout, "node not found") {
		t.Errorf("human: %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if r := h.run("env", "doctor", dir, "-v"); !strings.Contains(r.stdout, "skip  tools    node not found") {
		t.Errorf("verbose shows skipped: %q", r.stdout)
	}
	m := decodeJSON(t, h.run("env", "doctor", dir, "--json", "--require", "node").stdout)
	if s := m["summary"].(map[string]any); s["fail"] != float64(2) {
		t.Errorf("json summary: %v", m)
	}

	if r := h.run("env", "doctor", filepath.Join(dir, "go.mod")); r.code != clierr.ExitUsage {
		t.Errorf("file as dir: %d", r.code)
	}
	if r := h.run("env", "doctor", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing dir: %d", r.code)
	}
	if r := h.run("env", "doctor", "--timeout", "0s"); r.code != clierr.ExitUsage {
		t.Errorf("timeout: %d", r.code)
	}
}
