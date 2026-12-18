// Package cleanup finds local Git branches that are safe to delete
// (merged into the base branch, or optionally whose upstream is gone) and
// deletes them.
package cleanup

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/Rakiir/devkit/internal/git/repo"
)

// Statuses of a branch in a plan.
const (
	StatusPlanned = "planned"
	StatusDeleted = "deleted"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
)

// Reasons a branch is a candidate.
const (
	ReasonMerged = "merged"
	ReasonGone   = "gone"
)

// DefaultKeep are branch name patterns never deleted.
var DefaultKeep = []string{"main", "master", "develop", "dev", "trunk", "release/*"}

// Options control Find.
type Options struct {
	Base string   // branch the others are merged into; detected when empty
	Keep []string // extra glob patterns of branches never deleted
	Gone bool     // also branches whose upstream was deleted, merged or not
}

// Branch is a candidate for deletion.
type Branch struct {
	Name   string `json:"name"`
	Commit string `json:"commit"` // full hash, to restore with "git branch <name> <commit>"
	Reason string `json:"reason"` // merged or gone
	Status string `json:"status"`
	Note   string `json:"note,omitempty"` // why it was skipped or failed
}

// Plan is the outcome of Find.
type Plan struct {
	Base     string   `json:"base"`
	Current  string   `json:"current,omitempty"`
	Branches []Branch `json:"branches"`
	// GoneUnmerged counts branches whose upstream is gone but that are not
	// merged; they are candidates only with Options.Gone.
	GoneUnmerged int `json:"gone_unmerged"`
}

// BaseError means the base branch is missing or cannot be detected.
type BaseError struct{ Msg string }

func (e *BaseError) Error() string { return e.Msg }

// ValidateKeep checks the --keep patterns.
func ValidateKeep(patterns []string) error {
	for _, p := range patterns {
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("invalid pattern %q", p)
		}
	}
	return nil
}

