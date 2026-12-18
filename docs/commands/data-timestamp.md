# data timestamp

Convert between Unix timestamps and dates.

## Usage

```
devkit data timestamp [value | -] [flags]
```

- A number is read as a Unix timestamp and shown as a date.
- A date is shown as a Unix timestamp.
- No value (or `now`) shows the current time.
- `-` reads the value from stdin (one trailing newline is ignored).

The unit of a number is detected from its size: below 10^11 it is seconds,
then milliseconds, microseconds and nanoseconds. Decimals are allowed
(`1700000000.25`). Use `--unit` when the guess is wrong, for example for
millisecond timestamps from 1970.

Accepted date layouts include RFC 3339 (`2026-01-02T15:04:05Z`,
`2026-01-02T15:04:05.123+02:00`), `2026-01-02T15:04:05`,
`2026-01-02 15:04:05`, `2026-01-02 15:04`, `2026-01-02`, RFC 1123
(`Fri, 02 Jan 2026 15:04:05 GMT`), RFC 850, and the `date` and Ruby formats.
Dates without a time zone are read in `--tz`.

## Examples

```sh
devkit data timestamp                          # now
devkit data timestamp 1700000000               # seconds
devkit data timestamp 1700000000123 --tz UTC   # milliseconds, shown in UTC
devkit data timestamp 2026-01-02T15:04:05Z     # date to Unix
devkit data timestamp "2026-01-02 09:00" --tz America/New_York -q
devkit data timestamp 2026-01-02 --tz UTC -q --unit ms  # 1767312000000
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--unit` | `auto` | Unit of numeric input, and of `--quiet` output for dates: `auto`, `s`, `ms`, `us`, `ns` |
| `--tz` | `local` | Time zone for display and for dates without one: `local`, `UTC` or an IANA name such as `Europe/Paris` |

The time zone database is built in, so `--tz` works on every platform.

## Output

```
unix        1700000000
unix ms     1700000000123
utc         2023-11-14T22:13:20.123Z
local       2023-11-14T23:13:20.123+01:00 (Europe/Paris)
relative    3 years ago
input unit  ms
```

`input unit` appears only for numeric input. With `--quiet` a single value is
printed: the date in RFC 3339 (in `--tz`) for numeric input, otherwise the
Unix timestamp in `--unit` (seconds for `auto`).

With `--json`:

```json
{
  "input": "1700000000123",
  "input_unit": "ms",
  "unix": 1700000000,
  "unix_milli": 1700000000123,
  "utc": "2023-11-14T22:13:20.123Z",
  "local": "2023-11-14T23:13:20.123+01:00",
  "timezone": "Europe/Paris",
  "relative": "3 years ago"
}
```

`input_unit` is omitted for dates and for the current time.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 2 | The value cannot be parsed, or `--unit` or `--tz` is invalid |
