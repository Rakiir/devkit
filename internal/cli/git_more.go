package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/git/changelog"
	"github.com/Rakiir/devkit/internal/git/worktree"
)

// --- git changelog ---

func (a *app) gitChangelogCommand() *cobra.Command {
	var (
		opts     changelog.Options
		noHashes bool
	)
	cmd := &cobra.Command{
		Use:   "changelog [dir]",
		Short: "Write a changelog from commit messages",
		Long: fmt.Sprintf(`Write a Markdown changelog of the commits since the last tag, grouped by
Conventional Commits type ("feat: ...", "fix(parser): ...").

By default the range starts at the most recent tag reachable from --to
(HEAD); when --to is itself tagged, it starts at the tag before, so running
it right after tagging a release describes that release. --from sets the
start, and --all starts at the first commit. The heading is --title, the
tag at --to, or "Unreleased".

Types with a section, in order:

%s

Commits that do not follow the convention go under "Other changes".
Breaking changes ("feat!:" or a "BREAKING CHANGE:" footer) are also listed
first. Merge commits are left out unless --merges is given.

The repository is only read. Redirect the output to save it, for example
to paste it into CHANGELOG.md.`, wrapList(changelog.KnownTypes(), "  ", 76)),
		Example: a.examples(
			"git changelog",
			"git changelog --from v1.2.0 --to v1.3.0",
			"git changelog --types feat,fix --title v2.0.0",
			"git changelog --all > CHANGES.md",
			"git changelog --json",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.All && opts.From != "" {
				return clierr.Usage("--all and --from cannot be used together")
			}
			if err := changelog.ValidateTypes(opts.Types); err != nil {
				return clierr.Usage("--types: %s", err)
			}
			r, err := a.openRepo(cmd, args)
			if err != nil {
				return err
			}
			cl, err := changelog.Generate(cmd.Context(), r, opts)
			if err != nil {
				return gitError(err)
			}
			return a.printer.Result(cl, func(w io.Writer) error {
				if _, err := io.WriteString(w, changelog.Markdown(cl, !noHashes)); err != nil {
					return err
				}
				since := "the first commit"
				if cl.From != "" {
					since = cl.From
				}
				a.printer.Infof("%d %s since %s", cl.Total, plural(cl.Total, "change", "changes"), since)
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.From, "from", "", "start after this commit, branch or tag (default: the previous tag)")
	f.StringVar(&opts.To, "to", "HEAD", "end at this commit, branch or tag")
	f.BoolVar(&opts.All, "all", false, "start at the first commit, ignoring tags")
	f.BoolVar(&opts.Merges, "merges", false, "include merge commits")
	f.StringSliceVar(&opts.Types, "types", nil, "only these types: "+strings.Join(changelog.KnownTypes(), ", "))
	f.StringVar(&opts.Title, "title", "", `heading (default: the tag at --to, or "Unreleased")`)
	f.BoolVar(&noHashes, "no-hashes", false, "leave out commit hashes")
	return cmd
}

// --- git worktree ---

type worktreeResult struct {
	Worktrees []worktree.Worktree `json:"worktrees"`
	Prunable  int                 `json:"prunable"`
	Prune     *pruneResult        `json:"prune,omitempty"`
}

type pruneResult struct {
	DryRun bool     `json:"dry_run"`
	Paths  []string `json:"paths"`
}

func (a *app) gitWorktreeCommand() *cobra.Command {
	var prune, yes, dryRun bool
	cmd := &cobra.Command{
		Use:     "worktree [dir]",
		Aliases: []string{"worktrees"},
		Short:   "List work trees and prune stale ones",
		Long: `List the work trees of the repository that contains a directory (default:
the current one): path, branch or detached commit, and whether each has
uncommitted changes, is locked, or is stale because its folder was deleted.
The work tree you are in is marked with "*".

--prune removes git's records of stale work trees (as "git worktree prune"
does). Without --yes it only lists them. Folders on disk are never
deleted, and locked work trees are kept. --yes cannot be set in the
config file.

Create and remove work trees with "git worktree add" and "git worktree
remove".`,
		Example: a.examples(
			"git worktree",
			"git worktree ~/src/app --json",
			"git worktree --prune          # show stale records",
			"git worktree --prune --yes",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !prune && (yes || dryRun) {
				return clierr.Usage("--yes and --dry-run only apply with --prune")
			}
			r, err := a.openRepo(cmd, args)
			if err != nil {
				return err
			}
			list, err := worktree.List(cmd.Context(), r, true)
			if err != nil {
				return gitError(err)
			}
			res := worktreeResult{Worktrees: list}
			var stale []string
			for _, w := range list {
				if w.Prunable && !w.Locked {
					stale = append(stale, w.Path)
				}
				if w.Prunable {
					res.Prunable++
				}
			}
			if prune {
				really := yes && !dryRun
				res.Prune = &pruneResult{DryRun: !really, Paths: stale}
				if res.Prune.Paths == nil {
					res.Prune.Paths = []string{}
				}
				if really && len(stale) > 0 {
					if err := worktree.Prune(cmd.Context(), r); err != nil {
						return gitError(err)
					}
					if res.Worktrees, err = worktree.List(cmd.Context(), r, true); err != nil {
						return gitError(err)
					}
				}
			}
			return a.printer.Result(res, func(w io.Writer) error { return a.writeWorktrees(w, res) })
		},
	}
	f := cmd.Flags()
	f.BoolVar(&prune, "prune", false, "remove the records of work trees whose folder is gone (needs --yes)")
	f.BoolVarP(&yes, "yes", "y", false, "with --prune, really remove the records")
	f.BoolVar(&dryRun, "dry-run", false, "with --prune, only list what would be removed, even with --yes")
	noConfig(f, "yes")
	return cmd
}

func (a *app) writeWorktrees(w io.Writer, res worktreeResult) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, wt := range res.Worktrees {
		mark := " "
		if wt.Current {
			mark = "*"
		}
		ref := wt.Branch
		switch {
		case wt.Bare:
			ref = "(bare)"
		case wt.Detached:
			ref = "(detached " + short(wt.Head) + ")"
		}
		var state []string
		switch {
		case wt.Prunable:
			state = append(state, "stale: folder is gone")
		case wt.Changes != nil && *wt.Changes > 0:
			state = append(state, fmt.Sprintf("%d %s", *wt.Changes, plural(*wt.Changes, "change", "changes")))
		case wt.Changes != nil:
			state = append(state, "clean")
		}
		if wt.Locked {
			l := "locked"
			if wt.LockReason != "" {
				l += " (" + wt.LockReason + ")"
			}
			state = append(state, l)
		}
		if wt.Main {
			state = append(state, "main")
		}
		fmt.Fprintf(tw, "%s %s\t%s\t%s\n", mark, wt.Path, ref, strings.Join(state, ", "))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if p := res.Prune; p != nil {
		verb := "would prune"
		if !p.DryRun {
			verb = "pruned"
		}
		for _, path := range p.Paths {
			if _, err := fmt.Fprintf(w, "%s %s\n", verb, path); err != nil {
				return err
			}
		}
		switch {
		case len(p.Paths) == 0:
			a.printer.Infof("no stale work trees to prune")
		case p.DryRun:
			a.printer.Infof("nothing was pruned; run again with --yes to remove these records (folders are never deleted)")
		}
	} else if res.Prunable > 0 {
		a.printer.Infof("%d stale %s; run with --prune to clean up", res.Prunable, plural(res.Prunable, "work tree", "work trees"))
	}
	return nil
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}
