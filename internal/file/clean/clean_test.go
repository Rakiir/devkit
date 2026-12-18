package clean

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mk(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f))
		if strings.HasSuffix(f, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func rels(t *testing.T, root string, targets []Target, status string) []string {
	t.Helper()
	var out []string
	for _, tg := range targets {
		if tg.Status != status {
			continue
		}
		r, err := filepath.Rel(root, tg.Path)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, tg.Kind+":"+filepath.ToSlash(r))
	}
	return out
}

func noErr(string, error) {}

func fixture(t *testing.T) string {
	root := t.TempDir()
	mk(t, root,
		"web/package.json", "web/.next/cache/a.js", "web/node_modules/left-pad/index.js",
		"web/node_modules/left-pad/package.json", "web/node_modules/left-pad/build/x.js",
		"web/node_modules/.cache/babel/b.json",
		"api/pyproject.toml", "api/pkg/__pycache__/m.pyc", "api/.pytest_cache/v",
		"api/.venv/pyvenv.cfg", "api/.venv/lib/site/__pycache__/s.pyc",
		"rs/Cargo.toml", "rs/target/debug/app",
		"mvn/pom.xml", "mvn/target/classes/A.class",
		"gr/build.gradle.kts", "gr/build/out.jar", "gr/.gradle/cache",
		"net/app.csproj", "net/bin/Debug/app.dll", "net/obj/x",
		"docs/build/index.html", // no marker: user's own folder
		"mine/target/keep.txt",  // no marker
		"mine/bin/tool",         // no marker
		".DS_Store", "photos/Thumbs.db",
		".git/objects/__pycache__/x", // never entered
	)
	return root
}

