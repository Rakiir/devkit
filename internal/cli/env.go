package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/dotenv"
	"github.com/Rakiir/devkit/internal/env/doctor"
	"github.com/Rakiir/devkit/internal/env/envcheck"
)

func (a *app) envCommand() *cobra.Command {
	cmd := groupCommand("env", "Diagnose the development environment")
	cmd.Example = a.examples("env doctor", "env check", "env versions", "env path --which python", "env diff .env .env.example")
	cmd.AddCommand(a.envDoctorCommand(), a.envCheckCommand(), a.envVersionsCommand(), a.envPathCommand(), a.envDiffCommand())
	return cmd
}

// --- env doctor ---

type doctorResult struct {
	Dir     string         `json:"dir"`
	Checks  []doctor.Check `json:"checks"`
	Summary doctor.Summary `json:"summary"`
}

func (a *app) envDoctorCommand() *cobra.Command {
	var (
		require []string
		timeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "doctor [dir]",
		Short: "Diagnose the development environment",
		Long: `Diagnose the development environment and report each check as ok, warn or
fail.

Checks:
  tools    git, go, node, npm, python, java, rustc, cargo and docker: found on
           PATH, and their versions. Tools that are not installed are only
           listed with --verbose, unless --require names them.
  project  versions asked for by files in dir (default: the current
           directory): go.mod, .nvmrc, .node-version, package.json
           "engines.node", .python-version and .tool-versions.
  path     PATH entries that do not exist, are not directories, are empty
           or repeat.
  git      whether user.name and user.email are set (values are not shown).
  docker   whether the Docker daemon answers, when docker is installed.

Only fixed version commands such as "go version" are run, with a time limit
each; nothing named in project files is ever run, and no toolchain is
downloaded. The command exits with code 1 when any check fails; warnings do
not change the exit code.`,
		Example: a.examples(
			"env doctor",
			"env doctor ~/src/app --require go,node,docker",
			"env doctor --json",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			fi, err := os.Stat(dir)
			if err != nil {
				return fileError(err)
			}
			if !fi.IsDir() {
				return clierr.Usage("%s is not a directory", dir)
			}
			if timeout <= 0 {
				return clierr.Usage("--timeout must be positive")
			}
			for _, r := range require {
				if r == "" || strings.ContainsAny(r, `/\ `) {
					return clierr.Usage("--require: invalid tool name %q", r)
				}
			}
			s := doctor.RealSystem()
			if a.doctorSystem != nil {
				s = *a.doctorSystem
			}
			checks := doctor.Run(cmd.Context(), s, doctor.Options{Dir: dir, Require: require, Timeout: timeout})
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			res := doctorResult{Dir: dir, Checks: checks, Summary: doctor.Summarize(checks)}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeDoctor(w, res) }); err != nil {
				return err
			}
			if n := res.Summary.Fail; n > 0 {
				return fmt.Errorf("%d %s failed", n, plural(n, "check", "checks"))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&require, "require", nil, "tools that must be installed, such as go,node,docker")
	f.DurationVar(&timeout, "timeout", 5*time.Second, "time limit for each version probe")
	return cmd
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (a *app) writeDoctor(w io.Writer, res doctorResult) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, c := range res.Checks {
		if c.Status == doctor.Skip && !a.printer.Verbose() {
			continue
		}
		if a.printer.Quiet() && c.Status == doctor.OK {
			continue
		}
		msg := c.Message
		if c.Path != "" && c.Group == doctor.GroupPath {
			msg += ": " + c.Path
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", c.Status, c.Group, msg)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	s := res.Summary
	a.printer.Infof("%d ok, %d %s, %d %s", s.OK, s.Warn, plural(s.Warn, "warning", "warnings"), s.Fail, plural(s.Fail, "failure", "failures"))
	return nil
}

// --- env check ---

type envCheckResult struct {
	Source    string              `json:"source"`
	EnvFile   string              `json:"env_file,omitempty"`
	Variables []envcheck.Variable `json:"variables"`
	Missing   int                 `json:"missing"`
	Empty     int                 `json:"empty"`
}

func (a *app) envCheckCommand() *cobra.Command {
	var (
		from, envFile string
		allowEmpty    bool
	)
	cmd := &cobra.Command{
		Use:   "check [NAME...]",
		Short: "Validate environment variables",
		Long: `Check that the environment variables a project needs are set. Values are
never printed.

The names come from the arguments, or else from a template file: --from, or
the first of .env.example, .env.sample and .env.template in the current
directory. Every key in the template is required unless its line ends with
a comment starting with "optional", such as:

  SENTRY_DSN=   # optional: error reporting

--env-file also counts variables defined in a dotenv file (such as .env);
variables in the environment take precedence. A variable set to an empty
string is reported as empty and counts as missing unless --allow-empty is
given. On Windows, names are matched without regard to case.

The command exits with code 1 when a required variable is missing or empty.`,
		Example: a.examples(
			"env check",
			"env check DATABASE_URL API_KEY",
			"env check --from config/.env.example --env-file .env",
			"env check --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			var reqs []envcheck.Requirement
			source := "arguments"
			if len(args) > 0 {
				if from != "" {
					return clierr.Usage("give variable names or --from, not both")
				}
				for _, n := range args {
					if !dotenv.ValidKey(n) {
						return clierr.Usage("invalid variable name %q", n)
					}
					reqs = append(reqs, envcheck.Requirement{Name: n})
				}
			} else {
				path, err := findTemplate(from)
				if err != nil {
					return err
				}
				entries, err := readDotenv(path)
				if err != nil {
					return err
				}
				reqs, source = envcheck.Requirements(entries), path
			}
			insensitive := a.env.GOOS == "windows"
			sources := []envcheck.Source{{Name: envcheck.FromEnvironment, Lookup: envcheck.NewLookup(a.env.Environ, insensitive)}}
			if envFile != "" {
				entries, err := readDotenv(envFile)
				if err != nil {
					return err
				}
				sources = append(sources, envcheck.Source{Name: envFile, Lookup: envcheck.LookupFromEntries(entries, insensitive)})
			}
			res := envCheckResult{Source: source, EnvFile: envFile, Variables: envcheck.Check(reqs, sources)}
			bad := 0
			for _, v := range res.Variables {
				switch v.Status {
				case envcheck.StatusMissing:
					res.Missing++
				case envcheck.StatusEmpty:
					res.Empty++
				}
				if !v.Optional && (v.Status == envcheck.StatusMissing || v.Status == envcheck.StatusEmpty && !allowEmpty) {
					bad++
				}
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeEnvCheck(w, res) }); err != nil {
				return err
			}
			if bad > 0 {
				return fmt.Errorf("%d required %s missing or empty", bad, plural(bad, "variable is", "variables are"))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&from, "from", "", "template file whose keys are the required variables (default: .env.example)")
	f.StringVar(&envFile, "env-file", "", "also count variables defined in this dotenv file, such as .env")
	f.BoolVar(&allowEmpty, "allow-empty", false, "treat variables set to an empty string as present")
	return cmd
}

func findTemplate(from string) (string, error) {
	if from != "" {
		return from, nil
	}
	for _, name := range envcheck.TemplateNames {
		if fi, err := os.Stat(name); err == nil && !fi.IsDir() {
			return name, nil
		}
	}
	return "", clierr.Usage("no variable names given and no %s found here; name variables or use --from", strings.Join(envcheck.TemplateNames, ", "))
}

func readDotenv(path string) ([]dotenv.Entry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: file not found", filepath.Clean(path))
		}
		return nil, fileError(err)
	}
	entries, err := dotenv.Parse(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return entries, nil
}

func (a *app) writeEnvCheck(w io.Writer, res envCheckResult) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, v := range res.Variables {
		if a.printer.Quiet() && v.Status == envcheck.StatusSet {
			continue
		}
		note := ""
		if v.From != nil {
			note = "(" + *v.From + ")"
		}
		if v.Optional {
			note = strings.TrimSpace(note + " optional")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", v.Status, v.Name, note)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(res.Variables) == 0 {
		a.printer.Infof("%s lists no variables", res.Source)
	}
	return nil
}
