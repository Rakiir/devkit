// Package worktree lists a repository's linked work trees with their state,
// and prunes the records of work trees whose folder is gone.
package worktree

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Rakiir/devkit/internal/git/repo"
)

// Worktree is one work tree of a repository.
type Worktree struct {
	Path     string `json:"path"`
	Head     string `json:"head"`
	Branch   string `json:"branch"` // empty when detached or bare
	Main     bool   `json:"main"`
	Current  bool   `json:"current"` // contains the directory the command ran in
	Detached bool   `json:"detached"`
	Bare     bool   `json:"bare"`
	Locked   bool   `json:"locked"`
	// LockReason and PruneReason are git's explanations, when it gives one.
	LockReason  string `json:"lock_reason,omitempty"`
	Prunable    bool   `json:"prunable"`
	PruneReason string `json:"prune_reason,omitempty"`
	// Changes counts changed and untracked files; nil when not checked.
	Changes *int `json:"changes"`
}

// Parse reads "git worktree list --porcelain".
func Parse(out string) []Worktree {
	var (
		list []Worktree
		cur  *Worktree
	)
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			list = append(list, Worktree{Path: filepath.FromSlash(value)})
			cur = &list[len(list)-1]
		case "HEAD":
			if cur != nil {
				cur.Head = value
			}
		case "branch":
			if cur != nil {
				cur.Branch = strings.TrimPrefix(value, "refs/heads/")
			}
		case "detached":
			if cur != nil {
				cur.Detached = true
			}
		case "bare":
			if cur != nil {
				cur.Bare = true
			}
		case "locked":
			if cur != nil {
				cur.Locked, cur.LockReason = true, value
			}
		case "prunable":
			if cur != nil {
				cur.Prunable, cur.PruneReason = true, value
			}
		}
	}
	if len(list) > 0 {
		list[0].Main = true
	}
	return list
}

// List returns the work trees of r. With changes, each work tree that
// exists is asked for its status. cwd marks the current work tree.
func List(ctx context.Context, r *repo.Repo, changes bool) ([]Worktree, error) {
	out, err := r.Run(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	list := Parse(out)
	root := canonical(r.Root)
	for i := range list {
		w := &list[i]
		if canonical(w.Path) == root {
			w.Current = true
		}
		if _, err := os.Stat(w.Path); err != nil && !w.Bare {
			// Older git versions do not report "prunable".
			if !w.Prunable {
				w.Prunable, w.PruneReason = true, "gitdir file points to non-existent location"
			}
			continue
		}
		if changes && !w.Bare {
			if n, ok := countChanges(ctx, w.Path); ok {
				w.Changes = &n
			}
		}
	}
	return list, nil
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Clean(p)
}

func countChanges(ctx context.Context, dir string) (int, bool) {
	wr, err := repo.Open(ctx, dir)
	if err != nil {
		return 0, false
	}
	lines, err := wr.Lines(ctx, "status", "--porcelain")
	if err != nil {
		return 0, false
	}
	return len(lines), true
}

// Prune removes git's records of work trees whose folder no longer exists.
// Locked work trees are kept. The work tree folders themselves are never
// touched.
func Prune(ctx context.Context, r *repo.Repo) error {
	_, err := r.Run(ctx, "worktree", "prune")
	return err
}
