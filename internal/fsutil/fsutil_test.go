package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWalkRoot(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := WalkRoot(dir); got != dir {
		t.Errorf("plain dir: %q", got)
	}
	if got := WalkRoot(filepath.Join(dir, "missing")); got != filepath.Join(dir, "missing") {
		t.Errorf("missing: %q", got)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	if got := WalkRoot(link); got != link+string(filepath.Separator) {
		t.Errorf("dir link: %q", got)
	}
	fileLink := filepath.Join(t.TempDir(), "flink")
	if err := os.Symlink(file, fileLink); err != nil {
		t.Fatal(err)
	}
	if got := WalkRoot(fileLink); got != fileLink {
		t.Errorf("file link: %q", got)
	}
}

func TestPatterns(t *testing.T) {
	if err := ValidatePatterns([]string{"*.go", "node_modules"}); err != nil {
		t.Error(err)
	}
	if err := ValidatePatterns([]string{"["}); err == nil {
		t.Error("expected error")
	}
	if !MatchAny("a.min.js", []string{"x", "*.min.js"}) || MatchAny("a.js", []string{"*.min.js"}) || MatchAny("a", nil) {
		t.Error("MatchAny is wrong")
	}
}
