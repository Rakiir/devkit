// Package dockertest fakes the docker CLI for tests.
package dockertest

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/Rakiir/devkit/internal/docker"
)

// Fake answers docker commands from fixed responses, keyed by the
// space-joined arguments.
type Fake struct {
	mu       sync.Mutex
	Out      map[string]string // stdout per command
	Stderr   map[string]string // commands that fail, with their stderr
	Calls    []string
	Fallback func(args []string) (string, bool) // consulted for unknown commands

	// Attached commands (exec, logs): what they print and their exit code.
	AttachStdout string
	AttachStderr string
	AttachCode   int
}

// New returns a fake that answers the ping.
func New() *Fake {
	return &Fake{
		Out:    map[string]string{"version --format {{.Server.Version}}": "29.0.0\n"},
		Stderr: map[string]string{},
	}
}

// Run implements docker.Runner.
func (f *Fake) Run(_ context.Context, args ...string) ([]byte, error) {
	key := strings.Join(args, " ")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, key)
	if msg, ok := f.Stderr[key]; ok {
		return nil, &docker.Error{Args: args, Stderr: msg, Err: errors.New("exit status 1")}
	}
	if out, ok := f.Out[key]; ok {
		return []byte(out), nil
	}
	if f.Fallback != nil {
		if out, ok := f.Fallback(args); ok {
			return []byte(out), nil
		}
	}
	return nil, &docker.Error{Args: args, Stderr: "fake: unexpected command: docker " + key, Err: errors.New("exit status 1")}
}

// Attach implements docker.AttachFunc.
func (f *Fake) Attach(_ context.Context, _ io.Reader, stdout, stderr io.Writer, args ...string) (int, error) {
	f.mu.Lock()
	f.Calls = append(f.Calls, strings.Join(args, " "))
	f.mu.Unlock()
	if _, err := io.WriteString(stdout, f.AttachStdout); err != nil {
		return -1, err
	}
	if _, err := io.WriteString(stderr, f.AttachStderr); err != nil {
		return -1, err
	}
	return f.AttachCode, nil
}

// Client returns a docker client backed by f.
func (f *Fake) Client() *docker.Client { return docker.NewWithRunner(f.Run, f.Attach) }

// Called reports whether a command with this prefix was run.
func (f *Fake) Called(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.Calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}
