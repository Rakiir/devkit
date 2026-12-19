// Package doctor diagnoses a development environment: installed tools and
// their versions, the versions a project asks for, PATH problems, Git
// identity and the Docker daemon. It only runs a fixed list of read-only
// commands and never runs anything named in project files.
package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Statuses.
const (
	OK   = "ok"
	Warn = "warn"
	Fail = "fail"
	Skip = "skip"
)

// Groups.
const (
	GroupTools   = "tools"
	GroupProject = "project"
	GroupPath    = "path"
	GroupGit     = "git"
	GroupDocker  = "docker"
)

// Check is the result of one diagnostic.
type Check struct {
	ID      string `json:"id"`
	Group   string `json:"group"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
}

// System is what the doctor reads from the machine. Tests replace it.
type System struct {
	LookPath func(name string) (string, error)
	// Run runs a command in dir and returns its combined output.
	Run    func(ctx context.Context, dir, name string, args ...string) (string, error)
	Getenv func(string) string
	GOOS   string
}

// Options control a diagnosis.
type Options struct {
	Dir     string        // project directory to read version files from
	Require []string      // tools that must be present
	Timeout time.Duration // per probe
}

type tool struct {
	name    string
	cmds    [][]string     // alternatives, tried in order
	version *regexp.Regexp // where the version is in the output; nil for the first number
}

var (
	goVersionRE   = regexp.MustCompile(`\bgo(\d+\.\d+(?:\.\d+)?)`)
	javaVersionRE = regexp.MustCompile(`version "(\d[^"]*)"`)
)

var knownTools = []tool{
	{name: "git", cmds: [][]string{{"git", "--version"}}},
	{name: "go", cmds: [][]string{{"go", "version"}}, version: goVersionRE},
	{name: "node", cmds: [][]string{{"node", "--version"}}},
	{name: "npm", cmds: [][]string{{"npm", "--version"}}},
	{name: "python", cmds: [][]string{{"python3", "--version"}, {"python", "--version"}, {"py", "--version"}}},
	{name: "java", cmds: [][]string{{"java", "-version"}}, version: javaVersionRE},
	{name: "rustc", cmds: [][]string{{"rustc", "--version"}}},
	{name: "cargo", cmds: [][]string{{"cargo", "--version"}}},
	{name: "docker", cmds: [][]string{{"docker", "--version"}}},
}

// probe is what was found for one tool.
type probe struct {
	tool    tool
	path    string
	version Version
	hasVer  bool
	err     error
}

// Run performs every check and returns them in a stable order.
func Run(ctx context.Context, sys System, opts Options) []Check {
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Second
	}
	required := map[string]bool{}
	for _, r := range opts.Require {
		required[strings.ToLower(r)] = true
	}
	tools := slices.Clone(knownTools)
	for _, r := range opts.Require {
		r = strings.ToLower(r)
		if !slices.ContainsFunc(tools, func(t tool) bool { return t.name == r }) {
			tools = append(tools, tool{name: r, cmds: [][]string{{r, "--version"}}})
		}
	}

	probes := make([]probe, len(tools))
	var wg sync.WaitGroup
	for i, t := range tools {
		wg.Add(1)
		go func() {
			defer wg.Done()
			probes[i] = runProbe(ctx, sys, opts, t)
		}()
	}
	wg.Wait()

	found := map[string]probe{}
	var checks []Check
	for _, p := range probes {
		found[p.tool.name] = p
		checks = append(checks, toolCheck(p, required[p.tool.name]))
	}
	checks = append(checks, projectChecks(sys, opts.Dir, found)...)
	checks = append(checks, pathChecks(sys)...)
	if p := found["git"]; p.path != "" {
		checks = append(checks, gitChecks(ctx, sys, opts)...)
	}
	if p := found["docker"]; p.path != "" {
		checks = append(checks, dockerCheck(ctx, sys, opts, required["docker"]))
	}
	return checks
}

func runProbe(ctx context.Context, sys System, opts Options, t tool) probe {
	p := probe{tool: t}
	for _, c := range t.cmds {
		if c[0] == "py" && sys.GOOS != "windows" {
			continue
		}
		path, err := sys.LookPath(c[0])
		if err != nil {
			continue
		}
		pctx, cancel := context.WithTimeout(ctx, opts.Timeout)
		out, err := sys.Run(pctx, opts.Dir, path, c[1:]...)
		cancel()
		if err != nil {
			// The Windows Store "python3" stub exists but does not run;
			// try the next alternative.
			p.path, p.err = path, err
			continue
		}
		p.path, p.err = path, nil
		p.version, p.hasVer = toolVersion(t, out)
		return p
	}
	return p
}

