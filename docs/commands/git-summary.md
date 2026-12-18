# git summary

Show an overview of a repository.

## Usage

```
devkit git summary [dir] [flags]
```

Reports on the repository that contains the directory (default: the current
one): the branch and its upstream, an operation in progress, working tree
changes, stashes, branches, tags, remotes and the latest commits. It only
reads the repository. Needs `git` on `PATH`.

## Examples

```sh
devkit git summary
devkit git summary ~/src/app -n 10
devkit git summary --json | jq '.changes'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-n, --commits` | 5 | Number of recent commits to show; 0 shows none |

## Output

```
repository   /home/ana/src/app
branch       feature/login -> origin/feature/login (ahead 2, behind 1)
head         4f2a9c1  Validate the session cookie
in progress  rebasing
changes      1 conflicted, 2 staged, 1 unstaged, 3 untracked
stashes      1
branches     7 local
tags         12 (latest reachable: v1.4.0)
remotes      origin  https://github.com/ana/app.git

recent commits
  4f2a9c1  3 hours ago   Ana  Validate the session cookie
  91be0d2  2 days ago    Ana  Add the login form
```

- `branch` shows `(no upstream)`, `(gone)` when the upstream branch was
  deleted, or `(detached HEAD)`.
- `in progress` appears only during a merge, rebase, cherry-pick, revert or
  bisect.
- `untracked` counts entries as `git status` shows them: a new folder counts
  once.
- Remote URLs never show passwords or tokens: HTTP(S) URLs lose their user
  info, other URLs keep only the user name.

With `--json`:

```json
{
  "root": "/home/ana/src/app",
  "branch": "feature/login",
  "detached": false,
  "head": "4f2a9c1",
  "upstream": "origin/feature/login",
  "ahead": 2,
  "behind": 1,
  "state": "rebasing",
  "changes": {"staged": 2, "unstaged": 1, "untracked": 3, "conflicted": 1},
  "stashes": 1,
  "branches": 7,
  "tags": 12,
  "latest_tag": "v1.4.0",
  "remotes": [{"name": "origin", "url": "https://github.com/ana/app.git"}],
  "commits": [
    {"hash": "4f2a9c1e...", "short": "4f2a9c1", "author": "Ana", "date": "2026-12-18T09:12:44+01:00", "subject": "Validate the session cookie"}
  ]
}
```

`upstream_gone` is `true` when the upstream branch no longer exists. `head`
is missing before the first commit.

## Exit codes

| Code | When |
| --- | --- |
| 0 | The summary was shown |
| 1 | The directory does not exist, or a git command failed |
| 2 | The directory is not inside a Git repository, a negative `--commits`, or more than one directory |
| 3 | `git` is not installed |
