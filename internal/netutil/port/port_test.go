package port

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseRanges(t *testing.T) {
	got, err := ParseRanges([]string{"3000", "8000-8010", "80,443"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Range{{3000, 3000}, {8000, 8010}, {80, 80}, {443, 443}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	for _, bad := range []string{"0", "65536", "abc", "10-5", "-1", "1-x"} {
		if _, err := ParseRanges([]string{bad}); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestFreeAndOwners(t *testing.T) {
	socks := []Socket{
		{Port: 3000, Protocol: TCP, PID: 10, Process: "node"},
		{Port: 3000, Protocol: TCP, PID: 10, Process: "node"},
		{Port: 3001, Protocol: TCP, PID: 10, Process: "node"},
		{Port: 5432, Protocol: TCP},
	}
	ranges := []Range{{3000, 3000}, {3002, 3002}, {9000, 9100}, {3002, 3002}}
	if got := Free(socks, ranges); !reflect.DeepEqual(got, []int{3002}) {
		t.Errorf("free: %v", got)
	}
	owners := Owners(socks)
	if len(owners) != 1 || owners[0].PID != 10 || !reflect.DeepEqual(owners[0].Ports, []int{3000, 3001}) {
		t.Errorf("owners: %+v", owners)
	}
}

func TestCheckKillable(t *testing.T) {
	for _, pid := range []int{0, 1, os.Getpid()} {
		if CheckKillable(pid) == nil {
			t.Errorf("pid %d should be refused", pid)
		}
	}
	if err := CheckKillable(123456); err != nil {
		t.Error(err)
	}
}

const procTCP = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12345 1 0000000000000000 100 0 0 10 0
   1: 00000000:1538 00000000:0000 0A 00000000:00000000 00:00000000 00000000   999        0 222 1 0000000000000000 100 0 0 10 0
   2: 0100007F:0BB8 0100007F:D431 01 00000000:00000000 00:00000000 00000000  1000        0 333 1 0000000000000000 20 4 30 10 -1
`

const procTCP6 = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000001000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 444 1 0000000000000000 100 0 0 10 0
   1: 0000000000000000FFFF00000100007F:0050 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 555 1 0000000000000000 100 0 0 10 0
`

const procUDP = `   sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
  100: 00000000:14E9 00000000:0000 07 00000000:00000000 00:00000000 00000000   100        0 666 2 0000000000000000 0
  101: 0100007F:A000 0100007F:0035 01 00000000:00000000 00:00000000 00000000   100        0 777 2 0000000000000000 0
`

func TestParseProcNet(t *testing.T) {
	e, err := parseProcNet(strings.NewReader(procTCP), TCP)
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 3 {
		t.Fatalf("got %d entries", len(e))
	}
	if e[0].Port != 3000 || e[0].Address != "127.0.0.1" || e[0].State != StateListen || e[0].UID != 1000 || e[0].Inode != 12345 {
		t.Errorf("row 0: %+v", e[0])
	}
	if e[1].Port != 5432 || e[1].Address != "*" {
		t.Errorf("row 1: %+v", e[1])
	}
	if e[2].State != "established" {
		t.Errorf("row 2: %+v", e[2])
	}

	e, err = parseProcNet(strings.NewReader(procTCP6), TCP)
	if err != nil {
		t.Fatal(err)
	}
	if e[0].Port != 8080 || e[0].Address != "::1" {
		t.Errorf("v6 row 0: %+v", e[0])
	}
	if e[1].Port != 80 || e[1].Address != "127.0.0.1" {
		t.Errorf("v6 mapped row: %+v", e[1])
	}

	e, err = parseProcNet(strings.NewReader(procUDP), UDP)
	if err != nil {
		t.Fatal(err)
	}
	if e[0].Port != 5353 || e[0].State != StateListen || e[1].State != "connected" {
		t.Errorf("udp: %+v", e)
	}

	if _, err := parseProcNet(strings.NewReader("h\n 0: zz:0BB8 00000000:0000 0A 0 0 0 0 0 1\n"), TCP); err == nil {
		t.Error("bad address: want error")
	}
}

const lsofOut = `p41822
cnode
Lcastle
f21
tIPv4
PTCP
n127.0.0.1:3000
TST=LISTEN
TQR=0
TQS=0
f22
tIPv6
PTCP
n[::1]:3000->[::1]:52344
TST=ESTABLISHED
p501
cmDNSResponder
L_mdnsresponder
f5
tIPv4
PUDP
n*:5353
f6
tIPv6
PTCP
n*:7000
TST=LISTEN
`

func TestParseLsof(t *testing.T) {
	got, err := parseLsof(strings.NewReader(lsofOut))
	if err != nil {
		t.Fatal(err)
	}
	want := []Socket{
		{Port: 3000, Protocol: TCP, Address: "127.0.0.1", State: StateListen, PID: 41822, Process: "node", User: "castle"},
		{Port: 3000, Protocol: TCP, Address: "::1", State: "established", PID: 41822, Process: "node", User: "castle"},
		{Port: 5353, Protocol: UDP, Address: "*", State: StateListen, PID: 501, Process: "mDNSResponder", User: "_mdnsresponder"},
		{Port: 7000, Protocol: TCP, Address: "*", State: StateListen, PID: 501, Process: "mDNSResponder", User: "_mdnsresponder"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseMIBTable(t *testing.T) {
	le := binary.LittleEndian
	// Two IPv4 TCP rows.
	b := make([]byte, 4+2*tcp4RowSize)
	le.PutUint32(b, 2)
	r := b[4:]
	le.PutUint32(r[0:], 2) // LISTEN
	copy(r[4:], []byte{127, 0, 0, 1})
	r[8], r[9] = 0x0B, 0xB8 // 3000
	le.PutUint32(r[20:], 1234)
	r = b[4+tcp4RowSize:]
	le.PutUint32(r[0:], 5) // ESTABLISHED
	r[8], r[9] = 0x00, 0x50
	le.PutUint32(r[20:], 4)
	got, err := parseMIBTable(b, TCP, false)
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != (Socket{Port: 3000, Protocol: TCP, Address: "127.0.0.1", State: StateListen, PID: 1234}) {
		t.Errorf("row 0: %+v", got[0])
	}
	if got[1].Address != "*" || got[1].Port != 80 || got[1].State != "established" {
		t.Errorf("row 1: %+v", got[1])
	}

	// One IPv6 TCP row.
	b = make([]byte, 4+tcp6RowSize)
	le.PutUint32(b, 1)
	r = b[4:]
	r[15] = 1 // ::1
	r[20], r[21] = 0x1F, 0x90
	le.PutUint32(r[48:], 2)
	le.PutUint32(r[52:], 77)
	got, err = parseMIBTable(b, TCP, true)
	if err != nil || got[0] != (Socket{Port: 8080, Protocol: TCP, Address: "::1", State: StateListen, PID: 77}) {
		t.Errorf("v6: %+v %v", got, err)
	}

	// UDP rows.
	b = make([]byte, 4+udp4RowSize)
	le.PutUint32(b, 1)
	b[8], b[9] = 0x14, 0xE9
	le.PutUint32(b[12:], 9)
	got, err = parseMIBTable(b, UDP, false)
	if err != nil || got[0] != (Socket{Port: 5353, Protocol: UDP, Address: "*", State: StateListen, PID: 9}) {
		t.Errorf("udp: %+v %v", got, err)
	}
	b = make([]byte, 4+udp6RowSize)
	le.PutUint32(b, 1)
	b[4+20], b[4+21] = 0x00, 0x35
	le.PutUint32(b[4+24:], 11)
	got, err = parseMIBTable(b, UDP, true)
	if err != nil || got[0] != (Socket{Port: 53, Protocol: UDP, Address: "*", State: StateListen, PID: 11}) {
		t.Errorf("udp6: %+v %v", got, err)
	}

	if _, err := parseMIBTable([]byte{5, 0, 0, 0}, TCP, false); err == nil {
		t.Error("short table: want error")
	}
}

// TestListFindsOwnListener runs against the real system on every CI
// platform: a listener opened by this test must be reported with this
// process as its owner.
func TestListFindsOwnListener(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := l.Addr().(*net.TCPAddr).Port

	snap, err := List(context.Background(), Options{TCP: true, Ranges: []Range{{p, p}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Sockets) != 1 {
		t.Fatalf("want 1 socket on port %d, got %+v", p, snap.Sockets)
	}
	s := snap.Sockets[0]
	if s.PID != os.Getpid() || s.Protocol != TCP || s.State != StateListen || s.Address != "127.0.0.1" || s.Process == "" {
		t.Errorf("socket: %+v (want pid %d)", s, os.Getpid())
	}

	l.Close()
	snap, err = List(context.Background(), Options{TCP: true, Ranges: []Range{{p, p}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Sockets) != 0 {
		t.Errorf("closed port still listed: %+v", snap.Sockets)
	}
}
