package cli

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/tui/picker"
)

type pickFunc func(ctx context.Context, items []picker.Item, opts picker.Options) ([]int, error)

// isTerminalWriter reports whether w is an interactive terminal.
func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// canPrompt reports whether the command may show an interactive picker:
// stdin and stderr are terminals and the output is not JSON.
func (a *app) canPrompt() bool {
	if a.printer.JSON() {
		return false
	}
	if a.interactive != nil {
		return *a.interactive
	}
	return isTerminal(a.env.Stdin) && isTerminalWriter(a.env.Stderr)
}

// choose shows a picker on stderr and returns the chosen indexes. Canceling
// is a general error ("canceled"), so nothing happens and the exit code is 1.
func (a *app) choose(ctx context.Context, items []picker.Item, opts picker.Options) ([]int, error) {
	if !a.canPrompt() {
		return nil, clierr.Usage("cannot ask interactively: stdin and stderr must be a terminal (and --json is off)")
	}
	pick := a.pick
	if pick == nil {
		pick = func(ctx context.Context, items []picker.Item, opts picker.Options) ([]int, error) {
			return picker.Run(ctx, a.env.Stdin, a.env.Stderr, a.env.Environ, items, opts)
		}
	}
	idx, err := pick(ctx, items, opts)
	if errors.Is(err, picker.ErrCanceled) {
		return nil, errors.New("canceled; nothing was changed")
	}
	return idx, err
}