// DetectBase returns the branch that others are merged into: the branch
// origin/HEAD points at, or the first local main, master, trunk or develop,
// or else the first of those on origin.
func DetectBase(ctx context.Context, r *repo.Repo) (string, error) {
	if out, err := r.Run(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		remote := strings.TrimSpace(out)
		local := strings.TrimPrefix(remote, "origin/")
		if refExists(ctx, r, "refs/heads/"+local) {
			return local, nil
		}
		if refExists(ctx, r, "refs/remotes/"+remote) {
			return remote, nil
		}
	} else if ctx.Err() != nil {
		return "", ctx.Err()
	}
	for _, name := range []string{"main", "master", "trunk", "develop"} {
		if refExists(ctx, r, "refs/heads/"+name) {
			return name, nil
		}
	}
	for _, name := range []string{"main", "master", "trunk", "develop"} {
		if refExists(ctx, r, "refs/remotes/origin/"+name) {
			return "origin/" + name, nil
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", &BaseError{Msg: "cannot tell which branch is the base (no origin/HEAD, and no main, master, trunk or develop); name it with --base"}
}

func refExists(ctx context.Context, r *repo.Repo, ref string) bool {
	_, err := r.Run(ctx, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// Fetch updates remote-tracking branches and prunes the deleted ones, so
// that "upstream gone" is current.
func Fetch(ctx context.Context, r *repo.Repo) error {
	_, err := r.Run(ctx, "fetch", "--all", "--prune", "--quiet")
	return err
}

type localBranch struct {
	name, hash, track, worktree string
}

// Find lists the branches that could be deleted. It changes nothing.
func Find(ctx context.Context, r *repo.Repo, opts Options) (Plan, error) {
	if err := ValidateKeep(opts.Keep); err != nil {
		return Plan{}, err
	}
	if !r.HasCommits(ctx) {
		return Plan{}, &BaseError{Msg: "the repository has no commits yet"}
	}
	base := opts.Base
	if base == "" {
		var err error
		if base, err = DetectBase(ctx, r); err != nil {
			return Plan{}, err
		}
	}
	if strings.HasPrefix(base, "-") {
		return Plan{}, &BaseError{Msg: fmt.Sprintf("invalid base branch %q", base)}
	}
	baseHash, err := r.Run(ctx, "rev-parse", "--verify", "--quiet", base+"^{commit}")
	if err != nil {
		if ctx.Err() != nil {
			return Plan{}, ctx.Err()
		}
		return Plan{}, &BaseError{Msg: fmt.Sprintf("base branch %q does not exist", base)}
	}
	baseHash = strings.TrimSpace(baseHash)

	merged, err := mergedInto(ctx, r, base)
	if err != nil {
		return Plan{}, err
	}
	branches, err := listBranches(ctx, r)
	if err != nil {
		return Plan{}, err
	}
	current, _ := r.Run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	plan := Plan{Base: base, Current: strings.TrimSpace(current), Branches: []Branch{}}
	keep := append(slices.Clone(DefaultKeep), opts.Keep...)
	baseLocal := strings.TrimPrefix(base, "refs/heads/")

	for _, b := range branches {
		if b.name == baseLocal || matchAny(b.name, keep) {
			continue
		}
		gone := b.track == "[gone]"
		var c Branch
		switch {
		case merged[b.name]:
			c = Branch{Name: b.name, Commit: b.hash, Reason: ReasonMerged, Status: StatusPlanned}
		case gone && opts.Gone:
			c = Branch{Name: b.name, Commit: b.hash, Reason: ReasonGone, Status: StatusPlanned, Note: "not merged into " + base}
		case gone:
			plan.GoneUnmerged++
			continue
		default:
			continue
		}
		switch {
		case b.name == plan.Current:
			c.Status, c.Note = StatusSkipped, "current branch"
		case b.worktree != "":
			c.Status, c.Note = StatusSkipped, "checked out in "+b.worktree
		case c.Reason == ReasonMerged && b.hash == baseHash:
			c.Status, c.Note = StatusSkipped, "no commits of its own yet; it may be new"
		}
		plan.Branches = append(plan.Branches, c)
	}
	return plan, nil
}

// mergedInto returns the local branches merged into base, or into base's
// upstream when it has one (so a stale local main still counts work merged
// on the remote).
func mergedInto(ctx context.Context, r *repo.Repo, base string) (map[string]bool, error) {
	targets := []string{base}
	if up, err := r.Run(ctx, "rev-parse", "--abbrev-ref", base+"@{upstream}"); err == nil {
		targets = append(targets, strings.TrimSpace(up))
	} else if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	merged := map[string]bool{}
	for _, t := range targets {
		names, err := r.Lines(ctx, "for-each-ref", "--merged="+t, "--format=%(refname:short)", "refs/heads")
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			merged[n] = true
		}
	}
	return merged, nil
}

func listBranches(ctx context.Context, r *repo.Repo) ([]localBranch, error) {
	lines, err := r.Lines(ctx, "for-each-ref", "--format=%(refname:short)%1f%(objectname)%1f%(upstream:track)%1f%(worktreepath)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var out []localBranch
	for _, l := range lines {
		p := strings.Split(l, "\x1f")
		if len(p) != 4 {
			continue
		}
		out = append(out, localBranch{name: p[0], hash: p[1], track: p[2], worktree: p[3]})
	}
	return out, nil
}

func matchAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

// Delete deletes one planned branch, after checking that it still points
// at the planned commit.
func Delete(ctx context.Context, r *repo.Repo, b *Branch) error {
	if b.Status != StatusPlanned {
		return errors.New("internal error: branch is not planned for deletion")
	}
	now, err := r.Run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+b.Name)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s no longer exists", b.Name)
	}
	if strings.TrimSpace(now) != b.Commit {
		return fmt.Errorf("%s moved since it was checked; not deleted", b.Name)
	}
	// update-ref with the old value is atomic: it fails if the branch moved
	// in between.
	if _, err := r.Run(ctx, "update-ref", "-d", "refs/heads/"+b.Name, b.Commit); err != nil {
		return err
	}
	// Drop the branch's upstream settings, as "git branch -d" does. There
	// may be none.
	_, _ = r.Run(ctx, "config", "--remove-section", "branch."+b.Name)
	return nil
}
