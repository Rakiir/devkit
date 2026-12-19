package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rakiir/devkit/internal/git/gittest"
	"github.com/Rakiir/devkit/internal/git/repo"
)

var now = time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)

func open(t *testing.T, dir string) *repo.Repo {
	t.Helper()
	r, err := repo.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCreateAndRestore(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Git(t, dir, "branch", "feature")
	gittest.Git(t, dir, "tag", "v1")
	gittest.Write(t, dir, "README.md", "changed\n")
	gittest.Write(t, dir, "new.txt", "untracked\n")
	out := t.TempDir()

	res, err := Create(context.Background(), open(t, dir), Options{Output: out, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	wantName := filepath.Base(dir) + "-20261218-093000.bundle"
	if filepath.Base(res.Bundle) != wantName || res.Refs < 3 || res.Size == 0 || res.Head == "" || res.Untracked != 1 {
		t.Errorf("result: %+v", res)
	}
	patch, err := os.ReadFile(res.Patch)
	if err != nil || !strings.Contains(string(patch), "+changed") {
		t.Errorf("patch: %v %q", err, patch)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 2 {
		t.Errorf("leftover files: %v", entries)
	}

	restored := t.TempDir()
	gittest.Git(t, restored, "clone", "-q", res.Bundle, ".")
	if got := gittest.Git(t, restored, "branch", "-r"); !strings.Contains(got, "origin/feature") {
		t.Errorf("restored branches: %s", got)
	}

	// Same name again: refused, nothing overwritten.
	var ee *ExistsError
	if _, err := Create(context.Background(), open(t, dir), Options{Output: out, Now: now}); !errors.As(err, &ee) {
		t.Errorf("second run: %v", err)
	}
	if _, err := Create(context.Background(), open(t, dir), Options{Output: res.Patch, Now: now}); !errors.As(err, &ee) {
		t.Errorf("existing file: %v", err)
	}
}

func TestCreateDefaultsAndClean(t *testing.T) {
	dir := gittest.Init(t)
	res, err := Create(context.Background(), open(t, dir), Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Bundle) != filepath.Dir(open(t, dir).Root) || res.Patch != "" {
		t.Errorf("result: %+v", res)
	}
	t.Cleanup(func() { os.Remove(res.Bundle) })

	file := filepath.Join(t.TempDir(), "my.bundle")
	if res, err := Create(context.Background(), open(t, dir), Options{Output: file, Now: now}); err != nil || res.Bundle != file {
		t.Errorf("explicit file: %+v %v", res, err)
	}
	if _, err := Create(context.Background(), open(t, dir), Options{Output: filepath.Join(t.TempDir(), "no", "x.bundle"), Now: now}); err == nil {
		t.Error("missing folder: no error")
	}
}

func TestCreateEmpty(t *testing.T) {
	gittest.Init(t) // skips without git
	dir := t.TempDir()
	gittest.Git(t, dir, "init", "-q")
	if _, err := Create(context.Background(), open(t, dir), Options{Now: now}); !errors.Is(err, ErrNoCommits) {
		t.Errorf("err = %v", err)
	}
}
