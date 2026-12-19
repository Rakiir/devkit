package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/docker"
	"github.com/Rakiir/devkit/internal/docker/cleanup"
	"github.com/Rakiir/devkit/internal/file/large"
	"github.com/Rakiir/devkit/internal/tui/picker"
)

func (a *app) dockerCommand() *cobra.Command {
	cmd := groupCommand("docker", "Manage Docker containers, images and disk space")
	cmd.Example = a.examples("docker disk", "docker cleanup", "docker stats", "docker shell web", "docker logs web -f")
	cmd.AddCommand(a.dockerDiskCommand(), a.dockerCleanupCommand(), a.dockerStatsCommand(), a.dockerShellCommand(), a.dockerLogsCommand())
	return cmd
}

// dockerClient returns a client for the docker CLI, checking that the
// daemon answers.
func (a *app) dockerClient(cmd *cobra.Command) (*docker.Client, error) {
	newClient := a.newDocker
	if newClient == nil {
		newClient = docker.New
	}
	c, err := newClient()
	if err != nil {
		return nil, dockerError(err)
	}
	if err := c.Ping(cmd.Context()); err != nil {
		return nil, dockerError(err)
	}
	return c, nil
}

// dockerError maps errors from the docker packages to exit codes.
func dockerError(err error) error {
	var daemon *docker.DaemonError
	var amb *docker.AmbiguousError
	var nf *docker.NotFoundError
	switch {
	case errors.Is(err, docker.ErrNoDocker), errors.As(err, &daemon):
		return clierr.Environment(nil, "%s", err)
	case errors.As(err, &amb), errors.As(err, &nf):
		return clierr.Usage("%s", err)
	}
	return err
}

// chooseContainer turns the optional container argument into a container:
// by name, ID prefix or part of the name, or with a picker when it is
// missing or ambiguous and the terminal is interactive.
func (a *app) chooseContainer(cmd *cobra.Command, c *docker.Client, query string, all bool) (docker.Container, error) {
	list, err := c.Containers(cmd.Context(), all)
	if err != nil {
		return docker.Container{}, dockerError(err)
	}
	what := "running containers"
	if all {
		what = "containers"
	}
	candidates := list
	if query != "" {
		found, err := docker.Resolve(list, query)
		if err == nil {
			return found, nil
		}
		var amb *docker.AmbiguousError
		if !errors.As(err, &amb) || !a.canPrompt() {
			return docker.Container{}, dockerError(err)
		}
		candidates = amb.Matches
	}
	switch {
	case len(candidates) == 0:
		return docker.Container{}, clierr.Usage("there are no %s", what)
	case len(candidates) == 1:
		a.printer.Infof("using %s", candidates[0].Name)
		return candidates[0], nil
	case !a.canPrompt():
		names := make([]string, len(candidates))
		for i, ct := range candidates {
			names[i] = ct.Name
		}
		return docker.Container{}, clierr.Usage("name a container (%s: %s)", what, strings.Join(names, ", "))
	}
	items := make([]picker.Item, len(candidates))
	for i, ct := range candidates {
		items[i] = picker.Item{Label: ct.Name, Detail: ct.Image + "  " + ct.Status}
	}
	idx, err := a.choose(cmd.Context(), items, picker.Options{Title: "Container"})
	if err != nil {
		return docker.Container{}, err
	}
	return candidates[idx[0]], nil
}

// --- docker disk ---

type dockerDiskResult struct {
	Types       []docker.DiskUsage `json:"types"`
	Size        int64              `json:"size"`
	Reclaimable int64              `json:"reclaimable"`
}

func (a *app) dockerDiskCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "disk",
		Short: "Show the disk space Docker uses",
		Long: `Show the disk space used by Docker images, containers, local volumes and
the build cache, and how much of it is reclaimable (not used by a running
or existing container). Sizes use powers of 1024.`,
		Example: a.examples("docker disk", "docker disk --json"),
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.dockerClient(cmd)
			if err != nil {
				return err
			}
			usage, err := c.Disk(cmd.Context())
			if err != nil {
				return dockerError(err)
			}
			res := dockerDiskResult{Types: usage}
			for _, u := range usage {
				res.Size += u.Size
				res.Reclaimable += u.Reclaimable
			}
			return a.printer.Result(res, func(w io.Writer) error {
				rows := [][]string{{"Type", "Total", "Active", "Size", "Reclaimable"}}
				for _, u := range res.Types {
					rows = append(rows, []string{u.Type, fmt.Sprint(u.Total), fmt.Sprint(u.Active), large.FormatSize(u.Size), large.FormatSize(u.Reclaimable)})
				}
				rows = append(rows, []string{"Total", "", "", large.FormatSize(res.Size), large.FormatSize(res.Reclaimable)})
				if err := writeTable(w, rows); err != nil {
					return err
				}
				if res.Reclaimable > 0 {
					a.printer.Infof("run '%s docker cleanup' to see what can be removed", a.name)
				}
				return nil
			})
		},
	}
}

