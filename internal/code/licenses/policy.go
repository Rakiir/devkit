package licenses

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Policy decides which licenses are acceptable. Patterns are globs matched
// against SPDX identifiers without regard to case, such as "GPL-*".
type Policy struct {
	Allow []string // when set, only these are accepted (Unknown is refused)
	Deny  []string // these are refused
}

// Validate checks the patterns.
func (p Policy) Validate() error {
	for _, pat := range append(append([]string{}, p.Allow...), p.Deny...) {
		if _, err := filepath.Match(strings.ToUpper(pat), ""); err != nil {
			return fmt.Errorf("invalid pattern %q", pat)
		}
	}
	return nil
}

func match(id string, patterns []string) bool {
	id = strings.ToUpper(strings.TrimSuffix(strings.TrimSuffix(id, "+"), "-or-later"))
	id = strings.TrimSuffix(id, "-ONLY")
	for _, p := range patterns {
		if ok, _ := filepath.Match(strings.ToUpper(p), id); ok {
			return true
		}
	}
	return false
}

// terms splits an SPDX expression into alternatives (OR) of required
// licenses (AND). Parentheses and WITH exceptions are flattened, which is
// close enough for license policies.
func terms(expr string) [][]string {
	e := strings.NewReplacer("(", " ", ")", " ").Replace(expr)
	var out [][]string
	for _, alt := range splitWord(e, "OR") {
		var all []string
		for _, part := range splitWord(alt, "AND") {
			id, _, _ := strings.Cut(strings.TrimSpace(part), " WITH ")
			if id = strings.TrimSpace(id); id != "" {
				all = append(all, id)
			}
		}
		if len(all) > 0 {
			out = append(out, all)
		}
	}
	return out
}

func splitWord(s, word string) []string {
	fields := strings.Fields(s)
	var out []string
	var cur []string
	for _, f := range fields {
		if strings.EqualFold(f, word) {
			out = append(out, strings.Join(cur, " "))
			cur = nil
			continue
		}
		cur = append(cur, f)
	}
	return append(out, strings.Join(cur, " "))
}

// Check returns why license breaks the policy, or "" when it is accepted.
// An expression is accepted when at least one of its OR alternatives has
// every AND part accepted.
func (p Policy) Check(license string) string {
	if len(p.Allow) == 0 && len(p.Deny) == 0 {
		return ""
	}
	if license == Unknown || license == "" {
		if len(p.Allow) > 0 {
			return "license unknown"
		}
		return ""
	}
	for _, alt := range terms(license) {
		ok := true
		for _, id := range alt {
			if match(id, p.Deny) || len(p.Allow) > 0 && !match(id, p.Allow) {
				ok = false
				break
			}
		}
		if ok {
			return ""
		}
	}
	if len(p.Allow) > 0 && !anyMatch(license, p.Deny) {
		return "not in the allowed licenses"
	}
	return "denied license"
}

func anyMatch(license string, patterns []string) bool {
	for _, alt := range terms(license) {
		for _, id := range alt {
			if match(id, patterns) {
				return true
			}
		}
	}
	return false
}
