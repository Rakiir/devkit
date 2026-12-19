# file duplicates

Find files with identical content.

## Usage

```
devkit file duplicates [path...] [flags]
```

Alias: `file dupes`.

Looks under the given folders (default: the current one) for files with the
same content. Files are first grouped by size, then by a SHA-256 of their
first 64 KiB, and only then hashed whole, so large folders are scanned
quickly. Groups are listed with the most wasted space first.

- Empty files are ignored; `--min-size` ignores more.
- Symbolic links are not followed.
- Hard links to one file count once, since removing a link frees nothing.
- `.git`, `.hg` and `.svn` folders are skipped; `--exclude` skips more.

Nothing is deleted or changed. Review the groups and remove the copies you
do not need yourself.

## Examples

```sh
devkit file duplicates
devkit file duplicates ~/Pictures ~/Downloads --min-size 1M
devkit file dupes . --exclude node_modules
devkit file duplicates --json | jq '.groups[0].paths'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--min-size` | `1` | Ignore files smaller than this (`100K`, `1M`, `1G`) |
| `--exclude` | | Skip files and folders whose name matches these globs |

## Output

```
4.2 MiB × 3 (8.4 MiB wasted)
  Downloads/report (1).pdf
  Downloads/report.pdf
  Pictures/report.pdf

12 B × 2 (12 B wasted)
  a.txt
  sub/b.txt
```

A summary goes to stderr, such as
`3 duplicate copies in 2 groups, 8.4 MiB wasted (1204 files scanned)`.

With `--json`:

```json
{
  "groups": [
    {
      "size": 4404019,
      "sha256": "9f86d08…",
      "paths": ["Downloads/report (1).pdf", "Downloads/report.pdf", "Pictures/report.pdf"],
      "wasted": 8808038
    }
  ],
  "duplicates": 2,
  "wasted": 8808038,
  "scanned": 1204,
  "skipped": 0
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, whether or not duplicates were found |
| 1 | A path does not exist or cannot be read |
| 2 | Invalid flags |
