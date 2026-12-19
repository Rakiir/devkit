package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/data/jwt"
	"github.com/Rakiir/devkit/internal/data/timestamp"
	"github.com/Rakiir/devkit/internal/data/xmlfmt"
	"github.com/Rakiir/devkit/internal/data/yamlfmt"
	"github.com/Rakiir/devkit/internal/output"
)

type checkResult struct {
	Valid     bool `json:"valid"`
	Documents int  `json:"documents"`
}

// writeCheck prints the verdict of a --check run.
func (a *app) writeCheck(res checkResult, what string) error {
	return a.printer.Result(res, func(w io.Writer) error {
		if a.printer.Quiet() {
			return nil
		}
		_, err := fmt.Fprintln(w, "valid "+what)
		return err
	})
}

// --- data yaml ---

func (a *app) dataYAMLCommand() *cobra.Command {
	var (
		opts  yamlfmt.Options
		check bool
	)
	cmd := &cobra.Command{
		Use:     "yaml [file | -]",
		Aliases: []string{"yml"},
		Short:   "Format, validate and convert YAML",
		Long: `Format and validate YAML, or convert it to JSON.

Reads a file, or stdin when no file or "-" is given. Every document of a
multi-document stream ("---") is processed. Invalid YAML is reported with
its line, and the command exits with code 1.

Formatting re-indents the input and keeps its comments, key order, anchors
and the style of its values (quotes, flow lists such as [a, b], block
strings). JSON input, which is also valid YAML, is turned into block-style
YAML with quotes only where they are needed, so this converts JSON to YAML.

--to-json writes JSON instead, one value per document, keeping key order
and expanding anchors and merge keys ("<<"). Dates become RFC 3339 strings.
Values JSON cannot hold (.nan, .inf, collection keys) are errors.

The output is YAML or JSON already, so --json only changes --check, which
then prints {"valid": true, "documents": N}.`,
		Example: a.examples(
			"data yaml config.yaml",
			"data yaml docker-compose.yml --indent 4",
			"data yaml config.yaml --to-json",
			"data yaml package.json        # JSON to YAML",
			"data yaml --check .github/workflows/ci.yml",
		) + "\n  kubectl get pod web -o yaml | " + a.name + " data yaml --to-json --sort-keys",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if opts.Indent < 1 || opts.Indent > 16 {
				return clierr.Usage("--indent must be between 1 and 16")
			}
			if opts.Compact && !opts.JSON {
				return clierr.Usage("--compact only applies with --to-json")
			}
			name, data, err := a.readFileOrStdin(args)
			if err != nil {
				return err
			}
			if check {
				n, err := yamlfmt.Validate(data)
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				return a.writeCheck(checkResult{Valid: true, Documents: n}, "YAML")
			}
			out, err := yamlfmt.Format(data, opts)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = a.printer.RawStdout().Write(out)
			return err
		},
	}
	f := cmd.Flags()
	f.IntVar(&opts.Indent, "indent", 2, "spaces per indentation level")
	f.BoolVar(&opts.JSON, "to-json", false, "convert to JSON")
	f.BoolVarP(&opts.Compact, "compact", "c", false, "with --to-json, one line per document")
	f.BoolVarP(&opts.SortKeys, "sort-keys", "s", false, "sort mapping keys")
	f.BoolVar(&check, "check", false, "only validate; print nothing but the verdict")
	return cmd
}

// --- data xml ---

func (a *app) dataXMLCommand() *cobra.Command {
	var (
		indent  int
		tab     bool
		compact bool
		check   bool
	)
	cmd := &cobra.Command{
		Use:   "xml [file | -]",
		Short: "Format and validate XML",
		Long: `Format and validate XML.

Reads a file, or stdin when no file or "-" is given, checks that it is
well-formed (one root element, matching tags, defined entities, no
repeated attributes) and pretty-prints it. Invalid XML is reported with
its line, and the command exits with code 1. DTDs and schemas are not
checked.

The XML declaration, DOCTYPE, comments, processing instructions and
namespace prefixes are kept. Elements holding only other elements are
indented; an element holding text is kept as it is, so whitespace that
matters is never changed. Empty elements become <name/>. CDATA sections
become escaped text, which means the same.

The output is XML, so --json only changes --check, which then prints
{"valid": true, "documents": 1}.`,
		Example: a.examples(
			"data xml pom.xml",
			"data xml feed.xml --indent 4",
			"data xml --compact layout.xml",
			"data xml --check sitemap.xml",
		) + "\n  curl -s https://example.com/feed.xml | " + a.name + " data xml",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if indent < 0 || indent > 16 {
				return clierr.Usage("--indent must be between 0 and 16")
			}
			if compact && (tab || indent != 2) {
				return clierr.Usage("--compact cannot be combined with --indent or --tab")
			}
			name, data, err := a.readFileOrStdin(args)
			if err != nil {
				return err
			}
			if check {
				if err := xmlfmt.Validate(data); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				return a.writeCheck(checkResult{Valid: true, Documents: 1}, "XML")
			}
			opts := xmlfmt.Options{Indent: strings.Repeat(" ", indent), Compact: compact}
			if tab {
				opts.Indent = "\t"
			}
			out, err := xmlfmt.Format(data, opts)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = a.printer.RawStdout().Write(out)
			return err
		},
	}
	f := cmd.Flags()
	f.IntVar(&indent, "indent", 2, "spaces per indentation level")
	f.BoolVar(&tab, "tab", false, "indent with tabs")
	f.BoolVarP(&compact, "compact", "c", false, "remove whitespace between elements")
	f.BoolVar(&check, "check", false, "only validate; print nothing but the verdict")
	return cmd
}

