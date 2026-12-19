package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
)

type result struct {
	stdout string
	stderr string
	code   int
}

// harness runs the CLI in-process with an isolated environment. HOME points
// at a temporary directory so the user's real config file is never read.
type harness struct {
	t     *testing.T
	env   map[string]string
	extra []*cobra.Command
	ctx   context.Context
	stdin string
	now   time.Time // zero means the real clock
	setup func(a *app)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	home := t.TempDir()
	return &harness{
		t:   t,
		env: map[string]string{"HOME": home, "APPDATA": home},
		ctx: context.Background(),
	}
}

func (h *harness) writeConfig(content string) string {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		h.t.Fatal(err)
	}
	h.env["DEVKIT_CONFIG"] = path
	return path
}

func (h *harness) run(args ...string) result {
	h.t.Helper()
	var stdout, stderr bytes.Buffer
	var now func() time.Time
	if !h.now.IsZero() {
		now = func() time.Time { return h.now }
	}
	var environ []string
	for k, v := range h.env {
		environ = append(environ, k+"="+v)
	}
	a := newApp(Env{
		Args:       args,
		Getenv:     func(k string) string { return h.env[k] },
		Environ:    environ,
		GOOS:       runtime.GOOS,
		Executable: "devkit-bin",
		Stdin:      strings.NewReader(h.stdin),
		Stdout:     &stdout,
		Stderr:     &stderr,
		Now:        now,
	})
	if h.setup != nil {
		h.setup(a)
	}
	root := a.rootCommand()
	root.AddCommand(h.extra...)
	code := a.execute(h.ctx, root, args)
	return result{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", s, err)
	}
	return m
}

func TestCommandName(t *testing.T) {
	tests := []struct {
		value  string
		want   string
		wantOK bool
	}{
		{"", "devkit", true},
		{"   ", "devkit", true},
		{"mytools", "mytools", true},
		{" mytools ", "mytools", true},
		{"my-tools.v2", "my-tools.v2", true},
		{"my tools", "devkit", false},
		{"../evil", "devkit", false},
		{`C:\bin\x`, "devkit", false},
	}
	for _, tt := range tests {
		got, ok := CommandName(func(string) string { return tt.value })
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("CommandName(%q) = %q, %v; want %q, %v", tt.value, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestHelpUsesDefaultName(t *testing.T) {
	r := newHarness(t).run("--help")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "devkit version --json") {
		t.Errorf("help should show examples with the default name:\n%s", r.stdout)
	}
}

func TestConfiguredNameEverywhere(t *testing.T) {
	h := newHarness(t)
	h.env["DEVKIT_COMMAND"] = "mytools"

	checks := []struct {
		name   string
		args   []string
		stream func(result) string
	}{
		{"root help", []string{"--help"}, func(r result) string { return r.stdout }},
		{"subcommand help", []string{"config", "--help"}, func(r result) string { return r.stdout }},
		{"data help", []string{"data", "--help"}, func(r result) string { return r.stdout }},
		{"data json help", []string{"data", "json", "--help"}, func(r result) string { return r.stdout }},
		{"file help", []string{"file", "--help"}, func(r result) string { return r.stdout }},
		{"file hash help", []string{"file", "hash", "--help"}, func(r result) string { return r.stdout }},
		{"code help", []string{"code", "--help"}, func(r result) string { return r.stdout }},
		{"net help", []string{"net", "--help"}, func(r result) string { return r.stdout }},
		{"net port help", []string{"net", "port", "--help"}, func(r result) string { return r.stdout }},
		{"net http help", []string{"net", "http", "--help"}, func(r result) string { return r.stdout }},
		{"env help", []string{"env", "--help"}, func(r result) string { return r.stdout }},
		{"env doctor help", []string{"env", "doctor", "--help"}, func(r result) string { return r.stdout }},
		{"env check help", []string{"env", "check", "--help"}, func(r result) string { return r.stdout }},
		{"file clean help", []string{"file", "clean", "--help"}, func(r result) string { return r.stdout }},
		{"no args", nil, func(r result) string { return r.stdout }},
		{"error", []string{"bogus"}, func(r result) string { return r.stderr }},
		{"version", []string{"version"}, func(r result) string { return r.stdout }},
		{"bash completion", []string{"completion", "bash"}, func(r result) string { return r.stdout }},
		{"zsh completion", []string{"completion", "zsh"}, func(r result) string { return r.stdout }},
		{"fish completion", []string{"completion", "fish"}, func(r result) string { return r.stdout }},
		{"powershell completion", []string{"completion", "powershell"}, func(r result) string { return r.stdout }},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			out := c.stream(h.run(c.args...))
			if !strings.Contains(out, "mytools") {
				t.Errorf("output does not mention mytools:\n%s", out)
			}
			if strings.Contains(out, "devkit") {
				t.Errorf("output still mentions devkit:\n%s", out)
			}
		})
	}
}

