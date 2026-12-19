# Exit codes

Every command uses the same exit codes.

| Code | Meaning | Examples |
| --- | --- | --- |
| 0 | Success | The command did what was asked. `--help` also exits 0. |
| 1 | General error | Input that fails to parse or validate (invalid JSON or Base64, a checksum mismatch), a file that cannot be read, an unexpected failure, an unreadable or invalid config file, an invalid `DEVKIT_*` value, an interrupted command (Ctrl+C). |
| 2 | Invalid arguments or usage | Unknown command or flag, wrong number of arguments, `--verbose` with `--quiet`, a flag value of the wrong type. |
| 3 | External dependency or environment failure | A required tool (such as `git` or `docker`) is missing or unreachable; a network lookup or connection failed (`net dns`, `net ping`, `net ssl`). |

Usage errors (code 2) are followed by a hint such as
`Run 'devkit version --help' for usage.` In JSON mode the error is written to
stderr as a JSON object that includes `exit_code`; see [output.md](output.md).

Commands that need additional codes document them in their own page under
[commands/](commands/). Commands that check something, such as
`file hash --verify`, `code secrets`, `code licenses --deny`, `net ssl` and
`data jwt --key`, exit with 1 when the check fails, so they can gate a
script or CI job. Commands that compare, such as `file diff` and
`env diff`, exit with 1 when there is a difference, as `diff` does.
