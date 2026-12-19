package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/file/large"
	"github.com/Rakiir/devkit/internal/git/backup"
	"github.com/Rakiir/devkit/internal/git/changelog"
	"github.com/Rakiir/devkit/internal/git/cleanup"
	"github.com/Rakiir/devkit/internal/git/repo"
	"github.com/Rakiir/devkit/internal/git/summary"
	"github.com/Rakiir/devkit/internal/output"
	"github.com/Rakiir/devkit/internal/tui/picker"
)

func (a *app) gitCommand() *cobra.Command {
	cmd := groupCommand("git", "Work with Git repositories")
	cmd.Example = a.examples("git summary", "git cleanup", "git backup", "git changelog", "git worktree")
	cmd.AddCommand(a.gitSummaryCommand(), a.gitCleanupCommand(), a.gitBackupCommand(), a.gitChangelogCommand(), a.gitWorktreeCommand())
	return cmd
}

// gitError maps errors from the git packages to exit codes.
func gitError(err error) error {
	var notRepo *repo.NotRepoError
	var base *cleanup.BaseError
	var ref *changelog.RefError
	switch {
	case errors.Is(err, repo.ErrNoGit):
		return clierr.Environment(nil, "%s", err)
	case errors.As(err, &notRepo), errors.As(err, &base), errors.As(err, &ref):
		return clierr.Usage("%s", err)
	}
	return fileError(err)
}

// openRepo opens the repository containing the optional directory argument.
func (a *app) openRepo(cmd *cobra.Command, args []string) (*repo.Repo, error) {
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	}
	r, err := repo.Open(cmd.Context(), dir)
	if err != nil {
		return nil, gitError(err)
	}
	a.printer.Logger().Debug("repository", "root", r.Root)
	return r, nil
}

// --- git summary ---

func (a *app) gitSummaryCommand() *cobra.Command {
	var commits int
	cmd := &cobra.Command{
		Use:   "summary [dir]",
		Short: "Show an overview of a repository",
		Long: `Show an overview of the repository that contains a directory (default:
the current one): branch and upstream (ahead/behind, or gone), an operation
in progress (merge, rebase, ...), counts of staged, unstaged, untracked and
conflicted files, stashes, branches, tags, remotes and the latest commits.

It only reads the repository. Passwords and tokens in remote URLs are not
shown.`,
		Example: a.examples(
			"git summary",
			"git summary ~/src/app -n 10",
			"git summary --json",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if commits < 0 {
				return clierr.Usage("--commits must be 0 or more")
			}
			r, err := a.openRepo(cmd, args)
			if err != nil {
				return err
			}
			s, err := summary.Collect(cmd.Context(), r, summary.Options{Commits: commits})
			if err != nil {
				return gitError(err)
			}
			return a.printer.Result(s, func(w io.Writer) error { return a.writeGitSummary(w, s) })
		},
	}
	cmd.Flags().IntVarP(&commits, "commits", "n", 5, "number of recent commits to show")
	return cmd
}

