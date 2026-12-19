// Package docker talks to Docker through the docker command-line client,
// so it works with whatever context, socket or remote host the user's
// docker CLI is set up for, and needs no SDK.
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// ErrNoDocker is returned when the docker client is not on PATH.
var ErrNoDocker = errors.New("docker is not installed or not on PATH")

// DaemonError means the docker client could not reach the daemon.
type DaemonError struct{ Detail string }

func (e *DaemonError) Error() string {
	return "cannot reach the Docker daemon (is Docker running?): " + e.Detail
}

// Error is a docker command that failed.
type Error struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	msg := firstLine(e.Stderr)
	msg = strings.TrimPrefix(msg, "Error response from daemon: ")
	msg = strings.TrimPrefix(msg, "Error: ")
	if msg == "" {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("docker %s: %s", strings.Join(subcommand(e.Args), " "), msg)
}

func (e *Error) Unwrap() error { return e.Err }

func subcommand(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") || len(out) == 2 {
			break
		}
		out = append(out, a)
	}
	return out
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// Runner runs the docker client with args and returns its stdout. The
// error, if any, carries stderr. Tests replace it with a fake.
type Runner func(ctx context.Context, args ...string) ([]byte, error)

// AttachFunc runs docker with standard streams connected and returns its
// exit code. Tests replace it with a fake.
type AttachFunc func(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) (int, error)

// Client runs docker commands.
type Client struct {
	run    Runner
	attach AttachFunc
	bin    string
}

// New returns a client for the docker executable on PATH.
func New() (*Client, error) {
	bin, err := exec.LookPath("docker")
	if err != nil {
		return nil, ErrNoDocker
	}
	c := &Client{bin: bin}
	c.run, c.attach = c.exec, c.execAttached
	return c, nil
}

// NewWithRunner returns a client that runs commands through r and attached
// commands through attach.
func NewWithRunner(r Runner, attach AttachFunc) *Client {
	return &Client{run: r, attach: attach, bin: "docker"}
}

func (c *Client) exec(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.bin, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return stdout.Bytes(), &Error{Args: args, Stderr: stderr.String(), Err: err}
	}
	return stdout.Bytes(), nil
}

// Run runs docker with args and returns stdout. A daemon that cannot be
// reached is reported as a *DaemonError.
func (c *Client) Run(ctx context.Context, args ...string) ([]byte, error) {
	out, err := c.run(ctx, args...)
	if err != nil {
		return out, classify(err)
	}
	return out, nil
}

var daemonDown = []string{
	"cannot connect to the docker daemon",
	"failed to connect to the docker api",
	"error during connect",
	"is the docker daemon running",
	"docker daemon is not running",
}

func classify(err error) error {
	var de *Error
	if !errors.As(err, &de) {
		return err
	}
	lower := strings.ToLower(de.Stderr)
	for _, s := range daemonDown {
		if strings.Contains(lower, s) {
			return &DaemonError{Detail: firstLine(de.Stderr)}
		}
	}
	return err
}

// Ping checks that the daemon is reachable.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Run(ctx, "version", "--format", "{{.Server.Version}}")
	return err
}

// JSONLines runs docker with a "--format {{json .}}" style command and
// decodes one T per output line.
func JSONLines[T any](ctx context.Context, c *Client, args ...string) ([]T, error) {
	out, err := c.Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	var items []T
	for _, line := range bytes.Split(out, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var v T
		if err := json.Unmarshal(line, &v); err != nil {
			return nil, fmt.Errorf("docker %s: unexpected output: %w", strings.Join(subcommand(args), " "), err)
		}
		items = append(items, v)
	}
	return items, nil
}

// Attach runs docker with the given standard streams connected, for
// interactive or streaming commands (exec, logs). It returns the exit code
// of docker; err is set only when docker could not be started.
func (c *Client) Attach(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) (int, error) {
	return c.attach(ctx, stdin, stdout, stderr, args...)
}

func (c *Client) execAttached(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, c.bin, args...)
	// When stdin is the real terminal (an *os.File), docker gets it
	// directly, so "docker exec -t" works.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}
