package cleanup

import (
	"context"
	"errors"
	"strings"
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

func summary(p Plan) string {
	var parts []string
	for _, b := range p.Branches {
		s := b.Name + ":" + b.Reason + ":" + b.Status
		if b.Status == StatusSkipped {
			s += "(" + b.Note + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

// setup builds a clone with branches in every situation.
func setup(t *testing.T) (dir string) {
	origin := gittest.Init(t)
	dir = t.TempDir()
	gittest.Git(t, dir, "clone", "-q", origin, ".")
	// merged: a commit merged into main
	gittest.Git(t, dir, "checkout", "-q", "-b", "feature/done")
	gittest.Commit(t, dir, "done.txt", "x\n", "Done")
	gittest.Git(t, dir, "checkout", "-q", "main")
	gittest.Git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge", "feature/done")
	// unmerged work
	gittest.Git(t, dir, "checkout", "-q", "-b", "wip")
	gittest.Commit(t, dir, "wip.txt", "x\n", "WIP")
	// a new branch with no commits yet
	gittest.Git(t, dir, "branch", "fresh", "main")
	// a squash-merged branch whose remote branch was deleted
	gittest.Git(t, dir, "checkout", "-q", "-b", "squashed", "main")
	gittest.Commit(t, dir, "sq.txt", "x\n", "Squashed")
	gittest.Git(t, dir, "push", "-q", "-u", "origin", "squashed")
	gittest.Git(t, origin, "branch", "-D", "squashed")
	gittest.Git(t, dir, "fetch", "-q", "--prune")
	// protected names and the current branch
	gittest.Git(t, dir, "branch", "release/1.0", "feature/done")
	gittest.Git(t, dir, "branch", "keepme", "feature/done")
	gittest.Git(t, dir, "checkout", "-q", "-b", "here", "feature/done")
	return dir
}

func TestFind(t *testing.T) {
	dir := setup(t)
	r := open(t, dir)
	p, err := Find(context.Background(), r, Options{Keep: []string{"keep*"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "feature/done:merged:planned fresh:merged:skipped(no commits of its own yet; it may be new) here:merged:skipped(current branch)"
	if got := summary(p); got != want || p.Base != "main" || p.Current != "here" || p.GoneUnmerged != 1 {
		t.Errorf("plan:\n got %s base=%s current=%s gone=%d\nwant %s", got, p.Base, p.Current, p.GoneUnmerged, want)
	}

	p, err = Find(context.Background(), r, Options{Gone: true, Keep: []string{"keep*"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := summary(p); !strings.Contains(got, "squashed:gone:planned") {
		t.Errorf("--gone: %s", got)
	}
	for i := range p.Branches {
		if p.Branches[i].Status == StatusPlanned {
			if err := Delete(context.Background(), r, &p.Branches[i]); err != nil {
				t.Fatal(err)
			}
		}
	}
	left := gittest.Git(t, dir, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if got := strings.Join(strings.Fields(left), " "); got != "fresh here keepme main release/1.0 wip" {
		t.Errorf("branches left: %s", got)
	}
	if cfg, _ := r.Run(context.Background(), "config", "--get", "branch.squashed.remote"); cfg != "" {
		t.Errorf("upstream config left behind: %q", cfg)
	}
}

func TestDeleteRefusesMovedBranch(t *testing.T) {
	dir := setup(t)
	r := open(t, dir)
	p, err := Find(context.Background(), r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, dir, "branch", "-f", "feature/done", "wip")
	b := p.Branches[0]
	if err := Delete(context.Background(), r, &b); err == nil || !strings.Contains(err.Error(), "moved") {
		t.Errorf("err = %v", err)
	}
}

func TestBase(t *testing.T) {
	dir := gittest.Init(t)
	r := open(t, dir)
	var be *BaseError
	if _, err := Find(context.Background(), r, Options{Base: "nope"}); !errors.As(err, &be) {
		t.Errorf("missing base: %v", err)
	}
	if _, err := Find(context.Background(), r, Options{Keep: []string{"["}}); err == nil {
		t.Error("bad pattern: no error")
	}
	gittest.Git(t, dir, "branch", "-m", "main", "stuff")
	if _, err := Find(context.Background(), r, Options{}); !errors.As(err, &be) {
		t.Errorf("undetectable base: %v", err)
	}
	if p, err := Find(context.Background(), r, Options{Base: "stuff"}); err != nil || p.Base != "stuff" {
		t.Errorf("explicit base: %+v %v", p, err)
	}

	clone := t.TempDir()
	gittest.Git(t, clone, "clone", "-q", dir, ".")
	gittest.Git(t, clone, "checkout", "-q", "-b", "other")
	gittest.Git(t, clone, "branch", "-D", "stuff")
	if base, err := DetectBase(context.Background(), open(t, clone)); err != nil || base != "origin/stuff" {
		t.Errorf("origin/HEAD base = %q, %v", base, err)
	}
}