func TestInvalidConfiguredNameFallsBack(t *testing.T) {
	h := newHarness(t)
	h.env["DEVKIT_COMMAND"] = "bad name"
	r := h.run("version")
	if r.code != 0 {
		t.Fatalf("exit %d", r.code)
	}
	if !strings.HasPrefix(r.stdout, "devkit ") {
		t.Errorf("stdout = %q", r.stdout)
	}
	if !strings.Contains(r.stderr, "DEVKIT_COMMAND") {
		t.Errorf("expected a warning about DEVKIT_COMMAND, got %q", r.stderr)
	}
}

func TestVersion(t *testing.T) {
	h := newHarness(t)

	t.Run("human", func(t *testing.T) {
		r := h.run("version")
		if r.code != 0 || !strings.HasPrefix(r.stdout, "devkit ") {
			t.Errorf("code=%d stdout=%q", r.code, r.stdout)
		}
	})
	t.Run("flag", func(t *testing.T) {
		if a, b := h.run("--version").stdout, h.run("version").stdout; a != b {
			t.Errorf("--version %q differs from version %q", a, b)
		}
	})
	t.Run("quiet", func(t *testing.T) {
		r := h.run("version", "--quiet")
		if strings.Contains(r.stdout, "devkit") || strings.TrimSpace(r.stdout) == "" {
			t.Errorf("quiet should print only the version, got %q", r.stdout)
		}
	})
	t.Run("verbose", func(t *testing.T) {
		r := h.run("version", "--verbose")
		for _, want := range []string{"executable", "devkit-bin", "platform"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("verbose output missing %q:\n%s", want, r.stdout)
			}
		}
	})
	t.Run("json", func(t *testing.T) {
		r := h.run("version", "--json")
		m := decodeJSON(t, r.stdout)
		for _, key := range []string{"name", "executable", "version", "commit", "date", "go_version", "platform"} {
			if _, ok := m[key]; !ok {
				t.Errorf("JSON missing %q: %s", key, r.stdout)
			}
		}
		if m["executable"] != "devkit-bin" || m["name"] != "devkit" {
			t.Errorf("name/executable wrong: %v", m)
		}
	})
	t.Run("json with configured name", func(t *testing.T) {
		h2 := newHarness(t)
		h2.env["DEVKIT_COMMAND"] = "mytools"
		m := decodeJSON(t, h2.run("--version", "--json").stdout)
		if m["name"] != "mytools" || m["executable"] != "devkit-bin" {
			t.Errorf("logical and physical names not distinguished: %v", m)
		}
	})
}

func TestExitCodes(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"--help"}, clierr.ExitOK},
		{"no args", nil, clierr.ExitOK},
		{"unknown command", []string{"bogus"}, clierr.ExitUsage},
		{"unknown subcommand", []string{"config", "bogus"}, clierr.ExitUsage},
		{"unknown shell", []string{"completion", "nosh"}, clierr.ExitUsage},
		{"completion alone", []string{"completion"}, clierr.ExitOK},
		{"unknown flag", []string{"--bogus"}, clierr.ExitUsage},
		{"unknown shorthand", []string{"-Z"}, clierr.ExitUsage},
		{"extra argument", []string{"version", "extra"}, clierr.ExitUsage},
		{"verbose and quiet", []string{"version", "-v", "-q"}, clierr.ExitUsage},
		{"bad bool value", []string{"--json=maybe", "version"}, clierr.ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newHarness(t).run(tt.args...)
			if r.code != tt.want {
				t.Errorf("exit = %d, want %d (stderr: %s)", r.code, tt.want, r.stderr)
			}
			if tt.want == clierr.ExitUsage && !strings.Contains(r.stderr, "--help") {
				t.Errorf("usage error should include a help hint: %q", r.stderr)
			}
		})
	}
}

