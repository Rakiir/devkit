// Package large finds the largest files under a directory.
package large

import (
	"container/heap"
	"context"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// Options control a search.
type Options struct {
	MinSize int64    // ignore files smaller than this many bytes
	Top     int      // keep at most this many files; 0 keeps all
	Exclude []string // glob patterns matched against file and directory names
}

// File is one regular file and its size in bytes.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Result is the outcome of Find.
type Result struct {
	Files   []File // largest first
	Scanned int    // regular files examined
	Matched int    // files at or above MinSize, before Top is applied
	Skipped int    // entries that could not be read
}

// Find walks root and returns its largest regular files. Symbolic links are
// not followed. Entries that cannot be read are passed to onError and
// skipped; only a problem with root itself is returned as an error.
func Find(ctx context.Context, root string, opts Options, onError func(path string, err error)) (Result, error) {
	if err := fsutil.ValidatePatterns(opts.Exclude); err != nil {
		return Result{}, err
	}
	if _, err := os.Lstat(root); err != nil {
		return Result{}, err
	}

	var res Result
	top := &fileHeap{}
	root = fsutil.WalkRoot(root)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if path == root {
				return err
			}
			res.Skipped++
			onError(path, err)
			return nil // WalkDir skips an unreadable directory by itself
		}
		if path != root && fsutil.MatchAny(d.Name(), opts.Exclude) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			res.Skipped++
			onError(path, err)
			return nil
		}
		res.Scanned++
		if info.Size() < opts.MinSize {
			return nil
		}
		res.Matched++
		heap.Push(top, File{Path: path, Size: info.Size()})
		if opts.Top > 0 && top.Len() > opts.Top {
			heap.Pop(top)
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	res.Files = []File(*top)
	sort.Slice(res.Files, func(i, j int) bool { return larger(res.Files[i], res.Files[j]) })
	return res, nil
}

// larger orders files by size, largest first, then by path.
func larger(a, b File) bool {
	if a.Size != b.Size {
		return a.Size > b.Size
	}
	return a.Path < b.Path
}

// fileHeap is a min-heap (smallest at the root) so the smallest of the
// current top files can be dropped cheaply.
type fileHeap []File

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return larger(h[j], h[i]) }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x any)        { *h = append(*h, x.(File)) }
func (h *fileHeap) Pop() any {
	old := *h
	f := old[len(old)-1]
	*h = old[:len(old)-1]
	return f
}

var units = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}

// FormatSize returns n bytes in binary units, such as "1.5 MiB".
func FormatSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// ParseSize parses a size such as "500", "10K", "100MB", "1.5GiB" or
// "2 g". Units are powers of 1024 whether written K, KB or KiB.
func ParseSize(s string) (int64, error) {
	t := strings.ToUpper(strings.TrimSpace(s))
	i := 0
	for i < len(t) && (t[i] >= '0' && t[i] <= '9' || t[i] == '.') {
		i++
	}
	num, unit := t[:i], strings.TrimSpace(t[i:])
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || num == "" {
		return 0, fmt.Errorf("invalid size %q (examples: 500, 10K, 100MB, 1.5GiB)", s)
	}
	unit = strings.TrimSuffix(strings.TrimSuffix(unit, "B"), "I")
	exp := 0
	if unit != "" {
		exp = strings.Index("KMGTPE", unit) + 1
		if len(unit) != 1 || exp == 0 {
			return 0, fmt.Errorf("invalid size unit in %q (use B, K, M, G, T, P or E)", s)
		}
	}
	v *= math.Pow(1024, float64(exp))
	if v >= math.MaxInt64 {
		return 0, fmt.Errorf("size %q is too large", s)
	}
	return int64(v), nil
}
