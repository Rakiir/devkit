package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/dotenv"
	"github.com/Rakiir/devkit/internal/env/doctor"
	"github.com/Rakiir/devkit/internal/env/envdiff"
	"github.com/Rakiir/devkit/internal/env/pathenv"
)

// --- env versions ---

type versionsResult struct {
	Tools []doctor.ToolVersion `json:"tools"`
}

func (a *app) envVersionsCommand() *cobra.Command {
	var (
		all     bool
		timeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "versions [tool...]",
		Short: "Show installed versions of developer tools",
		Long: fmt.Sprintf(`Show which developer tools are installed, their versions and where they
are on PATH.

With no arguments, every known tool that is installed is listed (--all
also lists the missing ones):

%s

Named tools are shown whether or not they are installed; a name that is not
in the list is asked "<name> --version". Each tool only prints its
version, with a time limit; nothing is downloaded and nothing named in
project files is run.

The command exits with code 1 when a named tool is not installed or does
not run.`, wrapList(doctor.VersionToolNames(), "  ", 76)),
		Example: a.examples(
			"env versions",
			"env versions go node python",
			"env versions --all --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout <= 0 {
				return clierr.Usage("--timeout must be positive")
			}
			for _, n := range args {
				if n == "" || strings.ContainsAny(n, `/\ `) || strings.HasPrefix(n, "-") {
					return clierr.Usage("invalid tool name %q", n)
				}
			}
			s := doctor.RealSystem()
			if a.doctorSystem != nil {
				s = *a.doctorSystem
			}
			found := doctor.Versions(cmd.Context(), s, args, ".", timeout)
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			res := versionsResult{Tools: []doctor.ToolVersion{}}
			bad := 0
			for _, v := range found {
				if !v.Found || v.Error != "" {
					if len(args) > 0 {
						bad++
					} else if !all {
						continue
					}
				}
				res.Tools = append(res.Tools, v)
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeVersions(w, res) }); err != nil {
				return err
			}
			if bad > 0 {
				return fmt.Errorf("%d of %d %s not installed or not working", bad, len(args), plural(len(args), "tool is", "tools are"))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&all, "all", false, "also list tools that are not installed")
	f.DurationVar(&timeout, "timeout", 5*time.Second, "time limit for each tool")
	return cmd
}

