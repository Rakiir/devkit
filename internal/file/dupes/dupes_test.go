package dupes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("a", headLen+10)
	bigOther := strings.Repeat("a", headLen) + strings.Repeat("b", 10) // same size, same head
	write(t, filepath.Join(dir, "one.txt"), "hello")
	write(t, filepath.Join(dir, "sub", "two.txt"), "hello")
	write(t, filepath.Join(dir, "sub", "three.txt"), "hello")
	write(t, filepath.Join(dir, "diff.txt"), "world")
	write(t, filepath.Join(dir, "big1"), big)
	write(t, filepath.Join(dir, "big2"), big)
	write(t, filepath.Join(dir, "big3"), bigOther)
	write(t, filepath.Join(dir, "empty1"), "")
	write(t, filepath.Join(dir, "empty2"), "")
	write(t, filepath.Join(dir, ".git", "x"), "hello")
	write(t, filepath.Join(dir, "ignored", "x"), "hello")
	if err := os.Link(filepath.Join(dir, "diff.txt"), filepath.Join(dir, "hardlink.txt")); err != nil {
		t.Log("no hard links:", err)
	}
	noErr := func(string, error) {}

	res, err := Find(context.Background(), []string{dir, filepath.Join(dir, "sub")}, Options{Exclude: []string{"ignored"}}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Groups) != 2 {
		t.Fatalf("groups = %+v", res.Groups)
	}
	if g := res.Groups[0]; len(g.Paths) != 2 || g.Size != int64(len(big)) || g.Wasted != g.Size || len(g.Hash) != 64 {
		t.Errorf("big group = %+v", g)
	}
	if g := res.Groups[1]; len(g.Paths) != 3 || g.Wasted != 10 || len(g.Hash) != 64 {
		t.Errorf("hello group = %+v", g)
	}
	if res.Duplicates != 3 || res.Wasted != int64(len(big))+10 {
		t.Errorf("totals = %d, %d", res.Duplicates, res.Wasted)
	}

	res, _ = Find(context.Background(), []string{dir}, Options{MinSize: 100}, noErr)
	if len(res.Groups) != 1 {
		t.Errorf("min size: %+v", res.Groups)
	}
	if _, err := Find(context.Background(), []string{filepath.Join(dir, "nope")}, Options{}, noErr); err == nil {
		t.Error("want error for a missing root")
	}
}
