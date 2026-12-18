# net port

Identify the processes listening on local ports, and optionally stop them.

## Usage

```
devkit net port [port|range...] [flags]
```

With no arguments, every listening TCP socket is listed. Arguments are ports
(`3000`), ranges (`3000-3010`) or comma-separated lists of either. Named
single ports with no listener are reported as free. Nothing is changed unless
`--kill --yes` is given.

## Examples

```sh
devkit net port                         # everything listening over TCP
devkit net port 3000                    # who has port 3000?
devkit net port 8000-8100 --tcp --udp
devkit net port --all                   # established connections too
devkit net port 3000 --kill             # show what would be stopped
devkit net port 3000 --kill --yes       # stop it
devkit net port --json | jq '.ports[] | select(.process == "node")'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--tcp` | on when `--udp` is not given | Include TCP sockets |
| `--udp` | off | Include UDP sockets (bound but not connected counts as listening) |
| `--all` | off | Include sockets that are not listening, with a STATE column |
| `--kill` | off | Stop the processes that own the named ports. Needs at least one port |
| `-y, --yes` | off | With `--kill`, really stop them. Without it, `--kill` only shows what it would stop |
| `--dry-run` | off | With `--kill`, only show what would be stopped, even with `--yes` |
| `--force` | off | With `--kill`, send SIGKILL instead of SIGTERM (Linux and macOS) |

`--kill` and `--yes` cannot be set in the config file.

## Output

```
PORT  PROTO  ADDRESS    PID    PROCESS  USER
3000  tcp    127.0.0.1  41822  node     castle
5432  tcp    *          -      -        postgres
3001 is free
```

`*` means all addresses. `-` means the owner is hidden (see below). Full
command lines are never shown, because they often hold secrets.

With `--kill`, one line per process follows: `would stop 41822 (node)`,
`stopped 41822 (node)` or `could not stop ...` with the reason.

With `--json`:

```json
{
  "ports": [
    {"port": 3000, "protocol": "tcp", "address": "127.0.0.1", "state": "listen",
     "pid": 41822, "process": "node", "user": "castle"}
  ],
  "free": [3001],
  "incomplete": false,
  "kill": {
    "dry_run": true,
    "force": false,
    "processes": [{"pid": 41822, "process": "node", "ports": [3000], "status": "planned"}]
  }
}
```

`pid`, `process` and `user` are `null` when unknown. `incomplete` is true when
at least one owner is hidden. `kill` appears only with `--kill`; `status` is
`planned`, `stopped` or `failed` (with an `error` field).

## Platform notes

| Platform | How sockets are read | Without administrator rights |
| --- | --- | --- |
| Linux | `/proc/net/tcp*`, `/proc/net/udp*` and `/proc/<pid>/fd` | Sockets of other users are listed with their user but no PID |
| Windows | The system socket tables (`GetExtendedTcpTable`, `GetExtendedUdpTable`) | PIDs are always shown; some system process names are hidden |
| macOS | `lsof`, which is preinstalled | Sockets of other users are not listed by `lsof`; a named port that is in use anyway is shown with address `?` and a hidden owner |

Stopping a process: Linux and macOS send SIGTERM, so the program can shut
down cleanly (`--force` sends SIGKILL). Windows has no such signal for most
programs, so the process is terminated at once. PID 0, PID 1, the Windows
System process (PID 4) and DevKit itself are never stopped.

## Exit codes

| Code | When |
| --- | --- |
| 0 | The lookup ran, whether or not the ports are in use; every requested process was stopped |
| 1 | A process could not be stopped (no permission, already gone, or refused) |
| 2 | A port outside 1-65535, a bad range, `--kill` without a port, or `--yes`/`--force`/`--dry-run` without `--kill` |
| 3 | The socket table cannot be read, or `lsof` is missing on macOS |
