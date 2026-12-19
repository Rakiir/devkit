# file diff

Compare two files line by line, or two folders file by file.

## Usage

```
devkit file diff <a> <b> [flags]
```

**Two files** are shown as a unified diff, the format of `diff -u` and
`git diff`, with `--context` lines around each change. Either side may be
`-` to read stdin. `-w` ignores changes in the amount of whitespace and
whitespace at line ends. A last line without a line ending is marked
`\ No newline at end of file`. Files holding NUL bytes are compared as
binary: only whether they differ is reported.

The diff is minimal (Myers' algorithm) up to 2000 changed lines after the
common start and end of the files; beyond that, the differing middle is
shown as one replacement.

**Two folders** are compared recursively. The output lists files only in
one of them, files whose content differs, and paths that are a file on one
side and a folder on the other. A folder present on one side only is listed
once, without its content. Symbolic links are compared by target, never
followed. `--exclude` skips names on both sides.

Colors (red for removed, green for added) are used on terminals unless
`--no-color` or `NO_COLOR` is set.

## Examples

```sh
devkit file diff old.conf new.conf
devkit file diff -U 1 -w a.py b.py
devkit file diff build-a/ build-b/ --exclude '*.map'
curl -s https://example.com/config | devkit file diff local.conf -
devkit file diff a.json b.json -q && echo same
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-U, --context` | `3` | Lines of context around each change |
| `-w, --ignore-space` | off | Ignore changes in the amount of whitespace |
| `--exclude` | | With folders, skip names matching these globs |

## Output

```
--- old.conf
+++ new.conf
@@ -1,3 +1,3 @@
 host = localhost
-port = 8080
+port = 9090
 debug = false
```

```
only in build-a  legacy/
only in build-b  app.js.map
differs          index.html
file vs folder   assets
```

With `--quiet`, nothing is printed; the exit code tells the result.

With `--json`, for two files:

```json
{
  "a": "old.conf",
  "b": "new.conf",
  "identical": false,
  "binary": false,
  "deleted": 1,
  "inserted": 1,
  "hunks": [
    {
      "a_start": 1, "a_lines": 3, "b_start": 1, "b_lines": 3,
      "lines": [" host = localhost", "-port = 8080", "+port = 9090", " debug = false"]
    }
  ]
}
```

For two folders:

```json
{
  "a": "build-a",
  "b": "build-b",
  "identical": false,
  "entries": [
    { "path": "legacy", "status": "removed", "dir": true },
    { "path": "index.html", "status": "modified", "dir": false }
  ],
  "same": 41,
  "skipped": 0
}
```

Statuses are `added` (only in b), `removed` (only in a), `modified` and
`type_changed`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | No differences |
| 1 | The files or folders differ, or one cannot be read |
| 2 | A file compared with a folder, both sides `-`, or invalid flags |
