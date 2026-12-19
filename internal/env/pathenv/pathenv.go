// Package pathenv inspects the PATH variable: its entries, the problems in
// them, and which executable a command name resolves to.
package pathenv

import (
	"os"
	"path/filepath"
	"strings"
)

// Entry statuses.
const (
	OK        = "ok"
	Missing   = "missing"
	NotDir    = "not_dir"
	Duplicate = "duplicate"
	Empty     = "empty"
)

// Entry is one PATH entry.
type Entry struct {
	Index  int    `json:"index"` // 1-based position
	Dir    string `json:"dir"`
	Status string `json:"status"`
	// DuplicateOf is the 1-based index of the first entry with the same
	// directory, for duplicates.
	DuplicateOf int `json:"duplicate_of,omitempty"`
}

// System is what Inspect and Which read from the machine.
type System struct {
	GOOS string
	Stat func(string) (os.FileInfo, error)
}

// Real returns a System backed by the file system.
func Real(goos string) System { return System{GOOS: goos, Stat: os.Stat} }

// Separator returns the PATH list separator for goos.
func Separator(goos string) string {
	if goos == "windows" {
		return ";"
	}
	return ":"
}

func key(dir, goos string) string {
	k := filepath.Clean(dir)
	if goos == "windows" {
		k = strings.ToLower(strings.TrimRight(k, `\/`))
	}
	return k
}

// Inspect splits raw (the value of PATH) and checks each entry.
func Inspect(raw string, sys System) []Entry {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, Separator(sys.GOOS))
	first := map[string]int{}
	out := make([]Entry, len(parts))
	for i, p := range parts {
		e := Entry{Index: i + 1, Dir: p, Status: OK}
		switch {
		case strings.TrimSpace(p) == "":
			e.Status = Empty
		default:
			k := key(p, sys.GOOS)
			if j, ok := first[k]; ok {
				e.Status, e.DuplicateOf = Duplicate, j
				break
			}
			first[k] = i + 1
			fi, err := sys.Stat(p)
			switch {
			case err != nil:
				e.Status = Missing
			case !fi.IsDir():
				e.Status = NotDir
			}
		}
		out[i] = e
	}
	return out
}

// Match is an executable found for a command name.
type Match struct {
	Path  string `json:"path"`
	Entry int    `json:"entry"` // 1-based index of the PATH entry
}

// Extensions returns the executable extensions tried on Windows, from
// PATHEXT, or nil elsewhere.
func Extensions(goos, pathext string) []string {
	if goos != "windows" {
		return nil
	}
	if pathext == "" {
		pathext = ".COM;.EXE;.BAT;.CMD"
	}
	var out []string
	for _, e := range strings.Split(pathext, ";") {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, strings.ToLower(e))
		}
	}
	return out
}

// Which returns every executable named name in the usable PATH entries,
// in the order the shell searches them: the first one is the one that
// runs, the others are shadowed.
func Which(name string, entries []Entry, exts []string, sys System) []Match {
	var out []Match
	candidates := []string{name}
	if len(exts) > 0 && filepath.Ext(name) == "" {
		candidates = nil
		for _, e := range exts {
			candidates = append(candidates, name+e)
		}
	}
	for _, e := range entries {
		if e.Status != OK {
			continue
		}
		for _, c := range candidates {
			p := filepath.Join(e.Dir, c)
			fi, err := sys.Stat(p)
			if err != nil || fi.IsDir() {
				continue
			}
			if sys.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
				continue
			}
			out = append(out, Match{Path: p, Entry: e.Index})
			break
		}
	}
	return out
}
