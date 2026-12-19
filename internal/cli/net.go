package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/netutil/port"
)

func (a *app) netCommand() *cobra.Command {
	cmd := groupCommand("net", "Inspect addresses, ports and network endpoints")
	cmd.Example = a.examples("net ip", "net dns example.com", "net ping example.com", "net port 3000", "net http https://example.com/health", "net ssl example.com")
	cmd.AddCommand(a.netIPCommand(), a.netDNSCommand(), a.netPingCommand(), a.netPortCommand(), a.netHTTPCommand(), a.netSSLCommand())
	return cmd
}

// --- net port ---

type socketJSON struct {
	Port     int     `json:"port"`
	Protocol string  `json:"protocol"`
	Address  string  `json:"address"`
	State    string  `json:"state"`
	PID      *int    `json:"pid"`
	Process  *string `json:"process"`
	User     *string `json:"user"`
}

type killJSON struct {
	PID     int    `json:"pid"`
	Process string `json:"process"`
	Ports   []int  `json:"ports"`
	Status  string `json:"status"` // planned, stopped or failed
	Error   string `json:"error,omitempty"`
}

type portResult struct {
	Ports      []socketJSON `json:"ports"`
	Free       []int        `json:"free"`
	Incomplete bool         `json:"incomplete"`
	Kill       *killResult  `json:"kill,omitempty"`
}

type killResult struct {
	DryRun    bool       `json:"dry_run"`
	Force     bool       `json:"force"`
	Processes []killJSON `json:"processes"`
}

