# data jwt

Decode a JSON Web Token, and verify its signature.

## Usage

```
devkit data jwt [token | -] [flags]
```

Shows the token's header and payload, and when it was issued (`iat`),
becomes valid (`nbf`) and expires (`exp`), with relative times. The token is
the argument, or stdin when there is none or it is `-`. Prefer stdin (a
file or a pipe): arguments are saved in shell history. A `Bearer ` prefix,
as copied from an `Authorization` header, is ignored.

**Without `--key` the signature is not checked.** Anyone can create a token
with any content, so do not trust a decoded token until it is verified.

`--key` names a file holding:

- a PEM public key (`PUBLIC KEY` or `RSA PUBLIC KEY`) or certificate, for
  `RS256/384/512`, `PS256/384/512`, `ES256/384/512` and `EdDSA` tokens;
- the shared secret, for `HS256/384/512` tokens (one trailing newline is
  ignored).

A PEM key is never used as an HMAC secret, which blocks the classic
"algorithm confusion" attack, and private keys are refused. Tokens with
`alg: none` never verify. Encrypted tokens (JWE, five parts) cannot be
decoded.

## Examples

```sh
devkit data jwt < token.txt
pbpaste | devkit data jwt
devkit data jwt --key public.pem < token.txt
devkit data jwt --key secret.txt --leeway 30s < token.txt
devkit data jwt --json < token.txt | jq -r .payload.sub
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--key` | | Verify with this PEM public key, certificate or secret file |
| `--leeway` | `0s` | Clock skew allowed when checking `exp` and `nbf` |

## Output

```
header
{
  "alg": "HS256",
  "typ": "JWT"
}

payload
{
  "sub": "42",
  "iat": 1699990000,
  "exp": 1700003600
}

issued     2023-11-14T19:26:40Z (2 hours ago)
expires    2023-11-14T23:13:20Z (in 1 hour)
status     valid
signature  NOT VERIFIED (use --key to check it)
```

With `--json`:

```json
{
  "header": { "alg": "HS256", "typ": "JWT" },
  "payload": { "sub": "42", "iat": 1699990000, "exp": 1700003600 },
  "algorithm": "HS256",
  "issued_at": { "time": "2023-11-14T19:26:40Z", "relative": "2 hours ago" },
  "not_before": null,
  "expires_at": { "time": "2023-11-14T23:13:20Z", "relative": "in 1 hour" },
  "validity": "valid",
  "verified": null
}
```

`validity` is `valid`, `expired` or `not_yet_valid`. `verified` is `null`
without `--key`; when it is `false`, `verify_error` says why.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Decoded; with `--key`, also verified and currently valid |
| 1 | With `--key`: bad signature, wrong key type, expired or not yet valid. Also an unreadable key file |
| 2 | The input is not a JWT, or stdin is a terminal with no token given |

Without `--key`, an expired token still exits with code 0.