// toolVersion finds the version in a probe's output. Lines such as
// "Picked up JAVA_TOOL_OPTIONS: ..." that tools print first are skipped.
func toolVersion(t tool, out string) (Version, bool) {
	if t.version != nil {
		if m := t.version.FindStringSubmatch(out); m != nil {
			return ParseVersion(m[1])
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Picked up ") {
			continue
		}
		if v, ok := ParseVersion(line); ok {
			return v, true
		}
	}
	return Version{}, false
}

func toolCheck(p probe, required bool) Check {
	c := Check{ID: "tool." + p.tool.name, Group: GroupTools, Path: p.path}
	switch {
	case p.path == "" && required:
		c.Status, c.Message = Fail, p.tool.name+" is required but was not found on PATH"
	case p.path == "":
		c.Status, c.Message = Skip, p.tool.name+" not found"
	case p.err != nil:
		c.Status, c.Message = Warn, fmt.Sprintf("%s was found but did not run: %s", p.tool.name, shortErr(p.err))
		if required {
			c.Status = Fail
		}
	case !p.hasVer:
		c.Status, c.Message = OK, p.tool.name+" (version unknown)"
	default:
		c.Status, c.Message, c.Version = OK, p.tool.name+" "+p.version.String(), p.version.String()
	}
	return c
}

func shortErr(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	s := strings.TrimSpace(err.Error())
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// --- project requirements ---

type requirement struct {
	tool   string // key in knownTools
	source string // file name
	spec   string // as written
	check  func(Version) (bool, error)
	goMod  bool
}

var (
	goDirective   = regexp.MustCompile(`(?m)^go\s+(\d+(?:\.\d+){0,2})\s*$`)
	toolVersionRE = regexp.MustCompile(`^\s*(\S+)\s+(\S+)`)
	asdfNames     = map[string]string{"nodejs": "node", "node": "node", "golang": "go", "go": "go", "python": "python", "rust": "rustc"}
)

func prefixCheck(want Version) func(Version) (bool, error) {
	return func(v Version) (bool, error) { return v.HasPrefix(want), nil }
}

func readRequirements(dir string) []requirement {
	var reqs []requirement
	read := func(name string) (string, bool) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		return string(b), err == nil
	}
	if s, ok := read("go.mod"); ok {
		if m := goDirective.FindStringSubmatch(s); m != nil {
			want, _ := ParseVersion(m[1])
			reqs = append(reqs, requirement{tool: "go", source: "go.mod", spec: m[1], goMod: true,
				check: func(v Version) (bool, error) { return v.Compare(want) >= 0, nil }})
		}
	}
	for _, name := range []string{".nvmrc", ".node-version"} {
		if s, ok := read(name); ok {
			line := firstLine(s)
			if want, ok := parseExact(line); ok {
				reqs = append(reqs, requirement{tool: "node", source: name, spec: line, check: prefixCheck(want)})
			}
			break
		}
	}
	if s, ok := read("package.json"); ok {
		var pkg struct {
			Engines map[string]string `json:"engines"`
		}
		if json.Unmarshal([]byte(s), &pkg) == nil && pkg.Engines["node"] != "" {
			rng := pkg.Engines["node"]
			reqs = append(reqs, requirement{tool: "node", source: "package.json", spec: rng,
				check: func(v Version) (bool, error) { return Satisfies(v, rng) }})
		}
	}
	if s, ok := read(".python-version"); ok {
		line := firstLine(s)
		if want, ok := parseExact(line); ok {
			reqs = append(reqs, requirement{tool: "python", source: ".python-version", spec: line, check: prefixCheck(want)})
		}
	}
	if s, ok := read(".tool-versions"); ok {
		for _, line := range strings.Split(s, "\n") {
			line, _, _ = strings.Cut(line, "#")
			m := toolVersionRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			t, known := asdfNames[m[1]]
			want, exact := parseExact(m[2])
			if known && exact {
				reqs = append(reqs, requirement{tool: t, source: ".tool-versions", spec: m[2], check: prefixCheck(want)})
			}
		}
	}
	return reqs
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return l
		}
	}
	return ""
}

func projectChecks(sys System, dir string, found map[string]probe) []Check {
	var checks []Check
	for _, r := range readRequirements(dir) {
		c := Check{ID: "project." + r.tool, Group: GroupProject}
		p := found[r.tool]
		verb := "needs"
		if r.check == nil {
			continue
		}
		switch {
		case p.path == "":
			c.Status, c.Message = Fail, fmt.Sprintf("%s %s %s %s, but %s was not found", r.source, verb, r.tool, r.spec, r.tool)
		case !p.hasVer:
			c.Status, c.Message = Warn, fmt.Sprintf("%s %s %s %s, but the installed version is unknown", r.source, verb, r.tool, r.spec)
		default:
			ok, err := r.check(p.version)
			c.Version = p.version.String()
			switch {
			case err != nil:
				c.Status, c.Message = Warn, fmt.Sprintf("%s: cannot read %s requirement %q: %s", r.source, r.tool, r.spec, err)
			case ok:
				c.Status, c.Message = OK, fmt.Sprintf("%s %s %s %s, found %s", r.source, verb, r.tool, r.spec, p.version)
			case r.goMod && goWillSwitch(sys, p.version):
				c.Status, c.Message = Warn, fmt.Sprintf("%s needs go %s, found %s; go will download a newer toolchain on first use", r.source, r.spec, p.version)
			default:
				c.Status, c.Message = Fail, fmt.Sprintf("%s %s %s %s, found %s", r.source, verb, r.tool, r.spec, p.version)
			}
		}
		checks = append(checks, c)
	}
	return checks
}

