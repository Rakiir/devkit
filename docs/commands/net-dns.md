# net dns

Look up DNS records.

## Usage

```
devkit net dns <name | ip> [flags]
```

Looks up the `A`, `AAAA`, `CNAME`, `MX`, `TXT` and `NS` records of a name.
`--type` picks others among `A`, `AAAA`, `CNAME`, `MX`, `TXT`, `NS`, `SRV`
and `PTR` (`any` asks for all of them). An IP address is looked up in
reverse (`PTR`). SRV names are given in full, such as
`_sip._tcp.example.com`.

Queries go to the system resolver, which may answer from the hosts file or a
local cache, or to `--server`. A `CNAME` is only shown when the name is an
alias. Record TTLs are not available and not shown.

## Examples

```sh
devkit net dns example.com
devkit net dns example.com --type mx,txt
devkit net dns example.com --server 1.1.1.1
devkit net dns _sip._tcp.example.com -t srv
devkit net dns 8.8.8.8                 # reverse lookup
devkit net dns example.com -t a -q     # addresses only
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-t, --type` | `A,AAAA,CNAME,MX,TXT,NS` | Record types, comma-separated, or `any` |
| `--server` | system resolver | DNS server to ask: an address or name, port 53 unless given (`10.0.0.2:5353`) |
| `--timeout` | `5s` | Time limit for each query |

## Output

```
A      93.184.215.14
AAAA   2606:2800:21f:cb07:6820:80da:af6b:8b2c
MX     0 .
TXT    "v=spf1 -all"
NS     a.iana-servers.net
```

MX records show the preference, SRV records show priority, weight and port.
With `--quiet`, only the values are printed. A type whose query fails is
reported as a warning on stderr.

With `--json`:

```json
{
  "name": "example.com",
  "records": [
    { "type": "A", "value": "93.184.215.14" },
    { "type": "MX", "value": "mail.example.com", "priority": 10 }
  ],
  "failures": [],
  "not_found": false
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | At least one record was found |
| 1 | The name does not exist, or has none of the asked types |
| 2 | Invalid name, type or server |
| 3 | Queries failed (timeout, unreachable or failing server) and nothing was found |