// --- docker cleanup ---

type dockerCleanupResult struct {
	cleanup.Plan
	DryRun  bool  `json:"dry_run"`
	Size    int64 `json:"size"` // known sizes only: images and build cache
	Planned int   `json:"planned"`
	Removed int   `json:"removed"`
	Failed  int   `json:"failed"`
}

// parseAge reads a duration such as "36h", "90m" or "7d".
func parseAge(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	if d, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.ParseFloat(d, 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		return time.Duration(n * float64(24*time.Hour)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q (use for example 36h or 7d)", s)
	}
	return d, nil
}

func (a *app) dockerCleanupCommand() *cobra.Command {
	var (
		yes, dryRun, interactive, allImages, volumes bool
		only                                         []string
		olderThan                                    string
	)
	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "Remove stopped containers, unused images and other leftovers",
		Long: fmt.Sprintf(`Remove Docker resources that nothing uses.

Without --yes nothing is removed: the command lists what it would remove.
Run it again with --yes (or -y) to remove exactly those items, by ID.
With --interactive (-i) you pick the items in a list instead; pressing
enter removes the ones you chose.

By default:

  containers    stopped containers (exited, created or dead); never running ones
  images        dangling images (untagged layers left by rebuilds)
  networks      custom networks no container is connected to
  build-cache   the builder cache

--all-images also removes tagged images that no remaining container uses
(they must be pulled or built again). --volumes also removes unused
anonymous volumes, and the anonymous volumes of the containers it removes. Named volumes are never removed: they usually hold data
such as a database; the command says how many unused ones there are.

--older-than keeps anything created more recently (for example 24h or
7d); it does not apply to volumes. Nothing is forced: a container that was
started, or an image a new container uses, is refused by Docker and
reported. --yes cannot be set in the config file.

Kinds for --only: %s.`, strings.Join(cleanup.Kinds, ", ")),
		Example: a.examples(
			"docker cleanup                    # show what would be removed",
			"docker cleanup --yes",
			"docker cleanup -i                 # choose in a list",
			"docker cleanup --all-images --older-than 7d -y",
			"docker cleanup --only containers,images --json",
		),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cleanup.ValidateKinds(only); err != nil {
				return clierr.Usage("--only: %s", err)
			}
			age, err := parseAge(olderThan)
			if err != nil {
				return clierr.Usage("--older-than: %s", err)
			}
			if interactive && !a.canPrompt() {
				return clierr.Usage("--interactive needs a terminal (and no --json)")
			}
			c, err := a.dockerClient(cmd)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			opts := cleanup.Options{Only: only, AllImages: allImages, Volumes: volumes, OlderThan: age, Now: a.env.Now()}
			plan, err := cleanup.Find(ctx, c, opts)
			if err != nil {
				return dockerError(err)
			}
			cleanup.Sort(plan.Items)

			really := yes && !dryRun
			if interactive && len(plan.Items) > 0 {
				items := make([]picker.Item, len(plan.Items))
				all := make([]int, len(plan.Items))
				for i, it := range plan.Items {
					items[i] = picker.Item{Label: it.Kind + "  " + it.Name, Detail: strings.TrimSpace(it.ID + "  " + sizeOrEmpty(it.Size) + "  " + it.Note)}
					all[i] = i
				}
				idx, err := a.choose(ctx, items, picker.Options{Title: "Remove", Multi: true, Selected: all})
				if err != nil {
					return err
				}
				chosen := make([]cleanup.Item, 0, len(idx))
				for _, i := range idx {
					chosen = append(chosen, plan.Items[i])
				}
				plan.Items = chosen
				really = !dryRun
			}

			res := dockerCleanupResult{Plan: plan, DryRun: !really}
			for i := range res.Items {
				it := &res.Items[i]
				if really {
					if err := cleanup.Remove(ctx, c, it, opts); err != nil {
						if ctx.Err() != nil {
							return ctx.Err()
						}
						it.Status, it.Note = cleanup.StatusFailed, dockerError(err).Error()
						a.printer.Warnf("cannot remove %s %s: %s", strings.TrimSuffix(it.Kind, "s"), it.Name, it.Note)
						res.Failed++
						continue
					}
					it.Status = cleanup.StatusRemoved
					res.Removed++
				} else {
					res.Planned++
				}
				res.Size += it.Size
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeDockerCleanup(w, res) }); err != nil {
				return err
			}
			if res.Failed > 0 {
				return fmt.Errorf("%d of %d items could not be removed", res.Failed, res.Failed+res.Removed)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&yes, "yes", "y", false, "really remove (without it, only list)")
	f.BoolVar(&dryRun, "dry-run", false, "only list what would be removed, even with --yes or -i")
	f.BoolVarP(&interactive, "interactive", "i", false, "choose what to remove in a list")
	f.BoolVar(&allImages, "all-images", false, "also remove tagged images no container uses")
	f.BoolVar(&volumes, "volumes", false, "also remove unused anonymous volumes")
	f.StringSliceVar(&only, "only", nil, "limit to these kinds: "+strings.Join(cleanup.Kinds, ", "))
	f.StringVar(&olderThan, "older-than", "", "only items created at least this long ago (for example 24h, 7d)")
	noConfig(f, "yes")
	return cmd
}

