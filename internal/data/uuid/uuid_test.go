package uuid

import (
	"bytes"
	"crypto/rand"
	"errors"
	"regexp"
	"testing"
	"time"
)

var canonical = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestV4(t *testing.T) {
	g := &Generator{Rand: rand.Reader, Now: time.Now}
	seen := map[UUID]bool{}
	for range 1000 {
		u, err := g.New(V4)
		if err != nil {
			t.Fatal(err)
		}
		if !canonical.MatchString(u.String()) || u.Version() != 4 {
			t.Fatalf("bad v4 UUID %s", u)
		}
		if seen[u] {
			t.Fatalf("duplicate UUID %s", u)
		}
		seen[u] = true
	}
}

func TestV4Deterministic(t *testing.T) {
	g := &Generator{Rand: bytes.NewReader(make([]byte, 16))}
	u, err := g.New(V4)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := u.String(), "00000000-0000-4000-8000-000000000000"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestV7(t *testing.T) {
	now := time.Date(2026, 12, 18, 1, 2, 3, 456_000_000, time.UTC)
	g := &Generator{Rand: rand.Reader, Now: func() time.Time { return now }}
	var prev string
	for i := range 5000 { // more than 4096 per millisecond forces a carry
		u, err := g.New(V7)
		if err != nil {
			t.Fatal(err)
		}
		s := u.String()
		if !canonical.MatchString(s) || u.Version() != 7 {
			t.Fatalf("bad v7 UUID %s", s)
		}
		if s <= prev {
			t.Fatalf("UUID %d (%s) does not sort after %s", i, s, prev)
		}
		prev = s
		if i == 0 {
			if ts, ok := u.Time(); !ok || !ts.Equal(now.Truncate(time.Millisecond)) {
				t.Errorf("Time() = %v, %v; want %v", ts, ok, now)
			}
		}
	}
}

func TestV7ClockGoesBackwards(t *testing.T) {
	now := time.UnixMilli(2_000_000)
	g := &Generator{Rand: rand.Reader, Now: func() time.Time { return now }}
	a, _ := g.New(V7)
	now = now.Add(-time.Second)
	b, _ := g.New(V7)
	if b.String() <= a.String() {
		t.Errorf("%s should sort after %s", b, a)
	}
}

func TestFormat(t *testing.T) {
	u := UUID{0xde, 0xad, 0xbe, 0xef, 0, 1, 0x40, 2, 0x80, 3, 4, 5, 6, 7, 8, 9}
	tests := []struct {
		upper, hyphens bool
		want           string
	}{
		{false, true, "deadbeef-0001-4002-8003-040506070809"},
		{true, true, "DEADBEEF-0001-4002-8003-040506070809"},
		{false, false, "deadbeef000140028003040506070809"},
		{true, false, "DEADBEEF000140028003040506070809"},
	}
	for _, tt := range tests {
		if got := u.Format(tt.upper, tt.hyphens); got != tt.want {
			t.Errorf("Format(%v, %v) = %s, want %s", tt.upper, tt.hyphens, got, tt.want)
		}
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("no entropy") }

func TestErrors(t *testing.T) {
	g := &Generator{Rand: failingReader{}, Now: time.Now}
	for _, v := range []Version{V4, V7} {
		if _, err := g.New(v); err == nil {
			t.Errorf("v%d: expected error from failing random source", v)
		}
	}
	if _, err := g.New(5); err == nil {
		t.Error("expected error for unsupported version")
	}
	if _, ok := (UUID{}).Time(); ok {
		t.Error("Time() should be false for non-v7 UUIDs")
	}
}
