// Package backup saves a Git repository to a single bundle file (every
// branch, tag and stash), plus a patch of uncommitted changes when there
// are any. It never overwrites an existing file.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Rakiir/devkit/internal/git/repo"
)

// ErrNoCommits is returned for a repository without commits.
var ErrNoCommits = errors.New("nothing to back up: the repository has no commits yet")

// ExistsError means the target file already exists.
type ExistsError struct{ Path string }

func (e *ExistsError) Error() string {
	return fmt.Sprintf("%s already exists; not overwritten", e.Path)
}

// Options control Create.
type Options struct {
	// Output is the bundle file, or an existing directory to put it in.
	// Empty means the folder that contains the repository.
	Output  string
	Now     time.Time // names the file
	NoPatch bool      // skip the patch of uncommitted changes
}

// Result describes a backup.
type Result struct {
	Bundle    string `json:"bundle"`
	Size      int64  `json:"size"`
	Refs      int    `json:"refs"`
	Head      string `json:"head"`
	Patch     string `json:"patch,omitempty"`
	PatchSize int64  `json:"patch_size,omitempty"`
	// Untracked counts files that are neither committed nor ignored; they
	// are not in the backup.
	Untracked int `json:"untracked"`
}

// Target returns the bundle path for opts.
func Target(r *repo.Repo, opts Options) (string, error) {
	name := filepath.Base(r.Root) + "-" + opts.Now.Format("20060102-150405") + ".bundle"
	if opts.Output == "" {
		return filepath.Abs(filepath.Join(filepath.Dir(r.Root), name))
	}
	if fi, err := os.Stat(opts.Output); err == nil && fi.IsDir() {
		return filepath.Abs(filepath.Join(opts.Output, name))
	}
	return filepath.Abs(opts.Output)
}

// Create writes the backup.
func Create(ctx context.Context, r *repo.Repo, opts Options) (Result, error) {
	if !r.HasCommits(ctx) {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, ErrNoCommits
	}
	bundle, err := Target(r, opts)
	if err != nil {
		return Result{}, err
	}
	if _, err := os.Lstat(bundle); err == nil {
		return Result{}, &ExistsError{Path: bundle}
	}
	if fi, err := os.Stat(filepath.Dir(bundle)); err != nil {
		return Result{}, err
	} else if !fi.IsDir() {
		return Result{}, fmt.Errorf("%s is not a directory", filepath.Dir(bundle))
	}
	patch := strings.TrimSuffix(bundle, ".bundle") + ".patch"
	res := Result{Bundle: bundle}

	head, err := r.Run(ctx, "rev-parse", "--short", "HEAD")
	if err != nil {
		return Result{}, err
	}
	res.Head = strings.TrimSpace(head)

	// Write next to the target under a temporary name, verify, then move
	// into place without replacing anything.
	tmp := filepath.Join(filepath.Dir(bundle), "."+filepath.Base(bundle)+".tmp-"+strconv.Itoa(os.Getpid()))
	defer os.Remove(tmp)
	if _, err := r.Run(ctx, "bundle", "create", "--quiet", tmp, "--all"); err != nil {
		return Result{}, err
	}
	if _, err := r.Run(ctx, "bundle", "verify", "--quiet", tmp); err != nil {
		return Result{}, fmt.Errorf("the bundle failed verification: %w", err)
	}
	heads, err := r.Lines(ctx, "bundle", "list-heads", tmp)
	if err != nil {
		return Result{}, err
	}
	res.Refs = len(heads)
	if err := place(tmp, bundle); err != nil {
		return Result{}, err
	}
	if fi, err := os.Stat(bundle); err == nil {
		res.Size = fi.Size()
	}

	if !opts.NoPatch {
		diff, err := r.Run(ctx, "diff", "HEAD", "--binary", "--no-color", "--no-ext-diff")
		if err != nil {
			return res, err
		}
		if diff != "" {
			if err := writeNew(patch, []byte(diff)); err != nil {
				return res, err
			}
			res.Patch, res.PatchSize = patch, int64(len(diff))
		}
	}
	untracked, err := r.Run(ctx, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return res, err
	}
	res.Untracked = strings.Count(untracked, "\x00")
	return res, nil
}

// place moves tmp to final, failing if final exists.
func place(tmp, final string) error {
	err := os.Link(tmp, final)
	switch {
	case err == nil:
		return os.Remove(tmp)
	case errors.Is(err, fs.ErrExist):
		return &ExistsError{Path: final}
	}
	// Hard links are not supported here (some network or FAT drives).
	if _, err := os.Lstat(final); err == nil {
		return &ExistsError{Path: final}
	}
	return os.Rename(tmp, final)
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return &ExistsError{Path: path}
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
