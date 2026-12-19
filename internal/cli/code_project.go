package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/code/deps"
	"github.com/Rakiir/devkit/internal/code/secrets"
	"github.com/Rakiir/devkit/internal/code/stats"
	"github.com/Rakiir/devkit/internal/srcfiles"
)

// sourceFlags are the file selection flags shared by code stats,
// dependencies and secrets.
type sourceFlags struct {
	exclude  []string
	noIgnore bool
}

func (s *sourceFlags) register(f *pflag.FlagSet) {
	f.StringSliceVar(&s.exclude, "exclude", nil, "skip files and directories whose name matches these globs")
	f.BoolVar(&s.noIgnore, "no-ignore", false, "also read files that .gitignore excludes")
}

const sourceHelp = `Inside a Git repository the files are those Git would commit: tracked
files and untracked files that .gitignore does not exclude (--no-ignore
reads everything). Elsewhere the tree is walked, skipping %s and Python
virtual environments. --exclude adds glob patterns matched against file and
directory names.`

// listSources returns the files under the path arguments (default ".").
func (a *app) listSources(cmd *cobra.Command, args []string, s sourceFlags) (srcfiles.Result, error) {
	if len(args) == 0 {
		args = []string{"."}
	}
	if err := cmd.Context().Err(); err != nil {
		return srcfiles.Result{}, err
	}
	log := a.printer.Logger()
	res, err := srcfiles.List(cmd.Context(), args, srcfiles.Options{Exclude: s.exclude, NoIgnore: s.noIgnore},
		func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
	if err != nil {
		if strings.HasPrefix(err.Error(), "invalid exclude pattern") {
			return res, clierr.Usage("--exclude: %s", err)
		}
		return res, fileError(err)
	}
	log.Debug("files listed", "count", len(res.Files), "gitignore", res.UsedGit)
	return res, nil
}

// --- code stats ---

type statsResult struct {
	stats.Result
	Skipped int `json:"skipped"`
}

func (a *app) codeStatsCommand() *cobra.Command {
	var src sourceFlags
	cmd := &cobra.Command{
		Use:   "stats [path...]",
		Short: "Count lines of code per language",
		Long: fmt.Sprintf(`Count lines of code, comments and blank lines per language in the given
files and directories (default: the current directory).

The language comes from the file name; files of other languages, binary
files, minified files and generated lock files are left out. A line with
both code and a comment counts as code. Comment markers inside string
literals are not recognized, so counts are close but not exact.

`+sourceHelp, strings.Join(srcfiles.SkipDirs, ", ")),
		Example: a.examples(
			"code stats",
			"code stats src cmd",
			"code stats --exclude testdata,'*_test.go'",
			"code stats --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			files, err := a.listSources(cmd, args, src)
			if err != nil {
				return err
			}
			log := a.printer.Logger()
			counted, err := stats.Count(cmd.Context(), files.Files,
				func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
			if err != nil {
				return err
			}
			res := statsResult{Result: counted, Skipped: counted.Skipped + files.Skipped}
			a.warnSkipped(res.Skipped)
			return a.printer.Result(res, func(w io.Writer) error { return a.writeStats(w, res) })
		},
	}
	src.register(cmd.Flags())
	return cmd
}

func (a *app) writeStats(w io.Writer, res statsResult) error {
	if len(res.Languages) == 0 {
		a.printer.Infof("no source files found")
		return nil
	}
	rows := [][]string{{"Language", "Files", "Code", "Comment", "Blank", "Lines"}}
	row := func(name string, c stats.Counts) []string {
		return []string{name, fmt.Sprint(c.Files), fmt.Sprint(c.Code), fmt.Sprint(c.Comment), fmt.Sprint(c.Blank), fmt.Sprint(c.Lines)}
	}
	for _, l := range res.Languages {
		rows = append(rows, row(l.Language, l.Counts))
	}
	if len(res.Languages) > 1 {
		rows = append(rows, row("Total", res.Total))
	}
	if err := writeTable(w, rows); err != nil {
		return err
	}
	if res.Unrecognized > 0 {
		a.printer.Infof("%d other %s (unknown language, binary or generated) not counted", res.Unrecognized, plural(res.Unrecognized, "file", "files"))
	}
	return nil
}

// writeTable writes rows with the first column left-aligned and the others
// right-aligned.
func writeTable(w io.Writer, rows [][]string) error {
	widths := make([]int, len(rows[0]))
	for _, r := range rows {
		for i, c := range r {
			widths[i] = max(widths[i], len(c))
		}
	}
	for _, r := range rows {
		var b strings.Builder
		for i, c := range r {
			if i == 0 {
				fmt.Fprintf(&b, "%-*s", widths[i], c)
			} else {
				fmt.Fprintf(&b, "  %*s", widths[i], c)
			}
		}
		if _, err := fmt.Fprintln(w, b.String()); err != nil {
			return err
		}
	}
	return nil
}

// --- code dependencies ---

type depsResult struct {
	Manifests []deps.Manifest `json:"manifests"`
	Counts    map[string]int  `json:"counts"`
	Total     int             `json:"total"`
}

func (a *app) codeDependenciesCommand() *cobra.Command {
	var src sourceFlags
	cmd := &cobra.Command{
		Use:     "dependencies [path...]",
		Aliases: []string{"deps"},
		Short:   "List the dependencies declared in project manifests",
		Long: fmt.Sprintf(`List the dependencies declared in the project manifests under the given
paths (default: the current directory), with the version or range written
there, the kind (runtime, peer, optional, dev, build or indirect) and
whether a lock file sits beside the manifest.

Manifests read: go.mod, package.json, pyproject.toml (PEP 621, dependency
groups and Poetry), requirements*.txt, Pipfile, Cargo.toml, composer.json,
Gemfile, pom.xml and .csproj/.fsproj/.vbproj files.

The files are only read: no package manager is run and nothing is fetched,
so resolved versions and available updates are not shown. A manifest that
cannot be parsed is reported, the others are still listed, and the command
then exits with code 1.

`+sourceHelp, strings.Join(srcfiles.SkipDirs, ", ")),
		Example: a.examples(
			"code dependencies",
			"code deps services/api",
			"code dependencies --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			files, err := a.listSources(cmd, args, src)
			if err != nil {
				return err
			}
			a.warnSkipped(files.Skipped)
			res := depsResult{Manifests: []deps.Manifest{}}
			failed := 0
			for _, f := range files.Files {
				if !deps.IsManifest(f) {
					continue
				}
				m, err := deps.Parse(f)
				if err != nil {
					m = deps.Manifest{Path: f, Dependencies: []deps.Dependency{}, Error: fileError(err).Error()}
				}
				if m.Error != "" {
					failed++
					a.printer.Warnf("%s: %s", f, m.Error)
				}
				res.Manifests = append(res.Manifests, m)
				res.Total += len(m.Dependencies)
			}
			sort.SliceStable(res.Manifests, func(i, j int) bool { return res.Manifests[i].Path < res.Manifests[j].Path })
			res.Counts = deps.Counts(res.Manifests)
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeDeps(w, res) }); err != nil {
				return err
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d manifests could not be parsed", failed, len(res.Manifests))
			}
			return nil
		},
	}
	src.register(cmd.Flags())
	return cmd
}

