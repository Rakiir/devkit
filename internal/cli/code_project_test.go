package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/git/gittest"
)

func TestCodeStats(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "main.go"), []byte("package main\n\n// hi\nfunc main() {}\n"))
	writeTestFile(t, filepath.Join(dir, "app.py"), []byte("print(1)\n"))
	writeTestFile(t, filepath.Join(dir, "vendor", "v.go"), []byte("package v\n"))
	h := newHarness(t)

	r := h.run("code", "stats", dir, "--exclude", "vendor")
	if r.code != 0 || !strings.Contains(r.stdout, "Language") || !strings.Contains(r.stdout, "Total") {
		t.Errorf("stats: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("code", "stats", dir, "--json").stdout)
	total := m["total"].(map[string]any)
	if total["files"] != float64(3) || total["code"] != float64(4) || total["comment"] != float64(1) {
		t.Errorf("json: %v", m)
	}
	if r := h.run("code", "stats", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing: %d", r.code)
	}
	if r := h.run("code", "stats", dir, "--exclude", "["); r.code != clierr.ExitUsage {
		t.Errorf("bad exclude: %d", r.code)
	}
}

func TestCodeStatsRespectsGitignore(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Commit(t, dir, ".gitignore", "gen/\n", "Ignore")
	gittest.Write(t, dir, "gen/big.go", "package gen\n")
	gittest.Write(t, dir, "a.go", "package a\n")
	h := newHarness(t)
	goFiles := func(args ...string) any {
		m := decodeJSON(t, h.run(append([]string{"code", "stats", dir, "--json"}, args...)...).stdout)
		for _, l := range m["languages"].([]any) {
			if l := l.(map[string]any); l["language"] == "Go" {
				return l["files"]
			}
		}
		return nil
	}
	if n := goFiles(); n != float64(1) {
		t.Errorf("Go files = %v, want 1 (ignored file counted?)", n)
	}
	if n := goFiles("--no-ignore"); n != float64(2) {
		t.Errorf("--no-ignore: Go files = %v, want 2", n)
	}
}

func TestCodeDependencies(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "web", "package.json"), []byte(`{"dependencies":{"react":"^18"},"devDependencies":{"vite":"^5"}}`))
	writeTestFile(t, filepath.Join(dir, "api", "requirements.txt"), []byte("flask==3.0\n"))
	h := newHarness(t)

	r := h.run("code", "dependencies", dir)
	if r.code != 0 || !strings.Contains(r.stdout, "no lock file") || !strings.Contains(r.stdout, "vite") || !strings.Contains(r.stderr, "3 dependencies in 2 manifests") {
		t.Errorf("deps: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("code", "deps", dir, "--json").stdout)
	if m["total"] != float64(3) || m["counts"].(map[string]any)["dev"] != float64(1) {
		t.Errorf("json: %v", m)
	}

	writeTestFile(t, filepath.Join(dir, "Cargo.toml"), []byte("[dependencies\n"))
	r = h.run("code", "dependencies", dir)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "cannot parse") || !strings.Contains(r.stdout, "flask") {
		t.Errorf("broken manifest: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("code", "dependencies", t.TempDir()); r.code != 0 || !strings.Contains(r.stderr, "no manifests found") {
		t.Errorf("empty: %d %q", r.code, r.stderr)
	}
}

func TestCodeSecrets(t *testing.T) {
	dir := t.TempDir()
	token := "ghp_" + strings.Repeat("aB3dE5fG7h", 4)[:36]
	writeTestFile(t, filepath.Join(dir, "deploy.sh"), []byte("export GH="+token+"\n"))
	writeTestFile(t, filepath.Join(dir, "ok.go"), []byte("package ok\n"))
	h := newHarness(t)

	r := h.run("code", "secrets", dir)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stdout, "deploy.sh:1:11: github-token") || !strings.Contains(r.stderr, "1 possible secret found") {
		t.Errorf("secrets: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout+r.stderr, token) {
		t.Error("secret printed")
	}
	res := h.run("code", "secrets", dir, "--json")
	if strings.Contains(res.stdout, token) {
		t.Error("secret in JSON")
	}
	if m := decodeJSON(t, res.stdout); len(m["findings"].([]any)) != 1 {
		t.Errorf("json: %v", m)
	}
	if r := h.run("code", "secrets", filepath.Join(dir, "ok.go")); r.code != 0 || !strings.Contains(r.stderr, "no secrets found in 1 file") {
		t.Errorf("clean: %d %q", r.code, r.stderr)
	}
}
