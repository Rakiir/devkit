package secrets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test values are assembled at run time so this file does not itself look
// like it holds secrets.
func j(parts ...string) string { return strings.Join(parts, "") }

func TestScanLine(t *testing.T) {
	ghp := j("ghp_", "aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5")
	aws := j("AKIA", "Q3EGRIUHFS7XJQ2Z")
	tests := []struct {
		line string
		want []string // rule IDs
	}{
		{"token = \"" + ghp + "\"", []string{"github-token"}},
		{"key: " + aws, []string{"aws-access-key-id"}},
		{j("aws_secret_access_key = ", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYzQ8a9Zk3Pq"), []string{"aws-secret-access-key"}}, // devkit:allow
		{j("-----BEGIN RSA PRIVATE", " KEY-----"), []string{"private-key"}},
		{j("DATABASE_URL=postgres://app:", "Hx7#kq2Lm9@db.internal:5432/app"), []string{"url-password"}},
		{j(`password = "`, `Tr0ub4dor&3xQ"`), []string{"generic-secret"}},
		{j(`"apiKey": "`, `9f8e7d6c5b4a3f2e1d0c"`, `"`), []string{"generic-secret"}},
		{j("export API_TOKEN=", "q8Xz3vN1mK5pR7tY"), []string{"generic-secret"}},
		{j("slack = '", "xoxb-1234567890-abcdefghij", "'"), []string{"slack-token"}}, // devkit:allow
		{j("const k = \"", "AIza", "SyD3x9Kq2Lm8Nv5Rt7Wy1Zb4Hc6Jf0Pg3Qs", "\""), []string{"google-api-key"}},
		// not secrets
		{`password = "changeme123"`, nil},
		{`password = os.environ["DB_PASSWORD"]`, nil},
		{`token: ${GITHUB_TOKEN}`, nil},
		{`password = "aaaaaaaaaaaa"`, nil}, // low entropy
		{"url = https://example.com/path", nil},
		{"postgres://user:<password>@host/db", nil},
		{"token = \"" + ghp + "\" # devkit:allow", nil},
		{"func getToken() string { return t.token }", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, f := range ScanLine(tt.line) {
			got = append(got, f.Rule)
			if strings.Contains(tt.line, f.Match) && f.Rule != "private-key" {
				t.Errorf("%q: match %q is not masked", tt.line, f.Match)
			}
		}
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("%q: got %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestMaskAndEntropy(t *testing.T) {
	if got := Mask("ghp_abcdefghijklmnopqrstuvwxyz", 4); got != "ghp_************" {
		t.Errorf("Mask = %q", got)
	}
	if got := Mask("abc", 4); got != "a****" {
		t.Errorf("short Mask = %q", got)
	}
	if got := Mask("hunter2hunter2", 0); got != "************" {
		t.Errorf("generic Mask = %q", got)
	}
	if e := Entropy("aaaa"); e != 0 {
		t.Errorf("Entropy(aaaa) = %v", e)
	}
	if e := Entropy("abcd"); e != 2 {
		t.Errorf("Entropy(abcd) = %v", e)
	}
}

func TestScan(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"config.py":         "x = 1\nAPI_KEY = \"" + j("sk_live_", "4eC39HqLyjWDarjtT1zdp7dc") + "\"\n",
		"logo.png":          "\x00\x01" + j("AKIA", "Q3EGRIUHFS7XJQ2Z"),
		"package-lock.json": `{"token": "` + j("npm_", "abcdefghijklmnopqrstuvwxyz0123456789") + `"}`,
		"clean.go":          "package x\n",
	}
	var paths []string
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	paths = append(paths, filepath.Join(dir, "missing.txt"))
	errs := 0
	res, err := Scan(context.Background(), paths, func(string, error) { errs++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 1 || res.Findings[0].Rule != "stripe-key" || res.Findings[0].Line != 2 || res.Findings[0].Column != 12 {
		t.Errorf("findings: %+v", res.Findings)
	}
	if res.FilesScanned != 2 || res.Skipped != 1 || errs != 1 {
		t.Errorf("counts: %+v errs=%d", res, errs)
	}
}