func sizeOrEmpty(n int64) string {
	if n == 0 {
		return ""
	}
	return large.FormatSize(n)
}

func (a *app) writeDockerCleanup(w io.Writer, res dockerCleanupResult) error {
	rows := make([][]string, 0, len(res.Items))
	for _, it := range res.Items {
		note := it.Note
		if it.Status == cleanup.StatusFailed {
			note = "failed: " + note
		}
		rows = append(rows, []string{it.Kind, it.ID, it.Name, sizeOrEmpty(it.Size), note})
	}
	if len(rows) > 0 {
		if err := writeColumns(w, rows); err != nil {
			return err
		}
	}
	size := ""
	if res.Size > 0 {
		size = " (" + large.FormatSize(res.Size) + " or more)"
	}
	switch {
	case len(res.Items) == 0:
		a.printer.Infof("nothing to clean up")
	case res.DryRun:
		a.printer.Infof("%d %s%s. Nothing was removed; run again with --yes to remove them.", res.Planned, plural(res.Planned, "item", "items"), size)
	default:
		a.printer.Infof("removed %d %s%s", res.Removed, plural(res.Removed, "item", "items"), size)
	}
	if res.NamedVolumes > 0 {
		a.printer.Infof("%d unused named %s kept; remove one with 'docker volume rm <name>' if you are sure",
			res.NamedVolumes, plural(res.NamedVolumes, "volume", "volumes"))
	}
	return nil
}

// writeColumns writes left-aligned columns, trimming trailing spaces.
func writeColumns(w io.Writer, rows [][]string) error {
	widths := make([]int, len(rows[0]))
	for _, r := range rows {
		for i, c := range r {
			widths[i] = max(widths[i], len(c))
		}
	}
	for _, r := range rows {
		var b strings.Builder
		for i, c := range r {
			if i > 0 {
				b.WriteString("  ")
			}
			fmt.Fprintf(&b, "%-*s", widths[i], c)
		}
		if _, err := fmt.Fprintln(w, strings.TrimRight(b.String(), " ")); err != nil {
			return err
		}
	}
	return nil
}

// --- docker stats ---

