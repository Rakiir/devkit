package todo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	m, err := NewMatcher(nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		line string
		want *Item
	}{
		{"// TODO: add tests", &Item{Column: 4, Tag: "TODO", Text: "add tests"}},
		{"x := 1 // FIXME(alice): off by one", &Item{Column: 11, Tag: "FIXME", Author: "alice", Text: "off by one"}},
		{"# HACK work around bug", &Item{Column: 3, Tag: "HACK", Text: "work around bug"}},
		{"/* XXX: remove */", &Item{Column: 4, Tag: "XXX", Text: "remove"}},
		{"  * TODO - wrap this", &Item{Column: 5, Tag: "TODO", Text: "wrap this"}},
		{"<!-- TODO: fix layout -->", &Item{Column: 6, Tag: "TODO", Text: "fix layout"}},
		{"-- TODO", &Item{Column: 4, Tag: "TODO", Text: ""}},
		{"; TODO ini", &Item{Column: 3, Tag: "TODO", Text: "ini"}},
		{"// see the docs. TODO: later", &Item{Column: 18, Tag: "TODO", Text: "later"}},
		{"// é TODO: unicode column", &Item{Column: 6, Tag: "TODO", Text: "unicode column"}},
		{"TODO_LIST = []", nil},
		{"var todo = 1 // nothing here", nil},
		{"print('TODO')", nil},
		{"// TODOs are fine", nil},
		{"// todo lowercase", nil},
		{"MAX_TODO = 3 // limit", nil},
		{`t.Run("// TODO: in a string")`, nil},
		{"see http://example.com/TODO now", nil},
		{"run --tags TODO,FIXME", nil},
		{"// finds TODO, and more", nil},
		{"*, TODO list", nil},
		{"x = 1  # TODO(bob) tidy", &Item{Column: 10, Tag: "TODO", Author: "bob", Text: "tidy"}},
		{"//TODO:tight", &Item{Column: 3, Tag: "TODO", Text: "tight"}},
		{" *TODO: tight block", &Item{Column: 3, Tag: "TODO", Text: "tight block"}},
		{"*", nil},
		{"-- FIXME: sql", &Item{Column: 4, Tag: "FIXME", Text: "sql"}},
		{"// TODO", &Item{Column: 4, Tag: "TODO", Text: ""}},
	}
	for _, tt := range tests {
		got, ok := m.Match(tt.line)
		if tt.want == nil {
			if ok {
				t.Errorf("Match(%q) = %+v, want no match", tt.line, got)
			}
			continue
		}
		if !ok || got != *tt.want {
			t.Errorf("Match(%q) = %+v, %v; want %+v", tt.line, got, ok, *tt.want)
		}
	}
}

func TestCustomTags(t *testing.T) {
	m, err := NewMatcher([]string{"NOTE", "BUG"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Match("// TODO: x"); ok {
		t.Error("TODO should not match custom tags")
	}
	if it, ok := m.Match("// BUG: y"); !ok || it.Tag != "BUG" {
		t.Errorf("got %+v, %v", it, ok)
	}
	for _, bad := range []string{"", "a b", "TO|DO", "(x)"} {
		if _, err := NewMatcher([]string{bad}); err == nil {
			t.Errorf("tag %q should be rejected", bad)
		}
	}
}

func TestScanReader(t *testing.T) {
	m, _ := NewMatcher(nil)
	items, err := m.ScanReader(strings.NewReader("package x\n\n// TODO: one\nfunc f() {} // FIXME two\n"), "x.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Line != 3 || items[1].Line != 4 || items[1].Path != "x.go" {
		t.Errorf("got %+v", items)
	}
	if _, err := m.ScanReader(strings.NewReader("// TODO\x00binary"), "b"); !errors.Is(err, ErrBinary) {
		t.Errorf("binary: %v", err)
	}
	long := "// TODO: before\n" + strings.Repeat("a", maxLine+1) + "\n// TODO: after\n"
	items, err = m.ScanReader(strings.NewReader(long), "long")
	if err == nil || len(items) != 1 {
		t.Errorf("long line: items=%v err=%v", items, err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "main.go"), "// TODO: main\n")
	write(t, filepath.Join(root, "pkg", "a.py"), "x = 1\n# FIXME(bob): a\n# HACK: b\n")
	write(t, filepath.Join(root, "node_modules", "dep.js"), "// TODO: dependency\n")
	write(t, filepath.Join(root, ".git", "HEAD"), "# TODO: git\n")
	write(t, filepath.Join(root, "logo.png"), "\x89PNG\x00// TODO\n")
	write(t, filepath.Join(root, "gen", "z.go"), "// TODO: generated\n")

	noErr := func(p string, err error) { t.Errorf("unexpected error %s: %v", p, err) }
	res, err := Scan(context.Background(), []string{root}, Options{Exclude: []string{"gen"}}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range res.Items {
		rel, _ := filepath.Rel(root, it.Path)
		got = append(got, filepath.ToSlash(rel)+":"+it.Tag)
	}
	want := "main.go:TODO pkg/a.py:FIXME pkg/a.py:HACK"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v, want %s", got, want)
	}
	if res.FilesScanned != 2 {
		t.Errorf("FilesScanned = %d, want 2", res.FilesScanned)
	}
	c := Counts(res.Items)
	if c["TODO"] != 1 || c["FIXME"] != 1 || c["HACK"] != 1 {
		t.Errorf("Counts = %v", c)
	}

	// A file root is scanned directly.
	res, err = Scan(context.Background(), []string{filepath.Join(root, "main.go")}, Options{}, noErr)
	if err != nil || len(res.Items) != 1 {
		t.Errorf("file root: %+v %v", res, err)
	}
}

func TestScanErrors(t *testing.T) {
	noErr := func(string, error) {}
	if _, err := Scan(context.Background(), []string{filepath.Join(t.TempDir(), "missing")}, Options{}, noErr); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing root: %v", err)
	}
	if _, err := Scan(context.Background(), []string{t.TempDir()}, Options{Exclude: []string{"["}}, noErr); err == nil {
		t.Error("bad pattern should fail")
	}
	if _, err := Scan(context.Background(), []string{t.TempDir()}, Options{Tags: []string{"bad tag"}}, noErr); err == nil {
		t.Error("bad tag should fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, []string{t.TempDir()}, Options{}, noErr); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestScanUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions not enforced")
	}
	root := t.TempDir()
	path := filepath.Join(root, "secret.go")
	write(t, path, "// TODO\n")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	var reported int
	res, err := Scan(context.Background(), []string{root}, Options{}, func(string, error) { reported++ })
	if err != nil || reported != 1 || res.Skipped != 1 {
		t.Errorf("res=%+v err=%v reported=%d", res, err, reported)
	}
}
