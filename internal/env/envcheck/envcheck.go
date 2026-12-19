// Package envcheck checks that required environment variables are set,
// without ever returning their values.
package envcheck

import (
	"strings"

	"github.com/Rakiir/devkit/internal/dotenv"
)

// Statuses.
const (
	StatusSet     = "set"
	StatusEmpty   = "empty"
	StatusMissing = "missing"
)

// Sources of a value.
const (
	FromEnvironment = "environment"
)

// Requirement is one variable to check.
type Requirement struct {
	Name     string
	Optional bool
}

// Variable is the result for one requirement. It never holds the value.
type Variable struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	From     *string `json:"from"`
	Optional bool    `json:"optional"`
}

// Lookup tells whether a variable is defined, and whether it is empty.
type Lookup struct {
	vars        map[string]bool // key (folded when case-insensitive) -> non-empty
	insensitive bool
}

// NewLookup builds a Lookup from "KEY=VALUE" strings such as os.Environ.
// With insensitive (Windows), names match regardless of case.
func NewLookup(environ []string, insensitive bool) Lookup {
	l := Lookup{vars: map[string]bool{}, insensitive: insensitive}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			continue
		}
		l.vars[l.fold(k)] = v != ""
	}
	return l
}

// LookupFromEntries builds a Lookup from parsed dotenv entries.
func LookupFromEntries(entries []dotenv.Entry, insensitive bool) Lookup {
	l := Lookup{vars: map[string]bool{}, insensitive: insensitive}
	for _, e := range entries {
		l.vars[l.fold(e.Key)] = e.Value != ""
	}
	return l
}

func (l Lookup) fold(k string) string {
	if l.insensitive {
		return strings.ToUpper(k)
	}
	return k
}

func (l Lookup) get(name string) (defined, nonEmpty bool) {
	nonEmpty, defined = l.vars[l.fold(name)]
	return defined, nonEmpty
}

// Source is a named Lookup, checked in order.
type Source struct {
	Name   string
	Lookup Lookup
}

// Check reports each requirement's status. The first source where a
// variable is non-empty wins; a variable that is only defined empty is
// reported as empty with that source.
func Check(reqs []Requirement, sources []Source) []Variable {
	out := make([]Variable, 0, len(reqs))
	for _, r := range reqs {
		v := Variable{Name: r.Name, Status: StatusMissing, Optional: r.Optional}
		for _, s := range sources {
			defined, nonEmpty := s.Lookup.get(r.Name)
			if !defined {
				continue
			}
			name := s.Name
			if nonEmpty {
				v.Status, v.From = StatusSet, &name
				break
			}
			if v.Status == StatusMissing {
				v.Status, v.From = StatusEmpty, &name
			}
		}
		out = append(out, v)
	}
	return out
}

// Requirements turns template entries into requirements. A trailing
// comment that starts with "optional" marks the key optional. Duplicates
// keep their first position.
func Requirements(entries []dotenv.Entry) []Requirement {
	seen := map[string]int{}
	var out []Requirement
	for _, e := range entries {
		opt := strings.HasPrefix(strings.ToLower(e.Comment), "optional")
		if i, ok := seen[e.Key]; ok {
			out[i].Optional = opt
			continue
		}
		seen[e.Key] = len(out)
		out = append(out, Requirement{Name: e.Key, Optional: opt})
	}
	return out
}

// TemplateNames are the files looked for when no template is given.
var TemplateNames = []string{".env.example", ".env.sample", ".env.template"}
