package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/git/gittest"
	"github.com/Rakiir/devkit/internal/tui/picker"
)

func TestGitSummary(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Write(t, dir, "new.txt", "x")
	h := newHarness(t)
	h.now = time.Date(2026, 1, 2, 6, 4, 5, 0, time.UTC)

	r := h.run("git", "summary", dir)
	for _, want := range []string{"branch", "main (no upstream)", "1 untracked", "Initial commit", "3 hours ago"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, r.stdout)
		}
	}
	m := decodeJSON(t, h.run("git", "summary", dir, "--json", "-n", "0").stdout)
	if m["branch"] != "main" || len(m["commits"].([]any)) != 0 || m["changes"].(map[string]any)["untracked"] != float64(1) {
		t.Errorf("json: %v", m)
	}
	if r := h.run("git", "summary", t.TempDir()); r.code != clierr.ExitUsage || !strings.Contains(r.stderr, "not inside a Git repository") {
		t.Errorf("not a repo: %d %q", r.code, r.stderr)
	}
	if r := h.run("git", "summary", dir, "-n", "-1"); r.code != clierr.ExitUsage {
		t.Errorf("negative -n: %d", r.code)
	}
	if r := h.run("git", "summary", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing dir: %d", r.code)
	}
}

func TestGitMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, cmd := range []string{"summary", "cleanup", "backup", "changelog", "worktree"} {
		if r := newHarness(t).run("git", cmd); r.code != clierr.ExitEnvironment {
			t.Errorf("%s without git: %d %q", cmd, r.code, r.stderr)
		}
	}
}

func TestGitCleanup(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Git(t, dir, "checkout", "-q", "-b", "done")
	gittest.Commit(t, dir, "a.txt", "a", "A")
	gittest.Git(t, dir, "checkout", "-q", "main")
	gittest.Git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge", "done")
	h := newHarness(t)

	r := h.run("git", "cleanup", dir)
	if r.code != 0 || !strings.Contains(r.stdout, "merged   done") || !strings.Contains(r.stderr, "Nothing was deleted") {
		t.Errorf("preview: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := h.run("git", "cleanup", dir, "-y", "--dry-run"); r.code != 0 {
		t.Errorf("dry run: %d", r.code)
	}
	if got := gittest.Git(t, dir, "branch", "--list", "done"); got == "" {
		t.Fatal("preview deleted the branch")
	}

	// --yes in the config file is ignored.
	h.writeConfig("commands:\n  git.cleanup:\n    yes: true\n")
	if r := h.run("git", "cleanup", dir); !strings.Contains(r.stderr, "can only be given on the command line") {
		t.Errorf("config --yes: %q", r.stderr)
	}
	if got := gittest.Git(t, dir, "branch", "--list", "done"); got == "" {
		t.Fatal("config --yes deleted the branch")
	}

	m := decodeJSON(t, h.run("git", "cleanup", dir, "--yes", "--json").stdout)
	if m["deleted"] != float64(1) || m["dry_run"] != false || m["base"] != "main" {
		t.Errorf("json: %v", m)
	}
	if got := gittest.Git(t, dir, "branch", "--list", "done"); got != "" {
		t.Errorf("branch still there: %q", got)
	}

	for _, args := range [][]string{
		{"git", "cleanup", dir, "--base", "nope"},
		{"git", "cleanup", dir, "--keep", "["},
		{"git", "cleanup", t.TempDir()},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d, want 2 (%s)", args, r.code, r.stderr)
		}
	}
}

func TestGitBackup(t *testing.T) {
	dir := gittest.Init(t)
	out := t.TempDir()
	h := newHarness(t)
	h.now = time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)

	r := h.run("git", "backup", dir, "-o", out)
	if r.code != 0 || !strings.Contains(r.stdout, "-20261218-093000.bundle") || !strings.Contains(r.stderr, "git clone") {
		t.Errorf("backup: %d %q %q", r.code, r.stdout, r.stderr)
	}
	r = h.run("git", "backup", dir, "-o", out)
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "not overwritten") {
		t.Errorf("second backup: %d %q", r.code, r.stderr)
	}
	gittest.Write(t, dir, "README.md", "changed")
	gittest.Write(t, dir, "x.txt", "untracked")
	m := decodeJSON(t, h.run("git", "backup", dir, "-o", filepath.Join(out, "b.bundle"), "--json").stdout)
	if m["patch"] == nil || m["untracked"] != float64(1) {
		t.Errorf("json: %v", m)
	}
	if _, err := os.Stat(filepath.Join(out, "b.patch")); err != nil {
		t.Error(err)
	}
}

func TestGitCleanupInteractive(t *testing.T) {
	dir := gittest.Init(t)
	for _, b := range []string{"one", "two"} {
		gittest.Git(t, dir, "checkout", "-q", "-b", b)
		gittest.Commit(t, dir, b+".txt", b, b)
		gittest.Git(t, dir, "checkout", "-q", "main")
		gittest.Git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge "+b, b)
	}
	h := newHarness(t)
	if r := h.run("git", "cleanup", dir, "-i"); r.code != clierr.ExitUsage {
		t.Errorf("-i without a terminal: %d", r.code)
	}
	yes := true
	h.setup = func(a *app) {
		a.interactive = &yes
		a.pick = func(_ context.Context, items []picker.Item, opts picker.Options) ([]int, error) {
			if len(items) != 2 || len(opts.Selected) != 2 || !opts.Multi {
				t.Errorf("picker: %+v %+v", items, opts)
			}
			return []int{1}, nil // only "two"
		}
	}
	r := h.run("git", "cleanup", dir, "-i")
	if r.code != 0 || !strings.Contains(r.stdout, "not chosen") {
		t.Errorf("interactive: %d %q %q", r.code, r.stdout, r.stderr)
	}
	left := gittest.Git(t, dir, "branch", "--list", "one", "two")
	if !strings.Contains(left, "one") || strings.Contains(left, "two") {
		t.Errorf("branches left: %q", left)
	}
}
