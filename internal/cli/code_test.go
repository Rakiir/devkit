package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/git/gittest"
)

func TestCodeTodo(t *testing.T) {
	h := newHarness(t)
	root := t.TempDir()
	main := filepath.Join(root, "main.go")
	writeTestFile(t, main, []byte("package main\n\n// TODO(ana): handle errors\nfunc main() {} // FIXME: empty\n"))
	writeTestFile(t, filepath.Join(root, "script.sh"), []byte("#!/bin/sh\n# HACK: sleep\nsleep 1\n"))
	writeTestFile(t, filepath.Join(root, "vendor", "lib.go"), []byte("// TODO: vendored\n"))
	writeTestFile(t, filepath.Join(root, "node_modules", "x.js"), []byte("// TODO: dependency\n"))

	r := h.run("code", "todo", root, "--exclude", "vendor")
	want := main + ":3:4: TODO(ana): handle errors\n" + main + ":4:19: FIXME: empty\n" +
		filepath.Join(root, "script.sh") + ":2:3: HACK: sleep\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("code=%d stdout=%q\nwant %q", r.code, r.stdout, want)
	}
	if !strings.Contains(r.stderr, "3 markers (1 FIXME, 1 HACK, 1 TODO) in 2 files") {
		t.Errorf("summary: %q", r.stderr)
	}
	if r := h.run("code", "todo", root, "--exclude", "vendor", "-q"); r.stderr != "" {
		t.Errorf("quiet should drop the summary: %q", r.stderr)
	}

	m := decodeJSON(t, h.run("code", "todo", root, "--json").stdout)
	items := m["items"].([]any)
	counts := m["counts"].(map[string]any)
	if len(items) != 4 || counts["TODO"] != float64(2) || m["files_scanned"] != float64(3) {
		t.Errorf("json: %v", m)
	}
	first := items[0].(map[string]any)
	if first["author"] != "ana" || first["line"] != float64(3) || first["text"] != "handle errors" {
		t.Errorf("first item: %v", first)
	}

	if r := h.run("code", "todo", main, "--tags", "FIXME"); strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("custom tags: %q", r.stdout)
	}

	m = decodeJSON(t, h.run("code", "todo", filepath.Join(root, "node_modules"), "--json", "--tags", "NOPE").stdout)
	if items, ok := m["items"].([]any); !ok || len(items) != 0 {
		t.Errorf("items should be an empty list: %v", m)
	}
	if r := h.run("code", "todo", filepath.Join(root, "vendor"), "--tags", "NOPE"); !strings.Contains(r.stderr, "no markers found in 1 file") {
		t.Errorf("empty summary: %q", r.stderr)
	}

	for _, args := range [][]string{{"--tags", "bad tag"}, {"--exclude", "["}} {
		if r := h.run(append([]string{"code", "todo", root}, args...)...); r.code != clierr.ExitUsage {
			t.Errorf("%v: exit %d", args, r.code)
		}
	}
	if r := h.run("code", "todo", filepath.Join(root, "missing")); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "missing") {
		t.Errorf("missing path: %d %q", r.code, r.stderr)
	}
}

func TestCodeTodoGitignore(t *testing.T) {
	root := gittest.Init(t)
	gittest.Commit(t, root, ".gitignore", "build/\n*.log\n", "ignore")
	gittest.Write(t, root, "main.go", "// TODO: tracked\n")
	gittest.Write(t, root, "build/gen.go", "// TODO: generated\n")
	gittest.Write(t, root, "debug.log", "# TODO: log\n")
	h := newHarness(t)

	r := h.run("code", "todo", root)
	if r.code != 0 || !strings.Contains(r.stdout, "tracked") || strings.Contains(r.stdout, "generated") || strings.Contains(r.stdout, "log") {
		t.Errorf("gitignore honored: %d %q %q", r.code, r.stdout, r.stderr)
	}
	r = h.run("code", "todo", root, "--no-ignore")
	if !strings.Contains(r.stdout, "generated") || !strings.Contains(r.stdout, "TODO: log") {
		t.Errorf("--no-ignore: %q", r.stdout)
	}
}

func TestCodeLicenses(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "LICENSE"), []byte("Permission is hereby granted, free of charge, to any person obtaining a copy"))
	writeTestFile(t, filepath.Join(dir, "package.json"), []byte(`{"license":"MIT","dependencies":{"a":"1","b":"1"}}`))
	writeTestFile(t, filepath.Join(dir, "node_modules", "a", "package.json"), []byte(`{"name":"a","version":"1.0.0","license":"MIT"}`))
	writeTestFile(t, filepath.Join(dir, "node_modules", "b", "package.json"), []byte(`{"name":"b","version":"2.0.0","license":"GPL-3.0-only"}`))
	writeTestFile(t, filepath.Join(dir, "go.mod"), []byte("module m\n\nrequire example.com/x v1.0.0\n"))
	h := newHarness(t)
	h.env["GOMODCACHE"] = t.TempDir()

	r := h.run("code", "licenses", dir)
	if r.code != 0 || !strings.Contains(r.stdout, "project  MIT") || !strings.Contains(r.stdout, "npm  b  2.0.0  GPL-3.0-only") {
		t.Errorf("list: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "go dependencies are declared but not installed") || !strings.Contains(r.stderr, "2 dependencies: 1 GPL-3.0-only, 1 MIT") {
		t.Errorf("stderr: %q", r.stderr)
	}
	r = h.run("code", "licenses", dir, "--deny", "gpl-*", "-q")
	if r.code != clierr.ExitGeneral || strings.Contains(r.stdout, "npm  a") || !strings.Contains(r.stdout, "denied license") {
		t.Errorf("deny: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run("code", "licenses", dir, "--allow", "MIT", "--json").stdout)
	if m["violations"] != float64(1) || len(m["packages"].([]any)) != 2 || m["not_installed"].([]any)[0] != "go" {
		t.Errorf("json: %v", m)
	}
	if r := h.run("code", "licenses", dir, "--only", "maven"); r.code != clierr.ExitUsage {
		t.Errorf("bad --only: %d", r.code)
	}
	if r := h.run("code", "licenses", dir, "--deny", "["); r.code != clierr.ExitUsage {
		t.Errorf("bad pattern: %d", r.code)
	}
	if r := h.run("code", "licenses", filepath.Join(dir, "missing")); r.code != clierr.ExitGeneral {
		t.Errorf("missing dir: %d", r.code)
	}
}
