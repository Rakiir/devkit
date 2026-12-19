package port

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

func list(ctx context.Context, opts Options) ([]Socket, error) {
	var tables []struct{ file, proto string }
	if opts.TCP {
		tables = append(tables, struct{ file, proto string }{"tcp", TCP}, struct{ file, proto string }{"tcp6", TCP})
	}
	if opts.UDP {
		tables = append(tables, struct{ file, proto string }{"udp", UDP}, struct{ file, proto string }{"udp6", UDP})
	}
	var entries []procEntry
	for _, t := range tables {
		f, err := os.Open(filepath.Join("/proc/net", t.file))
		if err != nil {
			if os.IsNotExist(err) { // no IPv6 support, for example
				continue
			}
			return nil, err
		}
		e, err := parseProcNet(f, t.proto)
		f.Close()
		if err != nil {
			return nil, err
		}
		entries = append(entries, e...)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	owners := inodeOwners(ctx)
	users := map[int]string{}
	out := make([]Socket, 0, len(entries))
	for _, e := range entries {
		s := e.Socket
		if pid, ok := owners[e.Inode]; ok && e.Inode != 0 {
			s.PID = pid
			s.Process = processName(pid)
		}
		name, ok := users[e.UID]
		if !ok {
			if u, err := user.LookupId(strconv.Itoa(e.UID)); err == nil {
				name = u.Username
			}
			users[e.UID] = name
		}
		s.User = name
		out = append(out, s)
	}
	return out, nil
}

// inodeOwners maps socket inodes to the PID that holds them, from the
// /proc/<pid>/fd links this user is allowed to read.
func inodeOwners(ctx context.Context) map[uint64]int {
	owners := map[uint64]int{}
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return owners
	}
	for _, p := range procs {
		if ctx.Err() != nil {
			return owners
		}
		pid, err := strconv.Atoi(p.Name())
		if err != nil {
			continue
		}
		fdDir := filepath.Join("/proc", p.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			inode, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]"), 10, 64)
			if err == nil {
				if _, seen := owners[inode]; !seen {
					owners[inode] = pid
				}
			}
		}
	}
	return owners
}

func processName(pid int) string {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
