package doctor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Version is a dotted version with up to three numeric parts.
type Version struct {
	Parts [3]int
	N     int // how many parts were given (1 to 3)
}

func (v Version) String() string {
	s := make([]string, v.N)
	for i := range v.N {
		s[i] = strconv.Itoa(v.Parts[i])
	}
	return strings.Join(s, ".")
}

// Compare returns -1, 0 or 1. Missing parts count as zero.
func (v Version) Compare(o Version) int {
	for i := range 3 {
		switch {
		case v.Parts[i] < o.Parts[i]:
			return -1
		case v.Parts[i] > o.Parts[i]:
			return 1
		}
	}
	return 0
}

// HasPrefix reports whether v starts with the parts given in p, so "20"
// matches 20.11.1 and "3.12" matches 3.12.4.
func (v Version) HasPrefix(p Version) bool {
	for i := range p.N {
		if v.Parts[i] != p.Parts[i] {
			return false
		}
	}
	return true
}

var versionRE = regexp.MustCompile(`(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// ParseVersion reads the first version in s, such as "v20.1.0", "1.26" or
// "go1.26.0". ok is false when s holds no number.
func ParseVersion(s string) (Version, bool) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return Version{}, false
	}
	var v Version
	for i := 1; i <= 3; i++ {
		if m[i] == "" {
			break
		}
		n, err := strconv.Atoi(m[i])
		if err != nil {
			return Version{}, false
		}
		v.Parts[i-1] = n
		v.N = i
	}
	return v, true
}

// parseExact parses a whole version string (with an optional leading "v")
// and fails on anything else, such as "lts/*" or "pypy3.10".
func parseExact(s string) (Version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	m := versionRE.FindStringSubmatchIndex(s)
	if m == nil || m[0] != 0 || m[1] != len(s) {
		return Version{}, false
	}
	return ParseVersion(s)
}

// Satisfies reports whether v is in the npm-style semver range r, such as
// ">=18", "^20.1.0", "18.x || 20.x" or "16 - 18". ok is false when the range
// cannot be understood.
func Satisfies(v Version, r string) (bool, error) {
	for _, set := range strings.Split(r, "||") {
		match, err := satisfiesSet(v, strings.TrimSpace(set))
		if err != nil {
			return false, err
		}
		if match {
			return true, nil
		}
	}
	return false, nil
}

func satisfiesSet(v Version, set string) (bool, error) {
	if set == "" || set == "*" || set == "x" || set == "X" {
		return true, nil
	}
	fields := strings.Fields(set)
	if len(fields) == 3 && fields[1] == "-" { // hyphen range
		lo, err := bounds(">=", fields[0])
		if err != nil {
			return false, err
		}
		hi, err := bounds("<=", fields[2])
		if err != nil {
			return false, err
		}
		return lo.contains(v) && hi.contains(v), nil
	}
	// Join an operator written apart from its version: ">= 18".
	var comps []string
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if strings.Trim(f, "<>=^~") == "" && i+1 < len(fields) {
			f += fields[i+1]
			i++
		}
		comps = append(comps, f)
	}
	for _, c := range comps {
		op := strings.TrimRight(c[:len(c)-len(strings.TrimLeft(c, "<>=^~"))], " ")
		b, err := bounds(op, c[len(op):])
		if err != nil {
			return false, err
		}
		if !b.contains(v) {
			return false, nil
		}
	}
	return true, nil
}

// interval is [lo, hi) with optional ends; loExcl makes lo exclusive.
type interval struct {
	lo, hi       *Version
	loExcl, hiIn bool
}

func (iv interval) contains(v Version) bool {
	if iv.lo != nil {
		c := v.Compare(*iv.lo)
		if c < 0 || c == 0 && iv.loExcl {
			return false
		}
	}
	if iv.hi != nil {
		c := v.Compare(*iv.hi)
		if c > 0 || c == 0 && !iv.hiIn {
			return false
		}
	}
	return true
}

// bounds turns one comparator into an interval.
func bounds(op, ver string) (interval, error) {
	ver = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if i := strings.IndexAny(ver, "-+"); i > 0 { // drop pre-release and build tags
		ver = ver[:i]
	}
	parts := strings.Split(ver, ".")
	if len(parts) > 3 || ver == "" {
		return interval{}, fmt.Errorf("unsupported version %q", ver)
	}
	var base Version
	for i, p := range parts {
		if p == "x" || p == "X" || p == "*" {
			break
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return interval{}, fmt.Errorf("unsupported version %q", ver)
		}
		base.Parts[i] = n
		base.N = i + 1
	}
	// next bumps the last given part: the first version past the partial
	// version, so "1.2" -> 1.3.0.
	next := func(v Version, at int) *Version {
		n := Version{N: 3}
		copy(n.Parts[:at], v.Parts[:at])
		n.Parts[at-1]++
		return &n
	}
	lo := base
	lo.N = 3
	switch op {
	case "", "=":
		if base.N == 0 {
			return interval{}, nil
		}
		if base.N == 3 {
			return interval{lo: &lo, hi: &lo, hiIn: true}, nil
		}
		return interval{lo: &lo, hi: next(base, base.N)}, nil
	case ">=":
		return interval{lo: &lo}, nil
	case ">":
		if base.N < 3 && base.N > 0 {
			return interval{lo: next(base, base.N)}, nil
		}
		return interval{lo: &lo, loExcl: true}, nil
	case "<":
		return interval{hi: &lo}, nil
	case "<=":
		if base.N < 3 && base.N > 0 {
			return interval{hi: next(base, base.N)}, nil
		}
		return interval{hi: &lo, hiIn: true}, nil
	case "~":
		if base.N <= 1 {
			return interval{lo: &lo, hi: next(base, max(base.N, 1))}, nil
		}
		return interval{lo: &lo, hi: next(base, 2)}, nil
	case "^":
		switch {
		case base.Parts[0] > 0 || base.N == 1:
			return interval{lo: &lo, hi: next(base, 1)}, nil
		case base.Parts[1] > 0 || base.N == 2:
			return interval{lo: &lo, hi: next(base, 2)}, nil
		default:
			return interval{lo: &lo, hi: next(base, 3)}, nil
		}
	}
	return interval{}, fmt.Errorf("unsupported operator %q", op)
}
