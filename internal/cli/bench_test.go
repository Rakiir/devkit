package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
)

// TestBenchHelper is the command timed by TestBench.
func TestBenchHelper(t *testing.T) {
	if os.Getenv("DEVKIT_BENCH_HELPER") == "" {
		return
	}
	if os.Getenv("DEVKIT_BENCH_HELPER") == "fail" {
		os.Exit(4)
	}
	os.Exit(0)
}

func TestBench(t *testing.T) {
	t.Setenv("DEVKIT_BENCH_HELPER", "ok")
	self := []string{os.Args[0], "-test.run=^TestBenchHelper$"}
	h := newHarness(t)

	r := h.run(append([]string{"bench", "-r", "2", "-w", "0", "--"}, self...)...)
	if r.code != 0 || !strings.Contains(r.stdout, "mean ± σ, 2 runs") || !strings.Contains(r.stderr, "benchmark 1/1") {
		t.Errorf("bench: %d %q %q", r.code, r.stdout, r.stderr)
	}
	m := decodeJSON(t, h.run(append([]string{"bench", "-r", "1", "--json", "--"}, self...)...).stdout)
	if res := m["results"].([]any); len(res) != 1 || res[0].(map[string]any)["runs"] != float64(1) {
		t.Errorf("json: %v", m)
	}

	t.Setenv("DEVKIT_BENCH_HELPER", "fail")
	if r := h.run(append([]string{"bench", "-r", "1", "--"}, self...)...); r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "exited with code 4") {
		t.Errorf("failure: %d %q", r.code, r.stderr)
	}
	r = h.run(append([]string{"bench", "-r", "2", "-w", "0", "--ignore-failure", "--"}, self...)...)
	if r.code != 0 || !strings.Contains(r.stdout, "2 of 2 runs exited") {
		t.Errorf("ignore failure: %d %q", r.code, r.stdout)
	}

	if r := h.run("bench", "-r", "1", "--", "definitely-not-a-command-xyz"); r.code != clierr.ExitEnvironment {
		t.Errorf("missing program: %d", r.code)
	}
	for _, args := range [][]string{
		{"bench"},
		{"bench", "-r", "0", "x"},
		{"bench", "-w", "-1", "x"},
		{"bench", "x", "--", "y"},
		{"bench", "--"},
		{"bench", " "},
	} {
		if r := h.run(args...); r.code != clierr.ExitUsage {
			t.Errorf("%v: %d %q", args, r.code, r.stderr)
		}
	}
}

func TestBenchShellCompare(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	r := newHarness(t).run("bench", "-r", "2", "-w", "0", "true", "sleep 0.05")
	if r.code != 0 || !strings.Contains(r.stdout, "true is the fastest") || !strings.Contains(r.stdout, "times faster than sleep 0.05") {
		t.Errorf("compare: %d %q %q", r.code, r.stdout, r.stderr)
	}
}