func TestFindDefaults(t *testing.T) {
	root := fixture(t)
	plan, err := Find(context.Background(), root, Options{}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(rels(t, root, plan.Targets, StatusPlanned), " ")
	want := "os:.DS_Store python:api/.pytest_cache python:api/pkg/__pycache__ gradle:gr/.gradle gradle:gr/build " +
		"maven:mvn/target dotnet:net/bin dotnet:net/obj os:photos/Thumbs.db rust:rs/target node:web/.next node:web/node_modules/.cache"
	if got != want {
		t.Errorf("targets:\n got %s\nwant %s", got, want)
	}
	for _, tg := range plan.Targets {
		if tg.Path == filepath.Join(root, "rs", "target") && (tg.Size != 5 || tg.Files != 1) {
			t.Errorf("size: %+v", tg)
		}
	}
}

func TestFindFlagsAndFilters(t *testing.T) {
	root := fixture(t)
	plan, err := Find(context.Background(), root, Options{Only: []string{"python"}, Node: true, Venv: true, Exclude: []string{"pkg"}}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(rels(t, root, plan.Targets, StatusPlanned), " ")
	if got != "python:api/.pytest_cache venv:api/.venv node_modules:web/node_modules" {
		t.Errorf("got %s", got)
	}
	if err := ValidateKinds([]string{"cobol"}); err == nil {
		t.Error("unknown kind accepted")
	}
	if _, err := Find(context.Background(), root, Options{Only: []string{"node_modules"}}, noErr); err == nil {
		t.Error("node_modules is a flag, not a kind for --only")
	}
}

func TestFindSkipsLinksAndTracked(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	mk(t, outside, "precious/data.txt")
	mk(t, root, "rs/Cargo.toml", "gr/build.gradle", "gr/build/committed.txt", "gr/.gradle/x")
	if err := os.Symlink(filepath.Join(outside, "precious"), filepath.Join(root, "rs", "target")); err != nil {
		t.Skip("symlinks not available:", err)
	}
	tracked := func(context.Context, string) (TrackedSet, error) {
		return TrackedSet{"gr/build/committed.txt": true}, nil
	}
	plan, err := Find(context.Background(), root, Options{Tracked: tracked}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	skipped := strings.Join(rels(t, root, plan.Targets, StatusSkipped), " ")
	if skipped != "gradle:gr/build rust:rs/target" {
		t.Errorf("skipped: %s", skipped)
	}
	if planned := strings.Join(rels(t, root, plan.Targets, StatusPlanned), " "); planned != "gradle:gr/.gradle" {
		t.Errorf("planned: %s", planned)
	}
	for _, tg := range plan.Targets {
		if tg.Status == StatusPlanned {
			if err := Remove(&tg); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "precious", "data.txt")); err != nil {
		t.Errorf("file behind a link was touched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "gr", "build", "committed.txt")); err != nil {
		t.Errorf("tracked file removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "gr", ".gradle")); !os.IsNotExist(err) {
		t.Errorf(".gradle not removed: %v", err)
	}
}

func TestRemoveRefusesChangedTarget(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "f.txt")
	tg := Target{Path: filepath.Join(root, "f.txt"), Dir: true}
	if err := Remove(&tg); err == nil {
		t.Error("file planned as folder should be refused")
	}
	tg = Target{Path: filepath.Join(root, "gone"), Dir: true}
	if err := Remove(&tg); err != nil {
		t.Errorf("missing target: %v", err)
	}
}

func TestRemoveReadOnly(t *testing.T) {
	root := t.TempDir()
	mk(t, root, "Cargo.toml", "target/ro.txt")
	ro := filepath.Join(root, "target", "ro.txt")
	if err := os.Chmod(ro, 0o444); err != nil {
		t.Fatal(err)
	}
	tg := Target{Path: filepath.Join(root, "target"), Dir: true}
	if err := Remove(&tg); err != nil {
		t.Errorf("read-only file: %v", err)
	}
}

func TestCheckRoot(t *testing.T) {
	home := t.TempDir()
	if _, err := CheckRoot(home, home); err == nil {
		t.Error("home accepted")
	}
	vol := "/"
	if runtime.GOOS == "windows" {
		vol = `C:\`
	}
	if _, err := CheckRoot(vol, home); err == nil {
		t.Error("filesystem root accepted")
	}
	sub := filepath.Join(home, "proj")
	if got, err := CheckRoot(sub, home); err != nil || got != sub {
		t.Errorf("project: %q %v", got, err)
	}
}

func TestMarkOutside(t *testing.T) {
	root := t.TempDir()
	if err := markOutside(root, []Target{{Path: filepath.Dir(root)}}); err == nil {
		t.Error("outside target accepted")
	}
	if err := markOutside(root, []Target{{Path: root}}); err == nil {
		t.Error("root itself accepted")
	}
	if err := markOutside(root, []Target{{Path: filepath.Join(root, "a")}}); err != nil {
		t.Error(err)
	}
}

func TestGitTracked(t *testing.T) {
	set, err := GitTracked(context.Background(), t.TempDir())
	if err != nil || set != nil {
		t.Errorf("outside a repository: %v %v", set, err)
	}
	if !(TrackedSet{"a/b/c.txt": true}).Contains("a/b") || (TrackedSet{"a/bc": true}).Contains("a/b") {
		t.Error("Contains")
	}
}

func TestFindAll(t *testing.T) {
	root := t.TempDir()
	mk(t, root,
		"web/package.json", "web/dist/app.js", "web/coverage/lcov.info", "web/out/index.html",
		"lib/pyproject.toml", "lib/dist/lib.whl",
		"net/app.csproj", "net/out/app.dll",
		"site/dist/index.html", // no project file beside it
		"web/node_modules/x/package.json", "web/node_modules/x/dist/x.js",
	)
	plan, err := Find(context.Background(), root, Options{}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	if got := rels(t, root, plan.Targets, StatusPlanned); len(got) != 0 {
		t.Errorf("without --all: %v", got)
	}
	plan, err = Find(context.Background(), root, Options{All: true, Only: []string{"python"}}, noErr)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(rels(t, root, plan.Targets, StatusPlanned), " ")
	want := "output:lib/dist output:net/out output:web/coverage output:web/dist output:web/out"
	if got != want {
		t.Errorf("--all:\n got %s\nwant %s", got, want)
	}
}
