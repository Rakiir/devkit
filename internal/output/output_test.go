package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/config"
)

func newPrinter(format, verbosity, color string) (*Printer, *bytes.Buffer, *bytes.Buffer) {
	var out, errBuf bytes.Buffer
	p := New(Options{Stdout: &out, Stderr: &errBuf, Output: format, Verbosity: verbosity, Color: color})
	return p, &out, &errBuf
}

func TestResultHuman(t *testing.T) {
	p, out, _ := newPrinter(config.OutputHuman, config.VerbosityNormal, config.ColorNever)
	err := p.Result(map[string]int{"n": 1}, func(w io.Writer) error {
		_, err := fmt.Fprintln(w, "one")
		return err
	})
	if err != nil || out.String() != "one\n" {
		t.Errorf("err=%v out=%q", err, out.String())
	}
}

func TestResultJSON(t *testing.T) {
	p, out, _ := newPrinter(config.OutputJSON, config.VerbosityNormal, config.ColorAlways)
	called := false
	err := p.Result(map[string]string{"url": "a&b<c>"}, func(io.Writer) error {
		called = true
		return nil
	})
	if err != nil || called {
		t.Fatalf("err=%v humanCalled=%v", err, called)
	}
	var m map[string]string
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", out.String(), err)
	}
	if m["url"] != "a&b<c>" || strings.Contains(out.String(), `\u0026`) {
		t.Errorf("JSON should not HTML-escape: %q", out.String())
	}
	if strings.Contains(out.String(), "\x1b[") {
		t.Errorf("JSON must not contain ANSI codes: %q", out.String())
	}
}

func TestInfoAndWarn(t *testing.T) {
	tests := []struct {
		name      string
		format    string
		verbosity string
		wantInfo  bool
		wantWarn  bool
	}{
		{"normal", config.OutputHuman, config.VerbosityNormal, true, true},
		{"quiet", config.OutputHuman, config.VerbosityQuiet, false, false},
		{"json", config.OutputJSON, config.VerbosityNormal, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, out, errBuf := newPrinter(tt.format, tt.verbosity, config.ColorNever)
			p.Infof("info %d", 1)
			if got := strings.Contains(errBuf.String(), "info 1"); got != tt.wantInfo {
				t.Errorf("info shown = %v, want %v (%q)", got, tt.wantInfo, errBuf.String())
			}
			errBuf.Reset()
			p.Warnf("careful")
			if got := strings.Contains(errBuf.String(), "careful"); got != tt.wantWarn {
				t.Errorf("warn shown = %v, want %v (%q)", got, tt.wantWarn, errBuf.String())
			}
			if out.Len() != 0 {
				t.Errorf("diagnostics leaked to stdout: %q", out.String())
			}
		})
	}
}

func TestErrorHuman(t *testing.T) {
	p, out, errBuf := newPrinter(config.OutputHuman, config.VerbosityQuiet, config.ColorNever)
	p.Error(clierr.Usage("bad input"), "Run 'x --help' for usage.")
	want := "error: bad input\nRun 'x --help' for usage.\n"
	if errBuf.String() != want {
		t.Errorf("got %q, want %q", errBuf.String(), want)
	}
	if out.Len() != 0 {
		t.Error("errors must not go to stdout")
	}
}

func TestErrorJSON(t *testing.T) {
	p, _, errBuf := newPrinter(config.OutputJSON, config.VerbosityNormal, config.ColorNever)
	p.Error(errors.New("disk full"), "ignored hint")
	var e ErrorJSON
	if err := json.Unmarshal(errBuf.Bytes(), &e); err != nil {
		t.Fatalf("invalid JSON %q: %v", errBuf.String(), err)
	}
	want := ErrorBody{Kind: "general", Message: "disk full", ExitCode: 1}
	if e.Error != want {
		t.Errorf("got %+v, want %+v", e.Error, want)
	}
}

func TestColorModes(t *testing.T) {
	never, _, neverErr := newPrinter(config.OutputHuman, config.VerbosityNormal, config.ColorNever)
	never.Error(errors.New("x"), "")
	if strings.Contains(neverErr.String(), "\x1b[") {
		t.Errorf("never: got ANSI codes %q", neverErr.String())
	}
	always, _, alwaysErr := newPrinter(config.OutputHuman, config.VerbosityNormal, config.ColorAlways)
	always.Error(errors.New("x"), "")
	if !strings.Contains(alwaysErr.String(), "\x1b[") {
		t.Errorf("always: expected ANSI codes %q", alwaysErr.String())
	}
}

func TestKeyValues(t *testing.T) {
	p, out, _ := newPrinter(config.OutputHuman, config.VerbosityNormal, config.ColorNever)
	if err := p.KeyValues(p.Stdout(), []KV{{"a", "1"}, {"long", "2"}}); err != nil {
		t.Fatal(err)
	}
	want := "a     1\nlong  2\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

func TestLoggerLevels(t *testing.T) {
	p, _, errBuf := newPrinter(config.OutputHuman, config.VerbosityNormal, config.ColorNever)
	p.Logger().Debug("hidden")
	if errBuf.Len() != 0 {
		t.Errorf("debug should be hidden by default: %q", errBuf.String())
	}
	v, _, vErr := newPrinter(config.OutputJSON, config.VerbosityVerbose, config.ColorNever)
	v.Logger().Debug("shown")
	var m map[string]any
	if err := json.Unmarshal(vErr.Bytes(), &m); err != nil || m["msg"] != "shown" {
		t.Errorf("verbose JSON log: %q (%v)", vErr.String(), err)
	}
}
