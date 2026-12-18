# code todo

Find TODO, FIXME, HACK and XXX comments.

## Usage

```
devkit code todo [path...] [flags]
```

Scans files and directories (default: the current directory) and prints every
marker comment in a `file:line:column` format that editors and terminals turn
into links. Nothing is modified.

## What counts as a marker

- The tag is a case-sensitive whole word: `TODO` matches, `todo`, `TODOs`
  and `TODO_LIST` do not.
- After the tag comes an optional `(author)`, then a colon, a space or the
  end of the line: `TODO: x`, `TODO(ana): x`, `TODO x`. Prose like
  `TODO, FIXME` is not a marker.
- The tag must be in a comment: after `//`, `/*`, `#`, `-- `, `<!--`, `{-` or
  `(*` at the start of the line or after whitespace, or on a line starting
  with `* `, `;`, `%`, `REM` or `::`. This keeps identifiers, strings and
  URLs in code from matching. It is a heuristic, not a parser: a comment
  marker inside a string can still match.

Only the first marker on each line is reported.

## What is skipped

- Binary files (a NUL byte in the first 8000 bytes, as Git decides).
- The directories `.git`, `.hg`, `.svn` and `node_modules`.
- Anything matching `--exclude`.
- The rest of a file after a line longer than 1 MiB, with a warning.

`.gitignore` files are not read; use `--exclude` for build output.

## Examples

```sh
devkit code todo
devkit code todo src tests
devkit code todo --tags TODO,FIXME,BUG
devkit code todo --exclude vendor,dist,'*.min.js'
devkit code todo --json | jq '.counts'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--tags` | `TODO,FIXME,HACK,XXX` | Markers to search for (letters, digits and underscores) |
| `--exclude` | | Glob patterns matched against file and directory names |

## Output

```
internal/cli/app.go:42:5: TODO(ana): handle errors
scripts/build.sh:7:3: HACK: sleep until the server is up
```

A summary such as `2 markers (1 HACK, 1 TODO) in 87 files` goes to stderr
(hidden by `--quiet`). Columns count characters, starting at 1.

With `--json`:

```json
{
  "items": [
    {
      "path": "internal/cli/app.go",
      "line": 42,
      "column": 5,
      "tag": "TODO",
      "author": "ana",
      "text": "handle errors"
    }
  ],
  "counts": {"TODO": 1},
  "files_scanned": 87,
  "skipped": 0
}
```

`author` is omitted when there is none.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, whether or not markers were found |
| 1 | A path does not exist |
| 2 | An invalid tag or `--exclude` pattern |
