// Package todo finds marker comments (TODO, FIXME, HACK, XXX) in source files.
package todo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Rakiir/devkit/internal/fsutil"
)

// DefaultTags are the markers searched for when none are given.
var DefaultTags = []string{"TODO", "FIXME", "HACK", "XXX"}

// DefaultSkipDirs are directory names never descended into: version
// control metadata and installed JavaScript dependencies.
var DefaultSkipDirs = []string{".git", ".hg", ".svn", "node_modules"}

// maxLine is the longest line scanned. Longer lines (usually minified or
// generated files) end the scan of that file with a reported error.
const maxLine = 1 << 20

// sniffLen is how much of a file is checked for NUL bytes to detect binary
// files, the same heuristic Git uses.
const sniffLen = 8000

// Item is one marker found in a file.
type Item struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Tag    string `json:"tag"`
	Author string `json:"author,omitempty"`
	Text   string `json:"text"`
}

// Options control a scan.
type Options struct {
	Tags    []string // markers to find; DefaultTags when empty
	Exclude []string // glob patterns matched against file and directory names
}

// Result is the outcome of Scan.
type Result struct {
	Items        []Item
	FilesScanned int
	Skipped      int // entries that could not be read
}

// Matcher finds markers in lines of text.
type Matcher struct {
	re *regexp.Regexp
}

var tagName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// NewMatcher returns a Matcher for tags. Tags are case-sensitive words.
func NewMatcher(tags []string) (*Matcher, error) {
	if len(tags) == 0 {
		tags = DefaultTags
	}
	quoted := make([]string, len(tags))
	for i, t := range tags {
		if !tagName.MatchString(t) {
			return nil, fmt.Errorf("invalid tag %q: use letters, digits and underscores", t)
		}
		quoted[i] = regexp.QuoteMeta(t)
	}
	// TAG, an optional "(author)", then a colon, whitespace or the end of
	// the line (so prose like "TODO, FIXME" is not a marker), and the text.
	re := regexp.MustCompile(`\b(` + strings.Join(quoted, "|") + `)(?:\(([^)]*)\))?(?::|\s|$)\s*(.*)`)
	return &Matcher{re: re}, nil
}

// commentMarkers open a comment anywhere on a line when they stand at the
// start of the line or after whitespace (so "http://" and "--flag" do not
// count). "--" must also be followed by a space or end the text.
var commentMarkers = []string{"//", "/*", "#", "-- ", "<!--", "{-", "(*"}

// lineCommentPrefixes open a comment only at the start of a line: block
// comment continuations, Lisp and INI files, TeX and Erlang, batch files.
var lineCommentPrefixes = []string{"* ", ";", "%", "REM ", "rem ", "::"}

// inComment reports whether the text before a marker opens a comment, which
// keeps identifiers and strings in code from matching.
func inComment(before string) bool {
	padded := before + " " // lets "--" or "*" right before the marker count
	for _, m := range commentMarkers {
		for i := strings.Index(padded, m); i >= 0; {
			if i == 0 || padded[i-1] == ' ' || padded[i-1] == '\t' {
				return true
			}
			next := strings.Index(padded[i+1:], m)
			if next < 0 {
				break
			}
			i += 1 + next
		}
	}
	trimmed := strings.TrimLeft(padded, " \t")
	for _, p := range lineCommentPrefixes {
		if strings.HasPrefix(trimmed, p) {
			return true
		}
	}
	return false
}

// Match returns the first marker in a comment on line, if any.
func (m *Matcher) Match(line string) (Item, bool) {
	for _, loc := range m.re.FindAllStringSubmatchIndex(line, -1) {
		before := line[:loc[0]]
		if !inComment(before) {
			continue
		}
		it := Item{
			Column: utf8.RuneCountInString(before) + 1,
			Tag:    line[loc[2]:loc[3]],
			Text:   cleanText(line[loc[6]:loc[7]]),
		}
		if loc[4] >= 0 {
			it.Author = strings.TrimSpace(line[loc[4]:loc[5]])
		}
		return it, true
	}
	return Item{}, false
}

// cleanText trims comment closers and separators around a marker's text.
func cleanText(s string) string {
	s = strings.TrimSpace(s)
	for _, closer := range []string{"*/", "-->", "-}", "*)"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, closer))
	}
	return strings.TrimSpace(strings.TrimLeft(s, "-: "))
}

// ErrBinary is returned by ScanReader for files that look binary.
var ErrBinary = errors.New("binary file")

// ScanReader returns the markers in r, labeled with path.
func (m *Matcher) ScanReader(r io.Reader, path string) ([]Item, error) {
	br := bufio.NewReaderSize(r, sniffLen)
	if head, _ := br.Peek(sniffLen); bytes.IndexByte(head, 0) >= 0 {
		return nil, ErrBinary
	}
	sc := bufio.NewScanner(br)
	sc.Buffer(make([]byte, 64*1024), maxLine)
	var items []Item
	for n := 1; sc.Scan(); n++ {
		if it, ok := m.Match(sc.Text()); ok {
			it.Path, it.Line = path, n
			items = append(items, it)
		}
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			err = fmt.Errorf("line longer than %d bytes; rest of file skipped", maxLine)
		}
		return items, err
	}
	return items, nil
}

// Scan walks each root (a file or directory) and returns the markers found
// in text files. Binary files and DefaultSkipDirs are skipped. Unreadable
// entries are passed to onError and skipped; a root that does not exist is
// returned as an error.
func Scan(ctx context.Context, roots []string, opts Options, onError func(path string, err error)) (Result, error) {
	m, err := NewMatcher(opts.Tags)
	if err != nil {
		return Result{}, err
	}
	if err := fsutil.ValidatePatterns(opts.Exclude); err != nil {
		return Result{}, err
	}
	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			return Result{}, err
		}
	}
	var res Result
	for _, root := range roots {
		root = fsutil.WalkRoot(root)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if err != nil {
				res.Skipped++
				onError(path, err)
				return nil
			}
			if path != root && skip(d, opts.Exclude) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			items, err := m.scanFile(path)
			var pathErr *fs.PathError
			switch {
			case errors.Is(err, ErrBinary):
				return nil
			case errors.As(err, &pathErr): // could not open or read the file
				res.Skipped++
				onError(path, err)
				return nil
			case err != nil: // partly scanned
				res.Skipped++
				onError(path, err)
			}
			res.FilesScanned++
			res.Items = append(res.Items, items...)
			return nil
		})
		if err != nil {
			return Result{}, err
		}
	}
	return res, nil
}

func (m *Matcher) scanFile(path string) ([]Item, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return m.ScanReader(f, path)
}

func skip(d fs.DirEntry, exclude []string) bool {
	name := d.Name()
	if d.IsDir() {
		for _, s := range DefaultSkipDirs {
			if name == s {
				return true
			}
		}
	}
	return fsutil.MatchAny(name, exclude)
}

// Counts returns the number of items per tag.
func Counts(items []Item) map[string]int {
	c := map[string]int{}
	for _, it := range items {
		c[it.Tag]++
	}
	return c
}
