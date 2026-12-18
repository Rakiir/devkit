# code stats

Count lines of code per language.

## Usage

```
devkit code stats [path...] [flags]
```

Counts code, comment and blank lines per language in the given files and
directories (default: the current directory). Nothing is modified.

## Examples

```sh
devkit code stats
devkit code stats src cmd
devkit code stats --exclude testdata,'*_test.go'
devkit code stats --json | jq '.total.code'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--exclude` | | Glob patterns matched against file and directory names |
| `--no-ignore` | off | Also count files that `.gitignore` excludes |

## Which files

Inside a Git repository the files are those Git would commit: tracked files
and untracked files that `.gitignore` does not exclude. Elsewhere, or with
`--no-ignore`, the tree is walked, skipping `.git`, `.hg`, `.svn`,
`node_modules` and Python virtual environments.

The language comes from the file extension or name (`Dockerfile`,
`Makefile`, `CMakeLists.txt`, `Gemfile`, ...); about 50 languages are known.
Files of other languages, binary files, minified `.min.js`/`.min.css` files
and generated lock files (`package-lock.json`, `go.sum`, `Cargo.lock`, ...)
are not counted.

## How lines are classified

- **blank**: only whitespace.
- **comment**: only a comment, or inside a block comment.
- **code**: anything else, including a line with code and a trailing
  comment.

Comment markers inside string literals are not recognized, and Python
docstrings count as code, so results are close to tools such as cloc but not
identical.

## Output

```
Language    Files   Code  Comment  Blank  Lines
Go             93  12379     1135   1143  14657
Markdown       25   1599       56    515   2170
YAML            1     77        0      4     81
Total         119  14055     1191   1662  16908
4 other files (unknown language, binary or generated) not counted
```

The last line goes to stderr. With `--json`:

```json
{
  "languages": [
    {"language": "Go", "files": 93, "code": 12379, "comment": 1135, "blank": 1143, "lines": 14657}
  ],
  "total": {"files": 119, "code": 14055, "comment": 1191, "blank": 1662, "lines": 16908},
  "unrecognized": 4,
  "skipped": 0
}
```

`skipped` counts files that could not be read (`--verbose` lists them).

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, even when no source files are found |
| 1 | A path does not exist |
| 2 | A bad `--exclude` pattern |
