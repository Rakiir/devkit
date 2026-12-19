// Package size totals the size of files and directory trees.
package size

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// Entry is the total of one file or directory.
type Entry struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Files int    `json:"files"`
	Dir   bool   `json:"dir"`
}

// Result is the outcome of Measure.
type Result struct {
	Entry
	// Children holds the totals of the entries directly inside a directory,
	// largest first, when asked for.
	Children []Entry `json:"children,omitempty"`
	Skipped  int     `json:"skipped"`
}

// Options control Measure.
type Options struct {
	Children bool     // also total each entry directly inside the directory
	Exclude  []string // glob patterns matched against file and directory names
}

// Measure adds up the apparent size of the regular files under path (or of
// path itself when it is a file). Symbolic links are not followed or
// counted. Unreadable entries go to onError and are skipped.
func Measure(ctx context.Context, path string, opts Options, onError func(string, error)) (Result, error) {
	if err := fsutil.ValidatePatterns(opts.Exclude); err != nil {
		return Result{}, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return Result{}, err
	}
	res := Result{Entry: Entry{Path: path, Dir: fi.IsDir()}}
	if !fi.IsDir() {
		res.Size, res.Files = fi.Size(), 1
		return res, nil
	}
	root := fsutil.WalkRoot(path)
	children := map[string]*Entry{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if p == root {
				return err
			}
			res.Skipped++
			onError(p, err)
			return nil
		}
		if p == root {
			return nil
		}
		if fsutil.MatchAny(d.Name(), opts.Exclude) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		var child *Entry
		if opts.Children {
			rel, _ := filepath.Rel(root, p)
			top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
			child = children[top]
			if child == nil {
				child = &Entry{Path: filepath.Join(path, top), Dir: d.IsDir() && top == filepath.ToSlash(rel)}
				children[top] = child
			}
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			res.Skipped++
			onError(p, err)
			return nil
		}
		res.Size += info.Size()
		res.Files++
		if child != nil {
			child.Size += info.Size()
			child.Files++
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if opts.Children {
		res.Children = make([]Entry, 0, len(children))
		for _, c := range children {
			res.Children = append(res.Children, *c)
		}
		sort.Slice(res.Children, func(i, j int) bool {
			a, b := res.Children[i], res.Children[j]
			if a.Size != b.Size {
				return a.Size > b.Size
			}
			return a.Path < b.Path
		})
	}
	return res, nil
}
