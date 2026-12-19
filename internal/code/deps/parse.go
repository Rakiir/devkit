package deps

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// --- go.mod ---

func parseGoMod(data []byte, _ string) ([]Dependency, error) {
	var out []Dependency
	inBlock := false
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		code, comment, _ := strings.Cut(line, "//")
		code = strings.TrimSpace(code)
		switch {
		case code == "require (":
			inBlock = true
			continue
		case inBlock && code == ")":
			inBlock = false
			continue
		case strings.HasPrefix(code, "require "):
			code = strings.TrimSpace(strings.TrimPrefix(code, "require"))
		case !inBlock:
			continue
		}
		f := strings.Fields(code)
		if len(f) < 2 {
			continue
		}
		kind := KindRuntime
		if strings.TrimSpace(comment) == "indirect" || strings.HasPrefix(strings.TrimSpace(comment), "indirect;") {
			kind = KindIndirect
		}
		out = append(out, Dependency{Name: strings.Trim(f[0], `"`), Version: f[1], Kind: kind})
	}
	return out, sc.Err()
}

// --- package.json and composer.json ---

func parsePackageJSON(data []byte, _ string) ([]Dependency, error) {
	var pkg map[string]json.RawMessage
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	var out []Dependency
	for field, kind := range map[string]string{
		"dependencies": KindRuntime, "devDependencies": KindDev,
		"peerDependencies": KindPeer, "optionalDependencies": KindOptional,
	} {
		deps, err := stringMap(pkg[field], field)
		if err != nil {
			return nil, err
		}
		for name, v := range deps {
			out = append(out, Dependency{Name: name, Version: v, Kind: kind})
		}
	}
	return out, nil
}

func parseComposer(data []byte, _ string) ([]Dependency, error) {
	var pkg map[string]json.RawMessage
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	var out []Dependency
	for field, kind := range map[string]string{"require": KindRuntime, "require-dev": KindDev} {
		deps, err := stringMap(pkg[field], field)
		if err != nil {
			return nil, err
		}
		for name, v := range deps {
			if name == "php" || strings.HasPrefix(name, "ext-") || strings.HasPrefix(name, "lib-") {
				continue // platform requirements, not packages
			}
			out = append(out, Dependency{Name: name, Version: v, Kind: kind})
		}
	}
	return out, nil
}

func stringMap(raw json.RawMessage, field string) (map[string]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%q is not an object", field)
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = fmt.Sprint(v)
	}
	return out, nil
}

// --- Python ---

