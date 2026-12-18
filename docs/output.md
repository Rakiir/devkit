# Output and logging

## Streams

- **stdout** carries results only, so it can be piped into other tools.
- **stderr** carries errors, warnings, informational notes and diagnostics.

## Human output

Short, aligned and easy to scan. Colors are used only for emphasis (error and
warning labels, keys) and are removed when:

- `--no-color` is given, or
- `DEVKIT_COLOR=never`, `NO_COLOR` is set, or `color: never` is in the config, or
- `color` is `auto` (the default) and the stream is not a terminal.

## JSON output

With `--json` (or `DEVKIT_OUTPUT=json` / `output: json`), every command writes
a single JSON document to stdout (the one exception is `data json`, whose
output is the formatted input and so holds one document per input value):

- always valid JSON, never colored
- `snake_case` field names that do not change between releases without a
  CHANGELOG entry
- no HTML escaping (`&`, `<` and `>` appear as-is)

Errors in JSON mode are written to stderr as:

```json
{
  "error": {
    "kind": "usage",
    "message": "unknown command \"bogus\" for \"devkit\"",
    "exit_code": 2
  }
}
```

`kind` is one of `general`, `usage`, `environment` or `config`.

## Verbosity

| Level | How to set | Effect |
| --- | --- | --- |
| quiet | `-q`, `--quiet` | Results and errors only. Warnings and notes are hidden. Some commands print a shorter result (for example `version -q` prints just the number). |
| normal | default | Results, errors, warnings and short notes. |
| verbose | `-v`, `--verbose` | Adds debug diagnostics on stderr. |

`--verbose` and `--quiet` cannot be used together (exit code 2).

Diagnostics use Go's `log/slog`: `key=value` text lines normally, and JSON
lines in JSON mode. Diagnostics never include environment variable values.
