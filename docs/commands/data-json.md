# data json

Format and validate JSON.

## Usage

```
devkit data json [file | -] [flags]
```

Reads the file, or stdin when no file or `-` is given, and pretty-prints it
with two-space indentation. Key order and number formatting are kept unless
`--sort-keys` is given (numbers are kept exactly even then).

Input may hold several JSON values, such as newline-delimited JSON (NDJSON);
each is formatted in turn and followed by a newline. With `--compact` this
turns pretty-printed values back into NDJSON.

Invalid JSON is reported with its line and column:

```
error: config.json: invalid JSON at line 3, column 1: invalid character '}' looking for beginning of object key string
```

## Examples

```sh
devkit data json package.json
curl -s https://api.example.com/items | devkit data json
devkit data json --compact --sort-keys data.json > data.min.json
devkit data json --indent 4 data.json
devkit data json --check config.json && echo ok
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--indent` | `2` | Spaces per level, 0 to 16 |
| `--tab` | off | Indent with tabs |
| `-c, --compact` | off | Remove all whitespace; one value per line. Cannot be combined with `--indent` or `--tab` |
| `-s, --sort-keys` | off | Sort object keys |
| `--check` | off | Only validate |

## Output

The formatted JSON. Because it already is JSON, `--json` does not change it.
Unlike other commands, the output can hold several JSON documents when the
input does.

With `--check`, `valid JSON` is printed (nothing with `--quiet`), or with
`--json`:

```json
{
  "valid": true,
  "values": 1
}
```

`values` is the number of top-level JSON values. Invalid input is an error,
not a result: nothing is written to stdout.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Valid JSON |
| 1 | Invalid or empty JSON, or the file cannot be read |
| 2 | Invalid flags, or more than one file |
