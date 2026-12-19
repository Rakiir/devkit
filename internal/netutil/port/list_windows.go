package port

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi            = windows.NewLazySystemDLL("iphlpapi.dll")
	getExtendedTCPTable = iphlpapi.NewProc("GetExtendedTcpTable")
	getExtendedUDPTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	tcpTableOwnerPIDAll = 5 // TCP_TABLE_OWNER_PID_ALL
	udpTableOwnerPID    = 1 // UDP_TABLE_OWNER_PID
)

func list(ctx context.Context, opts Options) ([]Socket, error) {
	var out []Socket
	type table struct {
		proc  *windows.LazyProc
		class uintptr
		proto string
	}
	var tables []table
	if opts.TCP {
		tables = append(tables, table{getExtendedTCPTable, tcpTableOwnerPIDAll, TCP})
	}
	if opts.UDP {
		tables = append(tables, table{getExtendedUDPTable, udpTableOwnerPID, UDP})
	}
	for _, t := range tables {
		for _, ipv6 := range []bool{false, true} {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			b, err := readTable(t.proc, t.class, ipv6)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", t.proc.Name, err)
			}
			socks, err := parseMIBTable(b, t.proto, ipv6)
			if err != nil {
				return nil, err
			}
			out = append(out, socks...)
		}
	}
	names := map[int]string{}
	for i := range out {
		pid := out[i].PID
		name, ok := names[pid]
		if !ok {
			name = processName(pid)
			names[pid] = name
		}
		out[i].Process = name
	}
	return out, nil
}

func readTable(proc *windows.LazyProc, class uintptr, ipv6 bool) ([]byte, error) {
	af := uintptr(windows.AF_INET)
	if ipv6 {
		af = windows.AF_INET6
	}
	size := uint32(16 * 1024)
	for range 8 {
		b := make([]byte, size)
		r, _, _ := proc.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, af, class, 0)
		switch windows.Errno(r) {
		case 0:
			return b[:size], nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 4096 // the table can grow between calls
			continue
		default:
			return nil, windows.Errno(r)
		}
	}
	return nil, errors.New("socket table kept growing")
}

func processName(pid int) string {
	switch pid {
	case 0:
		return "System Idle Process"
	case 4:
		return "System"
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:n]))
}
