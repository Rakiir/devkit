// Package timestamp converts between Unix timestamps and calendar dates.
package timestamp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	// Embed the time zone database so --tz works on systems without one
	// (notably Windows).
	_ "time/tzdata"
)

// Unit is the unit of a Unix timestamp.
type Unit string

// Units. Auto picks the unit from the magnitude of the number.
const (
	Auto         Unit = "auto"
	Seconds      Unit = "s"
	Milliseconds Unit = "ms"
	Microseconds Unit = "us"
	Nanoseconds  Unit = "ns"
)

// ParseUnit parses a unit name as given on the command line.
func ParseUnit(s string) (Unit, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return Auto, nil
	case "s", "sec", "seconds":
		return Seconds, nil
	case "ms", "millis", "milliseconds":
		return Milliseconds, nil
	case "us", "µs", "micros", "microseconds":
		return Microseconds, nil
	case "ns", "nanos", "nanoseconds":
		return Nanoseconds, nil
	}
	return "", fmt.Errorf("unknown unit %q (want auto, s, ms, us or ns)", s)
}

// Thresholds for automatic unit detection. A number of seconds below 1e11
// covers dates up to the year 5138, so larger numbers are taken to be finer
// units.
const (
	maxSeconds = 1e11
	maxMillis  = 1e14
	maxMicros  = 1e17
)

// DetectUnit guesses the unit of a Unix timestamp from its magnitude.
func DetectUnit(v float64) Unit {
	switch a := math.Abs(v); {
	case a < maxSeconds:
		return Seconds
	case a < maxMillis:
		return Milliseconds
	case a < maxMicros:
		return Microseconds
	default:
		return Nanoseconds
	}
}

// Input is a parsed timestamp or date.
type Input struct {
	Time    time.Time
	Numeric bool // the input was a Unix timestamp
	Unit    Unit // unit of a numeric input
}

// dateLayouts are tried in order for non-numeric input. Layouts without a
// zone are interpreted in the location passed to Parse.
var dateLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999 -0700",
	"2006-01-02 15:04:05.999999999 -0700 MST",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04",
	"2006-01-02 15:04",
	"2006-01-02",
	time.RFC1123Z,
	time.RFC1123,
	time.RFC850,
	time.RubyDate,
	time.UnixDate,
	time.ANSIC,
}

// Parse parses s as a Unix timestamp (integer or decimal) or as a date in
// one of the common layouts. Dates without a zone are read in loc. An empty
// string or "now" returns now.
func Parse(s string, unit Unit, loc *time.Location, now time.Time) (Input, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "now") {
		return Input{Time: now}, nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil && isNumber(s) {
		return parseUnix(s, v, unit)
	}
	for _, layout := range dateLayouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return Input{Time: t}, nil
		}
	}
	return Input{}, fmt.Errorf("cannot parse %q as a Unix timestamp or date (try RFC 3339, like 2026-01-02T15:04:05Z)", s)
}

// isNumber rejects forms ParseFloat accepts but users do not mean as
// timestamps, such as "Inf", "NaN", hex and exponents.
func isNumber(s string) bool {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	dot := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r == '.' && !dot:
			dot = true
		default:
			return false
		}
	}
	return s != "" && s != "."
}

func parseUnix(s string, v float64, unit Unit) (Input, error) {
	if unit == Auto {
		unit = DetectUnit(v)
	}
	// Integers are converted exactly; decimals go through float64, which is
	// precise to well under a microsecond for seconds in the current era.
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		switch unit {
		case Seconds:
			return Input{Time: time.Unix(i, 0), Numeric: true, Unit: unit}, nil
		case Milliseconds:
			return Input{Time: time.UnixMilli(i), Numeric: true, Unit: unit}, nil
		case Microseconds:
			return Input{Time: time.UnixMicro(i), Numeric: true, Unit: unit}, nil
		case Nanoseconds:
			return Input{Time: time.Unix(0, i), Numeric: true, Unit: unit}, nil
		}
	}
	perUnit := map[Unit]float64{Seconds: 1e9, Milliseconds: 1e6, Microseconds: 1e3, Nanoseconds: 1}[unit]
	ns := v * perUnit
	if math.Abs(ns) > math.MaxInt64 {
		return Input{}, fmt.Errorf("timestamp %s is out of range", s)
	}
	return Input{Time: time.Unix(0, int64(ns)), Numeric: true, Unit: unit}, nil
}

// Info describes one instant in several representations.
type Info struct {
	Unix      int64  `json:"unix"`
	UnixMilli int64  `json:"unix_milli"`
	UTC       string `json:"utc"`
	Local     string `json:"local"`
	Timezone  string `json:"timezone"`
	Relative  string `json:"relative"`
}

// Describe returns t as Unix seconds and milliseconds, RFC 3339 in UTC and
// in loc, and relative to now.
func Describe(t time.Time, loc *time.Location, now time.Time) Info {
	return Info{
		Unix:      t.Unix(),
		UnixMilli: t.UnixMilli(),
		UTC:       t.UTC().Format(time.RFC3339Nano),
		Local:     t.In(loc).Format(time.RFC3339Nano),
		Timezone:  loc.String(),
		Relative:  Relative(t, now),
	}
}

// InUnit returns t as a Unix timestamp in unit (seconds for Auto).
func InUnit(t time.Time, unit Unit) int64 {
	switch unit {
	case Milliseconds:
		return t.UnixMilli()
	case Microseconds:
		return t.UnixMicro()
	case Nanoseconds:
		return t.UnixNano()
	default:
		return t.Unix()
	}
}

// Relative describes t relative to now, such as "3 hours ago" or
// "in 2 days". The largest whole unit is used.
func Relative(t, now time.Time) string {
	d := t.Sub(now)
	future := d > 0
	if d < 0 {
		d = -d
	}
	if d < time.Second {
		return "now"
	}
	const day = 24 * time.Hour
	var n int64
	var unit string
	switch {
	case d < time.Minute:
		n, unit = int64(d/time.Second), "second"
	case d < time.Hour:
		n, unit = int64(d/time.Minute), "minute"
	case d < day:
		n, unit = int64(d/time.Hour), "hour"
	case d < 365*day:
		n, unit = int64(d/day), "day"
	default:
		n, unit = int64(d/(365*day)), "year"
	}
	if n != 1 {
		unit += "s"
	}
	if future {
		return fmt.Sprintf("in %d %s", n, unit)
	}
	return fmt.Sprintf("%d %s ago", n, unit)
}

// LoadLocation resolves a time zone name. "local" and "" mean the system
// zone; anything else is an IANA name such as "UTC" or "Europe/Paris".
func LoadLocation(name string) (*time.Location, error) {
	switch strings.TrimSpace(name) {
	case "", "local", "Local":
		return time.Local, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q", name)
	}
	return loc, nil
}
