package clierr

import (
	"errors"
	"fmt"
	"testing"
)

func TestExitCode(t *testing.T) {
	base := errors.New("boom")
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, ExitOK},
		{"plain", base, ExitGeneral},
		{"usage", Usage("bad flag %q", "x"), ExitUsage},
		{"environment", Environment(base, "docker not found"), ExitEnvironment},
		{"config", Config(base, "invalid config"), ExitGeneral},
		{"wrapped usage", fmt.Errorf("context: %w", Usage("bad")), ExitUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExitCode(tt.err); got != tt.want {
				t.Errorf("ExitCode() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestErrorMessage(t *testing.T) {
	base := errors.New("permission denied")
	tests := []struct {
		err  *Error
		want string
	}{
		{Environment(base, "cannot read %s", "x"), "cannot read x: permission denied"},
		{Usage("missing argument"), "missing argument"},
		{From(base), "permission denied"},
		{&Error{Kind: KindGeneral}, "general error"},
	}
	for _, tt := range tests {
		if got := tt.err.Error(); got != tt.want {
			t.Errorf("Error() = %q, want %q", got, tt.want)
		}
	}
}

func TestUnwrap(t *testing.T) {
	base := errors.New("root cause")
	if !errors.Is(Environment(base, "wrapper"), base) {
		t.Error("errors.Is should find the wrapped error")
	}
}

func TestFromNil(t *testing.T) {
	if From(nil) != nil {
		t.Error("From(nil) should be nil")
	}
}
