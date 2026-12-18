package large

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.bin"), 3000)
	writeFile(t, filepath.Join(root, "b.txt"), 10)
	writeFile(t, filepath.Join(root, "sub", "c.bin"), 5000)
	writeFile(t, filepath.Join(root, "sub", "d.bin"), 3000)
	writeFile(t, filepath.Join(root, "node_modules", "big.js"), 9000)
	return root
}

func noErrors(t *testing.T) func(string, error) {
	return func(path string, err error) { t.Errorf("unexpected error for %s: %v", path, err) }
}

func paths(root string, files []File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		rel, _ := filepath.Rel(root, f.Path)
		out[i] = filepath.ToSlash(rel)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFind(t *testing.T) {
	root := tree(t)
	tests := []struct {
		name string
		opts Options
		want []string
	}{
		{"all", Options{}, []string{"node_modules/big.js", "sub/c.bin", "a.bin", "sub/d.bin", "b.txt"}},
		{"top", Options{Top: 2}, []string{"node_modules/big.js", "sub/c.bin"}},
		{"min size", Options{MinSize: 3000}, []string{"node_modules/big.js", "sub/c.bin", "a.bin", "sub/d.bin"}},
		{"exclude dir", Options{Exclude: []string{"node_modules"}}, []string{"sub/c.bin", "a.bin", "sub/d.bin", "b.txt"}},
		{"exclude glob", Options{Exclude: []string{"*.bin"}}, []string{"node_modules/big.js", "b.txt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Find(context.Background(), root, tt.opts, noErrors(t))
			if err != nil {
				t.Fatal(err)
			}
			if got := paths(root, res.Files); !equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}

	res, _ := Find(context.Background(), root, Options{Top: 1, MinSize: 20}, noErrors(t))
	if res.Scanned != 5 || res.Matched != 4 || len(res.Files) != 1 {
		t.Errorf("counts: %+v", res)
	}
}

func TestFindSingleFile(t *testing.T) {
	root := tree(t)
	path := filepath.Join(root, "a.bin")
	res, err := Find(context.Background(), path, Options{}, noErrors(t))
	if err != nil || len(res.Files) != 1 || res.Files[0].Size != 3000 {
		t.Errorf("got %+v, %v", res, err)
	}
}

func TestFindErrors(t *testing.T) {
	if _, err := Find(context.Background(), filepath.Join(t.TempDir(), "missing"), Options{}, noErrors(t)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing root: %v", err)
	}
	if _, err := Find(context.Background(), t.TempDir(), Options{Exclude: []string{"["}}, noErrors(t)); err == nil {
		t.Error("expected error for a bad pattern")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Find(ctx, tree(t), Options{}, noErrors(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestFindUnreadableDir(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions not enforced")
	}
	root := tree(t)
	locked := filepath.Join(root, "sub")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	var reported []string
	res, err := Find(context.Background(), root, Options{}, func(p string, _ error) { reported = append(reported, p) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped != 1 || len(reported) != 1 || len(res.Files) != 3 {
		t.Errorf("skipped=%d reported=%v files=%v", res.Skipped, reported, res.Files)
	}
}

func TestFindSkipsSymlinks(t *testing.T) {
	root := tree(t)
	if err := os.Symlink(filepath.Join(root, "sub"), filepath.Join(root, "link")); err != nil {
		t.Skip("symlinks not available:", err)
	}
	res, _ := Find(context.Background(), root, Options{}, noErrors(t))
	if len(res.Files) != 5 {
		t.Errorf("symlinked directory was followed: %v", paths(root, res.Files))
	}
}

func TestParseSize(t *testing.T) {
	tests := map[string]int64{
		"0": 0, "500": 500, "500B": 500, "10K": 10240, "10kb": 10240, "10KiB": 10240,
		"1.5M": 1572864, "100MB": 100 << 20, "2 g": 2 << 30, "1GiB": 1 << 30, "1T": 1 << 40,
	}
	for in, want := range tests {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "MB", "-5", "10X", "10 MBs", "1.2.3", "9999E"} {
		if _, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) should fail", in)
		}
	}
}

func TestFormatSize(t *testing.T) {
	tests := map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1572864: "1.5 MiB", 5 << 30: "5.0 GiB"}
	for in, want := range tests {
		if got := FormatSize(in); got != want {
			t.Errorf("FormatSize(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFindSymlinkedRoot(t *testing.T) {
	root := tree(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	res, err := Find(context.Background(), link, Options{}, noErrors(t))
	if err != nil || len(res.Files) != 5 {
		t.Fatalf("symlinked root was not entered: %+v %v", res, err)
	}
	if want := filepath.Join(link, "node_modules", "big.js"); res.Files[0].Path != want {
		t.Errorf("path = %q, want %q", res.Files[0].Path, want)
	}
}
