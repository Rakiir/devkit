package port

import (
	"encoding/binary"
	"fmt"
	"net"
)

// Windows socket tables, as returned by GetExtendedTcpTable and
// GetExtendedUdpTable with the *_OWNER_PID table classes. Parsing them from
// bytes keeps this code testable on every platform.

// Row sizes in bytes.
const (
	tcp4RowSize = 24 // MIB_TCPROW_OWNER_PID
	tcp6RowSize = 56 // MIB_TCP6ROW_OWNER_PID
	udp4RowSize = 12 // MIB_UDPROW_OWNER_PID
	udp6RowSize = 28 // MIB_UDP6ROW_OWNER_PID
)

// mibTCPStates maps MIB_TCP_STATE values to names.
var mibTCPStates = map[uint32]string{
	1: "close", 2: StateListen, 3: "syn_sent", 4: "syn_recv", 5: "established",
	6: "fin_wait1", 7: "fin_wait2", 8: "close_wait", 9: "closing",
	10: "last_ack", 11: "time_wait", 12: "delete_tcb",
}

// parseMIBTable decodes a table: a uint32 row count followed by rows.
func parseMIBTable(b []byte, proto string, ipv6 bool) ([]Socket, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("socket table too short")
	}
	n := int(binary.LittleEndian.Uint32(b))
	size := map[bool]map[bool]int{false: {false: udp4RowSize, true: udp6RowSize}, true: {false: tcp4RowSize, true: tcp6RowSize}}[proto == TCP][ipv6]
	if 4+n*size > len(b) {
		return nil, fmt.Errorf("socket table holds %d rows but only %d bytes", n, len(b))
	}
	out := make([]Socket, 0, n)
	for i := 0; i < n; i++ {
		r := b[4+i*size : 4+(i+1)*size]
		var s Socket
		s.Protocol = proto
		le := binary.LittleEndian.Uint32
		switch {
		case proto == TCP && !ipv6:
			s.State = mibTCPStates[le(r[0:])]
			s.Address = formatIP(net.IP(append([]byte(nil), r[4:8]...)))
			s.Port = netPort(r[8:])
			s.PID = int(le(r[20:]))
		case proto == TCP && ipv6:
			s.Address = formatIP(net.IP(append([]byte(nil), r[0:16]...)))
			s.Port = netPort(r[20:])
			s.State = mibTCPStates[le(r[48:])]
			s.PID = int(le(r[52:]))
		case !ipv6:
			s.Address = formatIP(net.IP(append([]byte(nil), r[0:4]...)))
			s.Port = netPort(r[4:])
			s.PID = int(le(r[8:]))
			s.State = StateListen
		default:
			s.Address = formatIP(net.IP(append([]byte(nil), r[0:16]...)))
			s.Port = netPort(r[20:])
			s.PID = int(le(r[24:]))
			s.State = StateListen
		}
		out = append(out, s)
	}
	return out, nil
}

// netPort reads a port stored in network byte order in the low 16 bits of a
// DWORD.
func netPort(b []byte) int { return int(b[0])<<8 | int(b[1]) }