// --- data jwt ---

type jwtTime struct {
	Time     time.Time `json:"time"`
	Relative string    `json:"relative"`
}

type jwtResult struct {
	Header      json.RawMessage `json:"header"`
	Payload     json.RawMessage `json:"payload"`
	Algorithm   string          `json:"algorithm"`
	IssuedAt    *jwtTime        `json:"issued_at"`
	NotBefore   *jwtTime        `json:"not_before"`
	ExpiresAt   *jwtTime        `json:"expires_at"`
	Validity    string          `json:"validity"`
	Verified    *bool           `json:"verified"` // null when no key was given
	VerifyError string          `json:"verify_error,omitempty"`
}

func (a *app) dataJWTCommand() *cobra.Command {
	var (
		keyFile string
		skew    time.Duration
	)
	cmd := &cobra.Command{
		Use:   "jwt [token | -]",
		Short: "Decode and verify JSON Web Tokens",
		Long: fmt.Sprintf(`Decode a JSON Web Token: show its header and payload, and when it was
issued, becomes valid and expires.

The token is the argument, or stdin when there is none or it is "-". Prefer
stdin, since arguments end up in shell history. A "Bearer " prefix is
ignored. Encrypted tokens (JWE) cannot be decoded.

Without --key the signature is NOT checked: anyone can make a token with
any content. --key verifies it with a file holding a PEM public key or
certificate (RS, PS, ES and EdDSA tokens) or the shared secret (HS tokens;
one trailing newline is ignored). A PEM key is never used as an HS secret.
Supported algorithms:

%s

The command exits with code 1 when a --key is given and the signature does
not match, or the token is expired or not yet valid (exp and nbf, with
--leeway). Without --key, an expired token is reported but the exit code
is 0.`, wrapList(jwt.Algorithms, "  ", 76)),
		Example: a.examples(
			"data jwt eyJhbGciOi...",
			"data jwt < token.txt",
			"data jwt --key public.pem < token.txt",
			"data jwt --key secret.txt --leeway 30s < token.txt",
			"data jwt --json < token.txt | jq .payload.sub",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if skew < 0 {
				return clierr.Usage("--leeway cannot be negative")
			}
			raw, err := a.readInput(args, true)
			if err != nil {
				return err
			}
			tok, err := jwt.Parse(string(raw))
			if err != nil {
				return clierr.Usage("invalid token: %s", err)
			}
			now := a.env.Now()
			res := jwtResult{Header: tok.Header, Payload: tok.Payload, Algorithm: tok.Alg, Validity: tok.Validity(now, skew)}
			for claim, dst := range map[string]**jwtTime{"iat": &res.IssuedAt, "nbf": &res.NotBefore, "exp": &res.ExpiresAt} {
				if t, ok := tok.Time(claim); ok {
					*dst = &jwtTime{Time: t, Relative: timestamp.Relative(t, now)}
				}
			}
			if keyFile != "" {
				key, err := os.ReadFile(keyFile)
				if err != nil {
					return fileError(err)
				}
				key = bytes.TrimSuffix(bytes.TrimSuffix(key, []byte("\n")), []byte("\r"))
				ok := true
				if err := tok.Verify(key); err != nil {
					ok, res.VerifyError = false, err.Error()
				}
				res.Verified = &ok
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeJWT(w, res) }); err != nil {
				return err
			}
			switch {
			case res.Verified == nil:
				return nil
			case !*res.Verified:
				return fmt.Errorf("signature check failed: %s", res.VerifyError)
			case res.Validity == jwt.Expired:
				return fmt.Errorf("the token expired %s", res.ExpiresAt.Relative)
			case res.Validity == jwt.NotYetValid:
				return fmt.Errorf("the token is not valid until %s", res.NotBefore.Time.Format(time.RFC3339))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&keyFile, "key", "", "verify the signature with this PEM public key, certificate or secret file")
	f.DurationVar(&skew, "leeway", 0, "clock skew allowed when checking exp and nbf")
	return cmd
}

func (a *app) writeJWT(w io.Writer, res jwtResult) error {
	pretty := func(raw json.RawMessage) string {
		var b bytes.Buffer
		if json.Indent(&b, raw, "", "  ") != nil {
			return string(raw)
		}
		return b.String()
	}
	if _, err := fmt.Fprintf(w, "header\n%s\n\npayload\n%s\n\n", pretty(res.Header), pretty(res.Payload)); err != nil {
		return err
	}
	var rows []output.KV
	for _, t := range []struct {
		key string
		v   *jwtTime
	}{{"issued", res.IssuedAt}, {"valid from", res.NotBefore}, {"expires", res.ExpiresAt}} {
		if t.v != nil {
			rows = append(rows, output.KV{Key: t.key, Value: fmt.Sprintf("%s (%s)", t.v.Time.Format(time.RFC3339), t.v.Relative)})
		}
	}
	status := map[string]string{jwt.Valid: "valid", jwt.Expired: "EXPIRED", jwt.NotYetValid: "NOT YET VALID"}[res.Validity]
	rows = append(rows, output.KV{Key: "status", Value: status})
	sig := "NOT VERIFIED (use --key to check it)"
	if res.Verified != nil {
		sig = "verified (" + res.Algorithm + ")"
		if !*res.Verified {
			sig = "INVALID: " + res.VerifyError
		}
	}
	rows = append(rows, output.KV{Key: "signature", Value: sig})
	return a.printer.KeyValues(w, rows)
}
