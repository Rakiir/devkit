// Package srcfiles lists the files of a project that commands such as code
// stats and code secrets analyze. Inside a Git work tree it asks Git, so
// .gitignore rules apply; elsewhere it walks the tree.
package srcfiles

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// SkipDirs are folder names never entered when walking without Git:
// version control metadata and installed JavaScript dependencies. Folders
// holding pyvenv.cfg (Python virtual environments) are skipped too.
var SkipDirs = []string{".git", ".hg", ".svn", "node_modules"}

// Options control List.
type Options struct {
	Exclude  []string // glob patterns matched against each file and folder name
	NoIgnore bool     // walk every file, ignoring .gitignore
}

// Result is the outcome of List.
type Result struct {
	Files   []string
	Skipped int  // entries that could not be read
	UsedGit bool // at least one root was listed by Git
}

// List returns the regular files under roots (files or directories). A
// root that does not exist is an error; unreadable entries go to onError.
func List(ctx context.Context, roots []string, opts Options, onError func(path string, err error)) (Result, error) {
	if err := fsutil.ValidatePatterns(opts.Exclude); err != nil {
		return Result{}, err
	}
	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			return Result{}, err
		}
	}
	var res Result
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			res.Files = append(res.Files, p)
		}
	}
	for _, root := range roots {
		fi, _ := os.Stat(root)
		if !fi.IsDir() {
			add(root)
			continue
		}
		if !opts.NoIgnore {
			if files, ok := gitFiles(ctx, root); ok {
				res.UsedGit = true
				for _, rel := range files {
					if excluded(rel, opts.Exclude) {
						continue
					}
					p := filepath.Join(root, filepath.FromSlash(rel))
					if lfi, err := os.Lstat(p); err == nil && lfi.Mode().IsRegular() {
						add(p) // deleted files, links and submodules are left out
					}
				}
				continue
			}
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err := walk(ctx, root, opts, &res, add, onError); err != nil {
			return Result{}, err
		}
	}
	return res, nil
}

func excluded(rel string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if fsutil.MatchAny(part, patterns) {
			return true
		}
	}
	return false
}

// gitFiles lists tracked files and untracked files that are not ignored,
// relative to root and slash-separated. ok is false when git is missing or
// root is not in a work tree.
func gitFiles(ctx context.Context, root string) ([]string, bool) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, false
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, git, "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	var files []string
	for _, f := range strings.Split(out.String(), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, true
}

func walk(ctx context.Context, root string, opts Options, res *Result, add func(string), onError func(string, error)) error {
	walkRoot := fsutil.WalkRoot(root)
	return filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			res.Skipped++
			onError(path, err)
			return nil
		}
		if path == walkRoot {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if fsutil.MatchAny(name, opts.Exclude) || fsutil.MatchAny(name, SkipDirs) {
				return filepath.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(path, "pyvenv.cfg")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && !fsutil.MatchAny(name, opts.Exclude) {
			add(path)
		}
		return nil
	})
}
