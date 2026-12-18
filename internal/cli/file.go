package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/file/hash"
	"github.com/Rakiir/devkit/internal/file/large"
)

func (a *app) fileCommand() *cobra.Command {
	cmd := groupCommand("file", "Inspect files")
	cmd.Example = a.examples("file hash go.sum", "file large ~/projects --min-size 100MB")
	cmd.AddCommand(a.fileHashCommand(), a.fileLargeCommand())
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
