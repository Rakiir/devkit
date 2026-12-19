// Package dupes finds files with identical content.
package dupes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// SkipDirs are never entered: version control metadata.
var SkipDirs = []string{".git", ".hg", ".svn"}

// headLen is how much of each file is hashed first, so that files of the
// same size but different content are usually told apart cheaply.
const headLen = 64 * 1024

// Group is a set of files with the same content.
type Group struct {
	Size   int64    `json:"size"`
	Hash   string   `json:"sha256"`
	Paths  []string `json:"paths"`
	Wasted int64    `json:"wasted"` // size times the number of extra copies
}

// Result is the outcome of Find.
type Result struct {
	Groups     []Group
	Scanned    int   // regular files examined
	Duplicates int   // extra copies across all groups
	Wasted     int64 // bytes taken by extra copies
	Skipped    int   // entries that could not be read
}

// Options control Find.
type Options struct {
	MinSize int64    // ignore smaller files; empty files are always ignored
	Exclude []string // glob patterns matched against file and directory names
}

type file struct {
	path string
	info fs.FileInfo
}

// Find walks roots and groups regular files with identical content, largest
// waste first. Symbolic links are not followed, and hard links to one file
// count as that file once. Unreadable entries go to onError.
func Find(ctx context.Context, roots []string, opts Options, onError func(string, error)) (Result, error) {
	if err := fsutil.ValidatePatterns(opts.Exclude); err != nil {
		return Result{}, err
	}
	for _, r := range roots {
		if _, err := os.Stat(r); err != nil {
			return Result{}, err
		}
	}
	minSize := max(opts.MinSize, 1)
	var res Result
	bySize := map[int64][]file{}
	seen := map[string]bool{}
	for _, root := range roots {
		walkRoot := fsutil.WalkRoot(root)
		err := filepath.WalkDir(walkRoot, func(p string, d fs.DirEntry, err error) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if err != nil {
				res.Skipped++
				onError(p, err)
				return nil
			}
			if p != walkRoot && (fsutil.MatchAny(d.Name(), opts.Exclude) || d.IsDir() && fsutil.MatchAny(d.Name(), SkipDirs)) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			clean := filepath.Clean(p)
			if seen[clean] { // overlapping roots
				return nil
			}
			seen[clean] = true
			info, err := d.Info()
			if err != nil {
				res.Skipped++
				onError(p, err)
				return nil
			}
			res.Scanned++
			if info.Size() >= minSize {
				bySize[info.Size()] = append(bySize[info.Size()], file{path: p, info: info})
			}
			return nil
		})
		if err != nil {
			return Result{}, err
		}
	}

	for size, files := range bySize {
		files = dropHardLinks(files)
		if len(files) < 2 {
			continue
		}
		n := int64(-1) // small files are hashed whole at once
		if size > headLen {
			n = headLen
		}
		for key, candidates := range groupBy(ctx, files, n, &res, onError) {
			full := map[string][]file{key: candidates}
			if n >= 0 {
				full = groupBy(ctx, candidates, -1, &res, onError)
			}
			for hash, g := range full {
				res.Groups = append(res.Groups, newGroup(size, hash, g))
			}
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
	}
	sort.Slice(res.Groups, func(i, j int) bool {
		a, b := res.Groups[i], res.Groups[j]
		if a.Wasted != b.Wasted {
			return a.Wasted > b.Wasted
		}
		return a.Paths[0] < b.Paths[0]
	})
	for _, g := range res.Groups {
		res.Duplicates += len(g.Paths) - 1
		res.Wasted += g.Wasted
	}
	return res, nil
}

func newGroup(size int64, hash string, files []file) Group {
	g := Group{Size: size, Hash: hash, Wasted: size * int64(len(files)-1)}
	for _, f := range files {
		g.Paths = append(g.Paths, f.path)
	}
	sort.Strings(g.Paths)
	return g
}

// dropHardLinks keeps one path per underlying file.
func dropHardLinks(files []file) []file {
	var out []file
	for _, f := range files {
		dup := false
		for _, o := range out {
			if os.SameFile(f.info, o.info) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, f)
		}
	}
	return out
}

// groupBy hashes the first n bytes of each file (all when n < 0) and returns
// the groups of two or more files with the same hash.
func groupBy(ctx context.Context, files []file, n int64, res *Result, onError func(string, error)) map[string][]file {
	groups := map[string][]file{}
	for _, f := range files {
		if ctx.Err() != nil {
			return nil
		}
		h, err := hashFile(f.path, n)
		if err != nil {
			res.Skipped++
			onError(f.path, err)
			continue
		}
		groups[h] = append(groups[h], f)
	}
	for h, g := range groups {
		if len(g) < 2 {
			delete(groups, h)
		}
	}
	return groups
}

func hashFile(path string, n int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var r io.Reader = f
	if n >= 0 {
		r = io.LimitReader(f, n)
	}
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