func TestJSONErrors(t *testing.T) {
	r := newHarness(t).run("--json", "bogus")
	if r.code != clierr.ExitUsage {
		t.Fatalf("exit %d", r.code)
	}
	if r.stdout != "" {
		t.Errorf("stdout should be empty, got %q", r.stdout)
	}
	m := decodeJSON(t, r.stderr)
	e, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error object: %s", r.stderr)
	}
	if e["kind"] != "usage" || e["exit_code"] != float64(2) || e["message"] == "" {
		t.Errorf("unexpected error object: %v", e)
	}
}

func TestJSONErrorsFromEnv(t *testing.T) {
	h := newHarness(t)
	h.env["DEVKIT_OUTPUT"] = "json"
	r := h.run("--bogus")
	decodeJSON(t, r.stderr)
}

func TestConfigFile(t *testing.T) {
	t.Run("missing file works", func(t *testing.T) {
		h := newHarness(t)
		h.env["DEVKIT_CONFIG"] = filepath.Join(t.TempDir(), "missing.yaml")
		r := h.run("config", "show", "--json")
		if r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		m := decodeJSON(t, r.stdout)
		if m["config_exists"] != false || m["output"] != "json" {
			t.Errorf("unexpected: %v", m)
		}
	})

	t.Run("file values apply", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig("output: json\nverbosity: quiet\n")
		r := h.run("config", "show")
		m := decodeJSON(t, r.stdout)
		sources := m["sources"].(map[string]any)
		if m["verbosity"] != "quiet" || sources["output"] != "file" {
			t.Errorf("unexpected: %v", m)
		}
	})

	t.Run("env beats file, flag beats env", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig("output: json\n")
		h.env["DEVKIT_OUTPUT"] = "human"
		if r := h.run("config", "show"); strings.HasPrefix(r.stdout, "{") {
			t.Errorf("env should override file: %s", r.stdout)
		}
		m := decodeJSON(t, h.run("config", "show", "--json").stdout)
		if m["sources"].(map[string]any)["output"] != "flag" {
			t.Errorf("flag should win: %v", m)
		}
	})

	t.Run("invalid file", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig("output: xml\n")
		r := h.run("version")
		if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "config") {
			t.Errorf("code=%d stderr=%q", r.code, r.stderr)
		}
	})

	t.Run("invalid file with json flag", func(t *testing.T) {
		h := newHarness(t)
		h.writeConfig("bogus_key: 1\n")
		r := h.run("version", "--json")
		m := decodeJSON(t, r.stderr)
		if m["error"].(map[string]any)["kind"] != "config" {
			t.Errorf("unexpected: %v", m)
		}
	})

	t.Run("invalid env", func(t *testing.T) {
		h := newHarness(t)
		h.env["DEVKIT_VERBOSITY"] = "loud"
		r := h.run("version")
		if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "DEVKIT_VERBOSITY") {
			t.Errorf("code=%d stderr=%q", r.code, r.stderr)
		}
	})

	t.Run("unreadable file", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("file permissions not enforced")
		}
		h := newHarness(t)
		path := h.writeConfig("output: json\n")
		if err := os.Chmod(path, 0o000); err != nil {
			t.Fatal(err)
		}
		r := h.run("version")
		if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "permission denied") {
			t.Errorf("code=%d stderr=%q", r.code, r.stderr)
		}
	})

	t.Run("config path", func(t *testing.T) {
		h := newHarness(t)
		path := h.writeConfig("")
		r := h.run("config", "path")
		if strings.TrimSpace(r.stdout) != path {
			t.Errorf("got %q, want %q", r.stdout, path)
		}
	})
}