// pep508 splits a requirement such as "requests[socks]>=2.31; python_version<'3.13'".
var pep508 = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(\[[^\]]*\])?\s*(.*)$`)

func requirement(spec string) (Dependency, bool) {
	m := pep508.FindStringSubmatch(spec)
	if m == nil {
		return Dependency{}, false
	}
	v, _, _ := strings.Cut(m[3], ";") // drop environment markers
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "@") {
		v = strings.TrimSpace(strings.TrimPrefix(v, "@"))
	}
	return Dependency{Name: m[1], Version: v}, true
}

func parseRequirements(data []byte, name string) ([]Dependency, error) {
	kind := KindRuntime
	lower := strings.ToLower(name)
	if strings.Contains(lower, "dev") || strings.Contains(lower, "test") || strings.Contains(lower, "lint") || strings.Contains(lower, "doc") {
		kind = KindDev
	}
	var out []Dependency
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue // comments and options such as -r, -e, --index-url
		}
		if d, ok := requirement(line); ok {
			d.Kind = kind
			out = append(out, d)
		}
	}
	return out, sc.Err()
}

type pyproject struct {
	Project struct {
		Dependencies         []string            `toml:"dependencies"`
		OptionalDependencies map[string][]string `toml:"optional-dependencies"`
	} `toml:"project"`
	DependencyGroups map[string][]any `toml:"dependency-groups"`
	Tool             struct {
		Poetry struct {
			Dependencies    map[string]any `toml:"dependencies"`
			DevDependencies map[string]any `toml:"dev-dependencies"`
			Group           map[string]struct {
				Dependencies map[string]any `toml:"dependencies"`
			} `toml:"group"`
		} `toml:"poetry"`
	} `toml:"tool"`
}

func parsePyproject(data []byte, _ string) ([]Dependency, error) {
	var p pyproject
	if err := toml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	var out []Dependency
	add := func(specs []string, kind, group string) {
		for _, s := range specs {
			if d, ok := requirement(s); ok {
				d.Kind, d.Group = kind, group
				out = append(out, d)
			}
		}
	}
	add(p.Project.Dependencies, KindRuntime, "")
	for _, g := range sortedKeys(p.Project.OptionalDependencies) {
		add(p.Project.OptionalDependencies[g], KindOptional, g)
	}
	for _, g := range sortedKeys(p.DependencyGroups) {
		var specs []string
		for _, s := range p.DependencyGroups[g] {
			if str, ok := s.(string); ok { // tables are {include-group = "..."}
				specs = append(specs, str)
			}
		}
		add(specs, KindDev, g)
	}
	poetry := p.Tool.Poetry
	out = append(out, tableDeps(poetry.Dependencies, KindRuntime, "", "python")...)
	out = append(out, tableDeps(poetry.DevDependencies, KindDev, "", "")...)
	for _, g := range sortedKeys(poetry.Group) {
		kind := KindDev
		if g == "main" {
			kind = KindRuntime
		}
		out = append(out, tableDeps(poetry.Group[g].Dependencies, kind, g, "")...)
	}
	return out, nil
}

func parsePipfile(data []byte, _ string) ([]Dependency, error) {
	var p struct {
		Packages    map[string]any `toml:"packages"`
		DevPackages map[string]any `toml:"dev-packages"`
	}
	if err := toml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return append(tableDeps(p.Packages, KindRuntime, "", ""), tableDeps(p.DevPackages, KindDev, "", "")...), nil
}

// tableDeps reads TOML dependency tables where each value is a version
// string or a table with version, git or path (Cargo, Poetry, Pipfile).
func tableDeps(m map[string]any, kind, group, skip string) []Dependency {
	var out []Dependency
	for _, name := range sortedKeys(m) {
		if name == skip {
			continue
		}
		out = append(out, Dependency{Name: name, Version: tomlVersion(m[name]), Kind: kind, Group: group})
	}
	return out
}

func tomlVersion(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		for _, key := range []string{"version", "git", "path", "url"} {
			if s, ok := t[key].(string); ok {
				if key == "version" {
					return s
				}
				return key + ": " + s
			}
		}
		if ws, ok := t["workspace"].(bool); ok && ws {
			return "workspace"
		}
	case []any:
		return "(several)"
	}
	return ""
}

// --- Cargo.toml ---

func parseCargo(data []byte, _ string) ([]Dependency, error) {
	var c struct {
		Dependencies      map[string]any `toml:"dependencies"`
		DevDependencies   map[string]any `toml:"dev-dependencies"`
		BuildDependencies map[string]any `toml:"build-dependencies"`
		Workspace         struct {
			Dependencies map[string]any `toml:"dependencies"`
		} `toml:"workspace"`
	}
	if err := toml.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	out := tableDeps(c.Dependencies, KindRuntime, "", "")
	out = append(out, tableDeps(c.DevDependencies, KindDev, "", "")...)
	out = append(out, tableDeps(c.BuildDependencies, KindBuild, "", "")...)
	out = append(out, tableDeps(c.Workspace.Dependencies, KindRuntime, "workspace", "")...)
	return out, nil
}

// --- Gemfile ---

var (
	gemLine   = regexp.MustCompile(`^\s*gem\s*\(?\s*["']([^"']+)["']((?:\s*,\s*["'][^"']*["'])*)`)
	gemVer    = regexp.MustCompile(`["']([^"']*)["']`)
	groupLine = regexp.MustCompile(`^\s*group\s+(.+?)\s+do\b`)
	blockOpen = regexp.MustCompile(`\bdo\s*(\|[^|]*\|)?\s*$`)
)

func parseGemfile(data []byte, _ string) ([]Dependency, error) {
	var out []Dependency
	// stack holds the group of each open "do" block ("" for other blocks).
	var stack []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		trimmed := strings.TrimSpace(line)
		switch {
		case groupLine.MatchString(line):
			g := groupLine.FindStringSubmatch(line)[1]
			stack = append(stack, strings.ReplaceAll(strings.ReplaceAll(g, ":", ""), " ", ""))
			continue
		case blockOpen.MatchString(trimmed):
			stack = append(stack, "")
			continue
		case trimmed == "end":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		m := gemLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var versions []string
		for _, v := range gemVer.FindAllStringSubmatch(m[2], -1) {
			versions = append(versions, v[1])
		}
		d := Dependency{Name: m[1], Version: strings.Join(versions, ", "), Kind: KindRuntime}
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i] != "" {
				d.Group = stack[i]
				if strings.Contains(stack[i], "development") || strings.Contains(stack[i], "test") {
					d.Kind = KindDev
				}
				break
			}
		}
		out = append(out, d)
	}
	return out, sc.Err()
}

// --- Maven and MSBuild ---

func parsePom(data []byte, _ string) ([]Dependency, error) {
	var pom struct {
		Dependencies []struct {
			GroupID    string `xml:"groupId"`
			ArtifactID string `xml:"artifactId"`
			Version    string `xml:"version"`
			Scope      string `xml:"scope"`
			Optional   string `xml:"optional"`
		} `xml:"dependencies>dependency"`
	}
	if err := xml.Unmarshal(data, &pom); err != nil {
		return nil, err
	}
	var out []Dependency
	for _, d := range pom.Dependencies {
		kind := KindRuntime
		switch {
		case d.Scope == "test":
			kind = KindDev
		case strings.TrimSpace(d.Optional) == "true":
			kind = KindOptional
		case d.Scope == "provided":
			kind = KindBuild
		}
		out = append(out, Dependency{Name: d.GroupID + ":" + d.ArtifactID, Version: strings.TrimSpace(d.Version), Kind: kind})
	}
	return out, nil
}

func parseMSBuild(data []byte, _ string) ([]Dependency, error) {
	var proj struct {
		ItemGroups []struct {
			Refs []struct {
				Include       string `xml:"Include,attr"`
				Version       string `xml:"Version,attr"`
				VersionElem   string `xml:"Version"`
				PrivateAssets string `xml:"PrivateAssets,attr"`
			} `xml:"PackageReference"`
		} `xml:"ItemGroup"`
	}
	if err := xml.Unmarshal(data, &proj); err != nil {
		return nil, err
	}
	var out []Dependency
	for _, g := range proj.ItemGroups {
		for _, r := range g.Refs {
			v := r.Version
			if v == "" {
				v = strings.TrimSpace(r.VersionElem)
			}
			kind := KindRuntime
			if strings.EqualFold(r.PrivateAssets, "all") {
				kind = KindBuild // analyzers and build tools
			}
			out = append(out, Dependency{Name: r.Include, Version: v, Kind: kind})
		}
	}
	return out, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
