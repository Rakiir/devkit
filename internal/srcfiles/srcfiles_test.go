package srcfiles

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/git/gittest"
)

func rel(t *testing.T, root string, files []string) string {
	t.Helper()
	out := make([]string, len(files))
	for i, f := range files {
		r, err := filepath.Rel(root, f)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = filepath.ToSlash(r)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func noErr(string, error) {}

func TestListGit(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Commit(t, dir, ".gitignore", "build/\n*.log\n", "Ignore")
	gittest.Commit(t, dir, "src/a.go", "package a\n", "A")
	gittest.Write(t, dir, "src/b.go", "package a\n")  // untracked, listed
	gittest.Write(t, dir, "build/out.bin", "x")       // ignored
	gittest.Write(t, dir, "debug.log", "x")           // ignored
	gittest.Write(t, dir, "vendor/v.go", "package v") // excluded below
	gittest.Commit(t, dir, "gone.txt", "x", "Gone")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}

	res, err := List(context.Background(), []string{dir}, Options{Exclude: []string{"vendor"}}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if got := rel(t, dir, res.Files); got != ".gitignore README.md src/a.go src/b.go" || !res.UsedGit {
		t.Errorf("git: %s (git=%v)", got, res.UsedGit)
	}

	res, err = List(context.Background(), []string{dir}, Options{NoIgnore: true}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if got := rel(t, dir, res.Files); got != ".gitignore README.md build/out.bin debug.log src/a.go src/b.go vendor/v.go" || res.UsedGit {
		t.Errorf("no-ignore: %s", got)
	}

	sub := filepath.Join(dir, "src")
	res, err = List(context.Background(), []string{sub, filepath.Join(dir, "debug.log")}, Options{}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if got := rel(t, dir, res.Files); got != "debug.log src/a.go src/b.go" {
		t.Errorf("subdir and file: %s", got)
	}
}

func TestListWalk(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.py", "node_modules/x/i.js", ".venv/pyvenv.cfg", ".venv/lib/s.py", "pkg/b.py"} {
		gittest.Write(t, dir, f, "x")
	}
	res, err := List(context.Background(), []string{dir}, Options{}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if got := rel(t, dir, res.Files); got != "a.py pkg/b.py" {
		t.Errorf("walk: %s", got)
	}
	if _, err := List(context.Background(), []string{filepath.Join(dir, "missing")}, Options{}, noErr); err == nil {
		t.Error("missing root: no error")
	}
	if _, err := List(context.Background(), []string{dir}, Options{Exclude: []string{"["}}, noErr); err == nil {
		t.Error("bad pattern: no error")
	}
}
