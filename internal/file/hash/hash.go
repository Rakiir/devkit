// Package hash computes file checksums with the standard library's hash
// functions.
package hash

import (
	"context"
	"crypto/md5"  //nolint:gosec // offered for legacy checksums, not security
	"crypto/sha1" //nolint:gosec // offered for legacy checksums, not security
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	stdhash "hash"
	"io"
	"os"
	"strings"
)

// Algorithm names a supported hash function.
type Algorithm string

// Supported algorithms.
const (
	MD5     Algorithm = "md5"
	SHA1    Algorithm = "sha1"
	SHA224  Algorithm = "sha224"
	SHA256  Algorithm = "sha256"
	SHA384  Algorithm = "sha384"
	SHA512  Algorithm = "sha512"
	SHA3256 Algorithm = "sha3-256"
	SHA3512 Algorithm = "sha3-512"
)

// Algorithms lists the supported algorithms in display order.
var Algorithms = []Algorithm{MD5, SHA1, SHA224, SHA256, SHA384, SHA512, SHA3256, SHA3512}

var constructors = map[Algorithm]func() stdhash.Hash{
	MD5:     md5.New,
	SHA1:    sha1.New,
	SHA224:  sha256.New224,
	SHA256:  sha256.New,
	SHA384:  sha512.New384,
	SHA512:  sha512.New,
	SHA3256: func() stdhash.Hash { return sha3.New256() },
	SHA3512: func() stdhash.Hash { return sha3.New512() },
}

// ParseAlgorithm parses an algorithm name, ignoring case and a hyphen after
// "sha" (so "SHA-256" works).
func ParseAlgorithm(s string) (Algorithm, error) {
	n := strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(n, "sha-") {
		n = "sha" + n[4:]
	}
	if n == "sha3256" || n == "sha3_256" {
		n = string(SHA3256)
	}
	if n == "sha3512" || n == "sha3_512" {
		n = string(SHA3512)
	}
	if _, ok := constructors[Algorithm(n)]; !ok {
		names := make([]string, len(Algorithms))
		for i, a := range Algorithms {
			names[i] = string(a)
		}
		return "", fmt.Errorf("unknown algorithm %q (want one of %s)", s, strings.Join(names, ", "))
	}
	return Algorithm(n), nil
}

// Reader returns the hex digest of everything read from r. It stops early
// with ctx.Err() when ctx is canceled.
func Reader(ctx context.Context, r io.Reader, alg Algorithm) (string, error) {
	newHash, ok := constructors[alg]
	if !ok {
		return "", fmt.Errorf("unknown algorithm %q", alg)
	}
	h := newHash()
	if _, err := io.Copy(h, ctxReader{ctx, r}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ErrIsDir is returned when asked to hash a directory.
var ErrIsDir = errors.New("is a directory")

// File returns the hex digest of the file at path.
func File(ctx context.Context, path string, alg Algorithm) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.IsDir() {
		return "", &os.PathError{Op: "hash", Path: path, Err: ErrIsDir}
	}
	return Reader(ctx, f, alg)
}

// Equal reports whether two hex digests are the same, ignoring case and
// surrounding whitespace.
func Equal(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
