// Package cli wires DevKit's commands together with Cobra. It owns argument
// parsing, global flags and presentation; business logic lives in other
// packages so that it can be tested without Cobra.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/config"
	"github.com/Rakiir/devkit/internal/docker"
	"github.com/Rakiir/devkit/internal/env/doctor"
	"github.com/Rakiir/devkit/internal/output"
)

// DefaultCommandName is the logical command name used when DEVKIT_COMMAND is
// unset or empty.
const DefaultCommandName = "devkit"

// EnvCommandName is the environment variable that sets the logical command
// name shown in help, examples, errors and shell completions.
const EnvCommandName = "DEVKIT_COMMAND"

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CommandName returns the logical command name from DEVKIT_COMMAND, or
// DefaultCommandName when it is unset or empty. ok is false when the variable
// is set to a name that cannot be used as a command (for example one with
// spaces or path separators); the default is returned in that case.
func CommandName(getenv func(string) string) (name string, ok bool) {
	v := strings.TrimSpace(getenv(EnvCommandName))
	if v == "" {
		return DefaultCommandName, true
	}
	if !validName.MatchString(v) {
		return DefaultCommandName, false
	}
	return v, true
}

// Env is everything the application reads from the process. Passing it in
// keeps the application free of global state and easy to test.
type Env struct {
	Args       []string            // arguments without the program name
	Getenv     func(string) string // environment lookup
	Environ    []string            // full environment, for terminal detection
	GOOS       string              // runtime.GOOS, overridable in tests
	Executable string              // physical executable file name
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Now        func() time.Time // clock; time.Now when nil
}

// app holds the state of one invocation.
type app struct {
	env         Env
	name        string
	nameInvalid bool

	configPath  string
	configFound bool
	configFile  config.File
	settings    config.Settings
	printer     *output.Printer

	doctorSystem *doctor.System // replaces the real machine in env doctor tests

	// Test hooks for Docker and interactive selection.
	newDocker   func() (*docker.Client, error) // docker.New when nil
	pick        pickFunc                       // picker.Run when nil
	interactive *bool                          // overrides terminal detection

	// Test hooks for the network commands.
	netHooks netHooks
}

// Run executes the command line in env and returns the process exit code.
func Run(ctx context.Context, env Env) int {
	a := newApp(env)
	return a.execute(ctx, a.rootCommand(), env.Args)
}

func newApp(env Env) *app {
	if env.Now == nil {
		env.Now = time.Now
	}
	name, ok := CommandName(env.Getenv)
	return &app{env: env, name: name, nameInvalid: !ok}
}

func (a *app) execute(ctx context.Context, root *cobra.Command, args []string) int {
	root.SetArgs(args)

	cmd, err := root.ExecuteContextC(ctx)
	if err == nil {
		return clierr.ExitOK
	}
	err = classify(err)
	if a.printer == nil {
		// Setup did not finish (for example a flag parse error), so build a
		// printer from what we can tell without the config file.
		a.printer = a.fallbackPrinter(args)
	}
	hint := ""
	if clierr.ExitCode(err) == clierr.ExitUsage && cmd != nil {
		hint = fmt.Sprintf("Run '%s --help' for usage.", cmd.CommandPath())
	}
	a.printer.Error(err, hint)
	return clierr.ExitCode(err)
}

// classify maps errors produced by Cobra itself to usage errors.
func classify(err error) error {
	var ce *clierr.Error
	if errors.As(err, &ce) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return &clierr.Error{Kind: clierr.KindGeneral, Code: clierr.ExitGeneral, Message: "interrupted"}
	}
	msg := err.Error()
	for _, prefix := range []string{"unknown command", "unknown flag", "unknown shorthand flag", "flag needs an argument", "invalid argument", "required flag", "accepts ", "requires at least "} {
		if strings.HasPrefix(msg, prefix) {
			return clierr.Usage("%s", msg)
		}
	}
	return err
}

func (a *app) fallbackPrinter(args []string) *output.Printer {
	var o config.Overrides
	for _, arg := range args {
		switch arg {
		case "--json":
			o.Output = config.OutputJSON
		case "--no-color":
			o.Color = config.ColorNever
		}
	}
	s, err := config.Resolve(o, a.env.Getenv, config.File{})
	if err != nil {
		s, _ = config.Resolve(o, func(string) string { return "" }, config.File{})
	}
	return output.New(output.Options{
		Stdout:    a.env.Stdout,
		Stderr:    a.env.Stderr,
		Environ:   a.env.Environ,
		Output:    s.Output,
		Color:     s.Color,
		Verbosity: s.Verbosity,
	})
}

// examples formats usage examples with the logical command name.
func (a *app) examples(lines ...string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "  " + a.name + " " + l
	}
	return strings.Join(out, "\n")
}
