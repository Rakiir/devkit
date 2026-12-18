package doctor

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
)

// RealSystem returns a System backed by the running machine. Probes run with
// GOTOOLCHAIN=local and RUSTUP_AUTO_INSTALL=0 so that checking a version
// never downloads a toolchain.
func RealSystem() System {
	return System{
		LookPath: exec.LookPath,
		Run: func(ctx context.Context, dir, name string, args ...string) (string, error) {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "RUSTUP_AUTO_INSTALL=0")
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			err := cmd.Run()
			if err == nil && ctx.Err() != nil {
				err = ctx.Err()
			}
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			return out.String(), err
		},
		Getenv: os.Getenv,
		GOOS:   runtime.GOOS,
	}
}