func optional[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

func (a *app) netPortCommand() *cobra.Command {
	var tcp, udp, all, kill, force, yes, dryRun bool
	cmd := &cobra.Command{
		Use:   "port [port|range...]",
		Short: "Identify processes occupying ports",
		Long: `Identify the processes listening on local ports.

With no arguments, every listening TCP socket is listed. Arguments are ports
(3000), ranges (3000-3010) or comma-separated lists of either. Named single
ports with no listener are reported as free.

The owner of a socket that belongs to another user may be hidden unless the
command runs with administrator rights; such rows show "-" and the JSON
field "incomplete" is true. Command lines are never shown, because they
often hold secrets.

--kill stops the processes that own the named ports. It needs at least one
port, and without --yes it only shows what it would stop. On Linux and
macOS it sends SIGTERM (SIGKILL with --force); on Windows the process is
terminated immediately.

Platform notes: Linux reads /proc, Windows reads the system socket tables,
and macOS runs lsof, which is preinstalled (exit code 3 if it is missing).`,
		Example: a.examples(
			"net port",
			"net port 3000",
			"net port 8000-8100 --udp --tcp",
			"net port 3000 --kill            # show what would be stopped",
			"net port 3000 --kill --yes",
			"net port --json",
		),
		RunE: func(cmd *cobra.Command, args []string) error {
			ranges, err := port.ParseRanges(args)
			if err != nil {
				return clierr.Usage("%s", err)
			}
			switch {
			case kill && len(ranges) == 0:
				return clierr.Usage("--kill needs at least one port")
			case !kill && (force || yes || dryRun):
				return clierr.Usage("--force, --yes and --dry-run only apply with --kill")
			}
			snap, err := port.List(cmd.Context(), port.Options{TCP: tcp, UDP: udp, All: all, Ranges: ranges})
			if err != nil {
				if errors.Is(err, port.ErrToolMissing) {
					return clierr.Environment(err, "cannot list sockets")
				}
				if cmd.Context().Err() != nil {
					return cmd.Context().Err()
				}
				return clierr.Environment(err, "cannot read the socket table")
			}
			res := portResult{Ports: make([]socketJSON, len(snap.Sockets)), Free: port.Free(snap.Sockets, ranges), Incomplete: snap.Incomplete}
			for i, s := range snap.Sockets {
				res.Ports[i] = socketJSON{Port: s.Port, Protocol: s.Protocol, Address: s.Address, State: s.State,
					PID: optional(s.PID), Process: optional(s.Process), User: optional(s.User)}
			}
			failed := 0
			if kill {
				res.Kill, failed = a.killOwners(snap.Sockets, force, yes && !dryRun)
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writePorts(w, res, all) }); err != nil {
				return err
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d processes could not be stopped", failed, len(res.Kill.Processes))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&tcp, "tcp", false, "include TCP sockets (the default when neither --tcp nor --udp is given)")
	f.BoolVar(&udp, "udp", false, "include UDP sockets")
	f.BoolVar(&all, "all", false, "include sockets that are not listening, such as established connections")
	f.BoolVar(&kill, "kill", false, "stop the processes that own the named ports (needs --yes)")
	f.BoolVar(&force, "force", false, "with --kill, send SIGKILL instead of SIGTERM (Linux and macOS)")
	f.BoolVarP(&yes, "yes", "y", false, "with --kill, really stop the processes")
	f.BoolVar(&dryRun, "dry-run", false, "with --kill, only show what would be stopped, even with --yes")
	noConfig(f, "kill", "yes")
	return cmd
}

// killOwners stops the processes that own socks when really is true, and
// otherwise lists them as planned.
func (a *app) killOwners(socks []port.Socket, force, really bool) (*killResult, int) {
	res := &killResult{DryRun: !really, Force: force, Processes: []killJSON{}}
	hidden := 0
	for _, s := range socks {
		if s.PID == 0 {
			hidden++
		}
	}
	if hidden > 0 {
		a.printer.Warnf("%d sockets have a hidden owner and cannot be stopped; run as administrator to see them", hidden)
	}
	failed := 0
	for _, p := range port.Owners(socks) {
		k := killJSON{PID: p.PID, Process: p.Process, Ports: p.Ports, Status: "planned"}
		if err := port.CheckKillable(p.PID); err != nil {
			k.Status, k.Error = "failed", err.Error()
			failed++
		} else if really {
			if err := port.Terminate(p.PID, force); err != nil {
				k.Status, k.Error = "failed", err.Error()
				a.printer.Warnf("cannot stop %d (%s): %s", p.PID, p.Process, err)
				failed++
			} else {
				k.Status = "stopped"
			}
		}
		res.Processes = append(res.Processes, k)
	}
	return res, failed
}

func (a *app) writePorts(w io.Writer, res portResult, all bool) error {
	if len(res.Ports) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		header := "PORT\tPROTO\tADDRESS\tPID\tPROCESS\tUSER"
		if all {
			header = "PORT\tPROTO\tADDRESS\tSTATE\tPID\tPROCESS\tUSER"
		}
		fmt.Fprintln(tw, header)
		for _, s := range res.Ports {
			pid, proc, user := "-", "-", "-"
			if s.PID != nil {
				pid = strconv.Itoa(*s.PID)
			}
			if s.Process != nil {
				proc = *s.Process
			}
			if s.User != nil {
				user = *s.User
			}
			cols := []string{strconv.Itoa(s.Port), s.Protocol, s.Address}
			if all {
				cols = append(cols, s.State)
			}
			cols = append(cols, pid, proc, user)
			fmt.Fprintln(tw, strings.Join(cols, "\t"))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	for _, p := range res.Free {
		if _, err := fmt.Fprintf(w, "%d is free\n", p); err != nil {
			return err
		}
	}
	if len(res.Ports) == 0 && len(res.Free) == 0 {
		a.printer.Infof("no listening sockets found")
	}
	if res.Incomplete {
		a.printer.Infof("some owners are hidden; run as administrator (or with sudo) to see them")
	}
	if res.Kill != nil {
		for _, k := range res.Kill.Processes {
			verb := map[string]string{"planned": "would stop", "stopped": "stopped", "failed": "could not stop"}[k.Status]
			line := fmt.Sprintf("%s %d (%s)", verb, k.PID, k.Process)
			if k.Error != "" {
				line += ": " + k.Error
			}
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
		if res.Kill.DryRun && len(res.Kill.Processes) > 0 {
			a.printer.Infof("nothing was stopped; run again with --yes to stop them")
		}
	}
	return nil
}
