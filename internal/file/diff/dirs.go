package diff

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// Statuses of an entry that differs between two directories.
const (
	Added       = "added"   // only in the second directory
	Removed     = "removed" // only in the first directory
	Modified    = "modified"
	TypeChanged = "type_changed" // a file on one side, a directory or link on the other
)

// Entry is a path that differs between two directories.
type Entry struct {
	Path   string `json:"path"` // slash-separated, relative to both roots
	Status string `json:"status"`
	Dir    bool   `json:"dir"` // a directory added or removed with everything in it
}

// DirResult is the outcome of Dirs.
type DirResult struct {
	Entries []Entry
	Same    int // files present on both sides with the same content
	Skipped int // entries that could not be read
}

type kind byte

const (
	kindFile kind = iota
	kindDir
	kindOther // symbolic links and special files
)

// Dirs compares the trees under a and b. Symbolic links are compared by
// target, never followed. Entries whose name matches exclude are ignored on
// both sides.
func Dirs(ctx context.Context, a, b string, exclude []string, onError func(string, error)) (DirResult, error) {
	if err := fsutil.ValidatePatterns(exclude); err != nil {
		return DirResult{}, err
	}
	var res DirResult
	ta, err := tree(ctx, a, exclude, &res, onError)
	if err != nil {
		return DirResult{}, err
	}
	tb, err := tree(ctx, b, exclude, &res, onError)
	if err != nil {
		return DirResult{}, err
	}
	names := map[string]bool{}
	for p := range ta {
		names[p] = true
	}
	for p := range tb {
		names[p] = true
	}
	sorted := make([]string, 0, len(names))
	for p := range names {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	var gone []string // directories reported whole; their content is skipped
	for _, p := range sorted {
		if err := ctx.Err(); err != nil {
			return DirResult{}, err
		}
		if under(p, gone) {
			continue
		}
		ka, inA := ta[p]
		kb, inB := tb[p]
		switch {
		case !inB:
			res.Entries = append(res.Entries, Entry{Path: p, Status: Removed, Dir: ka == kindDir})
			if ka == kindDir {
				gone = append(gone, p)
			}
		case !inA:
			res.Entries = append(res.Entries, Entry{Path: p, Status: Added, Dir: kb == kindDir})
			if kb == kindDir {
				gone = append(gone, p)
			}
		case ka != kb:
			res.Entries = append(res.Entries, Entry{Path: p, Status: TypeChanged})
			gone = append(gone, p)
		case ka == kindFile:
			same, err := sameFile(filepath.Join(a, filepath.FromSlash(p)), filepath.Join(b, filepath.FromSlash(p)))
			switch {
			case err != nil:
				res.Skipped++
				onError(p, err)
			case same:
				res.Same++
			default:
				res.Entries = append(res.Entries, Entry{Path: p, Status: Modified})
			}
		case ka == kindOther:
			la, _ := os.Readlink(filepath.Join(a, filepath.FromSlash(p)))
			lb, _ := os.Readlink(filepath.Join(b, filepath.FromSlash(p)))
			if la != lb {
				res.Entries = append(res.Entries, Entry{Path: p, Status: Modified})
			}
		}
	}
	return res, nil
}

func under(p string, dirs []string) bool {
	for _, d := range dirs {
		if strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

func tree(ctx context.Context, root string, exclude []string, res *DirResult, onError func(string, error)) (map[string]kind, error) {
	out := map[string]kind{}
	walkRoot := fsutil.WalkRoot(root)
	err := filepath.WalkDir(walkRoot, func(p string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if p == walkRoot {
				return err
			}
			res.Skipped++
			onError(p, err)
			return nil
		}
		if p == walkRoot {
			return nil
		}
		if fsutil.MatchAny(d.Name(), exclude) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(walkRoot, p)
		if err != nil {
			return err
		}
		k := kindOther
		switch {
		case d.IsDir():
			k = kindDir
		case d.Type().IsRegular():
			k = kindFile
		}
		out[path.Clean(filepath.ToSlash(rel))] = k
		return nil
	})
	return out, err
}

// sameFile compares two files byte for byte.
func sameFile(a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	ia, err := fa.Stat()
	if err != nil {
		return false, err
	}
	ib, err := fb.Stat()
	if err != nil {
		return false, err
	}
	if ia.Size() != ib.Size() {
		return false, nil
	}
	bufA, bufB := make([]byte, 64*1024), make([]byte, 64*1024)
	for {
		na, errA := io.ReadFull(fa, bufA)
		nb, errB := io.ReadFull(fb, bufB)
		if !bytes.Equal(bufA[:na], bufB[:nb]) {
			return false, nil
		}
		doneA := errA == io.EOF || errA == io.ErrUnexpectedEOF
		doneB := errB == io.EOF || errB == io.ErrUnexpectedEOF
		switch {
		case errA != nil && !doneA:
			return false, errA
		case errB != nil && !doneB:
			return false, errB
		case doneA || doneB:
			return doneA && doneB, nil
		}
	}
}
