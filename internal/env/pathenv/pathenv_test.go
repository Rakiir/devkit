package pathenv

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sep := Separator(runtime.GOOS)
	raw := strings.Join([]string{a, filepath.Join(dir, "missing"), "", file, a + string(filepath.Separator), b}, sep)
	got := Inspect(raw, Real(runtime.GOOS))
	want := []string{OK, Missing, Empty, NotDir, Duplicate, OK}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Status != w || got[i].Index != i+1 {
			t.Errorf("entry %d = %+v, want %s", i, got[i], w)
		}
	}
	if got[4].DuplicateOf != 1 {
		t.Errorf("duplicate of %d", got[4].DuplicateOf)
	}
	if Inspect("", Real(runtime.GOOS)) != nil {
		t.Error("empty PATH")
	}
}

func TestInspectWindowsCase(t *testing.T) {
	sys := System{GOOS: "windows", Stat: func(string) (os.FileInfo, error) { return os.Stat(".") }}
	got := Inspect(`C:\Go\bin;c:\go\BIN\`, sys)
	if got[1].Status != Duplicate {
		t.Errorf("got %+v", got)
	}
}

func TestWhich(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix permissions")
	}
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	for _, d := range []string{a, b, c} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{filepath.Join(a, "tool"), filepath.Join(c, "tool")} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(b, "tool"), nil, 0o644); err != nil { // not executable
		t.Fatal(err)
	}
	sys := Real("linux")
	entries := Inspect(strings.Join([]string{a, b, c}, ":"), sys)
	got := Which("tool", entries, nil, sys)
	if len(got) != 2 || got[0].Entry != 1 || got[1].Entry != 3 {
		t.Errorf("got %+v", got)
	}
	if len(Which("nothing", entries, nil, sys)) != 0 {
		t.Error("found a missing tool")
	}
}

func TestExtensions(t *testing.T) {
	if Extensions("linux", ".EXE") != nil {
		t.Error("no extensions outside Windows")
	}
	if got := Extensions("windows", ".EXE; .Cmd"); len(got) != 2 || got[1] != ".cmd" {
		t.Errorf("got %v", got)
	}
	if got := Extensions("windows", ""); len(got) != 4 {
		t.Errorf("default: %v", got)
	}
}
