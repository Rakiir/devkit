package changelog

import (
	"context"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/git/gittest"
	"github.com/Rakiir/devkit/internal/git/repo"
)

func TestParse(t *testing.T) {
	tests := []struct {
		subject, body    string
		typ, scope, subj string
		breaking         bool
	}{
		{"feat(api): add users endpoint", "", "feat", "api", "add users endpoint", false},
		{"fix: crash on empty input", "", "fix", "", "crash on empty input", false},
		{"feat!: drop Go 1.20", "", "feat", "", "drop Go 1.20", true},
		{"refactor(core)!: rename package", "", "refactor", "core", "rename package", true},
		{"Feature: dark mode", "", "feat", "", "dark mode", false},
		{"chore: bump deps", "BREAKING CHANGE: needs Node 22", "chore", "", "bump deps", true},
		{"Update README", "", Other, "", "Update README", false},
		{"wip: something", "", Other, "", "wip: something", false},
		{"Merge branch 'x'", "", Other, "", "Merge branch 'x'", false},
	}
	for _, tt := range tests {
		c := Parse(tt.subject, tt.body)
		if c.Type != tt.typ || c.Scope != tt.scope || c.Subject != tt.subj || c.Breaking != tt.breaking {
			t.Errorf("Parse(%q) = %+v", tt.subject, c)
		}
	}
}

func open(t *testing.T, dir string) *repo.Repo {
	t.Helper()
	r, err := repo.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGenerate(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Commit(t, dir, "a.txt", "a", "feat: first feature")
	gittest.Git(t, dir, "tag", "v1.0.0")
	gittest.Commit(t, dir, "b.txt", "b", "fix(parser): handle tabs")
	gittest.Commit(t, dir, "c.txt", "c", "feat(cli)!: new flags")
	gittest.Commit(t, dir, "d.txt", "d", "Tidy up")
	ctx := context.Background()
	r := open(t, dir)

	cl, err := Generate(ctx, r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if cl.From != "v1.0.0" || cl.Title != "Unreleased" || cl.Total != 3 || len(cl.Breaking) != 1 || len(cl.Sections) != 3 {
		t.Fatalf("unreleased = %+v", cl)
	}
	if cl.Sections[0].Type != "feat" || cl.Sections[1].Type != "fix" || cl.Sections[2].Type != Other {
		t.Errorf("section order: %+v", cl.Sections)
	}
	md := Markdown(cl, true)
	for _, want := range []string{"## Unreleased (2026-01-02)", "### ⚠ Breaking changes", "- **cli:** new flags (", "### Bug fixes", "- **parser:** handle tabs", "### Other changes"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}

	// Once HEAD is tagged, the changelog covers the previous tag up to it.
	gittest.Git(t, dir, "tag", "v1.1.0")
	cl, _ = Generate(ctx, r, Options{})
	if cl.From != "v1.0.0" || cl.Title != "v1.1.0" || cl.Total != 3 {
		t.Errorf("tagged = %+v", cl)
	}
	cl, _ = Generate(ctx, r, Options{To: "v1.0.0"})
	if cl.From != "" || cl.Total != 2 || cl.Title != "v1.0.0" {
		t.Errorf("first release = %+v", cl)
	}
	cl, _ = Generate(ctx, r, Options{All: true, Types: []string{"feat"}})
	if cl.Total != 2 || len(cl.Sections) != 1 {
		t.Errorf("all feats = %+v", cl)
	}
	cl, _ = Generate(ctx, r, Options{From: "HEAD~1", Title: "Next"})
	if cl.Total != 1 || cl.Title != "Next" {
		t.Errorf("from HEAD~1 = %+v", cl)
	}
	if _, err := Generate(ctx, r, Options{From: "nope"}); err == nil {
		t.Error("want error for unknown ref")
	}
	if _, err := Generate(ctx, r, Options{Types: []string{"feature"}}); err == nil {
		t.Error("want error for unknown type")
	}
}

func TestGenerateMerges(t *testing.T) {
	dir := gittest.Init(t)
	gittest.Git(t, dir, "checkout", "-q", "-b", "topic")
	gittest.Commit(t, dir, "t.txt", "t", "feat: topic work")
	gittest.Git(t, dir, "checkout", "-q", "main")
	gittest.Commit(t, dir, "m.txt", "m", "fix: main work")
	gittest.Git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge branch 'topic'", "topic")
	r := open(t, dir)
	cl, _ := Generate(context.Background(), r, Options{})
	if cl.Total != 3 { // initial, topic, main
		t.Errorf("without merges: %d", cl.Total)
	}
	cl, _ = Generate(context.Background(), r, Options{Merges: true})
	if cl.Total != 4 {
		t.Errorf("with merges: %d", cl.Total)
	}
	if md := Markdown(Changelog{Title: "x"}, false); !strings.Contains(md, "No changes.") {
		t.Errorf("empty: %q", md)
	}
}
