package port

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

// procEntry is one row of /proc/net/{tcp,tcp6,udp,udp6}.
type procEntry struct {
	Socket
	UID   int
	Inode uint64
}

// tcpStates maps the hex state codes of /proc/net/tcp to names.
var tcpStates = map[string]string{
	"01": "established", "02": "syn_sent", "03": "syn_recv", "04": "fin_wait1",
	"05": "fin_wait2", "06": "time_wait", "07": "close", "08": "close_wait",
	"09": "last_ack", "0A": StateListen, "0B": "closing", "0C": "new_syn_recv",
}

// parseProcNet parses the text of a /proc/net socket table. proto is TCP
// or UDP.
func parseProcNet(r io.Reader, proto string) ([]procEntry, error) {
	var out []procEntry
	sc := bufio.NewScanner(r)
	first := true
	for sc.Scan() {
		if first { // header line
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 10 {
			continue
		}
		addr, p, err := parseHexAddr(f[1])
		if err != nil {
			return nil, err
		}
		_, remotePort, err := parseHexAddr(f[2])
		if err != nil {
			return nil, err
		}
		state := tcpStates[strings.ToUpper(f[3])]
		if proto == UDP {
			// A UDP socket without a remote peer is bound and waiting.
			state = "connected"
			if remotePort == 0 {
				state = StateListen
			}
		}
		uid, _ := strconv.Atoi(f[7])
		inode, _ := strconv.ParseUint(f[9], 10, 64)
		out = append(out, procEntry{
			Socket: Socket{Port: p, Protocol: proto, Address: addr, State: state},
			UID:    uid,
			Inode:  inode,
		})
	}
	return out, sc.Err()
}

// parseHexAddr decodes "0100007F:0BB8" (IPv4) or the 32-digit IPv6 form.
// The address is stored as 32-bit words in host (little-endian) order.
func parseHexAddr(s string) (string, int, error) {
	h, ps, ok := strings.Cut(s, ":")
	if !ok {
		return "", 0, fmt.Errorf("bad socket address %q", s)
	}
	p, err := strconv.ParseUint(ps, 16, 16)
	if err != nil {
		return "", 0, fmt.Errorf("bad socket port %q", s)
	}
	b, err := hex.DecodeString(h)
	if err != nil || (len(b) != 4 && len(b) != 16) {
		return "", 0, fmt.Errorf("bad socket address %q", s)
	}
	ip := make(net.IP, len(b))
	for w := 0; w < len(b); w += 4 {
		ip[w], ip[w+1], ip[w+2], ip[w+3] = b[w+3], b[w+2], b[w+1], b[w]
	}
	return formatIP(ip), int(p), nil
}

// formatIP returns "*" for the unspecified address and the usual text
// otherwise, with IPv4-mapped IPv6 addresses shown as IPv4.
func formatIP(ip net.IP) string {
	if ip.IsUnspecified() {
		return "*"
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.String()
}
