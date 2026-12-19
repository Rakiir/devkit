# git changelog

Write a Markdown changelog from commit messages.

## Usage

```
devkit git changelog [dir] [flags]
```

Lists the commits since the last tag, grouped by
[Conventional Commits](https://www.conventionalcommits.org/) type, in the
repository that contains `dir` (default: the current directory).

The range starts at the most recent tag reachable from `--to` (default
`HEAD`). When `--to` is itself tagged, it starts at the tag before, so
running the command right after tagging a release describes that release.
`--from` sets another start; `--all` starts at the first commit. With no tag
at all, every commit is included.

Sections, in this order: Features (`feat`), Bug fixes (`fix`), Performance
(`perf`), Reverts, Refactoring, Documentation, Tests, Build, CI, Style,
Chores, and Other changes for commits that do not follow the convention.
`feature`, `bugfix`, `doc` and `tests` are read as their usual names.
Breaking changes (`feat!:` or a `BREAKING CHANGE:` footer) are also listed
first. Merge commits are left out unless `--merges` is given.

The heading is `--title`, the tag at `--to`, or `Unreleased`, followed by
the date of the last commit. The repository is only read; redirect the
output to keep it.

## Examples

```sh
devkit git changelog
devkit git changelog --from v1.2.0 --to v1.3.0
devkit git changelog --types feat,fix --title v2.0.0
devkit git changelog --all > CHANGES.md
devkit git changelog --json | jq '.breaking'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--from` | previous tag | Start after this commit, branch or tag |
| `--to` | `HEAD` | End at this commit, branch or tag |
| `--all` | off | Start at the first commit |
| `--merges` | off | Include merge commits |
| `--types` | all | Only these types (`feat,fix`, ...; `other` for the rest) |
| `--title` | tag or `Unreleased` | Heading text |
| `--no-hashes` | off | Leave out short commit hashes |

## Output

```markdown
## v1.3.0 (2026-12-19)

### ⚠ Breaking changes

- **cli:** rename --out to --output (4f2a9c1)

### Features

- **cli:** rename --out to --output (4f2a9c1)
- add --json to every command (9b1e004)

### Bug fixes

- **parser:** handle tabs (77de1a2)
```

A summary such as `5 changes since v1.2.0` goes to stderr.

With `--json`:

```json
{
  "from": "v1.2.0",
  "to": "HEAD",
  "title": "Unreleased",
  "date": "2026-12-19T10:00:00Z",
  "total": 2,
  "breaking": [],
  "sections": [
    {
      "type": "feat",
      "title": "Features",
      "commits": [
        {
          "hash": "9b1e004…",
          "short": "9b1e004",
          "type": "feat",
          "scope": "",
          "subject": "add --json to every command",
          "author": "Jane Doe",
          "date": "2026-12-18T09:00:00Z",
          "breaking": false
        }
      ]
    }
  ]
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, even when there are no changes |
| 1 | The repository has no commits, or git failed |
| 2 | Not a Git repository, unknown ref or type, `--all` with `--from` |
| 3 | git is not installed |
