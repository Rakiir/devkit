# data uuid

Generate UUIDs.

## Usage

```
devkit data uuid [flags]
```

Version 4 (random) UUIDs are the default. Version 7 UUIDs (`--v7`) start with
a Unix millisecond timestamp, so they sort by creation time, which makes them
good database keys. UUIDs made in one run are strictly increasing, even when
many fall in the same millisecond. Randomness comes from the operating
system's cryptographic generator.

## Examples

```sh
devkit data uuid                      # one random UUID
devkit data uuid -n 5                 # five, one per line
devkit data uuid --v7                 # time-ordered
devkit data uuid --upper --no-hyphens # 32 uppercase hex digits
devkit data uuid -n 3 --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-n, --count` | `1` | Number of UUIDs, from 1 to 100000 |
| `--v7` | off | Generate version 7 UUIDs |
| `-u, --upper` | off | Uppercase hexadecimal |
| `--no-hyphens` | off | Omit hyphens |

Defaults can be set in the config file under `commands: data.uuid:`.

## Output

One UUID per line:

```
3f0c5a1e-9b7d-4c2e-8f61-0d4b2a9e7c13
```

With `--json`:

```json
{
  "version": 4,
  "uuids": ["3f0c5a1e-9b7d-4c2e-8f61-0d4b2a9e7c13"]
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 2 | `--count` out of range, or an argument was given |
| 3 | The system random generator failed |
