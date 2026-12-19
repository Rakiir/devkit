// Package changelog builds a changelog from the commits between two refs,
// grouped by Conventional Commits type (feat, fix, ...).
package changelog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Rakiir/devkit/internal/git/repo"
)

// Commit is one change.
type Commit struct {
	Hash     string    `json:"hash"`
	Short    string    `json:"short"`
	Type     string    `json:"type"` // "other" when the subject is not conventional
	Scope    string    `json:"scope,omitempty"`
	Subject  string    `json:"subject"`
	Author   string    `json:"author"`
	Date     time.Time `json:"date"`
	Breaking bool      `json:"breaking"`
}

// Section is the commits of one type.
type Section struct {
	Type    string   `json:"type"`
	Title   string   `json:"title"`
	Commits []Commit `json:"commits"`
}

// Changelog is the result of Generate.
type Changelog struct {
	From     string    `json:"from"` // empty when starting at the first commit
	To       string    `json:"to"`
	Title    string    `json:"title"`
	Date     time.Time `json:"date"`
	Total    int       `json:"total"`
	Breaking []Commit  `json:"breaking"`
	Sections []Section `json:"sections"`
}

// Options control Generate.
type Options struct {
	From   string   // start (exclusive); the previous tag when empty
	To     string   // end (inclusive); HEAD when empty
	All    bool     // start at the first commit, ignoring tags
	Merges bool     // include merge commits
	Types  []string // only these types; all when empty
	Title  string   // heading; the tag at To, or "Unreleased"
}

// Other is the type of commits that do not follow Conventional Commits.
const Other = "other"

// sectionTitles gives the order and headings of known types.
var sectionTitles = []struct{ typ, title string }{
	{"feat", "Features"},
	{"fix", "Bug fixes"},
	{"perf", "Performance"},
	{"revert", "Reverts"},
	{"refactor", "Refactoring"},
	{"docs", "Documentation"},
	{"test", "Tests"},
	{"build", "Build"},
	{"ci", "CI"},
	{"style", "Style"},
	{"chore", "Chores"},
	{Other, "Other changes"},
}

// KnownTypes lists the types with their own section.
func KnownTypes() []string {
	out := make([]string, len(sectionTitles))
	for i, s := range sectionTitles {
		out[i] = s.typ
	}
	return out
}

// typeAliases fold common variants into the known types.
var typeAliases = map[string]string{"feature": "feat", "bugfix": "fix", "doc": "docs", "tests": "test", "performance": "perf"}

