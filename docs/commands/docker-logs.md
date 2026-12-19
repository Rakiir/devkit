# docker logs

Show or follow a container's logs.

## Usage

```
devkit docker logs [container] [flags]
```

Shows the last lines of a container's logs, optionally following new
output and filtering lines. The container is chosen as in
[docker shell](docker-shell.md), except that stopped containers count too.

## Examples

```sh
devkit docker logs web
devkit docker logs web -f --tail 0             # only new lines
devkit docker logs api --since 15m --grep 'error|panic' -i
devkit docker logs worker --json | jq -r 'select(.stream == "stderr") | .line'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-n, --tail` | 100 | Lines from the end, or `all` |
| `-f, --follow` | off | Keep printing new lines (Ctrl+C to stop) |
| `--since` | | Only lines since a time: `10m`, `2h`, or a date such as `2026-12-18T10:00` |
| `-t, --timestamps` | off | Prefix each line with its time |
| `--grep` | | Only lines matching a regular expression ([Go syntax](https://pkg.go.dev/regexp/syntax)) |
| `-i, --ignore-case` | off | Make `--grep` ignore case |

## Output

The container's stdout goes to stdout and its stderr to stderr, so
`2>/dev/null` hides its error output. With `--json`, both go to stdout as
one JSON object per line:

```
{"stream":"stdout","line":"listening on :8080"}
{"stream":"stderr","line":"warning: cache is cold"}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | `docker logs` failed, or the list was canceled |
| 2 | A bad `--grep` or `--tail`, or no or several matching containers outside a terminal |
| 3 | `docker` is not installed or the daemon cannot be reached |
