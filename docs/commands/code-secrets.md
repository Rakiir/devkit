# code secrets

Find credentials committed to source files.

## Usage

```
devkit code secrets [path...] [flags]
```

Scans the given files and directories (default: the current directory) for
API tokens, private keys and hard-coded passwords. Findings are printed in
`file:line:column` form with the secret **masked**. The command exits with
code 1 when it finds anything, so it can guard a commit hook or a CI job.

## Examples

```sh
devkit code secrets
devkit code secrets src config
devkit code secrets --no-ignore        # also scan .gitignored files such as .env
devkit code secrets --json | jq '.findings[].path'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--exclude` | | Glob patterns matched against file and directory names |
| `--no-ignore` | off | Also scan files that `.gitignore` excludes |

Files are selected as in [code stats](code-stats.md): inside a Git
repository, what Git would commit (so a `.gitignore`d `.env` is not
reported); elsewhere, a walk that skips `node_modules` and virtual
environments. Binary files, lock files and files over 10 MiB are not
scanned.

## Rules

| Rule | Finds |
| --- | --- |
| `private-key` | `-----BEGIN ... PRIVATE KEY-----` blocks |
| `aws-access-key-id` | `AKIA...`, `ASIA...` key IDs |
| `aws-secret-access-key` | 40-character secrets next to `aws` and `secret` |
| `github-token` | `ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_` and `github_pat_` tokens |
| `gitlab-token` | `glpat-` tokens |
| `slack-token`, `slack-webhook` | `xoxb-`-style tokens and `hooks.slack.com` URLs |
| `stripe-key` | `sk_live_` and `rk_live_` keys |
| `google-api-key` | `AIza...` keys |
| `anthropic-api-key`, `openai-api-key` | `sk-ant-...` and `sk-proj-...` style keys |
| `npm-token`, `sendgrid-key` | `npm_...` and `SG....` tokens |
| `jwt` | JSON Web Tokens (`eyJ...`) |
| `url-password` | `scheme://user:password@host` |
| `generic-secret` | A quoted value of 8+ characters assigned to a name containing `password`, `secret`, `token`, `api_key`, `access_key`, `private_key`, `client_secret` or `credential`, and `NAME=value` lines in `.env`-style files |

The generic rules skip values that look like placeholders or lookups
(`changeme`, `your-token-here`, `<password>`, `${TOKEN}`,
`os.environ[...]`, anything containing `example`, `test` or `dummy`) and
low-entropy values such as `aaaaaaaa`.

## Accepting a finding

Put `devkit:allow` in a comment on the line:

```python
TEST_KEY = "AKIA..."  # devkit:allow
```

`gitleaks:allow` and `pragma: allowlist secret` work too, so existing
annotations are honored.

## Output

```
deploy.sh:4:11: github-token: GitHub token (ghp_************)
config/settings.py:12:12: generic-secret: hard-coded credential (************)
error: 2 possible secrets found in 214 scanned files
```

Only a public prefix such as `ghp_` (never more than half the value) is
shown; the secret itself is never printed, in human or JSON output.

With `--json`:

```json
{
  "findings": [
    {"path": "deploy.sh", "line": 4, "column": 11, "rule": "github-token", "description": "GitHub token", "match": "ghp_************"}
  ],
  "files_scanned": 214,
  "skipped": 0
}
```

## Limitations

The check is heuristic: it can miss secrets in unusual formats and flag
harmless strings. It looks at files as they are now, not at Git history; a
secret that was committed and later removed is still in the history and
must be rotated.

## Exit codes

| Code | When |
| --- | --- |
| 0 | No secrets found |
| 1 | Possible secrets found, or a path does not exist |
| 2 | A bad `--exclude` pattern |
