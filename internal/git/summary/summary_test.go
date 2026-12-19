package summary

import (
	"context"
	"testing"

	"github.com/Rakiir/devkit/internal/git/gittest"
	"github.com/Rakiir/devkit/internal/git/repo"
)

func open(t *testing.T, dir string) *repo.Repo {
	t.Helper()
	r, err := repo.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCollect(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Commit(t, dir, "a.txt", "a\n", "Add a")
	gittest.Git(t, dir, "tag", "v1.0.0")
	gittest.Commit(t, dir, "b.txt", "b\n", "Add b")
	gittest.Git(t, dir, "branch", "feature")
	gittest.Write(t, dir, "a.txt", "stash me\n")
	gittest.Git(t, dir, "stash")
	gittest.Write(t, dir, "a.txt", "changed\n")                                             // unstaged
	gittest.Write(t, dir, "c.txt", "new\n")                                                 // staged
	gittest.Git(t, dir, "add", "c.txt")                                                     //
	gittest.Write(t, dir, "d.txt", "untracked\n")                                           // untracked
	gittest.Git(t, dir, "mv", "b.txt", "b-moved.txt")                                       // staged rename
	gittest.Git(t, dir, "remote", "add", "origin", "https://user:s3cret@example.com/x.git") // devkit:allow

	s, err := Collect(context.Background(), open(t, dir), Options{Commits: 2})
	if err != nil {
		t.Fatal(err)
	}
	if s.Branch != "main" || s.Detached || len(s.Head) != 7 || s.State != "" {
		t.Errorf("head: %+v", s)
	}
	want := Changes{Staged: 2, Unstaged: 1, Untracked: 1}
	if s.Changes != want {
		t.Errorf("changes = %+v, want %+v", s.Changes, want)
	}
	if s.Stashes != 1 || s.Branches != 2 || s.Tags != 1 || s.LatestTag != "v1.0.0" {
		t.Errorf("counts: %+v", s)
	}
	if len(s.Remotes) != 1 || s.Remotes[0].URL != "https://example.com/x.git" {
		t.Errorf("remotes: %+v", s.Remotes)
	}
	if len(s.Commits) != 2 || s.Commits[0].Subject != "Add b" || s.Commits[0].Author != "Test" || s.Commits[0].Date.IsZero() {
		t.Errorf("commits: %+v", s.Commits)
	}
}

func TestCollectEmptyAndDetached(t *testing.T) {
	dir := gittest.Init(t)
	empty := t.TempDir()
	gittest.Git(t, empty, "init", "-q")
	s, err := Collect(context.Background(), open(t, empty), Options{Commits: 5})
	if err != nil {
		t.Fatal(err)
	}
	if s.Head != "" || s.Branch != "main" || len(s.Commits) != 0 {
		t.Errorf("empty repo: %+v", s)
	}

	gittest.Commit(t, dir, "a.txt", "a\n", "Add a")
	gittest.Git(t, dir, "checkout", "-q", "--detach", "HEAD~1")
	s, err = Collect(context.Background(), open(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Detached || s.Branch != "" || len(s.Commits) != 0 {
		t.Errorf("detached: %+v", s)
	}
}

func TestCollectUpstreamAndMerge(t *testing.T) {
	remote := gittest.Init(t)
	clone := t.TempDir()
	gittest.Git(t, clone, "clone", "-q", remote, ".")
	gittest.Commit(t, clone, "x.txt", "x\n", "Local")
	gittest.Commit(t, remote, "y.txt", "y\n", "Remote")
	gittest.Git(t, clone, "fetch", "-q")
	s, err := Collect(context.Background(), open(t, clone), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Upstream != "origin/main" || s.Ahead != 1 || s.Behind != 1 || s.UpstreamGone {
		t.Errorf("upstream: %+v", s)
	}

	gittest.Commit(t, clone, "y.txt", "conflict\n", "Conflict")
	r := open(t, clone)
	_, _ = r.Run(context.Background(), "-c", "user.name=T", "-c", "user.email=t@e", "merge", "origin/main") // conflicts
	s, err = Collect(context.Background(), r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.State != "merging" || s.Changes.Conflicted != 1 {
		t.Errorf("merge: state=%q changes=%+v", s.State, s.Changes)
	}

	gittest.Git(t, clone, "merge", "--abort")
	gittest.Git(t, clone, "branch", "-q", "--set-upstream-to=origin/main")
	gittest.Git(t, clone, "update-ref", "-d", "refs/remotes/origin/main")
	s, err = Collect(context.Background(), r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !s.UpstreamGone {
		t.Errorf("upstream should be gone: %+v", s)
	}
}

func TestRedactURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://ghp_token@github.com/o/r.git": "https://github.com/o/r.git",
		"https://u:p@example.com/r":            "https://example.com/r",
		"ssh://git@example.com/r.git":          "ssh://git@example.com/r.git",
		"ssh://git:pw@example.com/r.git":       "ssh://git@example.com/r.git",
		"git@github.com:o/r.git":               "git@github.com:o/r.git",
		"/srv/repos/r.git":                     "/srv/repos/r.git",
		"https://github.com/o/r":               "https://github.com/o/r",
	} {
		if got := RedactURL(in); got != want {
			t.Errorf("RedactURL(%q) = %q, want %q", in, got, want)
		}
	}
}
