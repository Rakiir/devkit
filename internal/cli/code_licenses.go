package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/code/licenses"
)

type licensePackage struct {
	licenses.Package
	Violation string `json:"violation,omitempty"`
}

type licensesResult struct {
	Project    []licenses.Project `json:"project"`
	Packages   []licensePackage   `json:"packages"`
	Counts     map[string]int     `json:"counts"`
	Unknown    int                `json:"unknown"`
	Violations int                `json:"violations"`
	Missing    []string           `json:"not_installed"`
}

func (a *app) codeLicensesCommand() *cobra.Command {
	var (
		policy licenses.Policy
		only   []string
	)
	cmd := &cobra.Command{
		Use:   "licenses [dir]",
		Short: "List the licenses of a project and its dependencies",
		Long: `List the license of a project (default: the current directory) and of the
dependencies installed for it, read from files already on disk:

  npm       node_modules/*/package.json ("license"), or a LICENSE file
  composer  vendor/composer/installed.json
  pypi      .venv, venv or env: *.dist-info/METADATA
  go        the modules of go.mod, in vendor/ or the module cache
  cargo     the crates of Cargo.lock, in the Cargo registry

Nothing is downloaded and no package manager is run, so install the
dependencies first (npm install, go mod download, ...). Ecosystems that a
manifest declares but that are not installed are reported. License texts
are recognized by their wording (MIT, Apache-2.0, BSD, ISC, MPL, GPL,
LGPL, AGPL and others); anything else is UNKNOWN. This is an aid, not
legal advice.

--deny and --allow take SPDX identifiers or globs ("GPL-*"), compared
without regard to case. "MIT OR GPL-3.0" passes when one alternative
passes; "MIT AND GPL-3.0" needs both. With --allow, UNKNOWN licenses fail.
The command exits with code 1 when a dependency breaks the policy.`,
		Example: a.examples(
			"code licenses",
			"code licenses --deny 'GPL-*,AGPL-*'",
			"code licenses --allow MIT,Apache-2.0,'BSD-*',ISC --only npm",
			"code licenses --json",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := policy.Validate(); err != nil {
				return clierr.Usage("%s", err)
			}
			ecosystems := map[string]bool{"npm": true, "composer": true, "pypi": true, "go": true, "cargo": true}
			for _, e := range only {
				if !ecosystems[e] {
					return clierr.Usage("--only: unknown ecosystem %q (use npm, composer, pypi, go or cargo)", e)
				}
			}
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			found, err := licenses.Scan(cmd.Context(), dir, licenses.Options{GoModCache: a.goModCache(), CargoHome: a.cargoHome()})
			if err != nil {
				if cmd.Context().Err() != nil {
					return cmd.Context().Err()
				}
				return fileError(err)
			}
			res := licensesResult{Project: found.Project, Packages: []licensePackage{}, Counts: map[string]int{}, Missing: []string{}}
			if res.Project == nil {
				res.Project = []licenses.Project{}
			}
			keep := func(eco string) bool { return len(only) == 0 || contains(only, eco) }
			for _, p := range found.Packages {
				if !keep(p.Ecosystem) {
					continue
				}
				lp := licensePackage{Package: p, Violation: policy.Check(p.License)}
				if lp.Violation != "" {
					res.Violations++
				}
				if p.License == licenses.Unknown {
					res.Unknown++
				}
				res.Counts[p.License]++
				res.Packages = append(res.Packages, lp)
			}
			for _, eco := range found.Missing {
				if keep(eco) {
					res.Missing = append(res.Missing, eco)
				}
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeLicenses(w, res) }); err != nil {
				return err
			}
			if res.Violations > 0 {
				return fmt.Errorf("%d %s break the license policy", res.Violations, plural(res.Violations, "dependency does", "dependencies"))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&policy.Deny, "deny", nil, "fail on these licenses (SPDX identifiers or globs)")
	f.StringSliceVar(&policy.Allow, "allow", nil, "fail on any license but these (UNKNOWN fails too)")
	f.StringSliceVar(&only, "only", nil, "only these ecosystems: npm, composer, pypi, go, cargo")
	return cmd
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// goModCache returns where Go keeps downloaded modules, without running go.
func (a *app) goModCache() string {
	if c := a.env.Getenv("GOMODCACHE"); c != "" {
		return c
	}
	sep := ":"
	if a.env.GOOS == "windows" {
		sep = ";"
	}
	if gp := a.env.Getenv("GOPATH"); gp != "" {
		return filepath.Join(strings.Split(gp, sep)[0], "pkg", "mod")
	}
	if h := a.homeDir(); h != "" {
		return filepath.Join(h, "go", "pkg", "mod")
	}
	return ""
}

func (a *app) cargoHome() string {
	if c := a.env.Getenv("CARGO_HOME"); c != "" {
		return c
	}
	if h := a.homeDir(); h != "" {
		return filepath.Join(h, ".cargo")
	}
	return ""
}

func (a *app) writeLicenses(w io.Writer, res licensesResult) error {
	for _, p := range res.Project {
		if _, err := fmt.Fprintf(w, "project  %s  (%s)\n", p.License, p.Source); err != nil {
			return err
		}
	}
	if len(res.Project) == 0 {
		a.printer.Warnf("no license file or license field found for the project")
	}
	var rows []string
	for _, p := range res.Packages {
		if a.printer.Quiet() && p.Violation == "" {
			continue
		}
		lic := p.License
		if p.NotInstalled {
			lic += " (not downloaded)"
		}
		line := fmt.Sprintf("%s\t%s\t%s\t%s", p.Ecosystem, p.Name, p.Version, lic)
		if p.Violation != "" {
			line += "\t" + p.Violation
		}
		rows = append(rows, line)
	}
	if len(rows) > 0 {
		if len(res.Project) > 0 {
			fmt.Fprintln(w)
		}
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, r := range rows {
			fmt.Fprintln(tw, r)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	for _, eco := range res.Missing {
		a.printer.Warnf("%s dependencies are declared but not installed; install them to see their licenses", eco)
	}
	if len(res.Packages) == 0 {
		a.printer.Infof("no installed dependencies found")
		return nil
	}
	names := make([]string, 0, len(res.Counts))
	for l := range res.Counts {
		names = append(names, l)
	}
	sort.Slice(names, func(i, j int) bool {
		return res.Counts[names[i]] > res.Counts[names[j]] || res.Counts[names[i]] == res.Counts[names[j]] && names[i] < names[j]
	})
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = fmt.Sprintf("%d %s", res.Counts[n], n)
	}
	a.printer.Infof("%d %s: %s", len(res.Packages), plural(len(res.Packages), "dependency", "dependencies"), strings.Join(parts, ", "))
	return nil
}