// countCommand is a stand-in for a real command with its own flags.
func countCommand(got *int) *cobra.Command {
	cmd := &cobra.Command{
		Use: "count",
		RunE: func(cmd *cobra.Command, _ []string) error {
			*got, _ = cmd.Flags().GetInt("n")
			return nil
		},
	}
	cmd.Flags().Int("n", 1, "a number")
	return cmd
}

func TestCommandDefaultsFromConfig(t *testing.T) {
	var got int
	h := newHarness(t)
	h.extra = []*cobra.Command{countCommand(&got)}
	h.writeConfig("commands:\n  count:\n    n: 5\n    missing: 1\n")

	r := h.run("count")
	if r.code != 0 || got != 5 {
		t.Fatalf("code=%d n=%d stderr=%s", r.code, got, r.stderr)
	}
	if !strings.Contains(r.stderr, `no flag "missing"`) {
		t.Errorf("expected warning about unknown flag, got %q", r.stderr)
	}

	h.extra = []*cobra.Command{countCommand(&got)}
	if r := h.run("count", "--n", "9"); r.code != 0 || got != 9 {
		t.Errorf("explicit flag should win: code=%d n=%d", r.code, got)
	}

	h.extra = []*cobra.Command{countCommand(&got)}
	h.writeConfig("commands:\n  count:\n    n: notanumber\n")
	if r := h.run("count"); r.code != clierr.ExitGeneral {
		t.Errorf("invalid default should fail: code=%d", r.code)
	}
}

func TestColor(t *testing.T) {
	h := newHarness(t)
	h.env["DEVKIT_COLOR"] = "always"
	if r := h.run("bogus"); !strings.Contains(r.stderr, "\x1b[") {
		t.Errorf("expected ANSI codes with DEVKIT_COLOR=always: %q", r.stderr)
	}
	if r := h.run("version", "--no-color", "--extra"); strings.Contains(r.stderr, "\x1b[") {
		t.Errorf("--no-color output contains ANSI codes: %q", r.stderr)
	}
	h.env["DEVKIT_COLOR"] = ""
	h.env["NO_COLOR"] = "1"
	if r := h.run("config", "show"); strings.Contains(r.stdout, "\x1b[") {
		t.Errorf("NO_COLOR output contains ANSI codes: %q", r.stdout)
	}
}

func TestQuietSuppressesInfo(t *testing.T) {
	h := newHarness(t)
	h.env["DEVKIT_CONFIG"] = filepath.Join(t.TempDir(), "missing.yaml")
	if r := h.run("config", "path"); !strings.Contains(r.stderr, "does not exist") {
		t.Errorf("expected info note, got %q", r.stderr)
	}
	if r := h.run("config", "path", "-q"); r.stderr != "" {
		t.Errorf("quiet should suppress info, got %q", r.stderr)
	}
}

func TestVerboseDiagnosticsGoToStderr(t *testing.T) {
	r := newHarness(t).run("version", "--verbose")
	if !strings.Contains(r.stderr, "config") {
		t.Errorf("expected diagnostics on stderr, got %q", r.stderr)
	}
	if strings.Contains(r.stdout, "level=") {
		t.Errorf("diagnostics leaked to stdout: %q", r.stdout)
	}
}

func TestCanceledContext(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.ctx = ctx
	h.extra = []*cobra.Command{{
		Use:  "wait",
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Context().Err() },
	}}
	r := h.run("wait")
	if r.code != clierr.ExitGeneral || !strings.Contains(r.stderr, "interrupted") {
		t.Errorf("code=%d stderr=%q", r.code, r.stderr)
	}
}

func TestEnvironmentErrorExitCode(t *testing.T) {
	h := newHarness(t)
	h.extra = []*cobra.Command{{
		Use: "needs-tool",
		RunE: func(*cobra.Command, []string) error {
			return clierr.Environment(nil, "docker is not installed")
		},
	}}
	if r := h.run("needs-tool"); r.code != clierr.ExitEnvironment {
		t.Errorf("exit = %d, want %d", r.code, clierr.ExitEnvironment)
	}
}
