package doctor

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// versionTools are the tools env versions looks for, beyond those the
// doctor checks. Every command only prints a version; none of them
// contacts the network or changes anything.
var versionTools = []tool{
	{name: "pip", cmds: [][]string{{"pip3", "--version"}, {"pip", "--version"}}},
	{name: "pnpm", cmds: [][]string{{"pnpm", "--version"}}},
	{name: "yarn", cmds: [][]string{{"yarn", "--version"}}},
	{name: "bun", cmds: [][]string{{"bun", "--version"}}},
	{name: "deno", cmds: [][]string{{"deno", "--version"}}},
	{name: "ruby", cmds: [][]string{{"ruby", "--version"}}},
	{name: "php", cmds: [][]string{{"php", "--version"}}},
	{name: "perl", cmds: [][]string{{"perl", "-e", `print "$^V\n"`}}},
	{name: "dotnet", cmds: [][]string{{"dotnet", "--version"}}},
	{name: "mvn", cmds: [][]string{{"mvn", "--version"}}, version: regexp.MustCompile(`Apache Maven (\d+\.\d+(?:\.\d+)?)`)},
	{name: "kotlin", cmds: [][]string{{"kotlinc", "-version"}}},
	{name: "swift", cmds: [][]string{{"swift", "--version"}}, version: regexp.MustCompile(`Swift version (\d+\.\d+(?:\.\d+)?)`)},
	{name: "zig", cmds: [][]string{{"zig", "version"}}},
	{name: "gcc", cmds: [][]string{{"gcc", "--version"}}, version: regexp.MustCompile(`\) (\d+\.\d+(?:\.\d+)?)`)},
	{name: "clang", cmds: [][]string{{"clang", "--version"}}, version: regexp.MustCompile(`clang version (\d+\.\d+(?:\.\d+)?)`)},
	{name: "make", cmds: [][]string{{"make", "--version"}}},
	{name: "cmake", cmds: [][]string{{"cmake", "--version"}}},
	{name: "podman", cmds: [][]string{{"podman", "--version"}}},
	{name: "kubectl", cmds: [][]string{{"kubectl", "version", "--client"}}, version: regexp.MustCompile(`v(\d+\.\d+\.\d+)`)},
	{name: "helm", cmds: [][]string{{"helm", "version", "--short"}}},
	{name: "terraform", cmds: [][]string{{"terraform", "version"}}},
	{name: "gh", cmds: [][]string{{"gh", "--version"}}},
	{name: "aws", cmds: [][]string{{"aws", "--version"}}, version: regexp.MustCompile(`aws-cli/(\d+\.\d+\.\d+)`)},
}

// VersionToolNames lists the tools env versions knows, in display order.
func VersionToolNames() []string {
	var out []string
	for _, t := range allVersionTools() {
		out = append(out, t.name)
	}
	return out
}

func allVersionTools() []tool {
	return append(slices.Clone(knownTools), versionTools...)
}

// ToolVersion is what was found for one tool.
type ToolVersion struct {
	Name    string `json:"name"`
	Found   bool   `json:"found"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
	Error   string `json:"error,omitempty"` // the tool was found but did not run
}

// Versions probes tools in parallel: the given names, or every known tool
// when names is empty. A name that is not known is probed with
// "<name> --version". Results keep the order of names (or of the known
// list).
func Versions(ctx context.Context, sys System, names []string, dir string, timeout time.Duration) []ToolVersion {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	catalog := allVersionTools()
	tools := catalog
	if len(names) > 0 {
		tools = nil
		for _, n := range names {
			n = strings.ToLower(n)
			i := slices.IndexFunc(catalog, func(t tool) bool { return t.name == n })
			if i >= 0 {
				tools = append(tools, catalog[i])
			} else {
				tools = append(tools, tool{name: n, cmds: [][]string{{n, "--version"}}})
			}
		}
	}
	out := make([]ToolVersion, len(tools))
	var wg sync.WaitGroup
	for i, t := range tools {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := runProbe(ctx, sys, Options{Dir: dir, Timeout: timeout}, t)
			v := ToolVersion{Name: t.name, Found: p.path != "", Path: p.path}
			switch {
			case p.err != nil:
				v.Error = shortErr(p.err)
			case p.hasVer:
				v.Version = p.version.String()
			}
			out[i] = v
		}()
	}
	wg.Wait()
	return out
}
