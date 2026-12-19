# file size

Show how much space files and folders take.

## Usage

```
devkit file size [path...] [flags]
```

With a single folder (the default is the current one), every entry directly
inside it is listed with its total size, largest first, then the folder's
total: a quick way to see what takes the space. With several paths, or with
`--summarize`, one total per path is shown, then a grand total.

Sizes are apparent sizes, the sum of file lengths, not the blocks used on
disk, so sparse and compressed files may take less than shown. They use
powers of 1024. Symbolic links are not followed. A file with several hard
links is counted every time it is found.

## Examples

```sh
devkit file size
devkit file size ~/Downloads --top 10
devkit file size node_modules dist -s
devkit file size . --exclude .git
devkit file size --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-s, --summarize` | off | Only show each path's total |
| `-n, --top` | `0` (all) | Show only the largest entries inside the folder |
| `--exclude` | | Skip files and folders whose name matches these globs |
| `-b, --bytes` | off | Show sizes in bytes |

## Output

```
661.1 KiB  132 files  internal/
 88.9 KiB   38 files  docs/
 15.1 KiB             AGENTS.md
765.1 KiB  171 files  total
```

Entries that cannot be read are skipped with a warning (`--verbose` lists
them).

With `--json`:

```json
{
  "paths": [
    {
      "path": ".",
      "size": 783462,
      "files": 171,
      "dir": true,
      "children": [
        { "path": "internal", "size": 676966, "files": 132, "dir": true }
      ],
      "skipped": 0
    }
  ],
  "total": 783462,
  "skipped": 0
}
```

`children` is only present for the single-folder breakdown.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | A path does not exist or cannot be read |
| 2 | Invalid flags |
