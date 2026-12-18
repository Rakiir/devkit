package repo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/git/gittest"
)

func TestOpen(t *testing.T) {
	dir := gittest.Init(t)
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Open(context.Background(), sub)
	if err != nil {
		t.Fatal(err)
	}
	// Compare files, not strings: temp paths can differ by symlinks
	// (/tmp on macOS) or short names (Windows).
	want, err1 := os.Stat(dir)
	got, err2 := os.Stat(r.Root)
	if err1 != nil || err2 != nil || !os.SameFile(got, want) {
		t.Errorf("Root = %q, want %q", r.Root, dir)
	}
	if !r.HasCommits(context.Background()) {
		t.Error("HasCommits = false")
	}
	if _, err := r.Run(context.Background(), "rev-parse", "--verify", "nope"); err == nil || !strings.HasPrefix(err.Error(), "git rev-parse: ") {
		t.Errorf("error = %v", err)
	}

	var nr *NotRepoError
	if _, err := Open(context.Background(), t.TempDir()); !errors.As(err, &nr) {
		t.Errorf("plain dir: %v", err)
	}
	if _, err := Open(context.Background(), filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing dir: %v", err)
	}
	if _, err := Open(context.Background(), filepath.Join(dir, "README.md")); err == nil {
		t.Error("file: no error")
	}
}

func TestOpenNoGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := Open(context.Background(), "."); !errors.Is(err, ErrNoGit) {
		t.Errorf("err = %v, want ErrNoGit", err)
	}
}
