package size

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", n)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeasure(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "big", "a.bin"), 3000)
	write(t, filepath.Join(dir, "big", "sub", "b.bin"), 1000)
	write(t, filepath.Join(dir, "small.txt"), 10)
	write(t, filepath.Join(dir, "skip", "c.bin"), 9999)
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(filepath.Join(dir, "big"), filepath.Join(dir, "link"))
	noErr := func(string, error) {}

	res, err := Measure(context.Background(), dir, Options{Children: true, Exclude: []string{"skip"}}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if res.Size != 4010 || res.Files != 3 || !res.Dir {
		t.Errorf("total = %+v", res.Entry)
	}
	if len(res.Children) < 3 {
		t.Fatalf("children = %+v", res.Children)
	}
	if c := res.Children[0]; filepath.Base(c.Path) != "big" || c.Size != 4000 || c.Files != 2 || !c.Dir {
		t.Errorf("first child = %+v", c)
	}
	if c := res.Children[1]; filepath.Base(c.Path) != "small.txt" || c.Dir {
		t.Errorf("second child = %+v", c)
	}
	f, _ := Measure(context.Background(), filepath.Join(dir, "small.txt"), Options{Children: true}, noErr)
	if f.Size != 10 || f.Files != 1 || f.Dir || f.Children != nil {
		t.Errorf("file = %+v", f)
	}
	if _, err := Measure(context.Background(), filepath.Join(dir, "missing"), Options{}, noErr); err == nil {
		t.Error("want error for a missing path")
	}
	if _, err := Measure(context.Background(), dir, Options{Exclude: []string{"["}}, noErr); err == nil {
		t.Error("want error for a bad pattern")
	}
}
