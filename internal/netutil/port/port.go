// Package port lists the sockets listening on local ports and the processes
// that own them. Each operating system has its own implementation behind a
// build constraint; they all return the same Socket values.
package port

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// Protocols.
const (
	TCP = "tcp"
	UDP = "udp"
)

// StateListen is the state of a listening TCP socket, and of a UDP socket
// that is bound but not connected.
const StateListen = "listen"

// Socket is one local socket.
type Socket struct {
	Port     int
	Protocol string // TCP or UDP
	Address  string // local address: "127.0.0.1", "::", "*" for any
	State    string // StateListen, or a lowercase TCP state such as "established"
	PID      int    // 0 when the owner is hidden
	Process  string // executable name; empty when hidden
	User     string // owner's user name; empty when unknown
}

// Options select which sockets to list.
type Options struct {
	TCP    bool
	UDP    bool
	All    bool    // include sockets that are not listening
	Ranges []Range // only these ports; all ports when empty
}

// Snapshot is the result of List.
type Snapshot struct {
	Sockets []Socket
	// Incomplete is true when the owner of at least one socket could not be
	// read, usually because it belongs to another user.
	Incomplete bool
}

// ErrToolMissing is returned when the platform's helper tool (lsof on
// macOS) is not installed.
var ErrToolMissing = errors.New("required tool not found")

// List returns the local sockets selected by opts, sorted by port.
func List(ctx context.Context, opts Options) (Snapshot, error) {
	if !opts.TCP && !opts.UDP {
		opts.TCP = true
	}
	socks, err := list(ctx, opts)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	for _, s := range socks {
		if s.Protocol == TCP && !opts.TCP || s.Protocol == UDP && !opts.UDP {
			continue
		}
		if !opts.All && s.State != StateListen {
			continue
		}
		if !inRanges(s.Port, opts.Ranges) {
			continue
		}
		if s.PID == 0 {
			snap.Incomplete = true
		}
		snap.Sockets = append(snap.Sockets, s)
	}
	if ownersMayBeHidden && opts.TCP {
		// Sockets of other users are missing from the list entirely here, so
		// try to bind each named port that looks free to find hidden ones.
		for _, p := range Free(snap.Sockets, opts.Ranges) {
			if tcpPortInUse(p) {
				snap.Sockets = append(snap.Sockets, Socket{Port: p, Protocol: TCP, Address: "?", State: StateListen})
				snap.Incomplete = true
			}
		}
	}
	Sort(snap.Sockets)
	return snap, nil
}

func inRanges(p int, ranges []Range) bool {
	if len(ranges) == 0 {
		return true
	}
	for _, r := range ranges {
		if r.Contains(p) {
			return true
		}
	}
	return false
}

// tcpPortInUse reports whether binding the TCP port on all interfaces fails
// because something already uses it.
func tcpPortInUse(p int) bool {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(p))
	if err == nil {
		l.Close()
		return false
	}
	return errors.Is(err, syscall.EADDRINUSE)
}

// Sort orders sockets by port, protocol, address and PID.
func Sort(s []Socket) {
	sort.SliceStable(s, func(i, j int) bool {
		a, b := s[i], s[j]
		switch {
		case a.Port != b.Port:
			return a.Port < b.Port
		case a.Protocol != b.Protocol:
			return a.Protocol < b.Protocol
		case a.Address != b.Address:
			return a.Address < b.Address
		}
		return a.PID < b.PID
	})
}

// Range is an inclusive range of ports.
type Range struct{ From, To int }

// Contains reports whether p is in the range.
func (r Range) Contains(p int) bool { return p >= r.From && p <= r.To }

// ParseRanges parses arguments such as "3000", "3000-3010" or "80,443".
func ParseRanges(args []string) ([]Range, error) {
	var out []Range
	for _, arg := range args {
		for _, part := range strings.Split(arg, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			from, to, isRange := strings.Cut(part, "-")
			lo, err := parsePort(from)
			if err != nil {
				return nil, err
			}
			hi := lo
			if isRange {
				if hi, err = parsePort(to); err != nil {
					return nil, err
				}
				if hi < lo {
					return nil, fmt.Errorf("invalid port range %q: start is after end", part)
				}
			}
			out = append(out, Range{lo, hi})
		}
	}
	return out, nil
}

func parsePort(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("invalid port %q (use 1-65535)", s)
	}
	return n, nil
}

// Free returns the ports named by single-port ranges that have no socket in
// socks. Wider ranges are not expanded, so "1-65535" does not list every
// free port.
func Free(socks []Socket, ranges []Range) []int {
	used := map[int]bool{}
	for _, s := range socks {
		used[s.Port] = true
	}
	seen := map[int]bool{}
	free := []int{}
	for _, r := range ranges {
		if r.From == r.To && !used[r.From] && !seen[r.From] {
			seen[r.From] = true
			free = append(free, r.From)
		}
	}
	sort.Ints(free)
	return free
}

// Process is a process that owns one or more sockets.
type Process struct {
	PID     int
	Process string
	Ports   []int
}

// Owners groups sockets by owning process, skipping hidden owners.
func Owners(socks []Socket) []Process {
	byPID := map[int]*Process{}
	var order []int
	for _, s := range socks {
		if s.PID == 0 {
			continue
		}
		p, ok := byPID[s.PID]
		if !ok {
			p = &Process{PID: s.PID, Process: s.Process}
			byPID[s.PID] = p
			order = append(order, s.PID)
		}
		if len(p.Ports) == 0 || p.Ports[len(p.Ports)-1] != s.Port {
			p.Ports = append(p.Ports, s.Port)
		}
	}
	out := make([]Process, len(order))
	for i, pid := range order {
		out[i] = *byPID[pid]
	}
	return out
}

// Terminate stops the process pid. On Unix it sends SIGTERM, or SIGKILL
// with force. Windows has no graceful equivalent for console programs, so
// the process is always terminated there.
func Terminate(pid int, force bool) error {
	if err := CheckKillable(pid); err != nil {
		return err
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if force || runtime.GOOS == "windows" {
		return p.Kill()
	}
	return terminate(p)
}

// CheckKillable refuses PIDs that must never be stopped by this command:
// the system's own processes and DevKit itself.
func CheckKillable(pid int) error {
	switch {
	case pid <= 1:
		return fmt.Errorf("refusing to stop system process %d", pid)
	case runtime.GOOS == "windows" && pid == 4:
		return fmt.Errorf("refusing to stop system process %d", pid)
	case pid == os.Getpid():
		return fmt.Errorf("refusing to stop this process (%d)", pid)
	}
	return nil
}
