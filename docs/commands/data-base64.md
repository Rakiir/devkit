# data base64

Encode or decode Base64.

## Usage

```
devkit data base64 [value | -] [flags]
```

The input is the argument, the file given with `--file`, or stdin when there
is neither (or the argument is `-`). Stdin and files are used byte for byte:
`echo hi | devkit data base64` encodes the newline too (`aGkK`), just like
the `base64` tool. Pass the value as an argument, or use `printf`, to avoid
that.

Decoding is lenient: whitespace and line breaks are ignored, padding is
optional, and the URL-safe alphabet (`-` and `_`) is detected by itself.
Decoded bytes are written exactly as they are, with no newline added, so
binary data can be redirected to a file.

## Examples

```sh
devkit data base64 hello                    # aGVsbG8=
devkit data base64 -d aGVsbG8=              # hello
devkit data base64 --file logo.png > logo.b64
devkit data base64 -d < logo.b64 > logo.png
devkit data base64 --url --no-padding '<?>' # PD8-
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-d, --decode` | off | Decode instead of encode |
| `-f, --file` | | Read the input from a file |
| `--url` | off | Encode with the URL-safe alphabet |
| `--no-padding` | off | Encode without `=` padding |

`--url` and `--no-padding` only affect encoding.

## Output

Encoding prints the Base64 text and a newline. Decoding prints the raw bytes.

With `--json`:

```json
{
  "mode": "encode",
  "result": "aGVsbG8="
}
```

In JSON mode, decoded data must be valid UTF-8 text; binary data is an error.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | Invalid Base64, binary output with `--json`, or the file cannot be read |
| 2 | A value and `--file` were both given, or stdin is a terminal with no value |
