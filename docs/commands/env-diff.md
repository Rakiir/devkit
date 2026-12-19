# env diff

Compare two `.env` files, or one file and the environment, without showing
any value.

## Usage

```
devkit env diff <file> [file] [flags]
```

Lists the variables that are only in one file and those whose values
differ, such as `.env` against `.env.example`, or staging against
production settings. **Values are never printed**; a difference only notes
when one side is empty, which is often the cause and reveals nothing.

With one file, its variables are compared with the current environment.
Variables that are only in the environment are left out, so the output
shows what the file sets that the environment lacks or sets differently.

`--keys-only` compares names alone, which suits a template whose values are
placeholders. Files are read with the same dotenv rules as
[`env check`](env-check.md) (quotes, `export`, comments); when a name
repeats, the last value counts. On Windows, names are compared without
regard to case.

## Examples

```sh
devkit env diff .env .env.example --keys-only
devkit env diff .env.staging .env.production
devkit env diff .env                 # against the current environment
devkit env diff .env .env.example --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--keys-only` | off | Compare names only, not values |
| `--all` | off | Also list variables that are the same |

## Output

```
differs            DATABASE_URL
differs            DEBUG       (empty in .env)
only in .env       LOCAL_ONLY
only in .env.example  SENTRY_DSN
```

Against the environment, a variable the environment lacks is shown as
`not set in environment`.

With `--json`:

```json
{
  "a": ".env",
  "b": ".env.example",
  "changes": [
    { "name": "DATABASE_URL", "status": "changed" },
    { "name": "DEBUG", "status": "changed", "empty_a": true },
    { "name": "LOCAL_ONLY", "status": "only_a" },
    { "name": "SENTRY_DSN", "status": "only_b", "empty_b": true }
  ],
  "same": 1,
  "differ": 4
}
```

Statuses are `only_a`, `only_b`, `changed` and, with `--all`, `same`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | No differences |
| 1 | Some variables differ, or a file cannot be read or parsed |
| 2 | Wrong number of arguments |