var conventional = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^)]*)\))?(!)?:\s*(.+)$`)

// Parse reads a commit subject and body.
func Parse(subject, body string) Commit {
	c := Commit{Type: Other, Subject: strings.TrimSpace(subject)}
	if m := conventional.FindStringSubmatch(c.Subject); m != nil {
		t := strings.ToLower(m[1])
		if a, ok := typeAliases[t]; ok {
			t = a
		}
		if known(t) {
			c.Type, c.Scope, c.Breaking, c.Subject = t, strings.TrimSpace(m[2]), m[3] == "!", strings.TrimSpace(m[4])
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "BREAKING CHANGE:") || strings.HasPrefix(line, "BREAKING-CHANGE:") {
			c.Breaking = true
		}
	}
	return c
}

func known(t string) bool {
	for _, s := range sectionTitles {
		if s.typ == t && t != Other {
			return true
		}
	}
	return false
}

// ValidateTypes checks --types values.
func ValidateTypes(types []string) error {
	for _, t := range types {
		ok := false
		for _, s := range sectionTitles {
			ok = ok || s.typ == t
		}
		if !ok {
			return fmt.Errorf("unknown type %q (use %s)", t, strings.Join(KnownTypes(), ", "))
		}
	}
	return nil
}

// field and record separators in the git log format.
const (
	fs = "\x1f"
	rs = "\x1e"
)

// Generate builds the changelog of r between opts.From and opts.To.
func Generate(ctx context.Context, r *repo.Repo, opts Options) (Changelog, error) {
	if err := ValidateTypes(opts.Types); err != nil {
		return Changelog{}, err
	}
	if !r.HasCommits(ctx) {
		return Changelog{}, errors.New("the repository has no commits yet")
	}
	to := opts.To
	if to == "" {
		to = "HEAD"
	}
	if _, err := r.Run(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", to+"^{commit}"); err != nil {
		return Changelog{}, &RefError{Ref: to}
	}
	from := opts.From
	if from != "" {
		if _, err := r.Run(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", from+"^{commit}"); err != nil {
			return Changelog{}, &RefError{Ref: from}
		}
	} else if !opts.All {
		from = previousTag(ctx, r, to)
	}
	cl := Changelog{From: from, To: to, Title: opts.Title, Breaking: []Commit{}, Sections: []Section{}}
	if cl.Title == "" {
		cl.Title = exactTag(ctx, r, to)
		if cl.Title == "" {
			cl.Title = "Unreleased"
		}
	}
	if out, err := r.Run(ctx, "log", "-1", "--format=%cI", to); err == nil {
		cl.Date, _ = time.Parse(time.RFC3339, strings.TrimSpace(out))
	}

	args := []string{"log", "--format=%H" + fs + "%h" + fs + "%an" + fs + "%aI" + fs + "%s" + fs + "%b" + rs}
	if !opts.Merges {
		args = append(args, "--no-merges")
	}
	rng := to
	if from != "" {
		rng = from + ".." + to
	}
	args = append(args, rng, "--")
	out, err := r.Run(ctx, args...)
	if err != nil {
		return Changelog{}, err
	}
	commits := parseLog(out)
	groups := map[string][]Commit{}
	for _, c := range commits {
		if len(opts.Types) > 0 && !contains(opts.Types, c.Type) {
			continue
		}
		cl.Total++
		groups[c.Type] = append(groups[c.Type], c)
		if c.Breaking {
			cl.Breaking = append(cl.Breaking, c)
		}
	}
	for _, s := range sectionTitles {
		if cs := groups[s.typ]; len(cs) > 0 {
			cl.Sections = append(cl.Sections, Section{Type: s.typ, Title: s.title, Commits: cs})
		}
	}
	return cl, nil
}

// RefError is returned for a ref that does not name a commit.
type RefError struct{ Ref string }

func (e *RefError) Error() string { return fmt.Sprintf("%q is not a commit, branch or tag", e.Ref) }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func parseLog(out string) []Commit {
	var commits []Commit
	for _, rec := range strings.Split(out, rs) {
		rec = strings.TrimLeft(rec, "\r\n")
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, fs, 6)
		if len(f) < 6 {
			continue
		}
		c := Parse(f[4], f[5])
		c.Hash, c.Short, c.Author = f[0], f[1], f[2]
		c.Date, _ = time.Parse(time.RFC3339, f[3])
		commits = append(commits, c)
	}
	return commits
}

// exactTag returns a tag pointing at ref, or "".
func exactTag(ctx context.Context, r *repo.Repo, ref string) string {
	out, err := r.Run(ctx, "describe", "--tags", "--exact-match", "--end-of-options", ref)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// previousTag returns the most recent tag reachable from to, or, when to is
// itself tagged, the tag before it. It returns "" when there is none.
func previousTag(ctx context.Context, r *repo.Repo, to string) string {
	base := to
	if exactTag(ctx, r, to) != "" {
		base = to + "^"
		if _, err := r.Run(ctx, "rev-parse", "--verify", "--quiet", base); err != nil {
			return ""
		}
	}
	out, err := r.Run(ctx, "describe", "--tags", "--abbrev=0", "--end-of-options", base)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Markdown renders cl as Markdown. withHashes adds each commit's short hash.
func Markdown(cl Changelog, withHashes bool) string {
	var b strings.Builder
	title := "## " + cl.Title
	if !cl.Date.IsZero() {
		title += " (" + cl.Date.UTC().Format(time.DateOnly) + ")"
	}
	b.WriteString(title + "\n")
	if cl.Total == 0 {
		b.WriteString("\nNo changes.\n")
		return b.String()
	}
	line := func(c Commit) string {
		s := "- "
		if c.Scope != "" {
			s += "**" + c.Scope + ":** "
		}
		s += c.Subject
		if withHashes {
			s += " (" + c.Short + ")"
		}
		return s + "\n"
	}
	if len(cl.Breaking) > 0 {
		b.WriteString("\n### ⚠ Breaking changes\n\n")
		for _, c := range cl.Breaking {
			b.WriteString(line(c))
		}
	}
	for _, s := range cl.Sections {
		b.WriteString("\n### " + s.Title + "\n\n")
		for _, c := range s.Commits {
			b.WriteString(line(c))
		}
	}
	return b.String()
}
