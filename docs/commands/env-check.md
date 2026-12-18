# env check

Check that the environment variables a project needs are set. Values are
never printed.

## Usage

```
devkit env check [NAME...] [flags]
```

The names come from the arguments, or else from a template file: `--from`,
or the first of `.env.example`, `.env.sample` and `.env.template` in the
current directory.

## Examples

```sh
devkit env check                                   # uses .env.example
devkit env check DATABASE_URL API_KEY
devkit env check --from config/.env.example --env-file .env
devkit env check --json | jq -r '.variables[] | select(.status != "set") | .name'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--from` | `.env.example`, `.env.sample` or `.env.template` | Template file whose keys are the required variables |
| `--env-file` | | Also count variables defined in this dotenv file (such as `.env`). The environment takes precedence |
| `--allow-empty` | off | Treat a variable set to an empty string as present |

## Template files

Templates use dotenv syntax: `KEY=value` lines, `#` comments, an optional
`export ` prefix, and single or double quotes. Only the keys matter; the
example values are ignored. A key is optional when its line ends with a
comment that starts with `optional`:

```sh
DATABASE_URL=postgres://localhost/app
API_KEY=
SENTRY_DSN=          # optional: error reporting
```

Optional keys are reported but never fail the check. On Windows, names
match regardless of case, as the system does.

## Output

```
set      DATABASE_URL  (environment)
set      API_KEY       (.env)
empty    REDIS_URL     (environment)
missing  SENTRY_DSN    optional
```

With `--quiet`, variables that are set are left out.

With `--json`:

```json
{
  "source": ".env.example",
  "env_file": ".env",
  "variables": [
    {"name": "DATABASE_URL", "status": "set", "from": "environment", "optional": false},
    {"name": "SENTRY_DSN", "status": "missing", "from": null, "optional": true}
  ],
  "missing": 1,
  "empty": 1
}
```

`source` is `arguments` when names were given on the command line.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Every required variable is set (and not empty, unless `--allow-empty`) |
| 1 | A required variable is missing or empty, or a file cannot be read or parsed |
| 2 | An invalid name, names together with `--from`, or no names and no template found |
