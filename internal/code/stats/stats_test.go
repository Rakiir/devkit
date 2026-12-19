package stats

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lang(t *testing.T, file string) *Language {
	t.Helper()
	l := Detect(file)
	if l == nil {
		t.Fatalf("no language for %s", file)
	}
	return l
}

func TestCountReader(t *testing.T) {
	tests := []struct {
		file, src string
		want      Counts
	}{
		{"a.go", "package a\n\n// doc\nfunc f() {} // trailing\n/* block\n   still */\nvar x = 1 /* inline */ + 2\n", Counts{Files: 1, Code: 3, Comment: 3, Blank: 1, Lines: 7}},
		{"a.py", "#!/usr/bin/env python\nimport os\n\n  # indented\nx = 1  # note\n", Counts{Files: 1, Code: 2, Comment: 2, Blank: 1, Lines: 5}},
		{"a.lua", "--[[ long\ncomment ]]\nlocal x = 1 -- c\n-- line\n", Counts{Files: 1, Code: 1, Comment: 3, Lines: 4}},
		{"a.html", "<!-- a -->\n<p>x</p><!-- b\n-->\r\n", Counts{Files: 1, Code: 1, Comment: 2, Lines: 3}},
		{"a.css", "/* a */ body {}\n", Counts{Files: 1, Code: 1, Lines: 1}},
		{"Makefile", "all:\n\t# recipe comment\n", Counts{Files: 1, Code: 1, Comment: 1, Lines: 2}},
		{"no-newline.rs", "fn main() {}", Counts{Files: 1, Code: 1, Lines: 1}},
	}
	for _, tt := range tests {
		got, err := CountReader(strings.NewReader(tt.src), lang(t, tt.file))
		if err != nil || got != tt.want {
			t.Errorf("%s: got %+v, %v; want %+v", tt.file, got, err, tt.want)
		}
	}
	if _, err := CountReader(strings.NewReader("a\x00b"), lang(t, "x.go")); err != errBinary {
		t.Errorf("binary: %v", err)
	}
}

func TestDetect(t *testing.T) {
	for file, want := range map[string]string{
		"main.go": "Go", "App.TSX": "TypeScript", "Dockerfile": "Dockerfile", "src/CMakeLists.txt": "CMake",
		"Gemfile": "Ruby", "x.yml": "YAML", "build.gradle": "Groovy",
	} {
		if l := Detect(file); l == nil || l.Name != want {
			t.Errorf("Detect(%s) = %v, want %s", file, l, want)
		}
	}
	for _, file := range []string{"package-lock.json", "go.sum", "app.min.js", "README", "photo.png"} {
		if l := Detect(file); l != nil {
			t.Errorf("Detect(%s) = %s, want none", file, l.Name)
		}
	}
}

func TestCount(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a.go": "package a\n\n// c\n", "b.go": "package b\n", "c.py": "x = 1\n",
		"logo.png": "\x89PNG", "bin.go": "\x00\x01", "notes": "text\n",
	}
	var paths []string
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	paths = append(paths, filepath.Join(dir, "missing.go"))
	var errs int
	res, err := Count(context.Background(), paths, func(string, error) { errs++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Languages) != 2 || res.Languages[0].Language != "Go" || res.Languages[0].Files != 2 || res.Languages[0].Code != 2 {
		t.Errorf("languages: %+v", res.Languages)
	}
	want := Counts{Files: 3, Code: 3, Comment: 1, Blank: 1, Lines: 5}
	if res.Total != want || res.Unrecognized != 3 || res.Skipped != 1 || errs != 1 {
		t.Errorf("result: %+v", res)
	}
}