// goWillSwitch reports whether the go command will fetch a newer toolchain
// by itself (Go 1.21 and later, unless GOTOOLCHAIN=local).
func goWillSwitch(sys System, installed Version) bool {
	gt := sys.Getenv("GOTOOLCHAIN")
	return installed.Compare(Version{Parts: [3]int{1, 21, 0}, N: 3}) >= 0 && gt != "local" && !strings.HasSuffix(gt, "+path") && !strings.HasPrefix(gt, "go")
}

// --- PATH ---

func pathChecks(sys System) []Check {
	sep := ":"
	if sys.GOOS == "windows" {
		sep = ";"
	}
	raw := sys.Getenv("PATH")
	if raw == "" {
		return []Check{{ID: "path.empty", Group: GroupPath, Status: Fail, Message: "PATH is empty"}}
	}
	entries := strings.Split(raw, sep)
	seen := map[string]bool{}
	var checks []Check
	for _, e := range entries {
		if strings.TrimSpace(e) == "" {
			checks = append(checks, Check{ID: "path.empty_entry", Group: GroupPath, Status: Warn, Message: "PATH has an empty entry (it means the current directory on Unix)"})
			continue
		}
		key := filepath.Clean(e)
		if sys.GOOS == "windows" {
			key = strings.ToLower(strings.TrimRight(key, `\`))
		}
		if seen[key] {
			checks = append(checks, Check{ID: "path.duplicate", Group: GroupPath, Status: Warn, Message: "PATH entry appears more than once", Path: e})
			continue
		}
		seen[key] = true
		fi, err := os.Stat(e)
		switch {
		case err != nil:
			checks = append(checks, Check{ID: "path.missing", Group: GroupPath, Status: Warn, Message: "PATH entry does not exist", Path: e})
		case !fi.IsDir():
			checks = append(checks, Check{ID: "path.not_dir", Group: GroupPath, Status: Warn, Message: "PATH entry is not a directory", Path: e})
		}
	}
	if len(checks) == 0 {
		checks = append(checks, Check{ID: "path.ok", Group: GroupPath, Status: OK, Message: fmt.Sprintf("PATH has %d entries and no problems", len(entries))})
	}
	return checks
}

// --- Git and Docker ---

func gitChecks(ctx context.Context, sys System, opts Options) []Check {
	var missing []string
	for _, key := range []string{"user.name", "user.email"} {
		pctx, cancel := context.WithTimeout(ctx, opts.Timeout)
		out, err := sys.Run(pctx, opts.Dir, "git", "config", "--get", key)
		cancel()
		if err != nil || strings.TrimSpace(out) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return []Check{{ID: "git.identity", Group: GroupGit, Status: Warn,
			Message: "git " + strings.Join(missing, " and ") + " not set; commits will fail or use a guessed identity"}}
	}
	return []Check{{ID: "git.identity", Group: GroupGit, Status: OK, Message: "git user.name and user.email are set"}}
}

func dockerCheck(ctx context.Context, sys System, opts Options, required bool) Check {
	pctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	out, err := sys.Run(pctx, opts.Dir, "docker", "version", "--format", "{{.Server.Version}}")
	c := Check{ID: "docker.daemon", Group: GroupDocker}
	if err != nil || strings.TrimSpace(out) == "" {
		c.Status, c.Message = Warn, "docker daemon is not reachable (is Docker running?)"
		if required {
			c.Status = Fail
		}
		return c
	}
	v, _ := ParseVersion(out)
	c.Status, c.Message, c.Version = OK, "docker daemon "+v.String()+" is reachable", v.String()
	return c
}

// Summary counts checks by status.
type Summary struct {
	OK   int `json:"ok"`
	Warn int `json:"warn"`
	Fail int `json:"fail"`
	Skip int `json:"skip"`
}

// Summarize counts checks by status.
func Summarize(checks []Check) Summary {
	var s Summary
	for _, c := range checks {
		switch c.Status {
		case OK:
			s.OK++
		case Warn:
			s.Warn++
		case Fail:
			s.Fail++
		case Skip:
			s.Skip++
		}
	}
	return s
}
