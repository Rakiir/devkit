package clean

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
)

// GitTracked lists the files Git tracks under root, relative to root. It
// returns nil (no safeguard needed) when git is missing or root is not in
// a repository.
func GitTracked(ctx context.Context, root string) (TrackedSet, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, nil
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, git, "-C", root, "ls-files", "-z", "--cached")
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, nil // not a repository
	}
	set := TrackedSet{}
	for _, f := range strings.Split(out.String(), "\x00") {
		if f != "" {
			set[f] = true
		}
	}
	return set, nil
}