func (a *app) dockerStatsCommand() *cobra.Command {
	var sortBy string
	cmd := &cobra.Command{
		Use:   "stats [container...]",
		Short: "Show CPU, memory, network and disk use of running containers",
		Long: `Take one sample of the resource use of running containers (or the named
ones): CPU and memory (as a share of the container's limit), network and
block I/O since the container started, and process count.

Rows are sorted by CPU (--sort cpu), memory (mem) or name. Sizes use powers
of 1024.`,
		Example: a.examples("docker stats", "docker stats web db --sort mem", "docker stats --json"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if sortBy != "cpu" && sortBy != "mem" && sortBy != "name" {
				return clierr.Usage("--sort must be cpu, mem or name")
			}
			c, err := a.dockerClient(cmd)
			if err != nil {
				return err
			}
			stats, err := c.Stats(cmd.Context(), args)
			if err != nil {
				return dockerError(err)
			}
			sort.SliceStable(stats, func(i, j int) bool {
				switch sortBy {
				case "mem":
					return stats[i].MemUsage > stats[j].MemUsage
				case "name":
					return stats[i].Name < stats[j].Name
				}
				return stats[i].CPUPercent > stats[j].CPUPercent
			})
			if stats == nil {
				stats = []docker.Stats{}
			}
			return a.printer.Result(stats, func(w io.Writer) error {
				if len(stats) == 0 {
					a.printer.Infof("no running containers")
					return nil
				}
				rows := [][]string{{"Name", "CPU", "Memory", "Mem %", "Net rx/tx", "Block r/w", "PIDs"}}
				for _, s := range stats {
					rows = append(rows, []string{
						s.Name,
						fmt.Sprintf("%.1f%%", s.CPUPercent),
						large.FormatSize(s.MemUsage) + " / " + large.FormatSize(s.MemLimit),
						fmt.Sprintf("%.1f%%", s.MemPercent),
						large.FormatSize(s.NetRx) + " / " + large.FormatSize(s.NetTx),
						large.FormatSize(s.BlockRead) + " / " + large.FormatSize(s.BlockWrite),
						fmt.Sprint(s.PIDs),
					})
				}
				return writeTable(w, rows)
			})
		},
	}
	cmd.Flags().StringVar(&sortBy, "sort", "cpu", "sort by cpu, mem or name")
	return cmd
}

// --- docker shell ---

// autoShell starts bash when the image has it, else sh.
var autoShell = []string{"sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"}

func (a *app) dockerShellCommand() *cobra.Command {
	var shell, user, workdir string
	cmd := &cobra.Command{
		Use:   "shell [container] [-- command...]",
		Short: "Open a shell in a running container",
		Long: `Open an interactive shell in a running container: bash when the image
has it, otherwise sh (--shell picks another). After "--", runs that
command instead of a shell.

The container can be given by name, by ID prefix, or by part of its name
("web" finds "myapp-web-1"). Without one, or when several match, you pick
from a list; when only one container is running it is used.`,
		Example: a.examples(
			"docker shell",
			"docker shell web",
			"docker shell db --user postgres",
			"docker shell web -- env",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			argv := autoShell
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				if len(args) > dash {
					argv = args[dash:]
				}
				args = args[:dash]
			} else if shell != "" {
				argv = []string{shell}
			}
			if len(args) > 1 {
				return clierr.Usage("name one container; put a command after --")
			}
			c, err := a.dockerClient(cmd)
			if err != nil {
				return err
			}
			query := ""
			if len(args) == 1 {
				query = args[0]
			}
			ct, err := a.chooseContainer(cmd, c, query, false)
			if err != nil {
				return err
			}
			dargs := []string{"container", "exec", "--interactive"}
			if isTerminal(a.env.Stdin) && isTerminalWriter(a.env.Stdout) {
				dargs = append(dargs, "--tty")
			}
			if user != "" {
				dargs = append(dargs, "--user", user)
			}
			if workdir != "" {
				dargs = append(dargs, "--workdir", workdir)
			}
			dargs = append(append(dargs, ct.ID), argv...)
			a.printer.Logger().Debug("exec", "container", ct.Name, "command", strings.Join(argv, " "))
			code, err := c.Attach(cmd.Context(), a.env.Stdin, a.printer.RawStdout(), a.env.Stderr, dargs...)
			if err != nil {
				return err
			}
			custom := cmd.ArgsLenAtDash() >= 0 || shell != ""
			switch {
			case code == 0:
				return nil
			case code == 126 || code == 127:
				if !custom {
					return fmt.Errorf("%s has no shell (the image has no sh); try '-- <command>'", ct.Name)
				}
				return fmt.Errorf("cannot run %q in %s (exit code %d)", strings.Join(argv, " "), ct.Name, code)
			case code == 125:
				return fmt.Errorf("docker could not exec in %s", ct.Name)
			case custom && cmd.ArgsLenAtDash() >= 0:
				return fmt.Errorf("command exited with code %d", code)
			}
			return nil // an interactive shell's last exit code is not an error
		},
	}
	f := cmd.Flags()
	f.StringVar(&shell, "shell", "", "shell to start (default: bash, else sh)")
	f.StringVarP(&user, "user", "u", "", "user to run as (name or uid[:gid])")
	f.StringVarP(&workdir, "workdir", "w", "", "working directory inside the container")
	return cmd
}

// --- docker logs ---

