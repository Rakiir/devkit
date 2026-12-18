// Package summary collects an overview of a Git repository: branch,
// upstream, working tree changes, stashes, tags, remotes and recent
// commits. It only reads; it never changes the repository.
package summary

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Rakiir/devkit/internal/git/repo"
)

// Summary is the overview of one repository.
type Summary struct {
	Root         string   `json:"root"`
	Branch       string   `json:"branch,omitempty"` // empty when HEAD is detached
	Detached     bool     `json:"detached"`
	Head         string   `json:"head,omitempty"` // abbreviated commit; empty before the first commit
	Upstream     string   `json:"upstream,omitempty"`
	UpstreamGone bool     `json:"upstream_gone,omitempty"`
	Ahead        int      `json:"ahead"`
	Behind       int      `json:"behind"`
	State        string   `json:"state,omitempty"` // merging, rebasing, cherry-picking, reverting, bisecting
	Changes      Changes  `json:"changes"`
	Stashes      int      `json:"stashes"`
	Branches     int      `json:"branches"`
	Tags         int      `json:"tags"`
	LatestTag    string   `json:"latest_tag,omitempty"`
	Remotes      []Remote `json:"remotes"`
	Commits      []Commit `json:"commits"` // most recent first
}

// Changes counts working tree entries. A file staged and then modified
// again counts in both Staged and Unstaged.
type Changes struct {
	Staged     int `json:"staged"`
	Unstaged   int `json:"unstaged"`
	Untracked  int `json:"untracked"`
	Conflicted int `json:"conflicted"`
}

// Clean reports whether there is nothing to commit.
func (c Changes) Clean() bool { return c == Changes{} }

// Remote is a configured remote. Passwords and tokens in its URL are
// removed.
type Remote struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Commit is one commit.
type Commit struct {
	Hash    string    `json:"hash"`
	Short   string    `json:"short"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
	Subject string    `json:"subject"`
}

// Options control Collect.
type Options struct {
	Commits int // number of recent commits to include
}

// Collect gathers the summary of r.
func Collect(ctx context.Context, r *repo.Repo, opts Options) (Summary, error) {
	s := Summary{Root: r.Root, Remotes: []Remote{}, Commits: []Commit{}}
	status, err := r.Run(ctx, "status", "--porcelain=v2", "--branch", "-z")
	if err != nil {
		return s, err
	}
	parseStatus(status, &s)

	if s.State, err = state(ctx, r); err != nil {
		return s, err
	}
	if n, err := r.Run(ctx, "rev-list", "--walk-reflogs", "--count", "refs/stash"); err == nil {
		s.Stashes, _ = strconv.Atoi(strings.TrimSpace(n))
	} else if ctx.Err() != nil {
		return s, ctx.Err()
	}
	branches, err := r.Lines(ctx, "for-each-ref", "--format=%(refname)", "refs/heads")
	if err != nil {
		return s, err
	}
	s.Branches = len(branches)
	tags, err := r.Lines(ctx, "for-each-ref", "--format=%(refname)", "refs/tags")
	if err != nil {
		return s, err
	}
	s.Tags = len(tags)
	if s.Tags > 0 && s.Head != "" {
		if t, err := r.Run(ctx, "describe", "--tags", "--abbrev=0"); err == nil {
			s.LatestTag = strings.TrimSpace(t)
		} else if ctx.Err() != nil {
			return s, ctx.Err()
		}
	}
	remotes, err := r.Lines(ctx, "remote", "-v")
	if err != nil {
		return s, err
	}
	s.Remotes = parseRemotes(remotes)
	if s.Head != "" && opts.Commits > 0 {
		lines, err := r.Lines(ctx, "log", "-n", strconv.Itoa(opts.Commits), "--format=%H%x1f%h%x1f%an%x1f%aI%x1f%s")
		if err != nil {
			return s, err
		}
		s.Commits = parseLog(lines)
	}
	return s, nil
}

// parseStatus reads "git status --porcelain=v2 --branch -z".
func parseStatus(out string, s *Summary) {
	fields := strings.Split(out, "\x00")
	hasAB := false
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		switch {
		case strings.HasPrefix(f, "# branch.oid "):
			if oid := strings.TrimPrefix(f, "# branch.oid "); oid != "(initial)" && len(oid) >= 7 {
				s.Head = oid[:7]
			}
		case strings.HasPrefix(f, "# branch.head "):
			if h := strings.TrimPrefix(f, "# branch.head "); h == "(detached)" {
				s.Detached = true
			} else {
				s.Branch = h
			}
		case strings.HasPrefix(f, "# branch.upstream "):
			s.Upstream = strings.TrimPrefix(f, "# branch.upstream ")
		case strings.HasPrefix(f, "# branch.ab "):
			hasAB = true
			for _, n := range strings.Fields(strings.TrimPrefix(f, "# branch.ab ")) {
				v, _ := strconv.Atoi(n[1:])
				if n[0] == '+' {
					s.Ahead = v
				} else {
					s.Behind = v
				}
			}
		case strings.HasPrefix(f, "1 "), strings.HasPrefix(f, "2 "):
			if len(f) >= 4 {
				if f[2] != '.' {
					s.Changes.Staged++
				}
				if f[3] != '.' {
					s.Changes.Unstaged++
				}
			}
			if f[0] == '2' {
				i++ // a rename or copy is followed by the original path
			}
		case strings.HasPrefix(f, "u "):
			s.Changes.Conflicted++
		case strings.HasPrefix(f, "? "):
			s.Changes.Untracked++
		}
	}
	s.UpstreamGone = s.Upstream != "" && !hasAB
}

func state(ctx context.Context, r *repo.Repo) (string, error) {
	checks := []struct{ file, state string }{
		{"rebase-merge", "rebasing"},
		{"rebase-apply", "rebasing"},
		{"MERGE_HEAD", "merging"},
		{"CHERRY_PICK_HEAD", "cherry-picking"},
		{"REVERT_HEAD", "reverting"},
		{"BISECT_LOG", "bisecting"},
	}
	for _, c := range checks {
		p, err := r.GitPath(ctx, c.file)
		if err != nil {
			return "", err
		}
		if repo.Exists(p) {
			return c.state, nil
		}
	}
	return "", nil
}

func parseRemotes(lines []string) []Remote {
	out := []Remote{}
	seen := map[string]bool{}
	for _, l := range lines {
		name, rest, ok := strings.Cut(l, "\t")
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		u, _, _ := strings.Cut(rest, " ")
		out = append(out, Remote{Name: name, URL: RedactURL(u)})
	}
	return out
}

// RedactURL removes credentials from a remote URL. HTTP(S) URLs lose their
// whole user info (a token is often passed as the user name); other URLs,
// such as ssh://git@host/x, keep the user name but lose any password.
func RedactURL(s string) string {
	if !strings.Contains(s, "://") {
		return s // a path or scp-like "git@host:owner/repo"
	}
	u, err := url.Parse(s)
	if err != nil {
		return "(unparseable URL)"
	}
	if u.User == nil {
		return s
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		u.User = nil
	default:
		if _, has := u.User.Password(); has {
			u.User = url.User(u.User.Username())
		}
	}
	return u.String()
}

func parseLog(lines []string) []Commit {
	out := make([]Commit, 0, len(lines))
	for _, l := range lines {
		p := strings.SplitN(l, "\x1f", 5)
		if len(p) != 5 {
			continue
		}
		date, _ := time.Parse(time.RFC3339, p[3])
		out = append(out, Commit{Hash: p[0], Short: p[1], Author: p[2], Date: date, Subject: p[4]})
	}
	return out
}
