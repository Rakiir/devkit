package cli

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/data/codec"
	"github.com/Rakiir/devkit/internal/data/jsonfmt"
	"github.com/Rakiir/devkit/internal/data/timestamp"
	"github.com/Rakiir/devkit/internal/data/uuid"
	"github.com/Rakiir/devkit/internal/output"
)

func (a *app) dataCommand() *cobra.Command {
	cmd := groupCommand("data", "Generate, convert and format data")
	cmd.Example = a.examples(
		"data uuid",
		"data timestamp 1700000000",
		"data json config.json",
		"data yaml config.yaml --to-json",
		"data xml pom.xml",
		"data base64 hello",
		`data url "a b&c"`,
		"data jwt < token.txt",
	)
	cmd.AddCommand(
		a.dataUUIDCommand(),
		a.dataTimestampCommand(),
		a.dataJSONCommand(),
		a.dataYAMLCommand(),
		a.dataXMLCommand(),
		a.dataJWTCommand(),
		a.dataBase64Command(),
		a.dataURLCommand(),
	)
	return cmd
}

// --- data uuid ---

const maxUUIDCount = 100_000

type uuidResult struct {
	Version int      `json:"version"`
	UUIDs   []string `json:"uuids"`
}

func (a *app) dataUUIDCommand() *cobra.Command {
	var (
		count     int
		v7        bool
		upper     bool
		noHyphens bool
	)
	cmd := &cobra.Command{
		Use:   "uuid",
		Short: "Generate UUIDs",
		Long: fmt.Sprintf(`Generate random UUIDs.

Version 4 (random) is the default. Version 7 (--v7) starts with a Unix
millisecond timestamp, so the UUIDs sort by creation time; UUIDs from one run
are strictly increasing. Randomness comes from the operating system's
cryptographic generator. At most %d UUIDs can be made at once.`, maxUUIDCount),
		Example: a.examples("data uuid", "data uuid -n 5", "data uuid --v7", "data uuid --upper --no-hyphens"),
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if count < 1 || count > maxUUIDCount {
				return clierr.Usage("--count must be between 1 and %d", maxUUIDCount)
			}
			version := uuid.V4
			if v7 {
				version = uuid.V7
			}
			gen := &uuid.Generator{Rand: rand.Reader, Now: a.env.Now}
			res := uuidResult{Version: int(version), UUIDs: make([]string, count)}
			for i := range res.UUIDs {
				u, err := gen.New(version)
				if err != nil {
					return clierr.Environment(err, "cannot generate UUID")
				}
				res.UUIDs[i] = u.Format(upper, !noHyphens)
			}
			return a.printer.Result(res, func(w io.Writer) error {
				return writeLines(w, res.UUIDs)
			})
		},
	}
	f := cmd.Flags()
	f.IntVarP(&count, "count", "n", 1, "number of UUIDs to generate")
	f.BoolVar(&v7, "v7", false, "generate time-ordered version 7 UUIDs")
	f.BoolVarP(&upper, "upper", "u", false, "use uppercase hexadecimal")
	f.BoolVar(&noHyphens, "no-hyphens", false, "omit hyphens (32 characters)")
	return cmd
}

// --- data timestamp ---

type timestampResult struct {
	Input     string `json:"input"`
	InputUnit string `json:"input_unit,omitempty"`
	timestamp.Info
}

