# data yaml

Format and validate YAML, convert YAML to JSON, or JSON to YAML.

## Usage

```
devkit data yaml [file | -] [flags]
```

Alias: `data yml`.

Reads a file, or stdin when no file or `-` is given. Every document of a
multi-document stream (separated by `---`) is processed. Invalid YAML is
reported with its line, and the command exits with code 1.

**Formatting** re-indents the input and keeps comments, key order, anchors
and aliases, and the style of each value: quoted strings stay quoted, flow
lists such as `[a, b]` stay on one line, block strings (`|`, `>`) are kept.

**JSON to YAML**: JSON is valid YAML, so giving a JSON file converts it.
JSON input (starting with `{` or `[`) becomes block-style YAML, with quotes
only where a reader would otherwise see another type (`"yes"`, `"007"`,
`"true"` stay quoted).

**YAML to JSON** (`--to-json`) writes one JSON value per document, keeping
key order. Anchors, aliases and merge keys (`<<: *base`) are expanded. Dates
become RFC 3339 strings. Values JSON cannot hold, such as `.nan`, `.inf` or
a list used as a key, are errors.

## Examples

```sh
devkit data yaml config.yaml
devkit data yaml docker-compose.yml --indent 4
devkit data yaml config.yaml --to-json
devkit data yaml package.json > package.yaml
devkit data yaml --check .github/workflows/ci.yml
kubectl get pod web -o yaml | devkit data yaml --to-json --sort-keys
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--indent` | `2` | Spaces per level (YAML output) |
| `--to-json` | off | Convert to JSON |
| `-c, --compact` | off | With `--to-json`, one line per document |
| `-s, --sort-keys` | off | Sort mapping keys |
| `--check` | off | Only validate; print the verdict |

## Output

The formatted YAML or the JSON, on stdout. Because the output is already
structured, `--json` only changes `--check`:

```json
{
  "valid": true,
  "documents": 2
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | Invalid YAML, a value JSON cannot hold, or the file cannot be read |
| 2 | Invalid flags, or stdin is a terminal with no file given |
