// Package uuid generates RFC 9562 UUIDs (versions 4 and 7) using only the
// standard library.
package uuid

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"
)

// UUID is a 128-bit universally unique identifier.
type UUID [16]byte

// Version is a UUID version supported by Generator.
type Version int

// Supported versions.
const (
	V4 Version = 4 // random
	V7 Version = 7 // Unix-millisecond timestamp followed by random bits
)

// String returns the canonical form: 36 lowercase characters with hyphens.
func (u UUID) String() string { return u.Format(false, true) }

// Format returns u in lowercase or uppercase, with or without hyphens.
func (u UUID) Format(upper, hyphens bool) string {
	s := hex.EncodeToString(u[:])
	if hyphens {
		s = s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
	}
	if upper {
		s = strings.ToUpper(s)
	}
	return s
}

// Generator creates UUIDs. UUIDs of version 7 made by one Generator are
// strictly increasing, even when many are made in the same millisecond.
type Generator struct {
	Rand io.Reader        // source of randomness, normally crypto/rand.Reader
	Now  func() time.Time // clock used for version 7

	lastMs  int64
	counter uint16 // 12-bit sub-millisecond sequence in rand_a
}

// New returns a new UUID of version v.
func (g *Generator) New(v Version) (UUID, error) {
	switch v {
	case V4:
		return g.newV4()
	case V7:
		return g.newV7()
	default:
		return UUID{}, fmt.Errorf("unsupported UUID version %d", v)
	}
}

func (g *Generator) newV4() (UUID, error) {
	var u UUID
	if _, err := io.ReadFull(g.Rand, u[:]); err != nil {
		return UUID{}, fmt.Errorf("reading random bytes: %w", err)
	}
	setVersion(&u, 4)
	return u, nil
}

// newV7 lays out a version 7 UUID as RFC 9562 section 5.7 describes, using
// rand_a as a counter (section 6.2, method 1) so that UUIDs made in the same
// millisecond still sort in creation order.
func (g *Generator) newV7() (UUID, error) {
	var u UUID
	if _, err := io.ReadFull(g.Rand, u[6:]); err != nil {
		return UUID{}, fmt.Errorf("reading random bytes: %w", err)
	}
	ms := g.Now().UnixMilli()
	if ms <= g.lastMs {
		ms = g.lastMs
		g.counter++
		if g.counter > 0xfff { // counter exhausted: borrow the next millisecond
			ms++
			g.counter = 0
		}
	} else {
		// Start low in the range to leave room for increments.
		g.counter = binary.BigEndian.Uint16(u[6:8]) & 0x7ff
	}
	g.lastMs = ms

	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(ms))
	copy(u[0:6], ts[2:8])
	binary.BigEndian.PutUint16(u[6:8], g.counter)
	setVersion(&u, 7)
	return u, nil
}

func setVersion(u *UUID, v byte) {
	u[6] = u[6]&0x0f | v<<4
	u[8] = u[8]&0x3f | 0x80 // RFC 9562 variant
}

// Version returns the version number stored in u.
func (u UUID) Version() int { return int(u[6] >> 4) }

// Time returns the creation time stored in a version 7 UUID.
func (u UUID) Time() (time.Time, bool) {
	if u.Version() != 7 {
		return time.Time{}, false
	}
	var ts [8]byte
	copy(ts[2:], u[0:6])
	return time.UnixMilli(int64(binary.BigEndian.Uint64(ts[:]))).UTC(), true
}
