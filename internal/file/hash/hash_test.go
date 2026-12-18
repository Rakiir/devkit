package hash

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Digests of "hello\n", matching md5sum, sha1sum, sha256sum and friends.
var helloDigests = map[Algorithm]string{
	MD5:     "b1946ac92492d2347c6235b4d2611184",
	SHA1:    "f572d396fae9206628714fb2ce00f72e94f2258f",
	SHA224:  "2d6d67d91d0badcdd06cbbba1fe11538a68a37ec9c2e26457ceff12b",
	SHA256:  "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03",
	SHA384:  "1d0f284efe3edea4b9ca3bd514fa134b17eae361ccc7a1eefeff801b9bd6604e01f21f6bf249ef030599f0c218f2ba8c",
	SHA512:  "e7c22b994c59d9cf2b48e549b1e24666636045930d3da7c1acb299d1c3b7f931f94aae41edda2c2b207a36e10f8bcb8d45223e54878f5b316e7ce3b6bc019629",
	SHA3256: "b314e28493eae9dab57ac4f0c6d887bddbbeb810e900d818395ace558e96516d",
	SHA3512: "ac766ba623301e0ad63c48cb2fc469d10145f65c9f1f28fe761c78c386ed295a1fda1b05e280354e620757d8a83e05a45f66438dd734278668c1c27ac6f27150",
}

func TestReader(t *testing.T) {
	for _, alg := range Algorithms {
		got, err := Reader(context.Background(), strings.NewReader("hello\n"), alg)
		if err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		if want := helloDigests[alg]; got != want {
			t.Errorf("%s = %s, want %s", alg, got, want)
		}
	}
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := File(context.Background(), path, SHA256)
	if err != nil || got != helloDigests[SHA256] {
		t.Errorf("File = %s, %v", got, err)
	}

	if _, err := File(context.Background(), filepath.Join(dir, "missing"), SHA256); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := File(context.Background(), dir, SHA256); !errors.Is(err, ErrIsDir) {
		t.Errorf("directory: %v", err)
	}

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		locked := filepath.Join(dir, "locked")
		if err := os.WriteFile(locked, nil, 0o000); err != nil {
			t.Fatal(err)
		}
		if _, err := File(context.Background(), locked, SHA256); !errors.Is(err, os.ErrPermission) {
			t.Errorf("unreadable file: %v", err)
		}
	}
}

func TestCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Reader(ctx, strings.NewReader("x"), SHA256); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestParseAlgorithm(t *testing.T) {
	for in, want := range map[string]Algorithm{"sha256": SHA256, "SHA-256": SHA256, " md5 ": MD5, "sha3-256": SHA3256, "SHA3_512": SHA3512} {
		if got, err := ParseAlgorithm(in); err != nil || got != want {
			t.Errorf("ParseAlgorithm(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseAlgorithm("crc32"); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Errorf("expected error listing algorithms, got %v", err)
	}
	if _, err := Reader(context.Background(), strings.NewReader(""), "bogus"); err == nil {
		t.Error("Reader should reject unknown algorithms")
	}
}

func TestEqual(t *testing.T) {
	if !Equal("ABC123", " abc123\n") || Equal("abc", "abd") {
		t.Error("Equal is wrong")
	}
}
