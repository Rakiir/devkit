// Package diff compares text files line by line (Myers' algorithm) and
// directory trees file by file.
package diff

import (
	"bytes"
	"fmt"
	"strings"
)

// Ops of a line in an edit script.
const (
	Equal  = ' '
	Delete = '-'
	Insert = '+'
)

// noEOL marks a last line that has no line ending. It cannot clash with
// file content because files holding NUL bytes are treated as binary.
const noEOL = "\x00"

// NoEOLNote is printed after a line that ends a file without a newline.
const NoEOLNote = `\ No newline at end of file`

// Line is one line of an edit script.
type Line struct {
	Op   byte
	Text string
}

// Hunk is a group of changes with surrounding context.
type Hunk struct {
	AStart int    `json:"a_start"`
	ALines int    `json:"a_lines"`
	BStart int    `json:"b_start"`
	BLines int    `json:"b_lines"`
	Lines  []Line `json:"-"`
}

// sniffLen is how much of a file is checked for NUL bytes, as Git does.
const sniffLen = 8000

// IsBinary reports whether data looks like a binary file.
func IsBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), sniffLen)], 0) >= 0
}

// SplitLines splits text into lines without their "\n". A last line with no
// line ending is marked so that it differs from the same line with one.
func SplitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	s := string(data)
	lines := strings.Split(s, "\n")
	if strings.HasSuffix(s, "\n") {
		return lines[:len(lines)-1]
	}
	lines[len(lines)-1] += noEOL
	return lines
}

// Content returns a line's text and whether it lacks a line ending.
func (l Line) Content() (string, bool) {
	t, ok := strings.CutSuffix(l.Text, noEOL)
	return t, ok
}

// IgnoreSpace compares lines ignoring changes in the amount of whitespace
// and whitespace at either end, like diff -b plus trailing space.
func IgnoreSpace(x, y string) bool {
	return strings.Join(strings.Fields(strings.TrimSuffix(x, noEOL)), " ") == strings.Join(strings.Fields(strings.TrimSuffix(y, noEOL)), " ")
}

// Exact compares lines exactly.
func Exact(x, y string) bool { return x == y }

// MaxEdits bounds the work of the line diff. When two files differ by more
// lines than this (after their common start and end), the differing middle
// is shown as one replacement.
const MaxEdits = 2000

// Lines returns the edit script that turns a into b.
func Lines(a, b []string, eq func(x, y string) bool) []Line {
	pre := 0
	for pre < len(a) && pre < len(b) && eq(a[pre], b[pre]) {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && eq(a[len(a)-1-suf], b[len(b)-1-suf]) {
		suf++
	}
	var out []Line
	for _, l := range a[:pre] {
		out = append(out, Line{Equal, l})
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if mid, ok := myers(ma, mb, eq); ok {
		out = append(out, mid...)
	} else {
		for _, l := range ma {
			out = append(out, Line{Delete, l})
		}
		for _, l := range mb {
			out = append(out, Line{Insert, l})
		}
	}
	for _, l := range a[len(a)-suf:] {
		out = append(out, Line{Equal, l})
	}
	return out
}

// myers finds a shortest edit script. ok is false when it needs more than
// MaxEdits edits.
func myers(a, b []string, eq func(x, y string) bool) ([]Line, bool) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, true
	}
	limit := min(n+m, MaxEdits)
	off := limit + 1
	v := make([]int, 2*off+1)
	var trace [][]int
	for d := 0; d <= limit; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && eq(a[x], b[y]) {
				x, y = x+1, y+1
			}
			v[off+k] = x
			if x >= n && y >= m {
				trace = append(trace, append([]int(nil), v[off-d:off+d+1]...))
				return backtrack(a, b, trace), true
			}
		}
		trace = append(trace, append([]int(nil), v[off-d:off+d+1]...))
	}
	return nil, false
}

func backtrack(a, b []string, trace [][]int) []Line {
	x, y := len(a), len(b)
	var rev []Line
	for d := len(trace) - 1; d > 0; d-- {
		prev := trace[d-1] // indexed by k + (d-1)
		k := x - y
		var pk int
		if k == -d || k != d && prev[k-1+d-1] < prev[k+1+d-1] {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := prev[pk+d-1]
		py := px - pk
		for x > px && y > py {
			x, y = x-1, y-1
			rev = append(rev, Line{Equal, a[x]})
		}
		if x == px {
			y--
			rev = append(rev, Line{Insert, b[y]})
		} else {
			x--
			rev = append(rev, Line{Delete, a[x]})
		}
	}
	for x > 0 && y > 0 {
		x, y = x-1, y-1
		rev = append(rev, Line{Equal, a[x]})
	}
	out := make([]Line, len(rev))
	for i, l := range rev {
		out[len(rev)-1-i] = l
	}
	return out
}

// Hunks groups an edit script into hunks with context lines around each
// change. Changes closer than 2*context lines share a hunk.
func Hunks(edits []Line, context int) []Hunk {
	// Line numbers (0-based) in a and b before each edit.
	ai, bi := make([]int, len(edits)+1), make([]int, len(edits)+1)
	for i, e := range edits {
		ai[i+1], bi[i+1] = ai[i], bi[i]
		if e.Op != Insert {
			ai[i+1]++
		}
		if e.Op != Delete {
			bi[i+1]++
		}
	}
	var hunks []Hunk
	for i := 0; i < len(edits); {
		if edits[i].Op == Equal {
			i++
			continue
		}
		start, last := max(0, i-context), i
		for j := i; j < len(edits); {
			if edits[j].Op != Equal {
				last = j
				j++
				continue
			}
			k := j
			for k < len(edits) && edits[k].Op == Equal {
				k++
			}
			if k == len(edits) || k-j > 2*context {
				break
			}
			j = k
		}
		stop := min(len(edits), last+1+context)
		h := Hunk{AStart: ai[start] + 1, BStart: bi[start] + 1, ALines: ai[stop] - ai[start], BLines: bi[stop] - bi[start], Lines: edits[start:stop]}
		if h.ALines == 0 {
			h.AStart--
		}
		if h.BLines == 0 {
			h.BStart--
		}
		hunks = append(hunks, h)
		i = stop
	}
	return hunks
}

// Header returns the "@@ -a,b +c,d @@" line of h.
func (h Hunk) Header() string {
	return fmt.Sprintf("@@ -%s +%s @@", rangeText(h.AStart, h.ALines), rangeText(h.BStart, h.BLines))
}

func rangeText(start, n int) string {
	if n == 1 {
		return fmt.Sprint(start)
	}
	return fmt.Sprintf("%d,%d", start, n)
}

// Counts returns the number of deleted and inserted lines in hunks.
func Counts(hunks []Hunk) (deleted, inserted int) {
	for _, h := range hunks {
		for _, l := range h.Lines {
			switch l.Op {
			case Delete:
				deleted++
			case Insert:
				inserted++
			}
		}
	}
	return deleted, inserted
}
