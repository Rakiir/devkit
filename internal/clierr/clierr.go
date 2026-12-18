// Package clierr defines the structured errors and exit codes shared by all
// commands.
package clierr

import (
	"errors"
	"fmt"
)

// Exit codes used by every command. See docs/exit-codes.md.
const (
	ExitOK          = 0 // Success.
	ExitGeneral     = 1 // General error.
	ExitUsage       = 2 // Invalid arguments or usage.
	ExitEnvironment = 3 // External dependency or environment failure.
)

// Kind is a short, stable identifier for a class of error. It appears in
// JSON output as "kind".
type Kind string

// Error kinds.
const (
	KindGeneral     Kind = "general"
	KindUsage       Kind = "usage"
	KindEnvironment Kind = "environment"
	KindConfig      Kind = "config"
)

// Error is an error that carries an exit code and a kind.
type Error struct {
	Kind    Kind
	Code    int
	Message string
	Err     error
}

func (e *Error) Error() string {
	switch {
	case e.Message != "" && e.Err != nil:
		return e.Message + ": " + e.Err.Error()
	case e.Message != "":
		return e.Message
	case e.Err != nil:
		return e.Err.Error()
	default:
		return string(e.Kind) + " error"
	}
}

func (e *Error) Unwrap() error { return e.Err }

// Usage returns an error for invalid arguments or flags (exit code 2).
func Usage(format string, a ...any) *Error {
	return &Error{Kind: KindUsage, Code: ExitUsage, Message: fmt.Sprintf(format, a...)}
}

// Environment returns an error for a missing dependency or a broken
// environment (exit code 3).
func Environment(err error, format string, a ...any) *Error {
	return &Error{Kind: KindEnvironment, Code: ExitEnvironment, Message: fmt.Sprintf(format, a...), Err: err}
}

// Config returns an error for an unreadable or invalid configuration file
// (exit code 1).
func Config(err error, format string, a ...any) *Error {
	return &Error{Kind: KindConfig, Code: ExitGeneral, Message: fmt.Sprintf(format, a...), Err: err}
}

// From converts any error to an *Error. Errors that are not already an
// *Error become general errors (exit code 1).
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Kind: KindGeneral, Code: ExitGeneral, Err: err}
}

// ExitCode returns the exit code for err: 0 for nil.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	return From(err).Code
}
