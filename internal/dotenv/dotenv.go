// Package dotenv reads KEY=VALUE files such as .env and .env.example.
package dotenv

import (
	"fmt"
	"regexp"
	"strings"
)

// Entry is one variable in a file.
type Entry struct {
	Key     string
	Value   string
	Comment string // text of a trailing comment, without "#"
	Line    int
}

var validKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)

// ValidKey reports whether s is an acceptable variable name.
func ValidKey(s string) bool { return validKey.MatchString(s) }

// Parse reads dotenv text. It understands comments, blank lines, an
// optional "export " prefix, unquoted values (a " #" starts a comment),
// single-quoted literal values and double-quoted values with \n, \t, \"
// and \\ escapes, which may span lines. A line with just a key (no "=")
// is an entry with an empty value. Later entries for the same key win.
func Parse(text string) ([]Entry, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	lines := strings.Split(text, "\n")
	var out []Entry
	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export "); ok {
			line = strings.TrimSpace(rest)
		}
		key, rest, hasValue := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		comment := ""
		if !hasValue {
			key, comment = splitComment(key)
			key = strings.TrimSpace(key)
		}
		if !ValidKey(key) {
			return nil, fmt.Errorf("line %d: invalid variable name %q", lineNo, truncate(key))
		}
		e := Entry{Key: key, Line: lineNo, Comment: comment}
		if hasValue {
			rest = strings.TrimLeft(rest, " \t")
			switch {
			case strings.HasPrefix(rest, `"`):
				val, after, consumed, err := doubleQuoted(rest[1:], lines[i+1:])
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", lineNo, err)
				}
				i += consumed
				e.Value = val
				_, e.Comment = splitComment(after)
			case strings.HasPrefix(rest, "'"):
				end := strings.Index(rest[1:], "'")
				if end < 0 {
					return nil, fmt.Errorf("line %d: unterminated single quote", lineNo)
				}
				e.Value = rest[1 : 1+end]
				_, e.Comment = splitComment(rest[2+end:])
			default:
				val, c := splitComment(rest)
				e.Value, e.Comment = strings.TrimSpace(val), c
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// splitComment splits "value # comment". A "#" starts a comment only at
// the beginning or after whitespace.
func splitComment(s string) (string, string) {
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return s[:i], strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

// doubleQuoted reads a double-quoted value that starts in first and may
// continue in more. It returns the value, the text after the closing quote
// and how many extra lines were consumed.
func doubleQuoted(first string, more []string) (string, string, int, error) {
	var b strings.Builder
	s := first
	consumed := 0
	for {
		for i := 0; i < len(s); i++ {
			c := s[i]
			switch {
			case c == '\\' && i+1 < len(s):
				i++
				switch s[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case 'r':
					b.WriteByte('\r')
				default:
					b.WriteByte(s[i])
				}
			case c == '"':
				return b.String(), s[i+1:], consumed, nil
			default:
				b.WriteByte(c)
			}
		}
		if consumed >= len(more) {
			return "", "", 0, fmt.Errorf("unterminated double quote")
		}
		b.WriteByte('\n')
		s = more[consumed]
		consumed++
	}
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}