func (a *app) writeGitSummary(w io.Writer, s summary.Summary) error {
	branch := s.Branch
	switch {
	case s.Detached:
		branch = "(detached HEAD)"
	case s.Upstream == "":
		branch += " (no upstream)"
	case s.UpstreamGone:
		branch += " -> " + s.Upstream + " (gone)"
	default:
		branch += " -> " + s.Upstream + " (" + aheadBehind(s.Ahead, s.Behind) + ")"
	}
	head := "(no commits yet)"
	if s.Head != "" {
		head = s.Head
		if len(s.Commits) > 0 {
			head += "  " + s.Commits[0].Subject
		}
	}
	rows := []output.KV{
		{Key: "repository", Value: s.Root},
		{Key: "branch", Value: branch},
		{Key: "head", Value: head},
	}
	if s.State != "" {
		rows = append(rows, output.KV{Key: "in progress", Value: s.State})
	}
	rows = append(rows,
		output.KV{Key: "changes", Value: changesText(s.Changes)},
		output.KV{Key: "stashes", Value: fmt.Sprint(s.Stashes)},
		output.KV{Key: "branches", Value: fmt.Sprintf("%d local", s.Branches)},
	)
	tags := fmt.Sprint(s.Tags)
	if s.LatestTag != "" {
		tags += " (latest reachable: " + s.LatestTag + ")"
	}
	rows = append(rows, output.KV{Key: "tags", Value: tags})
	if len(s.Remotes) == 0 {
		rows = append(rows, output.KV{Key: "remotes", Value: "none"})
	}
	for i, rm := range s.Remotes {
		key := ""
		if i == 0 {
			key = "remotes"
		}
		rows = append(rows, output.KV{Key: key, Value: rm.Name + "  " + rm.URL})
	}
	if err := a.printer.KeyValues(w, rows); err != nil {
		return err
	}
	if len(s.Commits) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, "\nrecent commits"); err != nil {
		return err
	}
	now := a.env.Now()
	for _, c := range s.Commits {
		if _, err := fmt.Fprintf(w, "  %s  %-12s  %s  %s\n", c.Short, ago(now, c.Date), c.Author, c.Subject); err != nil {
			return err
		}
	}
	return nil
}

func aheadBehind(ahead, behind int) string {
	switch {
	case ahead == 0 && behind == 0:
		return "up to date"
	case behind == 0:
		return fmt.Sprintf("ahead %d", ahead)
	case ahead == 0:
		return fmt.Sprintf("behind %d", behind)
	}
	return fmt.Sprintf("ahead %d, behind %d", ahead, behind)
}

func changesText(c summary.Changes) string {
	if c.Clean() {
		return "clean"
	}
	var parts []string
	for _, p := range []struct {
		n    int
		what string
	}{{c.Conflicted, "conflicted"}, {c.Staged, "staged"}, {c.Unstaged, "unstaged"}, {c.Untracked, "untracked"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.what))
		}
	}
	return strings.Join(parts, ", ")
}

// ago formats how long before now t was, roughly.
func ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 0:
		return t.Format("2006-01-02")
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d %s ago", int(d.Hours()), plural(int(d.Hours()), "hour", "hours"))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	}
	return t.Format("2006-01-02")
}

// --- git cleanup ---

type gitCleanupResult struct {
	cleanup.Plan
	DryRun  bool `json:"dry_run"`
	Planned int  `json:"planned"`
	Deleted int  `json:"deleted"`
	Skipped int  `json:"skipped"`
	Failed  int  `json:"failed"`
}

