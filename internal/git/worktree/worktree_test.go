package worktree

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rakiir/devkit/internal/git/gittest"
	"github.com/Rakiir/devkit/internal/git/repo"
)

func TestParse(t *testing.T) {
	out := `worktree /src/app
HEAD 1111111111111111111111111111111111111111
branch refs/heads/main

worktree /src/app-feature
HEAD 2222222222222222222222222222222222222222
branch refs/heads/feature/x
locked on a USB drive

worktree /tmp/gone
HEAD 3333333333333333333333333333333333333333
detached
prunable gitdir file points to non-existent location
`
	list := Parse(out)
	if len(list) != 3 {
		t.Fatalf("got %d", len(list))
	}
	if !list[0].Main || list[0].Branch != "main" || list[1].Main {
		t.Errorf("main: %+v", list[:2])
	}
	if list[1].Branch != "feature/x" || !list[1].Locked || list[1].LockReason != "on a USB drive" {
		t.Errorf("locked: %+v", list[1])
	}
	if !list[2].Detached || !list[2].Prunable || list[2].Branch != "" {
		t.Errorf("prunable: %+v", list[2])
	}
}

func TestListAndPrune(t *testing.T) {
	dir := gittest.Init(t)
	base := t.TempDir()
	feature := filepath.Join(base, "feature")
	gone := filepath.Join(base, "gone")
	gittest.Git(t, dir, "worktree", "add", "-q", "-b", "feature", feature)
	gittest.Git(t, dir, "worktree", "add", "-q", "--detach", gone)
	gittest.Write(t, feature, "new.txt", "x")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r, err := repo.Open(ctx, feature)
	if err != nil {
		t.Fatal(err)
	}
	list, err := List(ctx, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("got %+v", list)
	}
	if !list[0].Main || list[0].Changes == nil || *list[0].Changes != 0 || list[0].Current {
		t.Errorf("main: %+v", list[0])
	}
	if list[1].Branch != "feature" || !list[1].Current || list[1].Changes == nil || *list[1].Changes != 1 {
		t.Errorf("feature: %+v", list[1])
	}
	if !list[2].Prunable || list[2].Changes != nil {
		t.Errorf("gone: %+v", list[2])
	}

	if err := Prune(ctx, r); err != nil {
		t.Fatal(err)
	}
	list, _ = List(ctx, r, false)
	if len(list) != 2 || list[0].Changes != nil {
		t.Errorf("after prune: %+v", list)
	}
	if _, err := os.Stat(feature); err != nil {
		t.Error("prune removed a live work tree")
	}
}
