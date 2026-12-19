# net ip

Show the machine's IP addresses, and optionally its public address.

## Usage

```
devkit net ip [flags]
```

Lists the addresses of the network interfaces with their prefix length and
scope: `private` (RFC 1918, unique local IPv6 and carrier-grade NAT),
`global`, `link-local` or `loopback`. The address the system uses for
outgoing traffic by default is marked `primary`; it is found by asking the
operating system for a route, without sending anything.

Loopback and inactive interfaces are hidden unless `--all` is given.

Nothing goes over the network unless `--public` is given. It asks
`https://checkip.amazonaws.com`, then `https://api.ipify.org` if that fails,
for the address the internet sees.

## Examples

```sh
devkit net ip
devkit net ip --all              # include loopback and inactive interfaces
devkit net ip --public           # also the public address
devkit net ip -4 -q              # IPv4 addresses only, one per line
devkit net ip --public -q        # just the public address
devkit net ip --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | off | Include loopback and inactive interfaces |
| `--public` | off | Ask a web service for the public address |
| `-4, --ipv4` | off | Only IPv4 addresses |
| `-6, --ipv6` | off | Only IPv6 addresses |
| `--timeout` | `5s` | Time limit for `--public` |

## Output

```
INTERFACE  ADDRESS              SCOPE
eth0       192.168.1.20/24      private  primary
eth0       fe80::1c2b:3aff:fe4d/64  link-local

public  203.0.113.9
```

With `--quiet`, only addresses are printed, one per line; with `--public`,
only the public address.

With `--json`:

```json
{
  "addresses": [
    {
      "interface": "eth0",
      "address": "192.168.1.20",
      "prefix": 24,
      "family": "ipv4",
      "scope": "private",
      "up": true,
      "mac": "aa:bb:cc:dd:ee:ff",
      "primary": true
    }
  ],
  "public": "203.0.113.9",
  "public_service": "https://checkip.amazonaws.com"
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 2 | Invalid flags (such as `-4` with `-6`) |
| 3 | The interfaces cannot be listed, or no public IP service answered |

## Platform notes

Works the same on Linux, macOS and Windows. On Windows, interface names are
the adapter names (such as `Ethernet`).