func (a *app) gitCleanupCommand() *cobra.Command {
	var (
		base        string
		keep        []string
		gone, fetch bool
		interactive bool
		yes, dryRun bool
	)
	cmd := &cobra.Command{
		Use:   "cleanup [dir]",
		Short: "Delete local branches that are already merged",
		Long: fmt.Sprintf(`Delete local branches that are already merged into the base branch.

Without --yes nothing is deleted: the command lists the branches it would
delete. Run it again with --yes (or -y) to delete them. Each deleted
branch's commit is printed, so it can be restored with
"git branch <name> <commit>".

The base is the branch origin/HEAD points at, or else the first of main,
master, trunk and develop (local, then on origin); --base overrides it. A branch counts as merged
when its tip is reachable from the base or from the base's upstream.

--gone also deletes branches whose upstream branch was deleted on the
remote, even when they are not merged. That is the usual sign of a
squash-merged or rebased pull request, but it can lose work: check the
preview. --fetch runs "git fetch --all --prune" first so that list is
current.

With --interactive (-i) you choose the branches in a list (all candidates
start selected); pressing enter deletes the ones you chose.

Never deleted: the base, the current branch, branches checked out in
another worktree, branches with no commits of their own, and branches
matching %s or a --keep pattern. Remote branches are never deleted. --yes
cannot be set in the config file.`, strings.Join(cleanup.DefaultKeep, ", ")),
		Example: a.examples(
			"git cleanup                  # show what would be deleted",
			"git cleanup --yes",
			"git cleanup --fetch --gone   # include squash-merged branches",
			"git cleanup -i               # choose in a list",
			"git cleanup --base develop --keep 'hotfix/*'",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cleanup.ValidateKeep(keep); err != nil {
				return clierr.Usage("--keep: %s", err)
			}
			if interactive && !a.canPrompt() {
				return clierr.Usage("--interactive needs a terminal (and no --json)")
			}
			r, err := a.openRepo(cmd, args)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if fetch {
				a.printer.Logger().Debug("fetching", "command", "git fetch --all --prune")
				if err := cleanup.Fetch(ctx, r); err != nil {
					return gitError(err)
				}
			}
			plan, err := cleanup.Find(ctx, r, cleanup.Options{Base: base, Keep: keep, Gone: gone})
			if err != nil {
				return gitError(err)
			}
			really := yes && !dryRun
			if interactive {
				if err := a.chooseBranches(cmd, &plan); err != nil {
					return err
				}
				really = !dryRun
			}
			res := gitCleanupResult{Plan: plan, DryRun: !really}
			for i := range res.Branches {
				b := &res.Branches[i]
				if b.Status != cleanup.StatusPlanned || !really {
					continue
				}
				if err := cleanup.Delete(ctx, r, b); err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					b.Status, b.Note = cleanup.StatusFailed, err.Error()
					a.printer.Warnf("cannot delete %s: %s", b.Name, b.Note)
					continue
				}
				b.Status = cleanup.StatusDeleted
			}
			for _, b := range res.Branches {
				switch b.Status {
				case cleanup.StatusPlanned:
					res.Planned++
				case cleanup.StatusDeleted:
					res.Deleted++
				case cleanup.StatusSkipped:
					res.Skipped++
				case cleanup.StatusFailed:
					res.Failed++
				}
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeGitCleanup(w, res) }); err != nil {
				return err
			}
			if res.Failed > 0 {
				return fmt.Errorf("%d of %d branches could not be deleted", res.Failed, res.Failed+res.Deleted)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&yes, "yes", "y", false, "really delete the branches (without it, only list them)")
	f.BoolVar(&dryRun, "dry-run", false, "only list what would be deleted, even with --yes or -i")
	f.BoolVarP(&interactive, "interactive", "i", false, "choose the branches to delete in a list")
	f.StringVar(&base, "base", "", "branch the others are merged into (default: detected)")
	f.StringSliceVar(&keep, "keep", nil, "never delete branches matching these glob patterns")
	f.BoolVar(&gone, "gone", false, "also delete branches whose upstream is gone, even if not merged")
	f.BoolVar(&fetch, "fetch", false, `run "git fetch --all --prune" first`)
	noConfig(f, "yes")
	return cmd
}

// chooseBranches lets the user pick among the planned branches; the
// others are marked skipped.
func (a *app) chooseBranches(cmd *cobra.Command, plan *cleanup.Plan) error {
	var planned []int
	for i, b := range plan.Branches {
		if b.Status == cleanup.StatusPlanned {
			planned = append(planned, i)
		}
	}
	if len(planned) == 0 {
		return nil
	}
	items := make([]picker.Item, len(planned))
	all := make([]int, len(planned))
	for i, bi := range planned {
		b := plan.Branches[bi]
		detail := b.Reason + "  " + shortHash(b.Commit)
		if b.Note != "" {
			detail += "  " + b.Note
		}
		items[i] = picker.Item{Label: b.Name, Detail: detail}
		all[i] = i
	}
	idx, err := a.choose(cmd.Context(), items, picker.Options{Title: "Delete branches", Multi: true, Selected: all})
	if err != nil {
		return err
	}
	chosen := map[int]bool{}
	for _, i := range idx {
		chosen[planned[i]] = true
	}
	for _, bi := range planned {
		if !chosen[bi] {
			plan.Branches[bi].Status, plan.Branches[bi].Note = cleanup.StatusSkipped, "not chosen"
		}
	}
	return nil
}

