// Package envdiff compares two sets of environment variables, such as two
// .env files, by name and value without exposing the values.
package envdiff

import (
	"sort"
	"strings"
)

// Statuses.
const (
	OnlyA   = "only_a"
	OnlyB   = "only_b"
	Changed = "changed"
	Same    = "same"
)

// Var is a name and its value.
type Var struct {
	Name  string
	Value string
}

// Change is how one variable compares. Values are never included.
type Change struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	// EmptyA and EmptyB tell whether the value is empty on that side, which
	// is often the cause of a difference and reveals nothing secret.
	EmptyA bool `json:"empty_a,omitempty"`
	EmptyB bool `json:"empty_b,omitempty"`
}

// Options control Compare.
type Options struct {
	KeysOnly       bool // compare names only
	Insensitive    bool // names are compared without regard to case (Windows)
	IgnoreExtraInB bool // leave out names that are only in b
}

// Compare returns every name in a or b with its status, sorted by name.
// When a name repeats on one side, its last value counts, as in dotenv.
func Compare(a, b []Var, opts Options) []Change {
	fold := func(s string) string {
		if opts.Insensitive {
			return strings.ToUpper(s)
		}
		return s
	}
	ma, mb := map[string]Var{}, map[string]Var{}
	for _, v := range a {
		ma[fold(v.Name)] = v
	}
	for _, v := range b {
		mb[fold(v.Name)] = v
	}
	var out []Change
	for k, va := range ma {
		vb, ok := mb[k]
		c := Change{Name: va.Name, EmptyA: va.Value == ""}
		switch {
		case !ok:
			c.Status = OnlyA
		case opts.KeysOnly || va.Value == vb.Value:
			c.Status = Same
		default:
			c.Status, c.EmptyB = Changed, vb.Value == ""
		}
		out = append(out, c)
	}
	if !opts.IgnoreExtraInB {
		for k, vb := range mb {
			if _, ok := ma[k]; !ok {
				out = append(out, Change{Name: vb.Name, Status: OnlyB, EmptyB: vb.Value == ""})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// FromEnviron converts "NAME=value" pairs.
func FromEnviron(environ []string) []Var {
	out := make([]Var, 0, len(environ))
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if ok && k != "" {
			out = append(out, Var{Name: k, Value: v})
		}
	}
	return out
}
