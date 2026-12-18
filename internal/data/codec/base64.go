// Package codec encodes and decodes Base64 and URL percent-encoding.
package codec

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Base64Options select the Base64 variant used for encoding.
type Base64Options struct {
	URL   bool // URL- and filename-safe alphabet (RFC 4648 section 5)
	NoPad bool // omit "=" padding
}

func (o Base64Options) encoding() *base64.Encoding {
	enc := base64.StdEncoding
	if o.URL {
		enc = base64.URLEncoding
	}
	if o.NoPad {
		enc = enc.WithPadding(base64.NoPadding)
	}
	return enc
}

// EncodeBase64 returns data encoded as Base64.
func EncodeBase64(data []byte, o Base64Options) string {
	return o.encoding().EncodeToString(data)
}

// DecodeBase64 decodes s leniently: whitespace (including line breaks) is
// ignored, padding is optional, and both the standard and URL-safe
// alphabets are accepted.
func DecodeBase64(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, "=")
	if len(s)%4 == 1 {
		return nil, errors.New("invalid Base64: input is truncated (wrong length)")
	}
	enc := base64.RawStdEncoding
	if strings.ContainsAny(s, "-_") {
		enc = base64.RawURLEncoding
	}
	out, err := enc.DecodeString(s)
	if err != nil {
		var ce base64.CorruptInputError
		if errors.As(err, &ce) {
			if int(ce) < len(s) {
				return nil, fmt.Errorf("invalid Base64: unexpected character %q at position %d", s[ce], int(ce)+1)
			}
			return nil, errors.New("invalid Base64: input is truncated")
		}
		return nil, fmt.Errorf("invalid Base64: %w", err)
	}
	return out, nil
}