func (a *app) writeGitCleanup(w io.Writer, res gitCleanupResult) error {
	width := 0
	for _, b := range res.Branches {
		width = max(width, len(b.Name))
	}
	for _, b := range res.Branches {
		if a.printer.Quiet() && b.Status == cleanup.StatusSkipped {
			continue
		}
		label := b.Reason
		switch b.Status {
		case cleanup.StatusSkipped, cleanup.StatusFailed:
			label = b.Status
		}
		line := fmt.Sprintf("%-7s  %-*s  %s", label, width, b.Name, shortHash(b.Commit))
		if b.Note != "" {
			line += "  (" + b.Note + ")"
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	switch {
	case res.DryRun && res.Planned > 0:
		a.printer.Infof("%d %s would be deleted (base: %s). Nothing was deleted; run again with --yes to delete them.",
			res.Planned, plural(res.Planned, "branch", "branches"), res.Base)
	case res.DryRun || res.Deleted == 0 && res.Failed == 0:
		a.printer.Infof("no branches to delete (base: %s)", res.Base)
	default:
		a.printer.Infof("deleted %d %s; restore one with: git branch <name> <commit>", res.Deleted, plural(res.Deleted, "branch", "branches"))
	}
	if res.GoneUnmerged > 0 {
		a.printer.Infof("%d unmerged %s whose upstream is gone; add --gone to include %s",
			res.GoneUnmerged, plural(res.GoneUnmerged, "branch", "branches"), plural(res.GoneUnmerged, "it", "them"))
	}
	return nil
}

func shortHash(h string) string {
	if len(h) > 10 {
		return h[:10]
	}
	return h
}

// --- git backup ---

func (a *app) gitBackupCommand() *cobra.Command {
	var (
		out     string
		noPatch bool
	)
	cmd := &cobra.Command{
		Use:   "backup [dir]",
		Short: "Save a repository to a single bundle file",
		Long: `Save the repository that contains a directory (default: the current one)
to a single Git bundle file holding every branch, tag and stash.

The file is named <repository>-<date>-<time>.bundle and goes in the folder
that contains the repository, or where --output says (a file name or an
existing folder). Existing files are never overwritten. The bundle is
verified before the command reports success.

Uncommitted changes to tracked files are saved beside it as a .patch file
(skip with --no-patch). Untracked files are not saved; the command says
how many there are.

Restore with "git clone <file>.bundle <dir>", then "git apply <file>.patch"
inside it for the uncommitted changes.`,
		Example: a.examples(
			"git backup",
			"git backup -o ~/backups",
			"git backup ~/src/app -o /mnt/usb/app.bundle --no-patch",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.openRepo(cmd, args)
			if err != nil {
				return err
			}
			res, err := backup.Create(cmd.Context(), r, backup.Options{Output: out, Now: a.env.Now(), NoPatch: noPatch})
			if err != nil {
				return gitError(err)
			}
			if res.Untracked > 0 {
				a.printer.Warnf("%d untracked %s not included", res.Untracked, plural(res.Untracked, "file is", "files are"))
			}
			return a.printer.Result(res, func(w io.Writer) error {
				rows := []output.KV{
					{Key: "bundle", Value: res.Bundle},
					{Key: "size", Value: large.FormatSize(res.Size)},
					{Key: "refs", Value: fmt.Sprintf("%d (HEAD at %s)", res.Refs, res.Head)},
				}
				if res.Patch != "" {
					rows = append(rows, output.KV{Key: "patch", Value: fmt.Sprintf("%s (%s of uncommitted changes)", res.Patch, large.FormatSize(res.PatchSize))})
				}
				if err := a.printer.KeyValues(w, rows); err != nil {
					return err
				}
				a.printer.Infof("restore with: git clone %q <dir>", res.Bundle)
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVarP(&out, "output", "o", "", "bundle file or existing folder (default: beside the repository)")
	f.BoolVar(&noPatch, "no-patch", false, "do not save uncommitted changes as a .patch file")
	return cmd
}
