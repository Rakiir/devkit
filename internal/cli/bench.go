package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/bench"
	"github.com/Rakiir/devkit/internal/clierr"
)

type benchResult struct {
	Results    []bench.Result     `json:"results"`
	Fastest    string             `json:"fastest,omitempty"`
	Comparison []bench.Comparison `json:"comparison,omitempty"`
}

func (a *app) benchCommand() *cobra.Command {
	var (
		runs, warmup              int
		ignoreFailure, showOutput bool
	)
	cmd := &cobra.Command{
		Use:   "bench <command>... | bench [flags] -- <program> [args...]",
		Short: "Time commands and compare them",
		Long: `Run commands several times and report how long they take: the mean and
standard deviation, the median and range, and the mean user and system CPU
time. With several commands, the summary says how many times faster the
fastest one is than each of the others.

Each argument is one command line, run through the shell ("sh -c" on
Linux and macOS, "cmd /C" on Windows), so quote it. After "--" the rest is
one program and its arguments, run without a shell, which also keeps shell
start-up time out of the measurement.

Warm-up runs (--warmup) fill caches and are not timed. Command output is
discarded unless --show-output is given. A run that exits with a non-zero
code stops the benchmark, unless --ignore-failure is set.

Only run commands you trust: they run exactly as given, as many times as
asked.`,
		Example: a.examples(
			`bench "sleep 0.1"`,
			`bench -r 20 "grep -r TODO ." "rg TODO"`,
			"bench --warmup 2 -- go build ./...",
			`bench "npm test" --ignore-failure --json`,
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			if runs < 1 {
				return clierr.Usage("--runs must be at least 1")
			}
			if warmup < 0 {
				return clierr.Usage("--warmup must be 0 or more")
			}
			var cmds []bench.Command
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				if dash > 0 {
					return clierr.Usage("put either quoted commands or one command after --, not both")
				}
				if len(args) == 0 {
					return clierr.Usage("no command after --")
				}
				cmds = []bench.Command{{Label: strings.Join(args, " "), Argv: args}}
			} else {
				for _, line := range args {
					if strings.TrimSpace(line) == "" {
						return clierr.Usage("empty command")
					}
					cmds = append(cmds, bench.Shell(a.env.GOOS, line))
				}
			}
			if len(cmds) == 0 {
				return clierr.Usage("name at least one command to time")
			}
			opts := bench.Options{Runs: runs, Warmup: warmup, IgnoreFailure: ignoreFailure}
			if showOutput {
				opts.Stdout, opts.Stderr = a.env.Stderr, a.env.Stderr // keep stdout for results
			}
			opts.Progress = func(c, run int, warm bool) {
				if run == 1 && (warm || warmup == 0) {
					a.printer.Infof("benchmark %d/%d: %s (%d runs)", c+1, len(cmds), cmds[c].Label, runs)
				}
			}
			results, err := bench.Run(cmd.Context(), cmds, opts)
			if err != nil {
				var se *bench.StartError
				if errors.As(err, &se) {
					return clierr.Environment(se.Err, "cannot run %q", se.Command)
				}
				return err
			}
			res := benchResult{Results: results}
			if len(results) > 1 {
				fastest, others := bench.Compare(results)
				res.Fastest, res.Comparison = results[fastest].Command, others
			}
			return a.printer.Result(res, func(w io.Writer) error { return writeBench(w, res) })
		},
	}
	f := cmd.Flags()
	f.IntVarP(&runs, "runs", "r", 10, "timed runs per command")
	f.IntVarP(&warmup, "warmup", "w", 1, "untimed runs before timing")
	f.BoolVar(&ignoreFailure, "ignore-failure", false, "keep timing when a command exits with a non-zero code")
	f.BoolVar(&showOutput, "show-output", false, "show the commands' output (on stderr)")
	return cmd
}

func writeBench(w io.Writer, res benchResult) error {
	var b strings.Builder
	for i, r := range res.Results {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s\n", r.Command)
		fmt.Fprintf(&b, "  time    %s ± %s  (mean ± σ, %d %s)\n", bench.FormatSeconds(r.Mean), bench.FormatSeconds(r.StdDev), r.Runs, plural(r.Runs, "run", "runs"))
		fmt.Fprintf(&b, "  range   %s … %s  (median %s)\n", bench.FormatSeconds(r.Min), bench.FormatSeconds(r.Max), bench.FormatSeconds(r.Median))
		fmt.Fprintf(&b, "  cpu     user %s, system %s  (mean)\n", bench.FormatSeconds(r.User), bench.FormatSeconds(r.System))
		if r.Failures > 0 {
			fmt.Fprintf(&b, "  failed  %d of %d runs exited with a non-zero code\n", r.Failures, r.Runs)
		}
	}
	if len(res.Comparison) > 0 {
		fmt.Fprintf(&b, "\n%s is the fastest:\n", res.Fastest)
		for _, c := range res.Comparison {
			fmt.Fprintf(&b, "  %.2f ± %.2f times faster than %s\n", c.Ratio, c.StdDev, c.Command)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
