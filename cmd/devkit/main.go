// Command devkit is a cross-platform toolkit of everyday developer utilities.
package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"

	"github.com/Rakiir/devkit/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, cli.Env{
		Args:       os.Args[1:],
		Getenv:     os.Getenv,
		Environ:    os.Environ(),
		GOOS:       runtime.GOOS,
		Executable: executableName(),
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
	})
	stop()
	os.Exit(code)
}

// executableName returns the physical file name of the running binary, which
// may differ from the logical command name set by DEVKIT_COMMAND.
func executableName() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Base(exe)
	}
	return filepath.Base(os.Args[0])
}
