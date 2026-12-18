package timestamp

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func TestParseUnix(t *testing.T) {
	tests := []struct {
		in       string
		unit     Unit
		want     time.Time
		wantUnit Unit
	}{
		{"0", Auto, time.Unix(0, 0), Seconds},
		{"1700000000", Auto, time.Unix(1700000000, 0), Seconds},
		{"1700000000123", Auto, time.UnixMilli(1700000000123), Milliseconds},
		{"1700000000123456", Auto, time.UnixMicro(1700000000123456), Microseconds},
		{"1700000000123456789", Auto, time.Unix(0, 1700000000123456789), Nanoseconds},
		{"-86400", Auto, time.Unix(-86400, 0), Seconds},
		{"+60", Auto, time.Unix(60, 0), Seconds},
		{"1700000000.5", Auto, time.Unix(1700000000, 500_000_000), Seconds},
		{"1700000000", Milliseconds, time.UnixMilli(1700000000), Milliseconds},
		{"1500", Nanoseconds, time.Unix(0, 1500), Nanoseconds},
		{"1.5", Microseconds, time.Unix(0, 1500), Microseconds},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in, tt.unit, time.UTC, now)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.in, err)
			continue
		}
		if !got.Time.Equal(tt.want) || !got.Numeric || got.Unit != tt.wantUnit {
			t.Errorf("Parse(%q, %s) = %v %s, want %v %s", tt.in, tt.unit, got.Time, got.Unit, tt.want, tt.wantUnit)
		}
	}
}

func TestParseDate(t *testing.T) {
	paris, err := LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		in   string
		loc  *time.Location
		want time.Time
	}{
		{"2026-01-02T15:04:05Z", time.UTC, time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)},
		{"2026-01-02T15:04:05.25+02:00", time.UTC, time.Date(2026, 1, 2, 13, 4, 5, 250_000_000, time.UTC)},
		{"2026-01-02 15:04:05", time.UTC, time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)},
		{"2026-01-02 15:04:05", paris, time.Date(2026, 1, 2, 14, 4, 5, 0, time.UTC)},
		{"2026-01-02T15:04", time.UTC, time.Date(2026, 1, 2, 15, 4, 0, 0, time.UTC)},
		{"2026-01-02", time.UTC, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"Fri, 02 Jan 2026 15:04:05 +0000", time.UTC, time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)},
		{"  2026-01-02  ", time.UTC, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in, Auto, tt.loc, now)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.in, err)
			continue
		}
		if !got.Time.Equal(tt.want) || got.Numeric {
			t.Errorf("Parse(%q) = %v, want %v", tt.in, got.Time, tt.want)
		}
	}
}

func TestParseNow(t *testing.T) {
	for _, in := range []string{"", "now", "NOW"} {
		got, err := Parse(in, Auto, time.UTC, now)
		if err != nil || !got.Time.Equal(now) {
			t.Errorf("Parse(%q) = %v, %v", in, got.Time, err)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{"yesterday", "Inf", "NaN", "0x10", "1e9", "2026-13-01", "12:00", ".", "1.2.3", "1e400"} {
		if _, err := Parse(in, Auto, time.UTC, now); err == nil {
			t.Errorf("Parse(%q) should fail", in)
		}
	}
	if _, err := Parse("99999999999999999999.5", Nanoseconds, time.UTC, now); err == nil {
		t.Error("out-of-range decimal should fail")
	}
}

func TestParseUnit(t *testing.T) {
	for in, want := range map[string]Unit{"": Auto, "AUTO": Auto, "s": Seconds, "ms": Milliseconds, "us": Microseconds, "µs": Microseconds, "ns": Nanoseconds} {
		if got, err := ParseUnit(in); err != nil || got != want {
			t.Errorf("ParseUnit(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseUnit("days"); err == nil {
		t.Error("expected error")
	}
}

func TestDescribe(t *testing.T) {
	tokyo, _ := LoadLocation("Asia/Tokyo")
	got := Describe(time.UnixMilli(1700000000123), tokyo, now)
	want := Info{
		Unix:      1700000000,
		UnixMilli: 1700000000123,
		UTC:       "2023-11-14T22:13:20.123Z",
		Local:     "2023-11-15T07:13:20.123+09:00",
		Timezone:  "Asia/Tokyo",
		Relative:  "3 years ago",
	}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestInUnit(t *testing.T) {
	ts := time.Unix(1, 2_003_004)
	for unit, want := range map[Unit]int64{Auto: 1, Seconds: 1, Milliseconds: 1002, Microseconds: 1002003, Nanoseconds: 1002003004} {
		if got := InUnit(ts, unit); got != want {
			t.Errorf("InUnit(%s) = %d, want %d", unit, got, want)
		}
	}
}

func TestRelative(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "now"},
		{500 * time.Millisecond, "now"},
		{-time.Second, "1 second ago"},
		{30 * time.Second, "in 30 seconds"},
		{-5 * time.Minute, "5 minutes ago"},
		{time.Hour, "in 1 hour"},
		{-49 * time.Hour, "2 days ago"},
		{800 * 24 * time.Hour, "in 2 years"},
	}
	for _, tt := range tests {
		if got := Relative(now.Add(tt.d), now); got != tt.want {
			t.Errorf("Relative(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestLoadLocation(t *testing.T) {
	for _, name := range []string{"", "local", "UTC", "America/New_York"} {
		if _, err := LoadLocation(name); err != nil {
			t.Errorf("LoadLocation(%q): %v", name, err)
		}
	}
	if _, err := LoadLocation("Mars/Olympus"); err == nil {
		t.Error("expected error for unknown zone")
	}
}
