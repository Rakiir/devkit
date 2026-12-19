package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/git/gittest"
)

func TestGitChangelog(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Git(t, dir, "tag", "v0.1.0")
	gittest.Commit(t, dir, "a.txt", "a", "feat(api): add search")
	gittest.Commit(t, dir, "b.txt", "b", "fix: off by one")
	h := newHarness(t)

	r := h.run("git", "changelog", dir)
	for _, want := range []string{"## Unreleased (2026-01-02)", "### Features", "- **api:** add search (", "### Bug fixes"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q:\n%s", want, r.stdout)
		}
	}
	if !strings.Contains(r.stderr, "2 changes since v0.1.0") {
		t.Errorf("summary: %q", r.stderr)
	}
	r = h.run("git", "changelog", dir, "--no-hashes", "--types", "fix", "--title", "v0.2.0")
	if !strings.Contains(r.stdout, "## v0.2.0") || !strings.Contains(r.stdout, "- off by one\n") || strings.Contains(r.stdout, "search") {
		t.Errorf("filtered: %q", r.stdout)
	}
	m := decodeJSON(t, h.run("git", "changelog", dir, "--all", "--json").stdout)
	if m["total"] != float64(3) || m["from"] != "" || len(m["sections"].([]any)) != 3 {
		t.Errorf("json: %v", m)
	}
	for _, args := range [][]string{{"--from", "nope"}, {"--types", "feature"}, {"--all", "--from", "v0.1.0"}} {
		if r := h.run(append([]string{"git", "changelog", dir}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d %q", args, r.code, r.stderr)
		}
	}
	if r := h.run("git", "changelog", t.TempDir()); r.code != clierr.ExitUsage {
		t.Errorf("not a repo: exit %d", r.code)
	}
}

func TestGitWorktree(t *testing.T) {
	dir := gittest.Init(t)
	base := t.TempDir()
	feature, gone := filepath.Join(base, "feature"), filepath.Join(base, "gone")
	gittest.Git(t, dir, "worktree", "add", "-q", "-b", "feature", feature)
	gittest.Git(t, dir, "worktree", "add", "-q", "--detach", gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)

	r := h.run("git", "worktree", dir)
	if r.code != 0 || !strings.Contains(r.stdout, "* ") || !strings.Contains(r.stdout, "clean, main") || !strings.Contains(r.stdout, "feature") || !strings.Contains(r.stdout, "stale") {
		t.Errorf("list: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "1 stale work tree") {
		t.Errorf("hint: %q", r.stderr)
	}
	r = h.run("git", "worktree", dir, "--prune")
	if !strings.Contains(r.stdout, "would prune") || !strings.Contains(r.stderr, "nothing was pruned") {
		t.Errorf("preview: %q %q", r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("git", "worktree", dir, "--prune", "--yes", "--dry-run", "--json").stdout)
	if m["prune"].(map[string]any)["dry_run"] != true || len(m["worktrees"].([]any)) != 3 {
		t.Errorf("dry run json: %v", m)
	}
	m = decodeJSON(t, h.run("git", "worktree", dir, "--prune", "--yes", "--json").stdout)
	if m["prune"].(map[string]any)["dry_run"] != false || len(m["worktrees"].([]any)) != 2 {
		t.Errorf("prune json: %v", m)
	}
	if _, err := os.Stat(feature); err != nil {
		t.Error("live work tree removed")
	}
	if r := h.run("git", "worktree", dir, "--yes"); r.code != clierr.ExitUsage {
		t.Errorf("--yes alone: exit %d", r.code)
	}
	h.writeConfig("commands:\n  git.worktree:\n    yes: true\n")
	if r := h.run("git", "worktree", dir, "--prune"); !strings.Contains(r.stderr, "can only be given on the command line") {
		t.Errorf("config --yes: %q", r.stderr)
	}
}
