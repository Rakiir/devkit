package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/code/todo"
)

func (a *app) codeCommand() *cobra.Command {
	cmd := groupCommand("code", "Analyze source code")
	cmd.Example = a.examples("code todo", "code todo src --tags TODO,FIXME", "code stats", "code dependencies", "code secrets")
	cmd.AddCommand(a.codeTodoCommand(), a.codeStatsCommand(), a.codeDependenciesCommand(), a.codeSecretsCommand())
	return cmd
}

type todoResult struct {
	Items        []todo.Item    `json:"items"`
	Counts       map[string]int `json:"counts"`
	FilesScanned int            `json:"files_scanned"`
	Skipped      int            `json:"skipped"`
}

func (a *app) codeTodoCommand() *cobra.Command {
	var tags, exclude []string
	cmd := &cobra.Command{
		Use:   "todo [path...]",
		Short: "Find TODO, FIXME, HACK and XXX comments",
		Long: fmt.Sprintf(`Find TODO, FIXME, HACK and XXX comments.

Scans the given files and directories (default: the current directory) and
prints each marker as "file:line:column: TAG: text", a format editors and
terminals can link to. A summary goes to stderr.

Markers are case-sensitive whole words and must be in a comment: after
//, /*, #, --, <!--, {- or (* on the same line, or on a line starting with
*, ;, %%, REM or ::. "TODO(name):" records name as the author.

Binary files are skipped, as are the directories %s.
--exclude adds glob patterns matched against file and directory names.
.gitignore files are not read.`, strings.Join(todo.DefaultSkipDirs, ", ")),
		Example: a.examples(
			"code todo",
			"code todo src tests",
			"code todo --tags TODO,FIXME,BUG",
			"code todo --exclude vendor,'*.min.js'",
			"code todo --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				args = []string{"."}
			}
			log := a.printer.Logger()
			found, err := todo.Scan(cmd.Context(), args, todo.Options{Tags: tags, Exclude: exclude},
				func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
			if err != nil {
				msg := err.Error()
				if strings.HasPrefix(msg, "invalid tag") || strings.HasPrefix(msg, "invalid exclude") {
					return clierr.Usage("%s", msg)
				}
				return fileError(err)
			}
			a.warnSkipped(found.Skipped)
			res := todoResult{Items: found.Items, Counts: todo.Counts(found.Items), FilesScanned: found.FilesScanned, Skipped: found.Skipped}
			if res.Items == nil {
				res.Items = []todo.Item{}
			}
			return a.printer.Result(res, func(w io.Writer) error {
				for _, it := range res.Items {
					tag := it.Tag
					if it.Author != "" {
						tag += "(" + it.Author + ")"
					}
					if _, err := fmt.Fprintf(w, "%s:%d:%d: %s: %s\n", it.Path, it.Line, it.Column, tag, it.Text); err != nil {
						return err
					}
				}
				a.printer.Infof("%s", todoSummary(res))
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&tags, "tags", todo.DefaultTags, "markers to search for")
	f.StringSliceVar(&exclude, "exclude", nil, "skip files and directories whose name matches these globs")
	return cmd
}

func todoSummary(res todoResult) string {
	files := fmt.Sprintf("%d file", res.FilesScanned)
	if res.FilesScanned != 1 {
		files += "s"
	}
	if len(res.Items) == 0 {
		return "no markers found in " + files
	}
	tags := make([]string, 0, len(res.Counts))
	for t := range res.Counts {
		tags = append(tags, t)
	}
	sort.Slice(tags, func(i, j int) bool {
		if res.Counts[tags[i]] != res.Counts[tags[j]] {
			return res.Counts[tags[i]] > res.Counts[tags[j]]
		}
		return tags[i] < tags[j]
	})
	parts := make([]string, len(tags))
	for i, t := range tags {
		parts[i] = fmt.Sprintf("%d %s", res.Counts[t], t)
	}
	return fmt.Sprintf("%d markers (%s) in %s", len(res.Items), strings.Join(parts, ", "), files)
}
