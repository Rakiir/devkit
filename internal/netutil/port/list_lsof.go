//go:build !linux && !windows

package port

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Sockets of other users are not shown by lsof without root.
const ownersMayBeHidden = true

func list(ctx context.Context, opts Options) ([]Socket, error) {
	path, err := exec.LookPath("lsof")
	if err != nil {
		path = "/usr/sbin/lsof"
		if _, err := exec.LookPath(path); err != nil {
			return nil, fmt.Errorf("lsof: %w", ErrToolMissing)
		}
	}
	args := []string{"-nP", "-w", "-F", "pcLftPnT", "-Ts"}
	if opts.TCP {
		args = append(args, "-iTCP")
	}
	if opts.UDP {
		args = append(args, "-iUDP")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// lsof exits with 1 when it finds nothing to list.
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 1 {
			return nil, fmt.Errorf("lsof: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
	}
	return parseLsof(&stdout)
}
