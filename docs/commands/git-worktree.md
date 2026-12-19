# git worktree

List a repository's work trees, and prune the records of deleted ones.

## Usage

```
devkit git worktree [dir] [flags]
```

Lists the work trees of the repository that contains `dir` (default: the
current directory): path, branch (or the detached commit), and state:
`clean` or the number of changed and untracked files, `locked`, `main` for
the main work tree, or `stale` when its folder was deleted without
`git worktree remove`. The work tree you are in is marked with `*`.

`--prune` removes git's records of stale work trees, as `git worktree prune`
does. Without `--yes` it only lists them. Folders on disk are never deleted,
and locked work trees are kept. `--yes` cannot be set in the config file.

To create or remove work trees, use `git worktree add` and
`git worktree remove`.

## Examples

```sh
devkit git worktree
devkit git worktree ~/src/app --json
devkit git worktree --prune           # list stale records
devkit git worktree --prune --yes     # remove them
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--prune` | off | Remove records of work trees whose folder is gone (needs `--yes`) |
| `-y, --yes` | off | With `--prune`, really remove the records |
| `--dry-run` | off | With `--prune`, only list, even with `--yes` |

## Output

```
* /home/me/src/app            main                clean, main
  /home/me/src/app-feature    feature/search      3 changes
  /home/me/src/app-hotfix     (detached 4f2a9c1)  locked (on a USB drive)
  /tmp/app-old                old-branch          stale: folder is gone
```

With `--json`:

```json
{
  "worktrees": [
    {
      "path": "/home/me/src/app",
      "head": "4f2a9c1…",
      "branch": "main",
      "main": true,
      "current": true,
      "detached": false,
      "bare": false,
      "locked": false,
      "prunable": false,
      "changes": 0
    }
  ],
  "prunable": 0,
  "prune": { "dry_run": true, "paths": [] }
}
```

`changes` is `null` for a stale or bare work tree. `prune` is only present
with `--prune`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | git failed |
| 2 | Not a Git repository, or `--yes`/`--dry-run` without `--prune` |
| 3 | git is not installed |
