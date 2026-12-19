package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/file/diff"
	"github.com/Rakiir/devkit/internal/file/dupes"
	"github.com/Rakiir/devkit/internal/file/large"
	"github.com/Rakiir/devkit/internal/file/size"
	"github.com/Rakiir/devkit/internal/fsutil"
)

// --- file size ---

type sizeResult struct {
	Paths   []size.Result `json:"paths"`
	Total   int64         `json:"total"`
	Skipped int           `json:"skipped"`
}

func (a *app) fileSizeCommand() *cobra.Command {
	var (
		summarize bool
		top       int
		exclude   []string
		bytes     bool
	)
	cmd := &cobra.Command{
		Use:   "size [path...]",
		Short: "Show the size of files and folders",
		Long: `Show how much space files and folders take (default: the current folder).

For a single folder, each entry directly inside it is listed with its total
size, largest first, followed by the folder's total, so you can see what
takes the space. With several paths, or with --summarize, one total per
path is shown.

Sizes are apparent sizes (the sum of file lengths), not blocks used on
disk, and use powers of 1024. Symbolic links are not followed. A file with
several hard links is counted each time it is found. --exclude takes glob
patterns matched against file and folder names.`,
		Example: a.examples(
			"file size",
			"file size ~/Downloads --top 10",
			"file size node_modules dist -s",
			"file size . --exclude .git",
			"file size --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			if top < 0 {
				return clierr.Usage("--top must be 0 (all) or more")
			}
			if err := fsutil.ValidatePatterns(exclude); err != nil {
				return clierr.Usage("--exclude: %s", err)
			}
			if len(args) == 0 {
				args = []string{"."}
			}
			children := len(args) == 1 && !summarize
			log := a.printer.Logger()
			res := sizeResult{Paths: []size.Result{}}
			for _, p := range args {
				r, err := size.Measure(cmd.Context(), p, size.Options{Children: children, Exclude: exclude},
					func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
				if err != nil {
					if cmd.Context().Err() != nil {
						return cmd.Context().Err()
					}
					return fileError(err)
				}
				if top > 0 && len(r.Children) > top {
					r.Children = r.Children[:top]
				}
				res.Paths = append(res.Paths, r)
				res.Total += r.Size
				res.Skipped += r.Skipped
			}
			a.warnSkipped(res.Skipped)
			return a.printer.Result(res, func(w io.Writer) error { return a.writeSizes(w, res, bytes) })
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&summarize, "summarize", "s", false, "only show the total of each path")
	f.IntVarP(&top, "top", "n", 0, "show only the largest entries inside the folder; 0 shows all")
	f.StringSliceVar(&exclude, "exclude", nil, "skip files and folders whose name matches these globs")
	f.BoolVarP(&bytes, "bytes", "b", false, "show sizes in bytes")
	return cmd
}

func (a *app) writeSizes(w io.Writer, res sizeResult, bytes bool) error {
	format := large.FormatSize
	if bytes {
		format = func(n int64) string { return fmt.Sprint(n) }
	}
	type row struct{ size, files, path string }
	var rows []row
	add := func(e size.Entry, label string) {
		files := ""
		if e.Dir {
			files = fmt.Sprintf("%d %s", e.Files, plural(e.Files, "file", "files"))
		}
		rows = append(rows, row{format(e.Size), files, label})
	}
	if len(res.Paths) == 1 && res.Paths[0].Children != nil {
		r := res.Paths[0]
		for _, c := range r.Children {
			label := c.Path
			if c.Dir {
				label += string(filepath.Separator)
			}
			add(c, label)
		}
		add(r.Entry, "total")
	} else {
		for _, r := range res.Paths {
			add(r.Entry, r.Path)
		}
		if len(res.Paths) > 1 {
			rows = append(rows, row{format(res.Total), "", "total"})
		}
	}
	sw, fw := 0, 0
	for _, r := range rows {
		sw, fw = max(sw, len(r.size)), max(fw, len(r.files))
	}
	for _, r := range rows {
		line := fmt.Sprintf("%*s  %*s  %s", sw, r.size, fw, r.files, r.path)
		if fw == 0 {
			line = fmt.Sprintf("%*s  %s", sw, r.size, r.path)
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

// --- file duplicates ---

type duplicatesResult struct {
	Groups     []dupes.Group `json:"groups"`
	Duplicates int           `json:"duplicates"`
	Wasted     int64         `json:"wasted"`
	Scanned    int           `json:"scanned"`
	Skipped    int           `json:"skipped"`
}

func (a *app) fileDuplicatesCommand() *cobra.Command {
	var (
		minSize string
		exclude []string
	)
	cmd := &cobra.Command{
		Use:     "duplicates [path...]",
		Aliases: []string{"dupes"},
		Short:   "Find files with identical content",
		Long: fmt.Sprintf(`Find files with identical content under the given folders (default: the
current one), and how much space the extra copies take.

Files are grouped by size, then by a SHA-256 of their first 64 KiB, then by
a SHA-256 of their whole content, so only likely duplicates are read in
full. Empty files are ignored. Symbolic links are not followed, a file
with several hard links counts once (removing a link frees nothing), and
%s folders are skipped. --exclude takes glob patterns matched
against file and folder names.

Nothing is deleted or changed; review the groups and remove copies
yourself. Groups are listed with the most wasted space first.`, strings.Join(dupes.SkipDirs, ", ")),
		Example: a.examples(
			"file duplicates",
			"file duplicates ~/Pictures ~/Downloads --min-size 1M",
			"file dupes . --exclude node_modules",
			"file duplicates --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			minBytes, err := large.ParseSize(minSize)
			if err != nil {
				return clierr.Usage("--min-size: %s", err)
			}
			if err := fsutil.ValidatePatterns(exclude); err != nil {
				return clierr.Usage("--exclude: %s", err)
			}
			if len(args) == 0 {
				args = []string{"."}
			}
			log := a.printer.Logger()
			found, err := dupes.Find(cmd.Context(), args, dupes.Options{MinSize: minBytes, Exclude: exclude},
				func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
			if err != nil {
				if cmd.Context().Err() != nil {
					return cmd.Context().Err()
				}
				return fileError(err)
			}
			a.warnSkipped(found.Skipped)
			res := duplicatesResult{Groups: found.Groups, Duplicates: found.Duplicates, Wasted: found.Wasted, Scanned: found.Scanned, Skipped: found.Skipped}
			if res.Groups == nil {
				res.Groups = []dupes.Group{}
			}
			return a.printer.Result(res, func(w io.Writer) error {
				for i, g := range res.Groups {
					if i > 0 {
						fmt.Fprintln(w)
					}
					fmt.Fprintf(w, "%s × %d (%s wasted)\n", large.FormatSize(g.Size), len(g.Paths), large.FormatSize(g.Wasted))
					for _, p := range g.Paths {
						if _, err := fmt.Fprintf(w, "  %s\n", p); err != nil {
							return err
						}
					}
				}
				if len(res.Groups) == 0 {
					a.printer.Infof("no duplicates among %d %s", res.Scanned, plural(res.Scanned, "file", "files"))
				} else {
					a.printer.Infof("%d duplicate %s in %d %s, %s wasted (%d files scanned)", res.Duplicates, plural(res.Duplicates, "copy", "copies"),
						len(res.Groups), plural(len(res.Groups), "group", "groups"), large.FormatSize(res.Wasted), res.Scanned)
				}
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&minSize, "min-size", "1", "ignore files smaller than this (for example 100K, 1M)")
	f.StringSliceVar(&exclude, "exclude", nil, "skip files and folders whose name matches these globs")
	return cmd
}

// --- file diff ---

type diffHunkJSON struct {
	diff.Hunk
	Lines []string `json:"lines"`
}

type fileDiffResult struct {
	A         string         `json:"a"`
	B         string         `json:"b"`
	Identical bool           `json:"identical"`
	Binary    bool           `json:"binary"`
	Deleted   int            `json:"deleted"`
	Inserted  int            `json:"inserted"`
	Hunks     []diffHunkJSON `json:"hunks"`
}

type dirDiffResult struct {
	A         string       `json:"a"`
	B         string       `json:"b"`
	Identical bool         `json:"identical"`
	Entries   []diff.Entry `json:"entries"`
	Same      int          `json:"same"`
	Skipped   int          `json:"skipped"`
}

func (a *app) fileDiffCommand() *cobra.Command {
	var (
		context     int
		ignoreSpace bool
		exclude     []string
	)
	cmd := &cobra.Command{
		Use:   "diff <a> <b>",
		Short: "Compare two files or two folders",
		Long: fmt.Sprintf(`Compare two files line by line, or two folders file by file.

Two files are shown as a unified diff (the format of "diff -u" and "git
diff") with --context lines around each change. Either file may be "-" for
stdin. Files holding NUL bytes are compared as binary: only whether they
differ is reported. -w ignores changes in the amount of whitespace and
whitespace at line ends. When two files differ by more than %d lines after
their common start and end, the rest is shown as one replacement.

Two folders are compared recursively: files only in one of them, files
whose content differs, and paths that are a file on one side and a folder
on the other. Symbolic links are compared by target, not followed.
--exclude takes glob patterns matched against file and folder names.

The command exits with code 0 when there is no difference and 1 when there
is one (as diff does), so it works in scripts. With --quiet nothing is
printed.`, diff.MaxEdits),
		Example: a.examples(
			"file diff old.conf new.conf",
			"file diff -U 1 -w a.py b.py",
			"file diff build-a/ build-b/ --exclude '*.map'",
		) + "\n  curl -s https://example.com/config | " + a.name + " file diff local.conf -",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if context < 0 {
				return clierr.Usage("--context must be 0 or more")
			}
			if err := fsutil.ValidatePatterns(exclude); err != nil {
				return clierr.Usage("--exclude: %s", err)
			}
			if args[0] == "-" && args[1] == "-" {
				return clierr.Usage("only one side can be stdin")
			}
			dirA, err := isDir(args[0])
			if err != nil {
				return fileError(err)
			}
			dirB, err := isDir(args[1])
			if err != nil {
				return fileError(err)
			}
			switch {
			case dirA && dirB:
				return a.diffDirs(cmd, args[0], args[1], exclude)
			case dirA || dirB:
				return clierr.Usage("compare two files or two folders, not a file with a folder")
			}
			return a.diffFiles(args[0], args[1], context, ignoreSpace)
		},
	}
	f := cmd.Flags()
	f.IntVarP(&context, "context", "U", 3, "lines of context around each change")
	f.BoolVarP(&ignoreSpace, "ignore-space", "w", false, "ignore changes in the amount of whitespace")
	f.StringSliceVar(&exclude, "exclude", nil, "with folders, skip files and folders whose name matches these globs")
	return cmd
}

func isDir(path string) (bool, error) {
	if path == "-" {
		return false, nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return fi.IsDir(), nil
}

func (a *app) diffFiles(pa, pb string, context int, ignoreSpace bool) error {
	_, da, err := a.readFileOrStdin([]string{pa})
	if err != nil {
		return err
	}
	_, db, err := a.readFileOrStdin([]string{pb})
	if err != nil {
		return err
	}
	res := fileDiffResult{A: pa, B: pb, Hunks: []diffHunkJSON{}}
	var hunks []diff.Hunk
	switch {
	case diff.IsBinary(da) || diff.IsBinary(db):
		res.Binary, res.Identical = true, string(da) == string(db)
	default:
		eq := diff.Exact
		if ignoreSpace {
			eq = diff.IgnoreSpace
		}
		hunks = diff.Hunks(diff.Lines(diff.SplitLines(da), diff.SplitLines(db), eq), context)
		res.Identical = len(hunks) == 0
		res.Deleted, res.Inserted = diff.Counts(hunks)
		for _, h := range hunks {
			j := diffHunkJSON{Hunk: h, Lines: make([]string, len(h.Lines))}
			for i, l := range h.Lines {
				text, _ := l.Content()
				j.Lines[i] = string(l.Op) + text
			}
			res.Hunks = append(res.Hunks, j)
		}
	}
	err = a.printer.Result(res, func(w io.Writer) error {
		if a.printer.Quiet() || res.Identical {
			return nil
		}
		if res.Binary {
			_, err := fmt.Fprintf(w, "Binary files %s and %s differ\n", pa, pb)
			return err
		}
		return writeUnified(w, pa, pb, hunks)
	})
	if err != nil {
		return err
	}
	if !res.Identical {
		return fmt.Errorf("%s and %s differ", pa, pb)
	}
	return nil
}

var (
	diffDel  = lipgloss.NewStyle().Foreground(lipgloss.Red)
	diffIns  = lipgloss.NewStyle().Foreground(lipgloss.Green)
	diffHunk = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	diffHead = lipgloss.NewStyle().Bold(true)
)

func writeUnified(w io.Writer, pa, pb string, hunks []diff.Hunk) error {
	var b strings.Builder
	b.WriteString(diffHead.Render("--- "+pa) + "\n" + diffHead.Render("+++ "+pb) + "\n")
	for _, h := range hunks {
		b.WriteString(diffHunk.Render(h.Header()) + "\n")
		for _, l := range h.Lines {
			text, noEOL := l.Content()
			line := string(l.Op) + text
			switch l.Op {
			case diff.Delete:
				line = diffDel.Render(line)
			case diff.Insert:
				line = diffIns.Render(line)
			}
			b.WriteString(line + "\n")
			if noEOL {
				b.WriteString(diff.NoEOLNote + "\n")
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func (a *app) diffDirs(cmd *cobra.Command, pa, pb string, exclude []string) error {
	log := a.printer.Logger()
	r, err := diff.Dirs(cmd.Context(), pa, pb, exclude, func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
	if err != nil {
		if cmd.Context().Err() != nil {
			return cmd.Context().Err()
		}
		return fileError(err)
	}
	a.warnSkipped(r.Skipped)
	res := dirDiffResult{A: pa, B: pb, Entries: r.Entries, Same: r.Same, Skipped: r.Skipped, Identical: len(r.Entries) == 0}
	if res.Entries == nil {
		res.Entries = []diff.Entry{}
	}
	err = a.printer.Result(res, func(w io.Writer) error {
		if a.printer.Quiet() {
			return nil
		}
		labels := map[string]string{diff.Added: "only in " + pb, diff.Removed: "only in " + pa, diff.Modified: "differs", diff.TypeChanged: "file vs folder"}
		width := 0
		for _, e := range res.Entries {
			width = max(width, len(labels[e.Status]))
		}
		for _, e := range res.Entries {
			p := filepath.FromSlash(e.Path)
			if e.Dir {
				p += string(filepath.Separator)
			}
			line := fmt.Sprintf("%-*s  %s", width, labels[e.Status], p)
			switch e.Status {
			case diff.Added:
				line = diffIns.Render(line)
			case diff.Removed:
				line = diffDel.Render(line)
			}
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
		if res.Identical {
			a.printer.Infof("no differences (%d %s compared)", res.Same, plural(res.Same, "file", "files"))
		} else {
			a.printer.Infof("%d %s, %d identical %s", len(res.Entries), plural(len(res.Entries), "difference", "differences"), res.Same, plural(res.Same, "file", "files"))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !res.Identical {
		return fmt.Errorf("%s and %s differ", pa, pb)
	}
	return nil
}
