// Package jsonfmt validates, pretty-prints and compacts JSON. Input may hold
// several top-level values (for example newline-delimited JSON); each is
// processed in turn.
package jsonfmt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// Options control formatting.
type Options struct {
	Indent   string // indentation for each level, such as "  " or "\t"
	Compact  bool   // remove all insignificant whitespace instead
	SortKeys bool   // sort object keys alphabetically
}

// SyntaxError reports invalid JSON with a 1-based line and column.
type SyntaxError struct {
	Line   int
	Column int
	Msg    string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("invalid JSON at line %d, column %d: %s", e.Line, e.Column, e.Msg)
}

// ErrEmpty is returned for input with no JSON value.
var ErrEmpty = errors.New("no JSON value in input")

// Values splits data into its top-level JSON values, validating each one.
func Values(data []byte) ([]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []json.RawMessage
	for {
		var v json.RawMessage
		err := dec.Decode(&v)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, syntaxError(data, err)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, ErrEmpty
	}
	return out, nil
}

// Validate reports whether data holds valid JSON, returning the number of
// top-level values.
func Validate(data []byte) (int, error) {
	vs, err := Values(data)
	return len(vs), err
}

// Format returns every top-level value in data formatted by opts, each
// followed by a newline.
func Format(data []byte, opts Options) ([]byte, error) {
	vs, err := Values(data)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	for _, v := range vs {
		if opts.SortKeys {
			if v, err = sortKeys(v); err != nil {
				return nil, err
			}
		}
		if opts.Compact {
			err = json.Compact(&buf, v)
		} else {
			err = json.Indent(&buf, v, "", opts.Indent)
		}
		if err != nil {
			return nil, err
		}
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// sortKeys re-encodes v with object keys in sorted order. Numbers are kept
// exactly as written.
func sortKeys(v json.RawMessage) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.UseNumber()
	var x any
	if err := dec.Decode(&x); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(x); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// syntaxError converts a decoder error into a *SyntaxError with a position.
func syntaxError(data []byte, err error) error {
	pos := int64(len(data))
	msg := err.Error()
	var se *json.SyntaxError
	switch {
	case errors.As(err, &se):
		pos = se.Offset - 1 // Offset is just past the offending byte
	case errors.Is(err, io.ErrUnexpectedEOF):
		msg = "unexpected end of input"
	default:
		return err
	}
	pos = max(0, min(pos, int64(len(data))))
	line, col := position(data[:pos])
	return &SyntaxError{Line: line, Column: col, Msg: msg}
}

// position returns the 1-based line and column (in characters) just after
// prefix.
func position(prefix []byte) (line, col int) {
	line = 1 + bytes.Count(prefix, []byte("\n"))
	if i := bytes.LastIndexByte(prefix, '\n'); i >= 0 {
		prefix = prefix[i+1:]
	}
	return line, utf8.RuneCount(prefix) + 1
}