func (a *app) dataTimestampCommand() *cobra.Command {
	var unitFlag, tzFlag string
	cmd := &cobra.Command{
		Use:   "timestamp [value | -]",
		Short: "Convert between Unix timestamps and dates",
		Long: `Convert between Unix timestamps and dates.

Give a Unix timestamp to see it as a date, or a date to see it as a Unix
timestamp. With no value, the current time is shown. Use "-" to read the
value from stdin.

The unit of a number is detected from its size (seconds, milliseconds,
microseconds or nanoseconds); set --unit to override it. Dates are accepted
in RFC 3339 and other common layouts, such as "2026-01-02", "2026-01-02
15:04:05" and RFC 1123. Dates without a time zone are read in --tz.

With --quiet only one value is printed: a date in RFC 3339 for a numeric
input, otherwise the Unix timestamp in --unit (seconds by default).`,
		Example: a.examples(
			"data timestamp",
			"data timestamp 1700000000",
			"data timestamp 1700000000123 --tz UTC",
			"data timestamp 2026-01-02T15:04:05Z",
			`data timestamp "2026-01-02 09:00" --tz America/New_York -q`,
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			unit, err := timestamp.ParseUnit(unitFlag)
			if err != nil {
				return clierr.Usage("--unit: %s", err)
			}
			loc, err := timestamp.LoadLocation(tzFlag)
			if err != nil {
				return clierr.Usage("--tz: %s", err)
			}
			raw := ""
			if len(args) == 1 {
				b, err := a.readInput(args, true)
				if err != nil {
					return err
				}
				raw = string(b)
			}
			now := a.env.Now()
			in, err := timestamp.Parse(raw, unit, loc, now)
			if err != nil {
				return clierr.Usage("%s", err)
			}
			res := timestampResult{Input: raw, InputUnit: string(in.Unit), Info: timestamp.Describe(in.Time, loc, now)}
			return a.printer.Result(res, func(w io.Writer) error {
				if a.printer.Quiet() {
					if in.Numeric {
						_, err := fmt.Fprintln(w, res.Local)
						return err
					}
					_, err := fmt.Fprintln(w, timestamp.InUnit(in.Time, unit))
					return err
				}
				rows := []output.KV{
					{Key: "unix", Value: fmt.Sprint(res.Unix)},
					{Key: "unix ms", Value: fmt.Sprint(res.UnixMilli)},
					{Key: "utc", Value: res.UTC},
					{Key: "local", Value: fmt.Sprintf("%s (%s)", res.Local, res.Timezone)},
					{Key: "relative", Value: res.Relative},
				}
				if in.Numeric {
					rows = append(rows, output.KV{Key: "input unit", Value: res.InputUnit})
				}
				return a.printer.KeyValues(w, rows)
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&unitFlag, "unit", "auto", "unit of numeric input and --quiet output: auto, s, ms, us or ns")
	f.StringVar(&tzFlag, "tz", "local", `time zone for display and for dates without one ("local", "UTC", "Europe/Paris", ...)`)
	return cmd
}

// --- data json ---

type jsonCheckResult struct {
	Valid  bool `json:"valid"`
	Values int  `json:"values"`
}

func (a *app) dataJSONCommand() *cobra.Command {
	var (
		indent   int
		tab      bool
		compact  bool
		sortKeys bool
		check    bool
	)
	cmd := &cobra.Command{
		Use:   "json [file | -]",
		Short: "Format and validate JSON",
		Long: `Format and validate JSON.

Reads a file, or stdin when no file or "-" is given, and pretty-prints it
with two-space indentation. Input may hold several JSON values, such as
newline-delimited JSON; each is formatted in turn. Invalid JSON is reported
with its line and column, and the command exits with code 1.

The output is JSON, so --json does not change it, except with --check, which
prints {"valid": true, "values": N}.`,
		Example: a.examples(
			"data json package.json",
			"data json --compact --sort-keys data.json",
			"data json --check config.json",
		) + "\n  curl -s https://api.example.com/items | " + a.name + " data json",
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
				n, err := jsonfmt.Validate(data)
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				res := jsonCheckResult{Valid: true, Values: n}
				return a.printer.Result(res, func(w io.Writer) error {
					if a.printer.Quiet() {
						return nil
					}
					_, err := fmt.Fprintln(w, "valid JSON")
					return err
				})
			}
			opts := jsonfmt.Options{Compact: compact, SortKeys: sortKeys, Indent: strings.Repeat(" ", indent)}
			if tab {
				opts.Indent = "\t"
			}
			out, err := jsonfmt.Format(data, opts)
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
	f.BoolVarP(&compact, "compact", "c", false, "remove all whitespace (one value per line)")
	f.BoolVarP(&sortKeys, "sort-keys", "s", false, "sort object keys")
	f.BoolVar(&check, "check", false, "only validate; print nothing but the verdict")
	return cmd
}

// --- data base64 ---

type codecResult struct {
	Mode   string `json:"mode"`
	Result string `json:"result"`
}

func (a *app) dataBase64Command() *cobra.Command {
	var (
		decode bool
		file   string
		opts   codec.Base64Options
	)
	cmd := &cobra.Command{
		Use:   "base64 [value | -]",
		Short: "Encode or decode Base64",
		Long: `Encode or decode Base64.

The input is the argument, the file given with --file, or stdin. Stdin and
files are encoded byte for byte, so "echo hi" includes its newline; pass the
value as an argument or use printf to avoid that.

Decoding ignores whitespace and line breaks, accepts missing padding, and
detects the URL-safe alphabet by itself. Decoded bytes are written exactly,
with no newline added. With --json, decoded data must be UTF-8 text.`,
		Example: a.examples(
			"data base64 hello",
			"data base64 -d aGVsbG8=",
			"data base64 --file logo.png",
			"data base64 --url --no-padding 'any?data'",
			"data base64 -d < encoded.txt > decoded.bin",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if file != "" && len(args) > 0 {
				return clierr.Usage("give either a value or --file, not both")
			}
			var (
				data []byte
				err  error
			)
			if file != "" {
				_, data, err = a.readFileOrStdin([]string{file})
			} else {
				data, err = a.readInput(args, false)
			}
			if err != nil {
				return err
			}
			if !decode {
				res := codecResult{Mode: "encode", Result: codec.EncodeBase64(data, opts)}
				return a.printer.Result(res, func(w io.Writer) error {
					_, err := fmt.Fprintln(w, res.Result)
					return err
				})
			}
			out, err := codec.DecodeBase64(string(data))
			if err != nil {
				return err
			}
			if a.printer.JSON() && !utf8.Valid(out) {
				return fmt.Errorf("decoded data is binary, not UTF-8 text, so it cannot be shown as JSON; run without --json")
			}
			res := codecResult{Mode: "decode", Result: string(out)}
			return a.printer.Result(res, func(io.Writer) error {
				_, err := a.printer.RawStdout().Write(out)
				return err
			})
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&decode, "decode", "d", false, "decode instead of encode")
	f.StringVarP(&file, "file", "f", "", "read input from this file")
	f.BoolVar(&opts.URL, "url", false, "encode with the URL-safe alphabet (- and _)")
	f.BoolVar(&opts.NoPad, "no-padding", false, "encode without = padding")
	return cmd
}

// --- data url ---

func (a *app) dataURLCommand() *cobra.Command {
	var (
		decode bool
		mode   string
	)
	cmd := &cobra.Command{
		Use:   "url [value | -]",
		Short: "Encode or decode URL percent-encoding",
		Long: `Encode or decode URL percent-encoding.

The input is the argument, or stdin when no argument or "-" is given; one
trailing newline is removed from stdin.

Modes:
  component  escape everything but letters, digits and "-._~"; spaces
             become %20 (default; safe anywhere in a URL)
  form       like component, but spaces become "+" and "+" decodes to a
             space (HTML forms, application/x-www-form-urlencoded)
  path       escape one path segment; "&", "=", "+", "@" and ":" are kept`,
		Example: a.examples(
			`data url "name=Jane Doe&x=1"`,
			"data url -d 'caf%C3%A9%20au%20lait'",
			"data url --mode form 'a b'",
			"data url -d --mode form 'q=a+b'",
		),
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			m, err := codec.ParseURLMode(mode)
			if err != nil {
				return clierr.Usage("--mode: %s", err)
			}
			data, err := a.readInput(args, true)
			if err != nil {
				return err
			}
			res := codecResult{Mode: "encode", Result: codec.EncodeURL(string(data), m)}
			if decode {
				res.Mode = "decode"
				if res.Result, err = codec.DecodeURL(string(data), m); err != nil {
					return err
				}
			}
			return a.printer.Result(res, func(io.Writer) error {
				_, err := fmt.Fprintln(a.printer.RawStdout(), res.Result)
				return err
			})
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&decode, "decode", "d", false, "decode instead of encode")
	f.StringVar(&mode, "mode", string(codec.Component), "encoding mode: component, form or path")
	return cmd
}

// --- helpers ---

// readFileOrStdin reads the file named by args[0], or stdin when args is
// empty or "-". It returns a name for error messages.
func (a *app) readFileOrStdin(args []string) (string, []byte, error) {
	if len(args) == 0 || args[0] == "-" {
		data, err := a.readInput(nil, false)
		return "stdin", data, err
	}
	path := args[0]
	data, err := os.ReadFile(path)
	if err != nil {
		return path, nil, fileError(err)
	}
	return path, data, nil
}

func writeLines(w io.Writer, lines []string) error {
	for _, l := range lines {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	return nil
}
