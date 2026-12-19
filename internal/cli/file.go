package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/file/clean"
	"github.com/Rakiir/devkit/internal/file/hash"
	"github.com/Rakiir/devkit/internal/file/large"
	"github.com/Rakiir/devkit/internal/fsutil"
)

func (a *app) fileCommand() *cobra.Command {
	cmd := groupCommand("file", "Inspect, compare and clean files")
	cmd.Example = a.examples("file size", "file hash go.sum", "file large ~/projects --min-size 100MB", "file duplicates ~/Downloads", "file diff a.txt b.txt", "file clean")
	cmd.AddCommand(a.fileSizeCommand(), a.fileHashCommand(), a.fileLargeCommand(), a.fileDuplicatesCommand(), a.fileDiffCommand(), a.fileCleanCommand())
	return cmd
}

// fileError turns a filesystem error into a short "path: reason" error.
func fileError(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %w", pe.Path, pe.Err)
	}
	return err
}

// --- file hash ---

type hashEntry struct {
	Path  string `json:"path"`
	Hash  string `json:"hash,omitempty"`
	Error string `json:"error,omitempty"`
}

type hashResult struct {
	Algorithm string      `json:"algorithm"`
	Files     []hashEntry `json:"files"`
	Expected  string      `json:"expected,omitempty"`
	Match     *bool       `json:"match,omitempty"`
}

