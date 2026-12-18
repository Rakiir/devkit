package port

import (
	"bufio"
	"io"
	"strconv"
	"strings"
)

// parseLsof parses the output of "lsof -F pcLtPnT" (one field per line,
// identified by its first character).
func parseLsof(r io.Reader) ([]Socket, error) {
	var (
		out     []Socket
		pid     int
		command string
		login   string
		cur     *Socket
	)
	flush := func() {
		if cur != nil && cur.Port != 0 {
			out = append(out, *cur)
		}
		cur = nil
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		v := line[1:]
		switch line[0] {
		case 'p':
			flush()
			pid, _ = strconv.Atoi(v)
			command, login = "", ""
		case 'c':
			command = v
		case 'L':
			login = v
		case 'f':
			flush()
			cur = &Socket{PID: pid, Process: command, User: login}
		case 'P':
			if cur != nil {
				cur.Protocol = strings.ToLower(v)
			}
		case 'n':
			if cur != nil {
				parseLsofName(cur, v)
			}
		case 'T':
			if cur != nil && strings.HasPrefix(v, "ST=") {
				st := strings.ToLower(strings.TrimPrefix(v, "ST="))
				cur.State = st
			}
		}
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	var socks []Socket
	for _, s := range out {
		if s.Protocol != TCP && s.Protocol != UDP {
			continue
		}
		if s.State == "" {
			s.State = StateListen // UDP without a peer
		}
		socks = append(socks, s)
	}
	return socks, nil
}

// parseLsofName reads the local address and port from an lsof name such as
// "127.0.0.1:3000", "*:3000", "[::1]:3000" or "10.0.0.2:5000->10.0.0.9:443".
func parseLsofName(s *Socket, name string) {
	local, remote, connected := strings.Cut(name, "->")
	i := strings.LastIndex(local, ":")
	if i < 0 {
		return
	}
	p, err := strconv.Atoi(local[i+1:])
	if err != nil {
		return
	}
	addr := strings.TrimSuffix(strings.TrimPrefix(local[:i], "["), "]")
	if addr == "" || addr == "0.0.0.0" || addr == "::" {
		addr = "*"
	}
	s.Port, s.Address = p, addr
	if connected && remote != "" && s.Protocol == UDP {
		s.State = "connected"
	}
}
