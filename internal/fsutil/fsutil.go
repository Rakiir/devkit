// Package fsutil holds small helpers shared by commands that walk
// directory trees.
package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
)

// WalkRoot returns the path to pass to filepath.WalkDir for root. When root
// itself is a symbolic link to a directory (such as /tmp on macOS), a
// trailing separator is added so the walk enters it, like "find -H". Links
// inside the tree are still not followed.
func WalkRoot(root string) string {
	fi, err := os.Lstat(root)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return root
	}
	if st, err := os.Stat(root); err == nil && st.IsDir() {
		return root + string(filepath.Separator)
	}
	return root
}

// ValidatePatterns checks that every glob pattern is well formed.
func ValidatePatterns(patterns []string) error {
	for _, p := range patterns {
		if _, err := filepath.Match(p, ""); err != nil {
			return fmt.Errorf("invalid exclude pattern %q", p)
		}
	}
	return nil
}

// MatchAny reports whether name matches any of the glob patterns.
func MatchAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if ok, _ := filepath.Match(p, name); ok {
			return true
		}
	}
	return false
}
