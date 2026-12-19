package bench

import (
	"context"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestHelperProcess is run as a child by the tests below.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("BENCH_HELPER") != "1" {
		return
	}
	ms, _ := strconv.Atoi(os.Getenv("BENCH_SLEEP_MS"))
	time.Sleep(time.Duration(ms) * time.Millisecond)
	code, _ := strconv.Atoi(os.Getenv("BENCH_EXIT"))
	os.Exit(code)
}

func helper(t *testing.T, label string) Command {
	return Command{Label: label, Argv: []string{os.Args[0], "-test.run=^TestHelperProcess$"}}
}

func TestRun(t *testing.T) {
	t.Setenv("BENCH_HELPER", "1")
	t.Setenv("BENCH_SLEEP_MS", "20")
	var progress []string
	res, err := Run(context.Background(), []Command{helper(t, "a")}, Options{Runs: 3, Warmup: 1,
		Progress: func(c, run int, warm bool) { progress = append(progress, strconv.FormatBool(warm)+strconv.Itoa(run)) }})
	if err != nil {
		t.Fatal(err)
	}
	r := res[0]
	if r.Runs != 3 || len(r.Times) != 3 || r.Min < 0.02 || r.Mean < r.Min || r.Max < r.Mean || r.Command != "a" {
		t.Errorf("result: %+v", r)
	}
	if len(progress) != 4 || progress[0] != "true1" || progress[3] != "false3" {
		t.Errorf("progress: %v", progress)
	}
}

func TestRunFailures(t *testing.T) {
	t.Setenv("BENCH_HELPER", "1")
	t.Setenv("BENCH_EXIT", "3")
	var fe *FailError
	if _, err := Run(context.Background(), []Command{helper(t, "bad")}, Options{Runs: 2}); !errors.As(err, &fe) || fe.Code != 3 {
		t.Errorf("err = %v", err)
	}
	res, err := Run(context.Background(), []Command{helper(t, "bad")}, Options{Runs: 2, IgnoreFailure: true})
	if err != nil || res[0].Failures != 2 {
		t.Errorf("ignore: %+v %v", res, err)
	}
	var se *StartError
	if _, err := Run(context.Background(), []Command{{Label: "nope", Argv: []string{"definitely-not-a-command-xyz"}}}, Options{Runs: 1}); !errors.As(err, &se) {
		t.Errorf("missing: %v", err)
	}
	if _, err := Run(context.Background(), nil, Options{}); err == nil {
		t.Error("zero runs: no error")
	}
}

func TestSummarizeAndCompare(t *testing.T) {
	r := Result{Times: []float64{1, 2, 3, 4}}
	summarize(&r)
	if r.Mean != 2.5 || r.Median != 2.5 || r.Min != 1 || r.Max != 4 || math.Abs(r.StdDev-1.2910) > 1e-3 {
		t.Errorf("summary: %+v", r)
	}
	fast, others := Compare([]Result{{Command: "slow", Mean: 3, StdDev: 0.3}, {Command: "fast", Mean: 1, StdDev: 0.1}})
	if fast != 1 || len(others) != 1 || others[0].Ratio != 3 || math.Abs(others[0].StdDev-3*math.Sqrt(0.02)) > 1e-9 {
		t.Errorf("compare: %d %+v", fast, others)
	}
	for s, want := range map[float64]string{2.5: "2.500 s", 0.0123: "12.3 ms", 0.0000456: "45.6 µs"} {
		if got := FormatSeconds(s); got != want {
			t.Errorf("FormatSeconds(%v) = %q", s, got)
		}
	}
	if c := Shell("windows", "dir"); c.Argv[0] != "cmd" {
		t.Errorf("shell: %v", c)
	}
}