func (a *app) fileHashCommand() *cobra.Command {
	var algFlag, verify string
	names := make([]string, len(hash.Algorithms))
	for i, alg := range hash.Algorithms {
		names[i] = string(alg)
	}
	cmd := &cobra.Command{
		Use:   "hash [file...]",
		Short: "Calculate file checksums",
		Long: fmt.Sprintf(`Calculate file checksums.

Hashes each file, or stdin when no file or "-" is given. The output has the
same "<hash>  <file>" layout as sha256sum and similar tools, so it can be
checked with them. With --quiet only the hashes are printed.

Algorithms: %s (default sha256).
MD5 and SHA-1 are offered for comparing with published checksums; do not
rely on them for security.

With --verify, the single file's hash is compared with the given one (case
is ignored), and the command exits with code 1 if they differ.

Files that cannot be read are reported and the others are still hashed; the
command then exits with code 1.`, strings.Join(names, ", ")),
		Example: a.examples(
			"file hash go.mod go.sum",
			"file hash -a sha512 release.tar.gz",
			"file hash release.tar.gz --verify 5891b5b5...",
		) + "\n  curl -sL https://example.com/file | " + a.name + " file hash",
		RunE: func(cmd *cobra.Command, args []string) error {
			alg, err := hash.ParseAlgorithm(algFlag)
			if err != nil {
				return clierr.Usage("--algorithm: %s", err)
			}
			if len(args) == 0 {
				args = []string{"-"}
			}
			if verify != "" && len(args) != 1 {
				return clierr.Usage("--verify needs exactly one file")
			}
			res := hashResult{Algorithm: string(alg), Files: make([]hashEntry, len(args))}
			failed := 0
			for i, path := range args {
				var sum string
				if path == "-" {
					if isTerminal(a.env.Stdin) {
						return clierr.Usage("no input: name a file or pipe data on stdin")
					}
					sum, err = hash.Reader(cmd.Context(), a.env.Stdin, alg)
				} else {
					sum, err = hash.File(cmd.Context(), path, alg)
				}
				if ctxErr := cmd.Context().Err(); ctxErr != nil {
					return ctxErr
				}
				res.Files[i] = hashEntry{Path: path, Hash: sum}
				if err != nil {
					err = fileError(err)
					res.Files[i].Error = err.Error()
					a.printer.Warnf("%s", err)
					failed++
				}
			}
			if verify != "" && failed == 0 {
				match := hash.Equal(res.Files[0].Hash, verify)
				res.Expected = strings.ToLower(strings.TrimSpace(verify))
				res.Match = &match
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeHashes(w, res) }); err != nil {
				return err
			}
			switch {
			case failed > 0 && len(args) == 1:
				return errors.New(res.Files[0].Error)
			case failed > 0:
				return fmt.Errorf("%d of %d files could not be hashed", failed, len(args))
			case res.Match != nil && !*res.Match:
				return fmt.Errorf("checksum mismatch for %s: got %s, want %s", args[0], res.Files[0].Hash, res.Expected)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVarP(&algFlag, "algorithm", "a", string(hash.SHA256), "hash algorithm: "+strings.Join(names, ", "))
	f.StringVar(&verify, "verify", "", "expected hash; exit with code 1 if it does not match")
	return cmd
}

func (a *app) writeHashes(w io.Writer, res hashResult) error {
	if res.Match != nil {
		verdict := "OK"
		if !*res.Match {
			verdict = "FAILED"
		}
		_, err := fmt.Fprintf(w, "%s: %s\n", res.Files[0].Path, verdict)
		return err
	}
	for _, e := range res.Files {
		if e.Error != "" {
			continue
		}
		var err error
		if a.printer.Quiet() {
			_, err = fmt.Fprintln(w, e.Hash)
		} else {
			_, err = fmt.Fprintf(w, "%s  %s\n", e.Hash, e.Path)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// --- file large ---

type largeResult struct {
	Root    string       `json:"root"`
	MinSize int64        `json:"min_size"`
	Files   []large.File `json:"files"`
	Scanned int          `json:"scanned"`
	Matched int          `json:"matched"`
	Skipped int          `json:"skipped"`
}

func (a *app) fileLargeCommand() *cobra.Command {
	var (
		minSize string
		top     int
		exclude []string
	)
	cmd := &cobra.Command{
		Use:   "large [dir]",
		Short: "Find the largest files",
		Long: `Find the largest files under a directory (default: the current one).

Lists the --top largest regular files, largest first. Symbolic links inside
the tree are not followed. Sizes use powers of 1024: K, KB and KiB all mean
1024 bytes.

--exclude takes glob patterns matched against file and directory names (not
whole paths); a matching directory is skipped entirely. Entries that cannot
be read are skipped with a warning; --verbose lists them.`,
		Example: a.examples(
			"file large",
			"file large ~/projects --min-size 100MB",
			"file large . --top 0 --min-size 10M --exclude node_modules,.git",
			"file large --json",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			minBytes, err := large.ParseSize(minSize)
			if err != nil {
				return clierr.Usage("--min-size: %s", err)
			}
			if top < 0 {
				return clierr.Usage("--top must be 0 (all) or more")
			}
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			log := a.printer.Logger()
			found, err := large.Find(cmd.Context(), root, large.Options{MinSize: minBytes, Top: top, Exclude: exclude},
				func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
			if err != nil {
				if strings.HasPrefix(err.Error(), "invalid exclude pattern") {
					return clierr.Usage("--exclude: %s", err)
				}
				return fileError(err)
			}
			a.warnSkipped(found.Skipped)
			res := largeResult{Root: root, MinSize: minBytes, Files: found.Files, Scanned: found.Scanned, Matched: found.Matched, Skipped: found.Skipped}
			if res.Files == nil {
				res.Files = []large.File{}
			}
			return a.printer.Result(res, func(w io.Writer) error {
				sizes := make([]string, len(res.Files))
				width := 0
				for i, f := range res.Files {
					sizes[i] = large.FormatSize(f.Size)
					width = max(width, len(sizes[i]))
				}
				for i, f := range res.Files {
					if _, err := fmt.Fprintf(w, "%*s  %s\n", width, sizes[i], f.Path); err != nil {
						return err
					}
				}
				switch {
				case res.Matched == 0:
					a.printer.Infof("no files of %s or more among %d scanned", large.FormatSize(minBytes), res.Scanned)
				case len(res.Files) < res.Matched:
					a.printer.Infof("showing %d of %d matching files (%d scanned); use --top 0 for all", len(res.Files), res.Matched, res.Scanned)
				default:
					a.printer.Infof("%d matching files (%d scanned)", res.Matched, res.Scanned)
				}
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&minSize, "min-size", "0", "ignore files smaller than this (for example 500K, 100MB, 1G)")
	f.IntVarP(&top, "top", "n", 10, "number of files to show; 0 shows all")
	f.StringSliceVar(&exclude, "exclude", nil, "skip files and directories whose name matches these globs")
	return cmd
}

// warnSkipped reports entries a scan could not read.
func (a *app) warnSkipped(n int) {
	if n == 0 {
		return
	}
	hint := ""
	if !a.printer.Verbose() {
		hint = " (use --verbose to list them)"
	}
	a.printer.Warnf("%d entries could not be read and were skipped%s", n, hint)
}

// --- file clean ---

type cleanResult struct {
	Root      string         `json:"root"`
	DryRun    bool           `json:"dry_run"`
	Targets   []clean.Target `json:"targets"`
	TotalSize int64          `json:"total_size"`
	Planned   int            `json:"planned"`
	Removed   int            `json:"removed"`
	Skipped   int            `json:"skipped"`
	Failed    int            `json:"failed"`
}

func (a *app) fileCleanCommand() *cobra.Command {
	var (
		yes, dryRun, node, venv, all bool
		only, exclude                []string
	)
	cmd := &cobra.Command{
		Use:   "clean [dir]",
		Short: "Remove common build artifacts and caches",
		Long: fmt.Sprintf(`Remove build artifacts and caches under a directory (default: the current
one).

Without --yes nothing is removed: the command lists what it would remove,
with sizes. Run it again with --yes (or -y) to delete.

A folder is only removed when its name matches and the project file it
belongs to sits beside it:

  node      .next .nuxt .turbo .parcel-cache .svelte-kit, node_modules/.cache   (beside package.json)
  python    __pycache__ .pytest_cache .mypy_cache .ruff_cache .tox             (anywhere)
  rust      target                                                              (beside Cargo.toml)
  maven     target                                                              (beside pom.xml)
  gradle    build .gradle                                                       (beside build.gradle[.kts] or settings.gradle[.kts])
  dotnet    bin obj                                                             (beside a .csproj, .fsproj or .vbproj)
  os        .DS_Store and Thumbs.db files                                       (anywhere)

Dependencies are only removed when asked: --node adds node_modules (beside
package.json) and --venv adds .venv and venv folders that hold pyvenv.cfg.
--all adds dist, out and coverage folders beside a project file (%s,
...). Projects sometimes commit these, so they are off by default; folders
holding tracked files are still skipped. --all does not imply --node or
--venv.

Safety: symbolic links and junctions are never followed or removed, .git is
never entered, nothing outside the directory is touched, and inside a Git
repository any folder holding tracked files is skipped. The filesystem root
and your home directory are refused. --yes cannot be set in the config file.

Kinds for --only: %s.`, strings.Join(clean.ProjectFiles[:6], ", "), strings.Join(clean.DefaultKinds(), ", ")),
		Example: a.examples(
			"file clean                      # show what would be removed",
			"file clean --yes",
			"file clean ~/src/app --only python,rust -y",
			"file clean --node --venv        # include dependencies",
			"file clean --all                # include dist, out and coverage",
			"file clean --exclude vendored --json",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) == 1 {
				root = args[0]
			}
			if err := clean.ValidateKinds(only); err != nil {
				return clierr.Usage("--only: %s", err)
			}
			if err := fsutil.ValidatePatterns(exclude); err != nil {
				return clierr.Usage("--exclude: %s", err)
			}
			fi, err := os.Stat(root)
			if err != nil {
				return fileError(err)
			}
			if !fi.IsDir() {
				return clierr.Usage("%s is not a directory", root)
			}
			if _, err := clean.CheckRoot(root, a.homeDir()); err != nil {
				return clierr.Usage("%s", err)
			}
			log := a.printer.Logger()
			plan, err := clean.Find(cmd.Context(), root, clean.Options{Only: only, Node: node, Venv: venv, All: all, Exclude: exclude, Tracked: clean.GitTracked},
				func(path string, err error) { log.Debug("skipped", "path", path, "error", err.Error()) })
			if err != nil {
				return fileError(err)
			}
			a.warnSkipped(plan.Skipped)

			really := yes && !dryRun
			res := cleanResult{Root: root, DryRun: !really, Targets: plan.Targets}
			if res.Targets == nil {
				res.Targets = []clean.Target{}
			}
			for i := range res.Targets {
				t := &res.Targets[i]
				if t.Status != clean.StatusPlanned {
					continue
				}
				if really {
					if err := cmd.Context().Err(); err != nil {
						return err
					}
					if err := clean.Remove(t); err != nil {
						t.Status, t.Reason = clean.StatusFailed, fileError(err).Error()
						a.printer.Warnf("cannot remove %s: %s", t.Path, t.Reason)
						continue
					}
					t.Status = clean.StatusRemoved
				}
				res.TotalSize += t.Size
			}
			for _, t := range res.Targets {
				switch t.Status {
				case clean.StatusPlanned:
					res.Planned++
				case clean.StatusRemoved:
					res.Removed++
				case clean.StatusSkipped:
					res.Skipped++
				case clean.StatusFailed:
					res.Failed++
				}
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeClean(w, res) }); err != nil {
				return err
			}
			if res.Failed > 0 {
				return fmt.Errorf("%d of %d items could not be removed", res.Failed, res.Failed+res.Removed)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&yes, "yes", "y", false, "really remove the files (without it, only list them)")
	f.BoolVar(&dryRun, "dry-run", false, "only list what would be removed, even with --yes")
	f.StringSliceVar(&only, "only", nil, "limit to these kinds: "+strings.Join(clean.DefaultKinds(), ", "))
	f.BoolVar(&node, "node", false, "also remove node_modules folders")
	f.BoolVar(&venv, "venv", false, "also remove Python virtual environments (.venv, venv)")
	f.BoolVar(&all, "all", false, "also remove dist, out and coverage folders beside a project file")
	f.StringSliceVar(&exclude, "exclude", nil, "never remove or enter files and folders whose name matches these globs")
	noConfig(f, "yes")
	return cmd
}

// homeDir returns the user's home directory from the environment.
func (a *app) homeDir() string {
	if a.env.GOOS == "windows" {
		if h := a.env.Getenv("USERPROFILE"); h != "" {
			return h
		}
	}
	return a.env.Getenv("HOME")
}

func (a *app) writeClean(w io.Writer, res cleanResult) error {
	sizes := make([]string, len(res.Targets))
	width := 0
	for i, t := range res.Targets {
		if t.Status == clean.StatusSkipped {
			sizes[i] = "skipped"
		} else {
			sizes[i] = large.FormatSize(t.Size)
		}
		width = max(width, len(sizes[i]))
	}
	kindWidth := 0
	for _, t := range res.Targets {
		kindWidth = max(kindWidth, len(t.Kind))
	}
	for i, t := range res.Targets {
		if a.printer.Quiet() && t.Status == clean.StatusSkipped {
			continue
		}
		line := fmt.Sprintf("%*s  %-*s  %s", width, sizes[i], kindWidth, t.Kind, t.Path)
		if t.Reason != "" {
			line += " (" + t.Reason + ")"
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	size := large.FormatSize(res.TotalSize)
	switch {
	case len(res.Targets) == 0:
		a.printer.Infof("nothing to clean in %s", res.Root)
	case res.DryRun && res.Planned > 0:
		a.printer.Infof("%d %s, %s. Nothing was removed; run again with --yes to remove them.", res.Planned, plural(res.Planned, "item", "items"), size)
	case res.DryRun:
		a.printer.Infof("nothing to remove")
	default:
		a.printer.Infof("removed %d %s, freed %s", res.Removed, plural(res.Removed, "item", "items"), size)
	}
	return nil
}
