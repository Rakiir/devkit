package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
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