func (a *app) writeVersions(w io.Writer, res versionsResult) error {
	if len(res.Tools) == 0 {
		a.printer.Infof("none of the known tools were found on PATH")
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, v := range res.Tools {
		version := v.Version
		switch {
		case !v.Found:
			version = "not installed"
		case v.Error != "":
			version = "does not run: " + v.Error
		case version == "":
			version = "unknown"
		}
		line := v.Name + "\t" + version
		if v.Path != "" {
			line += "\t" + v.Path
		}
		fmt.Fprintln(tw, line)
	}
	return tw.Flush()
}

// --- env path ---

type pathResult struct {
	Entries  []pathenv.Entry `json:"entries"`
	Problems int             `json:"problems"`
	Which    *whichResult    `json:"which,omitempty"`
}

type whichResult struct {
	Name    string          `json:"name"`
	Matches []pathenv.Match `json:"matches"`
}

func (a *app) envPathCommand() *cobra.Command {
	var which string
	cmd := &cobra.Command{
		Use:   "path",
		Short: "Inspect PATH entries and find which program runs",
		Long: `List the entries of PATH in search order, each marked ok, missing (the
folder does not exist), not_dir, duplicate (an earlier entry is the same
folder) or empty (the current directory, on Unix).

--which NAME lists every executable called NAME in PATH order: the first
runs when you type NAME, the others are shadowed by it. This shows why the
wrong version of a tool runs. On Windows, the extensions in PATHEXT are
tried, and names are compared without regard to case.

The command exits with code 1 when --which finds nothing. Problems in PATH
are reported but do not change the exit code; use "env doctor" for a
pass/fail check.`,
		Example: a.examples(
			"env path",
			"env path --which python",
			"env path --json",
		),
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if strings.ContainsAny(which, `/\`) {
				return clierr.Usage("--which takes a program name, not a path")
			}
			sys := pathenv.Real(a.env.GOOS)
			res := pathResult{Entries: pathenv.Inspect(a.env.Getenv("PATH"), sys)}
			if res.Entries == nil {
				res.Entries = []pathenv.Entry{}
			}
			for _, e := range res.Entries {
				if e.Status != pathenv.OK {
					res.Problems++
				}
			}
			if which != "" {
				m := pathenv.Which(which, res.Entries, pathenv.Extensions(a.env.GOOS, a.env.Getenv("PATHEXT")), sys)
				if m == nil {
					m = []pathenv.Match{}
				}
				res.Which = &whichResult{Name: which, Matches: m}
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writePath(w, res) }); err != nil {
				return err
			}
			if res.Which != nil && len(res.Which.Matches) == 0 {
				return fmt.Errorf("%s was not found in any PATH entry", which)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&which, "which", "w", "", "list every executable with this name, in the order PATH finds them")
	return cmd
}

func (a *app) writePath(w io.Writer, res pathResult) error {
	if res.Which != nil {
		for i, m := range res.Which.Matches {
			note := "runs"
			if i > 0 {
				note = "shadowed"
			}
			if _, err := fmt.Fprintf(w, "%-8s  %s  (PATH entry %d)\n", note, m.Path, m.Entry); err != nil {
				return err
			}
		}
		return nil
	}
	if len(res.Entries) == 0 {
		a.printer.Warnf("PATH is empty")
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, e := range res.Entries {
		if a.printer.Quiet() && e.Status == pathenv.OK {
			continue
		}
		dir := e.Dir
		status := e.Status
		switch e.Status {
		case pathenv.Duplicate:
			status = fmt.Sprintf("duplicate of %d", e.DuplicateOf)
		case pathenv.Empty:
			dir = `""`
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\n", e.Index, status, dir)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if res.Problems > 0 {
		a.printer.Infof("%d of %d entries have problems", res.Problems, len(res.Entries))
	}
	return nil
}

// --- env diff ---

type envDiffResult struct {
	A       string           `json:"a"`
	B       string           `json:"b"`
	Changes []envdiff.Change `json:"changes"`
	Same    int              `json:"same"`
	Differ  int              `json:"differ"`
}

func (a *app) envDiffCommand() *cobra.Command {
	var keysOnly, showSame bool
	cmd := &cobra.Command{
		Use:   "diff <file> [file]",
		Short: "Compare .env files without showing values",
		Long: `Compare the variables of two dotenv files, such as .env and
.env.example, or of one file and the current environment. Values are
never printed: only which names are missing on one side and which have
different values (and whether a value is empty).

With one file, its variables are compared with the environment; variables
that are only in the environment are left out. --keys-only compares names
alone, which suits a template whose values are placeholders. On Windows,
names are compared without regard to case.

The command exits with code 1 when there is any difference.`,
		Example: a.examples(
			"env diff .env .env.example --keys-only",
			"env diff .env.staging .env.production",
			"env diff .env                   # against the current environment",
			"env diff .env .env.example --json",
		),
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			ea, err := readDotenv(args[0])
			if err != nil {
				return err
			}
			opts := envdiff.Options{KeysOnly: keysOnly, Insensitive: a.env.GOOS == "windows"}
			res := envDiffResult{A: args[0], B: "environment"}
			var vb []envdiff.Var
			if len(args) == 2 {
				eb, err := readDotenv(args[1])
				if err != nil {
					return err
				}
				res.B, vb = args[1], dotenvVars(eb)
			} else {
				vb, opts.IgnoreExtraInB = envdiff.FromEnviron(a.env.Environ), true
			}
			all := envdiff.Compare(dotenvVars(ea), vb, opts)
			res.Changes = []envdiff.Change{}
			for _, c := range all {
				if c.Status == envdiff.Same {
					res.Same++
					if !showSame {
						continue
					}
				} else {
					res.Differ++
				}
				res.Changes = append(res.Changes, c)
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeEnvDiff(w, res) }); err != nil {
				return err
			}
			if res.Differ > 0 {
				return fmt.Errorf("%d %s differ between %s and %s", res.Differ, plural(res.Differ, "variable", "variables"), res.A, res.B)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&keysOnly, "keys-only", false, "compare variable names only, not values")
	f.BoolVar(&showSame, "all", false, "also list variables that are the same")
	return cmd
}

func dotenvVars(entries []dotenv.Entry) []envdiff.Var {
	out := make([]envdiff.Var, len(entries))
	for i, e := range entries {
		out[i] = envdiff.Var{Name: e.Key, Value: e.Value}
	}
	return out
}

func (a *app) writeEnvDiff(w io.Writer, res envDiffResult) error {
	labels := map[string]string{
		envdiff.OnlyA:   "only in " + res.A,
		envdiff.OnlyB:   "only in " + res.B,
		envdiff.Changed: "differs",
		envdiff.Same:    "same",
	}
	if res.B == "environment" {
		labels[envdiff.OnlyA] = "not set in environment"
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, c := range res.Changes {
		note := ""
		switch {
		case c.Status == envdiff.Changed && c.EmptyA:
			note = "(empty in " + res.A + ")"
		case c.Status == envdiff.Changed && c.EmptyB:
			note = "(empty in " + res.B + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", labels[c.Status], c.Name, note)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if res.Differ == 0 {
		a.printer.Infof("no differences (%d %s)", res.Same, plural(res.Same, "variable", "variables"))
	}
	return nil
}

// wrapList joins items with commas into lines of at most width characters,
// each starting with indent.
func wrapList(items []string, indent string, width int) string {
	var lines []string
	line := indent
	for i, it := range items {
		word := it
		if i < len(items)-1 {
			word += ","
		}
		if line != indent && len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = indent
		}
		if line != indent {
			line += " "
		}
		line += word
	}
	return strings.Join(append(lines, line), "\n")
}
