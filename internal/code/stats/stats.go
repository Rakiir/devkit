// Package stats counts lines of code, comments and blank lines per
// language.
package stats

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
)

// Counts are line counts.
type Counts struct {
	Files   int `json:"files"`
	Code    int `json:"code"`
	Comment int `json:"comment"`
	Blank   int `json:"blank"`
	Lines   int `json:"lines"`
}

func (c *Counts) add(o Counts) {
	c.Files += o.Files
	c.Code += o.Code
	c.Comment += o.Comment
	c.Blank += o.Blank
	c.Lines += o.Lines
}

// LanguageCounts are the counts of one language.
type LanguageCounts struct {
	Language string `json:"language"`
	Counts
}

// Result is the outcome of Count.
type Result struct {
	Languages    []LanguageCounts `json:"languages"` // most code first
	Total        Counts           `json:"total"`
	Unrecognized int              `json:"unrecognized"` // files of no known language, binary files and lock files
	Skipped      int              `json:"skipped"`      // files that could not be read
}

const sniffLen = 8000

// errBinary marks files that look binary.
var errBinary = errors.New("binary file")

// Count counts the given files. Unreadable files go to onError.
func Count(ctx context.Context, files []string, onError func(path string, err error)) (Result, error) {
	by := map[string]*Counts{}
	var res Result
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		lang := Detect(f)
		if lang == nil {
			res.Unrecognized++
			continue
		}
		c, err := countFile(f, lang)
		switch {
		case errors.Is(err, errBinary):
			res.Unrecognized++
			continue
		case err != nil:
			res.Skipped++
			onError(f, err)
			continue
		}
		if by[lang.Name] == nil {
			by[lang.Name] = &Counts{}
		}
		by[lang.Name].add(c)
		res.Total.add(c)
	}
	res.Languages = make([]LanguageCounts, 0, len(by))
	for name, c := range by {
		res.Languages = append(res.Languages, LanguageCounts{Language: name, Counts: *c})
	}
	sort.Slice(res.Languages, func(i, j int) bool {
		a, b := res.Languages[i], res.Languages[j]
		if a.Code != b.Code {
			return a.Code > b.Code
		}
		return a.Language < b.Language
	})
	return res, nil
}

func countFile(path string, lang *Language) (Counts, error) {
	f, err := os.Open(path)
	if err != nil {
		return Counts{}, err
	}
	defer f.Close()
	return CountReader(f, lang)
}

// CountReader counts the lines read from r as source in lang.
func CountReader(r io.Reader, lang *Language) (Counts, error) {
	br := bufio.NewReaderSize(r, sniffLen)
	if head, _ := br.Peek(sniffLen); bytes.IndexByte(head, 0) >= 0 {
		return Counts{}, errBinary
	}
	c := Counts{Files: 1}
	var cl classifier
	cl.lang = lang
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			c.Lines++
			switch cl.classify(strings.TrimRight(line, "\r\n")) {
			case kindBlank:
				c.Blank++
			case kindComment:
				c.Comment++
			default:
				c.Code++
			}
		}
		if err == io.EOF {
			return c, nil
		}
		if err != nil {
			return c, err
		}
	}
}

type kind int

const (
	kindBlank kind = iota
	kindComment
	kindCode
)

// classifier tracks block comments across lines. It does not parse
// strings, so a comment marker inside a string literal can be miscounted.
type classifier struct {
	lang     *Language
	blockEnd string // end marker of the open block comment, if any
}

func (c *classifier) classify(line string) kind {
	rest := strings.TrimSpace(line)
	if rest == "" {
		return kindBlank
	}
	code, comment := false, false
	for rest != "" {
		if c.blockEnd != "" {
			comment = true
			i := strings.Index(rest, c.blockEnd)
			if i < 0 {
				break
			}
			rest = rest[i+len(c.blockEnd):]
			c.blockEnd = ""
			continue
		}
		pos, isLine, end, startLen := c.next(rest)
		if pos < 0 {
			if strings.TrimSpace(rest) != "" {
				code = true
			}
			break
		}
		if strings.TrimSpace(rest[:pos]) != "" {
			code = true
		}
		comment = true
		if isLine {
			break
		}
		c.blockEnd = end
		rest = rest[pos+startLen:]
	}
	switch {
	case code:
		return kindCode
	case comment:
		return kindComment
	}
	return kindBlank
}

// next finds the earliest comment marker in s. For block comments it
// returns the end marker and the length of the start marker.
func (c *classifier) next(s string) (pos int, isLine bool, end string, startLen int) {
	pos = -1
	for _, m := range c.lang.Line {
		if i := strings.Index(s, m); i >= 0 && (pos < 0 || i < pos) {
			pos, isLine, end, startLen = i, true, "", len(m)
		}
	}
	for _, b := range c.lang.Blocks {
		// A block start wins over a line marker at the same position, so
		// Lua's "--[[" is a block and not a "--" line comment.
		if i := strings.Index(s, b[0]); i >= 0 && (pos < 0 || i < pos || i == pos && len(b[0]) > startLen) {
			pos, isLine, end, startLen = i, false, b[1], len(b[0])
		}
	}
	return pos, isLine, end, startLen
}