func (a *app) dockerLogsCommand() *cobra.Command {
	var (
		follow, timestamps, ignoreCase bool
		tail, since, grep              string
	)
	cmd := &cobra.Command{
		Use:   "logs [container]",
		Short: "Show or follow a container's logs",
		Long: `Show the last lines of a container's logs (--tail, default 100; "all" for
everything), optionally following new output (-f) or starting from a time
(--since 10m, --since 2026-12-18T10:00).

--grep keeps only lines matching a regular expression (-i ignores case).
The container's stdout and stderr stay separate. With --json each line is
written as one JSON object per line: {"stream": "stdout", "line": "..."}.

The container can be given by name, ID prefix or part of its name; without
one, or when several match, you pick from a list. Stopped containers count.`,
		Example: a.examples(
			"docker logs web",
			"docker logs web -f --tail 0",
			"docker logs api --since 15m --grep 'error|panic' -i",
			"docker logs worker --json | jq -r .line",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var re *regexp.Regexp
			if grep != "" {
				expr := grep
				if ignoreCase {
					expr = "(?i)" + expr
				}
				var err error
				if re, err = regexp.Compile(expr); err != nil {
					return clierr.Usage("--grep: %s", err)
				}
			}
			if tail != "all" {
				if n, err := strconv.Atoi(tail); err != nil || n < 0 {
					return clierr.Usage("--tail must be a number or \"all\"")
				}
			}
			c, err := a.dockerClient(cmd)
			if err != nil {
				return err
			}
			query := ""
			if len(args) == 1 {
				query = args[0]
			}
			ct, err := a.chooseContainer(cmd, c, query, true)
			if err != nil {
				return err
			}
			dargs := []string{"container", "logs", "--tail", tail}
			if follow {
				dargs = append(dargs, "--follow")
			}
			if timestamps {
				dargs = append(dargs, "--timestamps")
			}
			if since != "" {
				dargs = append(dargs, "--since", since)
			}
			dargs = append(dargs, ct.ID)

			var stdout, stderr io.Writer = a.printer.RawStdout(), a.env.Stderr
			var flush func()
			if re != nil || a.printer.JSON() {
				var mu sync.Mutex
				o := &lineFilter{mu: &mu, out: a.printer.RawStdout(), stream: "stdout", re: re, json: a.printer.JSON()}
				e := &lineFilter{mu: &mu, out: a.env.Stderr, stream: "stderr", re: re, json: a.printer.JSON()}
				if a.printer.JSON() {
					e.out = a.printer.RawStdout() // one JSON stream
				}
				stdout, stderr = o, e
				flush = func() { o.Flush(); e.Flush() }
			}
			code, err := c.Attach(cmd.Context(), nil, stdout, stderr, dargs...)
			if flush != nil {
				flush()
			}
			if err != nil {
				return err
			}
			if code != 0 && cmd.Context().Err() == nil {
				return fmt.Errorf("docker logs exited with code %d", code)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&follow, "follow", "f", false, "keep printing new lines")
	f.StringVarP(&tail, "tail", "n", "100", `number of lines from the end, or "all"`)
	f.StringVar(&since, "since", "", "only lines since a time (10m, 2h, or a date)")
	f.BoolVarP(&timestamps, "timestamps", "t", false, "prefix each line with its time")
	f.StringVar(&grep, "grep", "", "only lines matching this regular expression")
	f.BoolVarP(&ignoreCase, "ignore-case", "i", false, "make --grep ignore case")
	return cmd
}

// lineFilter splits a stream into lines, keeps those matching re (all when
// nil), and writes them as text or as JSON objects.
type lineFilter struct {
	mu     *sync.Mutex
	out    io.Writer
	stream string
	re     *regexp.Regexp
	json   bool
	buf    []byte
}

func (l *lineFilter) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	for {
		i := strings.IndexByte(string(l.buf), '\n')
		if i < 0 {
			break
		}
		line := string(l.buf[:i])
		l.buf = l.buf[i+1:]
		if err := l.emit(line); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Flush writes a final line without a newline.
func (l *lineFilter) Flush() {
	if len(l.buf) > 0 {
		_ = l.emit(string(l.buf))
		l.buf = nil
	}
}

func (l *lineFilter) emit(line string) error {
	line = strings.TrimSuffix(line, "\r")
	if l.re != nil && !l.re.MatchString(line) {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.json {
		_, err := io.WriteString(l.out, line+"\n")
		return err
	}
	data, err := json.Marshal(struct {
		Stream string `json:"stream"`
		Line   string `json:"line"`
	}{l.stream, line})
	if err != nil {
		return err
	}
	w := bufio.NewWriter(l.out)
	w.Write(data)
	w.WriteByte('\n')
	return w.Flush()
}
