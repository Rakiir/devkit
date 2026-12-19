# net ping

Measure the time it takes to open a TCP connection to a host.

## Usage

```
devkit net ping <host[:port] | url> [flags]
```

This is ping over TCP: it needs no administrator rights, passes firewalls
that block ICMP, and also tells you whether the port is open. Each
connection is closed as soon as it opens; nothing is sent over it.

The port comes from the target (`db.internal:5432`), from a URL's scheme
(`https://…` is 443, `http://…` 80, `ssh://…` 22, `postgres://…` 5432), or
from `--port` (default 443). The name is resolved once, before the first
probe, preferring IPv4.

## Examples

```sh
devkit net ping example.com
devkit net ping localhost:5432 -c 10
devkit net ping https://api.example.com --interval 200ms
devkit net ping example.com -c 0     # until Ctrl-C
devkit net ping example.com --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-p, --port` | `443` | Port, when the target names none |
| `-c, --count` | `4` | Number of probes; `0` probes until interrupted |
| `-i, --interval` | `1s` | Time between the start of two probes |
| `--timeout` | `2s` | Time limit for each connection, and for resolving the name |

## Output

```
TCP ping example.com (93.184.215.14) port 443
connected to 93.184.215.14:443: seq=1 time=11.82 ms
connected to 93.184.215.14:443: seq=2 time=12.04 ms
no connection to 93.184.215.14:443: seq=3 timed out
3 sent, 2 connected, 33.33% loss; min/avg/max/stddev = 11.82/11.93/12.04/0.11 ms
```

With `--quiet`, only the statistics line is printed.

With `--json`, the probes and statistics are printed once at the end:

```json
{
  "host": "example.com",
  "address": "93.184.215.14",
  "port": 443,
  "probes": [{ "seq": 1, "ok": true, "rtt_ms": 11.82 }],
  "sent": 1,
  "received": 1,
  "loss_pct": 0,
  "min_ms": 11.82,
  "avg_ms": 11.82,
  "max_ms": 11.82,
  "stddev_ms": 0
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | At least one probe connected |
| 1 | No probe connected (port closed, filtered or host down) |
| 2 | Invalid target or flags |
| 3 | The name cannot be resolved |

## Platform notes

The time measured includes the TCP handshake only, so it is close to, but
usually slightly above, an ICMP round trip.
