// Package clean finds build artifacts and caches under a directory and
// removes them. A folder is only a target when its name matches a rule and
// the project file that rule needs sits beside it, so a user's own folder
// that happens to be called "build" or "target" is never touched.
package clean

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// Statuses of a target.
const (
	StatusPlanned = "planned"
	StatusRemoved = "removed"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
)

// Rule describes one kind of artifact.
type Rule struct {
	Kind  string
	Dirs  []string // folder names
	Files []string // file names
	// Marker reports whether the folder or file named name, inside parent,
	// belongs to this kind. Nil means any location.
	Marker func(parent, name string) bool
	// Flag is the option that enables the rule; empty means it is on by
	// default.
	Flag string
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func besideAny(names ...string) func(parent, name string) bool {
	return func(parent, _ string) bool {
		for _, n := range names {
			if exists(filepath.Join(parent, n)) {
				return true
			}
		}
		return false
	}
}

func besideGlob(patterns ...string) func(parent, name string) bool {
	return func(parent, _ string) bool {
		for _, p := range patterns {
			if m, _ := filepath.Glob(filepath.Join(parent, p)); len(m) > 0 {
				return true
			}
		}
		return false
	}
}

// Rules are the kinds file clean knows, in the order they are tried.
var Rules = []Rule{
	{Kind: "node", Dirs: []string{".next", ".nuxt", ".turbo", ".parcel-cache", ".svelte-kit"}, Marker: besideAny("package.json")},
	{Kind: "python", Dirs: []string{"__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox"}},
	{Kind: "rust", Dirs: []string{"target"}, Marker: besideAny("Cargo.toml")},
	{Kind: "maven", Dirs: []string{"target"}, Marker: besideAny("pom.xml")},
	{Kind: "gradle", Dirs: []string{"build", ".gradle"}, Marker: besideAny("build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts")},
	{Kind: "dotnet", Dirs: []string{"bin", "obj"}, Marker: besideGlob("*.csproj", "*.fsproj", "*.vbproj")},
	{Kind: "os", Files: []string{".DS_Store", "Thumbs.db"}},
	{Kind: "node_modules", Dirs: []string{"node_modules"}, Marker: besideAny("package.json"), Flag: "node"},
	{Kind: "venv", Dirs: []string{".venv", "venv"}, Marker: func(parent, name string) bool {
		return exists(filepath.Join(parent, name, "pyvenv.cfg"))
	}, Flag: "venv"},
	{Kind: "output", Dirs: []string{"dist", "out", "coverage"}, Marker: beside(ProjectFiles, ProjectGlobs), Flag: "all"},
}

// ProjectFiles and ProjectGlobs name the project files beside which dist,
// out and coverage folders count as build output (with --all).
var (
	ProjectFiles = []string{
		"package.json", "pyproject.toml", "setup.py", "setup.cfg", "Cargo.toml", "go.mod",
		"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts",
		"composer.json", "Gemfile", "mix.exs", "pubspec.yaml", "CMakeLists.txt", "deno.json",
	}
	ProjectGlobs = []string{"*.csproj", "*.fsproj", "*.vbproj", "*.sln"}
)

func beside(names, patterns []string) func(parent, name string) bool {
	byName, byGlob := besideAny(names...), besideGlob(patterns...)
	return func(parent, name string) bool { return byName(parent, name) || byGlob(parent, name) }
}

// DefaultKinds lists the kinds that are on without a flag.
func DefaultKinds() []string {
	var out []string
	for _, r := range Rules {
		if r.Flag == "" {
			out = append(out, r.Kind)
		}
	}
	return out
}

// Options choose what to look for.
type Options struct {
	Only    []string // default kinds to keep; empty keeps all of them
	Node    bool     // also node_modules
	Venv    bool     // also Python virtual environments
	All     bool     // also dist, out and coverage beside a project file
	Exclude []string // glob patterns on names; matches are neither removed nor entered
	// Tracked reports which paths (relative to the root, slash-separated)
	// hold files tracked by Git; nil skips that safeguard.
	Tracked func(ctx context.Context, root string) (TrackedSet, error)
}

// TrackedSet holds the Git-tracked files under a root.
type TrackedSet map[string]bool

// Contains reports whether rel is a tracked file or a folder that holds
// one.
func (t TrackedSet) Contains(rel string) bool {
	rel = filepath.ToSlash(rel)
	if t[rel] {
		return true
	}
	prefix := rel + "/"
	for f := range t {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	return false
}

// Target is one thing to remove.
type Target struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Dir    bool   `json:"-"`
	Size   int64  `json:"size"`
	Files  int    `json:"files"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// Plan is the outcome of Find.
type Plan struct {
	Root    string
	Targets []Target
	Skipped int // entries that could not be read
}

// ValidateKinds checks names given to Options.Only.
func ValidateKinds(kinds []string) error {
	valid := DefaultKinds()
	for _, k := range kinds {
		if !slices.Contains(valid, k) {
			return fmt.Errorf("unknown kind %q (use %s)", k, strings.Join(valid, ", "))
		}
	}
	return nil
}

// CheckRoot refuses roots that are too broad to clean: a filesystem root or
// the home directory itself. It returns the absolute root.
func CheckRoot(root, home string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if filepath.Dir(abs) == abs {
		return "", fmt.Errorf("refusing to clean the filesystem root %s", abs)
	}
	if home != "" {
		if h, err := filepath.Abs(home); err == nil && samePath(filepath.Clean(h), abs) {
			return "", fmt.Errorf("refusing to clean the home directory %s; name a project folder", abs)
		}
	}
	return abs, nil
}

func samePath(a, b string) bool {
	if os.PathSeparator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Find walks root and returns the targets, each measured, in path order.
// Symbolic links (and Windows junctions) are never followed and never
// targets. Unreadable entries go to onError.
func Find(ctx context.Context, root string, opts Options, onError func(path string, err error)) (Plan, error) {
	if err := fsutil.ValidatePatterns(opts.Exclude); err != nil {
		return Plan{}, err
	}
	if err := ValidateKinds(opts.Only); err != nil {
		return Plan{}, err
	}
	fi, err := os.Stat(root)
	if err != nil {
		return Plan{}, err
	}
	if !fi.IsDir() {
		return Plan{}, fmt.Errorf("%s is not a directory", root)
	}
	rules := activeRules(opts)
	nodeOn := !opts.Node && slices.ContainsFunc(rules, func(r Rule) bool { return r.Kind == "node" })
	plan := Plan{Root: root}
	walkRoot := fsutil.WalkRoot(root)
	err = filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if path == walkRoot {
				return err
			}
			plan.Skipped++
			onError(path, err)
			return nil
		}
		if path == walkRoot {
			return nil
		}
		name := d.Name()
		if fsutil.MatchAny(name, opts.Exclude) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if name == ".git" && d.IsDir() {
			return filepath.SkipDir
		}
		parent := filepath.Dir(path)
		switch {
		case d.IsDir():
			if r, ok := match(rules, parent, name, true); ok {
				plan.Targets = append(plan.Targets, Target{Path: path, Kind: r.Kind, Dir: true, Status: StatusPlanned})
				return filepath.SkipDir
			}
			if name == "node_modules" {
				// Never enter a dependency tree: its packages hold their own
				// package.json files and build folders. Its .cache folder
				// is a build cache, though.
				cache := filepath.Join(path, ".cache")
				if nodeOn && !fsutil.MatchAny(".cache", opts.Exclude) && exists(filepath.Join(parent, "package.json")) {
					if fi, err := os.Lstat(cache); err == nil && fi.IsDir() {
						plan.Targets = append(plan.Targets, Target{Path: cache, Kind: "node", Dir: true, Status: StatusPlanned})
					}
				}
				return filepath.SkipDir
			}
			if exists(filepath.Join(path, "pyvenv.cfg")) {
				return filepath.SkipDir // a virtual environment
			}
		case d.Type().IsRegular():
			if r, ok := match(rules, parent, name, false); ok {
				plan.Targets = append(plan.Targets, Target{Path: path, Kind: r.Kind, Status: StatusPlanned})
			}
		default: // a symbolic link, junction or other special file
			r, ok := match(rules, parent, name, true)
			if !ok {
				r, ok = match(rules, parent, name, false)
			}
			if ok {
				plan.Targets = append(plan.Targets, Target{Path: path, Kind: r.Kind, Status: StatusSkipped, Reason: "symbolic link or special file"})
			}
		}
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	if err := markOutside(root, plan.Targets); err != nil {
		return Plan{}, err
	}
	if opts.Tracked != nil {
		if tracked, err := opts.Tracked(ctx, root); err == nil && tracked != nil {
			for i := range plan.Targets {
				t := &plan.Targets[i]
				rel, _ := filepath.Rel(walkRoot, t.Path)
				if t.Status == StatusPlanned && tracked.Contains(rel) {
					t.Status, t.Reason = StatusSkipped, "contains files tracked by git"
				}
			}
		}
	}
	for i := range plan.Targets {
		t := &plan.Targets[i]
		if t.Status != StatusPlanned {
			continue
		}
		if ctx.Err() != nil {
			return Plan{}, ctx.Err()
		}
		t.Size, t.Files, err = fsutil.TreeSize(ctx, t.Path)
		if err != nil && ctx.Err() != nil {
			return Plan{}, ctx.Err()
		}
	}
	sort.Slice(plan.Targets, func(i, j int) bool { return plan.Targets[i].Path < plan.Targets[j].Path })
	return plan, nil
}

func activeRules(opts Options) []Rule {
	var out []Rule
	for _, r := range Rules {
		switch r.Flag {
		case "":
			if len(opts.Only) == 0 || slices.Contains(opts.Only, r.Kind) {
				out = append(out, r)
			}
		case "node":
			if opts.Node {
				out = append(out, r)
			}
		case "venv":
			if opts.Venv {
				out = append(out, r)
			}
		case "all":
			if opts.All {
				out = append(out, r)
			}
		}
	}
	return out
}

// match returns the first rule whose name and marker fit, looking at
// folder names when dir is true and file names otherwise.
func match(rules []Rule, parent, name string, dir bool) (Rule, bool) {
	for _, r := range rules {
		names := r.Files
		if dir {
			names = r.Dirs
		}
		if !slices.Contains(names, name) {
			continue
		}
		if r.Marker == nil || r.Marker(parent, name) {
			return r, true
		}
	}
	return Rule{}, false
}

// markOutside is a last line of defense: every target must lie strictly
// inside root.
func markOutside(root string, targets []Target) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	for _, t := range targets {
		abs, err := filepath.Abs(t.Path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(absRoot, abs)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return fmt.Errorf("internal error: %s is outside %s; nothing was removed", t.Path, root)
		}
	}
	return nil
}

// Remove deletes one planned target. It checks again that the path is
// still a real folder (or file) and not a link before deleting.
func Remove(t *Target) error {
	fi, err := os.Lstat(t.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // already gone
		}
		return err
	}
	if t.Dir && !fi.IsDir() || !t.Dir && !fi.Mode().IsRegular() {
		return fmt.Errorf("%s changed since it was planned; not removed", t.Path)
	}
	if t.Dir {
		return os.RemoveAll(t.Path)
	}
	return os.Remove(t.Path)
}
