// Package secrets looks for credentials committed to source files: API
// tokens with a recognizable format, private keys, passwords in URLs and
// values assigned to names such as "password" or "api_key". It never
// returns the full secret, only a masked form.
package secrets

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// AllowMarkers on a line suppress findings on it.
var AllowMarkers = []string{"devkit:allow", "gitleaks:allow", "pragma: allowlist secret"}

// MaxFileSize is the largest file scanned.
const MaxFileSize = 10 << 20

const (
	sniffLen = 8000
	maxLine  = 1 << 20
)

// Finding is one possible secret.
type Finding struct {
	Path        string `json:"path"`
	Line        int    `json:"line"`
	Column      int    `json:"column"`
	Rule        string `json:"rule"`
	Description string `json:"description"`
	Match       string `json:"match"` // masked
}

// Result is the outcome of Scan.
type Result struct {
	Findings     []Finding
	FilesScanned int
	Skipped      int // files that could not be read
}

// generated files whose content is hashes, not secrets.
var skipNames = map[string]bool{
	"package-lock.json": true, "npm-shrinkwrap.json": true, "yarn.lock": true, "pnpm-lock.yaml": true,
	"Cargo.lock": true, "go.sum": true, "poetry.lock": true, "uv.lock": true, "Pipfile.lock": true,
	"composer.lock": true, "Gemfile.lock": true, "packages.lock.json": true,
}

var errBinary = errors.New("binary file")

// Scan checks each file. Unreadable files go to onError.
func Scan(ctx context.Context, files []string, onError func(path string, err error)) (Result, error) {
	var res Result
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if skipNames[filepath.Base(f)] {
			continue
		}
		found, err := scanFile(f)
		switch {
		case errors.Is(err, errBinary):
			continue
		case err != nil:
			res.Skipped++
			onError(f, err)
			if found == nil {
				continue
			}
		}
		res.FilesScanned++
		res.Findings = append(res.Findings, found...)
	}
	return res, nil
}

func scanFile(path string) ([]Finding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > MaxFileSize {
		return nil, fmt.Errorf("larger than %d MiB; not scanned", MaxFileSize>>20)
	}
	return ScanReader(f, path)
}

// ScanReader checks the text read from r, labeling findings with path.
func ScanReader(r io.Reader, path string) ([]Finding, error) {
	br := bufio.NewReaderSize(r, sniffLen)
	if head, _ := br.Peek(sniffLen); bytes.IndexByte(head, 0) >= 0 {
		return nil, errBinary
	}
	sc := bufio.NewScanner(br)
	sc.Buffer(make([]byte, 64*1024), maxLine)
	var out []Finding
	for n := 1; sc.Scan(); n++ {
		for _, f := range ScanLine(sc.Text()) {
			f.Path, f.Line = path, n
			out = append(out, f)
		}
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			err = fmt.Errorf("line longer than %d bytes; rest of file skipped", maxLine)
		}
		return out, err
	}
	return out, nil
}

// ScanLine returns the findings on one line, without Path and Line set.
func ScanLine(line string) []Finding {
	lower := strings.ToLower(line)
	for _, m := range AllowMarkers {
		if strings.Contains(lower, m) {
			return nil
		}
	}
	var out []Finding
	covered := map[int]bool{} // start offsets already reported by an earlier rule
	for i := range Rules {
		r := &Rules[i]
		if !containsAny(lower, r.keywords) {
			continue
		}
		for _, loc := range r.re.FindAllStringSubmatchIndex(line, -1) {
			start, end := loc[2], loc[3]
			if start < 0 || covered[start] || overlaps(covered, start, end) {
				continue
			}
			secret := line[start:end]
			if r.minEntropy > 0 && Entropy(secret) < r.minEntropy {
				continue
			}
			if r.generic && placeholder(secret) {
				continue
			}
			covered[start] = true
			out = append(out, Finding{
				Column:      utf8.RuneCountInString(line[:start]) + 1,
				Rule:        r.ID,
				Description: r.Description,
				Match:       Mask(secret, r.show),
			})
		}
	}
	return out
}

func overlaps(covered map[int]bool, start, end int) bool {
	for s := range covered {
		if s >= start && s < end {
			return true
		}
	}
	return false
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// placeholders are values that are clearly not real credentials.
var placeholders = []string{
	"example", "changeme", "change_me", "change-me", "your", "xxx", "dummy", "sample", "placeholder",
	"redacted", "fake", "test", "secret", "password", "token", "todo", "replace", "insert", "here",
	"localhost", "123456", "pass", "hunter2",
}

func placeholder(v string) bool {
	l := strings.ToLower(v)
	if strings.ContainsAny(v, "<>{}$%*") || strings.HasPrefix(l, "env.") || strings.Contains(l, "env[") ||
		strings.Contains(l, "environ") || strings.Contains(l, "getenv") {
		return true // templates, variables and lookups, not values
	}
	for _, p := range placeholders {
		if strings.Contains(l, p) {
			return true
		}
	}
	return false
}

// Entropy returns the Shannon entropy of s in bits per character.
func Entropy(s string) float64 {
	if s == "" {
		return 0
	}
	counts := map[rune]int{}
	n := 0
	for _, r := range s {
		counts[r]++
		n++
	}
	var h float64
	for _, c := range counts {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// Mask hides a secret, keeping at most show leading characters (a public
// prefix such as "ghp_") and never more than half of it. A negative show
// returns s unchanged, for matches that are not secret themselves.
func Mask(s string, show int) string {
	if show < 0 {
		return s
	}
	runes := []rune(s)
	show = min(show, len(runes)/2)
	if show >= len(runes) {
		return s
	}
	hidden := min(len(runes)-show, 12)
	return string(runes[:show]) + strings.Repeat("*", max(hidden, 4))
}
