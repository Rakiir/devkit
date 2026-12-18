// Package output writes command results and diagnostics in human-readable or
// JSON form. Results go to stdout; errors and diagnostics go to stderr.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/config"
)

// Options configure a Printer.
type Options struct {
	Stdout    io.Writer
	Stderr    io.Writer
	Output    string   // config.OutputHuman or config.OutputJSON
	Color     string   // config.ColorAuto, ColorAlways or ColorNever
	Verbosity string   // config.VerbosityQuiet, VerbosityNormal or VerbosityVerbose
	Environ   []string // used to detect color support in auto mode
}

// Printer is the single place commands write output through.
type Printer struct {
	raw       io.Writer
	out       io.Writer
	err       io.Writer
	json      bool
	verbosity string
	logger    *slog.Logger
	styles    styles
}

type styles struct {
	errorLabel lipgloss.Style
	warnLabel  lipgloss.Style
	key        lipgloss.Style
	hint       lipgloss.Style
}

// New returns a Printer for the given options.
func New(o Options) *Printer {
	p := &Printer{
		raw:       o.Stdout,
		out:       colorWriter(o.Stdout, o.Color, o.Environ),
		err:       colorWriter(o.Stderr, o.Color, o.Environ),
		json:      o.Output == config.OutputJSON,
		verbosity: o.Verbosity,
		styles: styles{
			errorLabel: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red),
			warnLabel:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow),
			key:        lipgloss.NewStyle().Bold(true),
			hint:       lipgloss.NewStyle().Faint(true),
		},
	}
	p.logger = newLogger(o.Stderr, p.json, o.Verbosity)
	return p
}

// colorWriter wraps w so that ANSI styling is kept, downsampled or stripped
// according to the color mode.
func colorWriter(w io.Writer, mode string, environ []string) io.Writer {
	cw := colorprofile.NewWriter(w, environ)
	switch mode {
	case config.ColorNever:
		cw.Profile = colorprofile.NoTTY
	case config.ColorAlways:
		if cw.Profile < colorprofile.ANSI {
			cw.Profile = colorprofile.ANSI
		}
	}
	return cw
}

func newLogger(w io.Writer, jsonMode bool, verbosity string) *slog.Logger {
	level := slog.LevelWarn
	switch verbosity {
	case config.VerbosityVerbose:
		level = slog.LevelDebug
	case config.VerbosityQuiet:
		level = slog.LevelError
	}
	opts := &slog.HandlerOptions{Level: level}
	if jsonMode {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// JSON reports whether output is machine-readable JSON.
func (p *Printer) JSON() bool { return p.json }

// Verbose reports whether diagnostic output is enabled.
func (p *Printer) Verbose() bool { return p.verbosity == config.VerbosityVerbose }

// Quiet reports whether nonessential output is suppressed.
func (p *Printer) Quiet() bool { return p.verbosity == config.VerbosityQuiet }

// Logger returns the diagnostic logger. It writes to stderr, at debug level
// with --verbose, warn level by default and error level with --quiet.
func (p *Printer) Logger() *slog.Logger { return p.logger }

// Stdout returns the result stream with color handling applied.
func (p *Printer) Stdout() io.Writer { return p.out }

// RawStdout returns stdout without color processing, for commands that
// write exact bytes (decoded data, file contents). The color-aware writer
// from Stdout strips escape sequences when colors are off, which would
// corrupt such output.
func (p *Printer) RawStdout() io.Writer { return p.raw }

// Result writes a command's result to stdout: data encoded as JSON in JSON
// mode, otherwise whatever human writes.
func (p *Printer) Result(data any, human func(w io.Writer) error) error {
	if p.json {
		return writeJSON(p.out, data)
	}
	return human(p.out)
}

// Infof writes a nonessential human message to stderr. It is suppressed by
// --quiet and in JSON mode.
func (p *Printer) Infof(format string, a ...any) {
	if p.json || p.Quiet() {
		return
	}
	fmt.Fprintf(p.err, format+"\n", a...)
}

// Warnf writes a warning to stderr. It is suppressed by --quiet.
func (p *Printer) Warnf(format string, a ...any) {
	if p.Quiet() {
		return
	}
	if p.json {
		p.logger.Warn(fmt.Sprintf(format, a...))
		return
	}
	fmt.Fprintf(p.err, "%s %s\n", p.styles.warnLabel.Render("warning:"), fmt.Sprintf(format, a...))
}

// ErrorJSON is the JSON shape of an error written to stderr.
type ErrorJSON struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody holds the fields of a structured error.
type ErrorBody struct {
	Kind     string `json:"kind"`
	Message  string `json:"message"`
	ExitCode int    `json:"exit_code"`
}

// Error writes err to stderr: as {"error": {...}} in JSON mode, otherwise as
// "error: message", followed by hint when hint is not empty. Errors are
// never suppressed by --quiet.
func (p *Printer) Error(err error, hint string) {
	e := clierr.From(err)
	if p.json {
		_ = writeJSON(p.err, ErrorJSON{Error: ErrorBody{Kind: string(e.Kind), Message: e.Error(), ExitCode: e.Code}})
		return
	}
	fmt.Fprintf(p.err, "%s %s\n", p.styles.errorLabel.Render("error:"), e.Error())
	if hint != "" {
		fmt.Fprintln(p.err, p.styles.hint.Render(hint))
	}
}

// KV is one row of key/value output.
type KV struct {
	Key   string
	Value string
}

// KeyValues writes aligned "key  value" rows.
func (p *Printer) KeyValues(w io.Writer, rows []KV) error {
	width := 0
	for _, r := range rows {
		width = max(width, len(r.Key))
	}
	for _, r := range rows {
		pad := width - len(r.Key) + 2
		if _, err := fmt.Fprintf(w, "%s%*s%s\n", p.styles.key.Render(r.Key), pad, "", r.Value); err != nil {
			return err
		}
	}
	return nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
