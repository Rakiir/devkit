package codec

import (
	"fmt"
	"net/url"
	"strings"
)

// URLMode selects which characters are escaped and how spaces are written.
type URLMode string

// URL encoding modes.
const (
	// Component escapes everything except unreserved characters and writes
	// spaces as %20. It is safe in any part of a URL, like JavaScript's
	// encodeURIComponent.
	Component URLMode = "component"
	// Form is application/x-www-form-urlencoded: like Component, but spaces
	// are written as "+", and "+" decodes to a space.
	Form URLMode = "form"
	// Path escapes a single path segment, leaving characters such as
	// "&", "=" and "@" that are legal in paths.
	Path URLMode = "path"
)

// ParseURLMode parses a mode name.
func ParseURLMode(s string) (URLMode, error) {
	switch m := URLMode(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return Component, nil
	case Component, Form, Path:
		return m, nil
	}
	return "", fmt.Errorf("unknown mode %q (want component, form or path)", s)
}

// EncodeURL percent-encodes s.
func EncodeURL(s string, m URLMode) string {
	switch m {
	case Form:
		return url.QueryEscape(s)
	case Path:
		return url.PathEscape(s)
	default:
		return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
	}
}

// DecodeURL decodes percent-encoding in s. In Form mode "+" becomes a space.
func DecodeURL(s string, m URLMode) (string, error) {
	var (
		out string
		err error
	)
	if m == Form {
		out, err = url.QueryUnescape(s)
	} else {
		out, err = url.PathUnescape(s)
	}
	if err != nil {
		return "", fmt.Errorf("invalid URL encoding: %w", err)
	}
	return out, nil
}