// ecosystems whose manifests are usually paired with a lock file.
var lockedEcosystems = map[string]bool{"go": true, "npm": true, "cargo": true, "composer": true, "rubygems": true}

func (a *app) writeDeps(w io.Writer, res depsResult) error {
	if len(res.Manifests) == 0 {
		a.printer.Infof("no manifests found")
		return nil
	}
	for i, m := range res.Manifests {
		head := fmt.Sprintf("%s  (%s", m.Path, m.Ecosystem)
		switch {
		case m.Lockfile != "":
			head += ", locked by " + m.Lockfile
		case lockedEcosystems[m.Ecosystem] && len(m.Dependencies) > 0 && filepath.Base(m.Path) != "go.mod":
			head += ", no lock file"
		}
		head += ")"
		if i > 0 {
			head = "\n" + head
		}
		if _, err := fmt.Fprintln(w, head); err != nil {
			return err
		}
		if m.Error != "" {
			if _, err := fmt.Fprintf(w, "  cannot parse: %s\n", m.Error); err != nil {
				return err
			}
			continue
		}
		nameW, verW := 0, 0
		for _, d := range m.Dependencies {
			nameW, verW = max(nameW, len(d.Name)), max(verW, len(d.Version))
		}
		for _, d := range m.Dependencies {
			note := ""
			if d.Kind != deps.KindRuntime {
				note = d.Kind
			}
			if d.Group != "" {
				note = strings.TrimSpace(note + " (" + d.Group + ")")
			}
			line := strings.TrimRight(fmt.Sprintf("  %-*s  %-*s  %s", nameW, d.Name, verW, d.Version, note), " ")
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
	}
	kinds := make([]string, 0, len(res.Counts))
	for k := range res.Counts {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool {
		return res.Counts[kinds[i]] > res.Counts[kinds[j]] || res.Counts[kinds[i]] == res.Counts[kinds[j]] && kinds[i] < kinds[j]
	})
	parts := make([]string, len(kinds))
	for i, k := range kinds {
		parts[i] = fmt.Sprintf("%d %s", res.Counts[k], k)
	}
	summary := fmt.Sprintf("%d %s in %d %s", res.Total, plural(res.Total, "dependency", "dependencies"), len(res.Manifests), plural(len(res.Manifests), "manifest", "manifests"))
	if len(parts) > 0 {
		summary += " (" + strings.Join(parts, ", ") + ")"
	}
	a.printer.Infof("%s", summary)
	return nil
}

// --- code secrets ---

type secretsResult struct {
	Findings     []secrets.Finding `json:"findings"`
	FilesScanned int               `json:"files_scanned"`
	Skipped      int               `json:"skipped"`
}

func (a *app) codeSecretsCommand() *cobra.Command {
	var src sourceFlags
	cmd := &cobra.Command{
		Use:   "secrets [path...]",
		Short: "Find credentials committed to source files",
		Long: fmt.Sprintf(`Find credentials in source files: tokens with a known format (AWS,
GitHub, GitLab, Slack, Stripe, Google, OpenAI, Anthropic, npm, SendGrid),
private keys, JSON Web Tokens, passwords in URLs and values assigned to
names such as password, secret, token or api_key.

Each finding is printed as "file:line:column: rule: description (match)"
with the match masked: only a public prefix such as "ghp_" is shown, never
the secret. The command exits with code 1 when anything is found, so it can
guard a commit or a CI job.

Generic checks skip values that look like placeholders or lookups
("changeme", "<password>", "${TOKEN}", os.environ[...]) and low-entropy
strings. To accept a finding, add "devkit:allow" in a comment on its line
("gitleaks:allow" and "pragma: allowlist secret" work too). Lock files and
binary files are not scanned, nor are files over %d MiB.

The check is heuristic: it can miss secrets and flag harmless strings. It
looks at the files as they are now, not at Git history.

`+sourceHelp, secrets.MaxFileSize>>20, strings.Join(srcfiles.SkipDirs, ", ")),
		Example: a.examples(
			"code secrets",
			"code secrets src config",
			"code secrets --no-ignore     # include .gitignored files such as .env",
			"code secrets --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			files, err := a.listSources(cmd, args, src)
			if err != nil {
				return err
			}
			log := a.printer.Logger()
			found, err := secrets.Scan(cmd.Context(), files.Files,
				func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
			if err != nil {
				return err
			}
			res := secretsResult{Findings: found.Findings, FilesScanned: found.FilesScanned, Skipped: found.Skipped + files.Skipped}
			if res.Findings == nil {
				res.Findings = []secrets.Finding{}
			}
			a.warnSkipped(res.Skipped)
			err = a.printer.Result(res, func(w io.Writer) error {
				for _, f := range res.Findings {
					if _, err := fmt.Fprintf(w, "%s:%d:%d: %s: %s (%s)\n", f.Path, f.Line, f.Column, f.Rule, f.Description, f.Match); err != nil {
						return err
					}
				}
				if len(res.Findings) == 0 {
					a.printer.Infof("no secrets found in %d %s", res.FilesScanned, plural(res.FilesScanned, "file", "files"))
				}
				return nil
			})
			if err != nil {
				return err
			}
			if n := len(res.Findings); n > 0 {
				return fmt.Errorf("%d possible %s found in %d scanned %s", n, plural(n, "secret", "secrets"), res.FilesScanned, plural(res.FilesScanned, "file", "files"))
			}
			return nil
		},
	}
	src.register(cmd.Flags())
	return cmd
}
