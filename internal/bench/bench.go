// Package bench times commands: it runs each one several times and reports
// the mean, spread and CPU time, like a small hyperfine.
package bench

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"slices"
	"time"
)

// Command is one command to time.
type Command struct {
	Label string   // how the command is shown
	Argv  []string // program and arguments
}

// Shell returns the command that runs line through the platform shell:
// "sh -c" on Unix and "cmd /C" on Windows.
func Shell(goos, line string) Command {
	if goos == "windows" {
		return Command{Label: line, Argv: []string{"cmd", "/C", line}}
	}
	return Command{Label: line, Argv: []string{"sh", "-c", line}}
}

// Options control a benchmark.
type Options struct {
	Runs          int // timed runs per command (at least 1)
	Warmup        int // untimed runs first
	IgnoreFailure bool
	Dir           string
	Stdout        io.Writer // where command output goes; discarded when nil
	Stderr        io.Writer
	// Progress, when set, is called before each run (warmup runs have
	// warmup set).
	Progress func(cmd int, run int, warmup bool)
}

// Result holds the timings of one command, in seconds.
type Result struct {
	Command  string    `json:"command"`
	Runs     int       `json:"runs"`
	Mean     float64   `json:"mean"`
	StdDev   float64   `json:"stddev"`
	Median   float64   `json:"median"`
	Min      float64   `json:"min"`
	Max      float64   `json:"max"`
	User     float64   `json:"user"`   // mean user CPU time
	System   float64   `json:"system"` // mean system CPU time
	Times    []float64 `json:"times"`
	Failures int       `json:"failures"` // runs that exited with a non-zero code
}

// FailError means a command exited with a non-zero code.
type FailError struct {
	Command string
	Code    int
}

func (e *FailError) Error() string {
	return fmt.Sprintf("%q exited with code %d (use --ignore-failure to time it anyway)", e.Command, e.Code)
}

// StartError means a command could not be started.
type StartError struct {
	Command string
	Err     error
}

func (e *StartError) Error() string { return fmt.Sprintf("cannot run %q: %v", e.Command, e.Err) }
func (e *StartError) Unwrap() error { return e.Err }

// Run times each command.
func Run(ctx context.Context, cmds []Command, opts Options) ([]Result, error) {
	if opts.Runs < 1 {
		return nil, errors.New("runs must be at least 1")
	}
	out := make([]Result, 0, len(cmds))
	for ci, c := range cmds {
		r := Result{Command: c.Label}
		var user, sys float64
		for i := 0; i < opts.Warmup+opts.Runs; i++ {
			warm := i < opts.Warmup
			if opts.Progress != nil {
				run := i + 1
				if !warm {
					run = i - opts.Warmup + 1
				}
				opts.Progress(ci, run, warm)
			}
			wall, u, s, code, err := once(ctx, c, opts)
			if err != nil {
				return out, err
			}
			if code != 0 {
				if !opts.IgnoreFailure {
					return out, &FailError{Command: c.Label, Code: code}
				}
				if !warm {
					r.Failures++
				}
			}
			if warm {
				continue
			}
			r.Times = append(r.Times, wall)
			user += u
			sys += s
		}
		summarize(&r)
		r.User, r.System = user/float64(r.Runs), sys/float64(r.Runs)
		out = append(out, r)
	}
	return out, nil
}

func once(ctx context.Context, c Command, opts Options) (wall, user, sys float64, code int, err error) {
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Dir = opts.Dir
	cmd.Stdout, cmd.Stderr = opts.Stdout, opts.Stderr
	start := time.Now()
	err = cmd.Run()
	wall = time.Since(start).Seconds()
	if ctx.Err() != nil {
		return 0, 0, 0, 0, ctx.Err()
	}
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee):
		code = ee.ExitCode()
	case err != nil:
		return 0, 0, 0, 0, &StartError{Command: c.Label, Err: err}
	}
	if ps := cmd.ProcessState; ps != nil {
		user, sys = ps.UserTime().Seconds(), ps.SystemTime().Seconds()
	}
	return wall, user, sys, code, nil
}

func summarize(r *Result) {
	t := r.Times
	r.Runs = len(t)
	if r.Runs == 0 {
		return
	}
	sorted := slices.Clone(t)
	slices.Sort(sorted)
	r.Min, r.Max = sorted[0], sorted[len(sorted)-1]
	if n := len(sorted); n%2 == 1 {
		r.Median = sorted[n/2]
	} else {
		r.Median = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	var sum float64
	for _, v := range t {
		sum += v
	}
	r.Mean = sum / float64(r.Runs)
	if r.Runs > 1 {
		var sq float64
		for _, v := range t {
			sq += (v - r.Mean) * (v - r.Mean)
		}
		r.StdDev = math.Sqrt(sq / float64(r.Runs-1))
	}
}

// Comparison says how much slower a command is than the fastest.
type Comparison struct {
	Command string  `json:"command"`
	Ratio   float64 `json:"ratio"`  // mean / fastest mean
	StdDev  float64 `json:"stddev"` // of the ratio, propagated from both
}

// Compare returns the index of the fastest result (by mean) and how the
// others compare to it.
func Compare(results []Result) (fastest int, others []Comparison) {
	for i, r := range results {
		if r.Mean < results[fastest].Mean {
			fastest = i
		}
	}
	f := results[fastest]
	for i, r := range results {
		if i == fastest || f.Mean == 0 {
			continue
		}
		ratio := r.Mean / f.Mean
		sd := ratio * math.Sqrt(math.Pow(r.StdDev/r.Mean, 2)+math.Pow(f.StdDev/f.Mean, 2))
		others = append(others, Comparison{Command: r.Command, Ratio: ratio, StdDev: sd})
	}
	return fastest, others
}

// FormatSeconds shows a duration in seconds with a fitting unit.
func FormatSeconds(s float64) string {
	switch {
	case s == 0:
		return "0 s"
	case s >= 1:
		return fmt.Sprintf("%.3f s", s)
	case s >= 1e-3:
		return fmt.Sprintf("%.1f ms", s*1e3)
	}
	return fmt.Sprintf("%.1f µs", s*1e6)
}
