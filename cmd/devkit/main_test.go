package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestBinary builds the real executable and checks the behavior that only the
// process boundary can show: exit codes and the logical vs physical name.
func TestBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "devkit-test")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	run := func(env []string, args ...string) (string, string, int) {
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "HOME="+dir, "APPDATA="+dir, "DEVKIT_CONFIG=", "NO_COLOR=1")
		cmd.Env = append(cmd.Env, env...)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return stdout.String(), stderr.String(), code
	}

	if _, _, code := run(nil, "version"); code != 0 {
		t.Errorf("version exit = %d", code)
	}
	if _, stderr, code := run(nil, "nope"); code != 2 || !strings.Contains(stderr, "unknown command") {
		t.Errorf("unknown command: exit=%d stderr=%q", code, stderr)
	}
	stdout, _, _ := run([]string{"DEVKIT_COMMAND=mytools"}, "version", "--json")
	if !strings.Contains(stdout, `"name": "mytools"`) || !strings.Contains(stdout, `"executable": "devkit-test`) {
		t.Errorf("version JSON should show logical and physical names: %s", stdout)
	}
}
