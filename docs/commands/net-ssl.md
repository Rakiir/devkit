# net ssl

Check a server's TLS certificate.

## Usage

```
devkit net ssl <host[:port] | url> [flags]
```

Connects to a TLS server and shows its certificate: subject, issuer, the
names it covers, validity dates and days left, key and signature algorithm,
plus the negotiated protocol, cipher and ALPN. The chain is verified against
the system's trusted roots for the host name (or `--servername`), as a
browser would; a certificate that fails verification is still described.

The port comes from the target, a URL's scheme, or `--port` (default 443).
Only direct TLS is supported, not STARTTLS (SMTP on port 587, for example).

## Examples

```sh
devkit net ssl example.com
devkit net ssl https://api.example.com:8443
devkit net ssl 10.0.0.5 --servername internal.example.com
devkit net ssl example.com --min-days 30      # fail if it expires within 30 days
devkit net ssl example.com --chain --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-p, --port` | `443` | Port, when the target names none |
| `--servername` | the target's host | Name sent in SNI and verified against the certificate |
| `--min-days` | `0` | Exit with code 1 when the certificate expires in fewer days |
| `--timeout` | `10s` | Time limit for connecting and the handshake |
| `--chain` | off | Show every certificate the server sent, with serials and fingerprints |

## Output

```
server    example.com:443 (93.184.215.14)
trusted   yes
protocol  TLS 1.3, TLS_AES_256_GCM_SHA384
alpn      h2
subject   www.example.org
issuer    DigiCert Global G2 TLS RSA SHA256 2020 CA1
names     www.example.org, example.com, example.net
valid     2026-01-15 to 2027-01-15 (27 days left)
key       RSA 2048, SHA256-RSA
```

`--verbose` adds the serial number and SHA-256 fingerprint.

With `--json`:

```json
{
  "address": "example.com:443",
  "server_name": "example.com",
  "remote_ip": "93.184.215.14",
  "protocol": "1.3",
  "cipher": "TLS_AES_256_GCM_SHA384",
  "alpn": "h2",
  "trusted": true,
  "chain": [
    {
      "subject": "www.example.org",
      "issuer": "DigiCert Global G2 TLS RSA SHA256 2020 CA1",
      "dns_names": ["www.example.org", "example.com"],
      "not_before": "2026-01-15T00:00:00Z",
      "not_after": "2027-01-15T23:59:59Z",
      "days_left": 27,
      "serial": "0A1B…",
      "key": "RSA 2048",
      "signature_algorithm": "SHA256-RSA",
      "sha256": "5E7F…",
      "is_ca": false
    }
  ],
  "expires": "2027-01-15T23:59:59Z",
  "days_left": 27,
  "ok": true,
  "min_days": 0
}
```

`verify_error` explains why `trusted` is false. Without `--chain`, `chain`
holds only the server's certificate.

## Exit codes

| Code | When |
| --- | --- |
| 0 | The certificate is trusted and has at least `--min-days` days left |
| 1 | Not trusted (expired, wrong name, unknown authority) or expiring too soon |
| 2 | Invalid target or flags |
| 3 | No TLS connection (name not resolved, refused, timeout, not a TLS server) |

## Platform notes

The trusted roots are the operating system's: the system certificate store
on Windows and macOS, the usual CA bundle files on Linux.
