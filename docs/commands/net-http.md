# net http

Send one HTTP request and report the status, timings, redirects and TLS
certificate.

## Usage

```
devkit net http <url> [flags]
```

A URL without a scheme gets `https://`, except `localhost`, `*.localhost` and
loopback addresses, which get `http://`. Redirects are followed, up to 10,
unless `--no-follow` is given. When a redirect goes to another host or
scheme, `Authorization`, `Cookie` and `Proxy-Authorization` are dropped.

## Examples

```sh
devkit net http example.com
devkit net http localhost:3000/health --expect 200
devkit net http https://api.example.com/items -H 'Accept: application/json' --body | jq .
devkit net http https://api.example.com/items -X POST -H 'Content-Type: application/json' -d '{"name":"x"}'
devkit net http https://api.example.com/upload -d @payload.json
echo '{"a":1}' | devkit net http https://api.example.com/items -d -
devkit net http example.com -i --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-X, --method` | `GET`, or `POST` with `--data` | HTTP method |
| `-H, --header` | | Request header `Name: value`; repeatable. `Host: name` sets the Host header |
| `-d, --data` | | Request body: a string, `@file`, or `-` for stdin |
| `--timeout` | `10s` | Limit for the whole exchange, redirects included |
| `--expect` | `2xx,3xx` | Status codes that count as success: codes (`200`) or classes (`2xx`), comma-separated |
| `--no-follow` | off | Report the first response instead of following redirects |
| `-i, --include` | off | Show response headers |
| `--body` | off | Write the response body to stdout; the summary moves to stderr |
| `--insecure` | off | Skip TLS certificate verification (a warning is printed) |

`HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` are honored.

## Output

```
200 OK  HTTP/2.0  1.2 KiB  in 184 ms
  dns 12 ms · connect 31 ms · tls 58 ms · first byte 176 ms
  tls 1.3, certificate for example.com expires 2027-03-02 (74 days)
  redirected: http://example.com/ (301) → https://example.com/
```

Timings are for the final request; a phase that did not happen (such as DNS
for an IP address, or TLS for plain HTTP) is left out. `first byte` is
measured from the start of that request.

With `--json`:

```json
{
  "url": "https://example.com/",
  "method": "GET",
  "status": 200,
  "status_text": "OK",
  "protocol": "HTTP/2.0",
  "ok": true,
  "expect": "2xx,3xx",
  "timings_ms": {"dns": 12.1, "connect": 31.4, "tls": 58.2, "first_byte": 176.3, "total": 184.0},
  "redirects": [{"url": "http://example.com/", "status": 301}],
  "body_bytes": 1256,
  "tls": {"version": "1.3", "cipher": "TLS_AES_128_GCM_SHA256", "subject": "example.com",
          "issuer": "Example CA", "expires": "2027-03-02T00:00:00Z", "days_left": 74}
}
```

`headers` (lowercase names) appears with `--include`. With `--body`, `body`
holds the text, or Base64 with `"body_encoding": "base64"` when it is not
valid UTF-8. A kept body is cut at 10 MiB and flagged with
`"body_truncated": true`. `tls` is `null` for plain HTTP.

## Secrets

Credentials are never printed:

- `Set-Cookie` values appear as `name=[redacted]`; `Authorization`,
  `Proxy-Authorization`, `Cookie`, `X-Api-Key`, `X-Auth-Token` and
  `X-Amz-Security-Token` appear as `[redacted]`.
- User info (`https://user:pass@host`) is removed from every URL shown, and
  query parameters whose names look secret (`token`, `key`, `secret`,
  `password`, `signature`, `auth`, `session` and similar) show `redacted`.
- Request headers are never echoed.

## Exit codes

| Code | When |
| --- | --- |
| 0 | A response arrived and its status matches `--expect` |
| 1 | A response arrived with another status, or its body could not be read |
| 2 | Invalid URL, header, method, `--expect` or `--timeout` |
| 3 | No response: DNS failure, refused connection, timeout, TLS failure or a redirect loop |
