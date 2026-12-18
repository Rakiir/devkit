// Package deps lists the dependencies declared in project manifests
// (go.mod, package.json, pyproject.toml, requirements.txt, Pipfile,
// Cargo.toml, composer.json, Gemfile, pom.xml and .NET project files). It
// reads the files only; it never runs a package manager or goes online.
package deps

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Kinds of dependency.
const (
	KindRuntime  = "runtime"
	KindDev      = "dev"
	KindOptional = "optional"
	KindPeer     = "peer"
	KindBuild    = "build"
	KindIndirect = "indirect"
)

// Dependency is one declared dependency.
type Dependency struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"` // as written: a version, a range, or "git: ..." / "path: ..."
	Kind    string `json:"kind"`
	Group   string `json:"group,omitempty"` // extra, dependency group or Gemfile group
}

// Manifest is a parsed project file.
type Manifest struct {
	Path         string       `json:"path"`
	Ecosystem    string       `json:"ecosystem"`
	Lockfile     string       `json:"lockfile,omitempty"` // name of the lock file beside it, if any
	Dependencies []Dependency `json:"dependencies"`
	Error        string       `json:"error,omitempty"` // set when the file could not be parsed
}

type parser struct {
	ecosystem string
	lockfiles []string
	parse     func(data []byte, name string) ([]Dependency, error)
}

var requirementsFile = regexp.MustCompile(`(?i)^(.*[-_.])?requirements([-_.].*)?\.txt$`)

func parserFor(name string) *parser {
	switch {
	case name == "go.mod":
		return &parser{"go", []string{"go.sum"}, parseGoMod}
	case name == "package.json":
		return &parser{"npm", []string{"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb"}, parsePackageJSON}
	case name == "pyproject.toml":
		return &parser{"pypi", []string{"uv.lock", "poetry.lock", "pdm.lock", "pylock.toml"}, parsePyproject}
	case name == "Pipfile":
		return &parser{"pypi", []string{"Pipfile.lock"}, parsePipfile}
	case requirementsFile.MatchString(name):
		return &parser{"pypi", nil, parseRequirements}
	case name == "Cargo.toml":
		return &parser{"cargo", []string{"Cargo.lock"}, parseCargo}
	case name == "composer.json":
		return &parser{"composer", []string{"composer.lock"}, parseComposer}
	case name == "Gemfile":
		return &parser{"rubygems", []string{"Gemfile.lock"}, parseGemfile}
	case name == "pom.xml":
		return &parser{"maven", nil, parsePom}
	case strings.HasSuffix(name, ".csproj"), strings.HasSuffix(name, ".fsproj"), strings.HasSuffix(name, ".vbproj"):
		return &parser{"nuget", []string{"packages.lock.json"}, parseMSBuild}
	}
	return nil
}

// IsManifest reports whether the file name is a manifest Parse reads.
func IsManifest(path string) bool { return parserFor(filepath.Base(path)) != nil }

// Parse reads one manifest. A file that cannot be parsed is returned with
// Error set; an error is returned only when it cannot be read.
func Parse(path string) (Manifest, error) {
	p := parserFor(filepath.Base(path))
	if p == nil {
		return Manifest{}, os.ErrInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	m := Manifest{Path: path, Ecosystem: p.ecosystem, Dependencies: []Dependency{}}
	for _, lock := range p.lockfiles {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), lock)); err == nil {
			m.Lockfile = lock
			break
		}
	}
	found, err := p.parse(data, filepath.Base(path))
	if err != nil {
		m.Error = err.Error()
		return m, nil
	}
	sort.SliceStable(found, func(i, j int) bool {
		if ki, kj := kindOrder(found[i].Kind), kindOrder(found[j].Kind); ki != kj {
			return ki < kj
		}
		return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name)
	})
	if found != nil {
		m.Dependencies = found
	}
	return m, nil
}

func kindOrder(k string) int {
	for i, o := range []string{KindRuntime, KindPeer, KindOptional, KindDev, KindBuild, KindIndirect} {
		if k == o {
			return i
		}
	}
	return 99
}

// Counts returns the number of dependencies of each kind.
func Counts(manifests []Manifest) map[string]int {
	out := map[string]int{}
	for _, m := range manifests {
		for _, d := range m.Dependencies {
			out[d.Kind]++
		}
	}
	return out
}
