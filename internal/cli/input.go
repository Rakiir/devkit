package cli

import (
	"bytes"
	"io"
	"os"

	"github.com/Rakiir/devkit/internal/clierr"
)

// readInput returns the command's input: the single positional argument when
// one is given (and is not "-"), otherwise everything on stdin. It refuses to
// wait on an interactive terminal so that a forgotten argument does not hang.
// With trimNewline, one trailing line ending is removed from stdin input,
// which is what "echo value | cmd" expects for text values.
func (a *app) readInput(args []string, trimNewline bool) ([]byte, error) {
	if len(args) > 0 && args[0] != "-" {
		return []byte(args[0]), nil
	}
	if isTerminal(a.env.Stdin) {
		return nil, clierr.Usage("no input: pass a value as an argument or pipe it on stdin")
	}
	data, err := io.ReadAll(a.env.Stdin)
	if err != nil {
		return nil, err
	}
	if trimNewline {
		data = bytes.TrimSuffix(data, []byte("\n"))
		data = bytes.TrimSuffix(data, []byte("\r"))
	}
	return data, nil
}

// isTerminal reports whether r is an interactive terminal.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
