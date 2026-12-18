# file large

Find the largest files under a directory.

## Usage

```
devkit file large [dir] [flags]
```

Walks the directory (default: the current one) and lists the largest regular
files, largest first. Symbolic links inside the tree are not followed, so
nothing outside the directory is counted; the directory you name is entered
even if it is itself a link (such as `/tmp` on macOS). Nothing is modified.

## Examples

```sh
devkit file large                                  # top 10 here
devkit file large ~/projects --min-size 100MB
devkit file large . --top 0 --min-size 10M         # every file of 10 MiB or more
devkit file large --exclude node_modules,.git,'*.iso'
devkit file large --json | jq -r '.files[].path'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--min-size` | `0` | Ignore smaller files. Examples: `500`, `10K`, `100MB`, `1.5G` |
| `-n, --top` | `10` | Number of files to show; `0` shows all |
| `--exclude` | | Glob patterns matched against file and directory names (not whole paths). A matching directory is skipped entirely. Repeat the flag or separate with commas |

Sizes use powers of 1024: `K`, `KB` and `KiB` all mean 1024 bytes, and output
uses `KiB`, `MiB` and `GiB`.

Defaults can be set in the config file:

```yaml
commands:
  file.large:
    min-size: 100MB
    exclude: [node_modules, .git]
```

## Output

```
 3.2 GiB  videos/demo.mov
41.0 MiB  node_modules/.cache/build.pack
```

A summary such as `showing 10 of 523 matching files (8214 scanned)` goes to
stderr (hidden by `--quiet`).

With `--json`:

```json
{
  "root": ".",
  "min_size": 0,
  "files": [{"path": "videos/demo.mov", "size": 3435973837}],
  "scanned": 8214,
  "matched": 8214,
  "skipped": 0
}
```

`size` is in bytes. `matched` counts files at or above `--min-size` before
`--top` is applied. `skipped` counts entries that could not be read.

Unreadable directories and files are skipped with one warning; `--verbose`
lists each of them.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, even if some entries were skipped |
| 1 | The directory does not exist or cannot be read |
| 2 | Invalid `--min-size`, `--top` or `--exclude` pattern, or more than one directory |
