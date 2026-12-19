# git cleanup

Delete local branches that are already merged.

## Usage

```
devkit git cleanup [dir] [flags]
```

Lists the local branches of the repository that contains the directory
(default: the current one) that are merged into the base branch. **Nothing is
deleted without `--yes`** (or `-y`): run the command once to see the list,
then again with `--yes` to delete. With `--interactive` (`-i`) you choose
the branches in a list instead (all start selected), and pressing enter
deletes the ones you chose. Needs `git` on `PATH`.

## Examples

```sh
devkit git cleanup                   # preview
devkit git cleanup --yes             # delete
devkit git cleanup --fetch --gone    # include squash-merged branches
devkit git cleanup -i                # choose in a list
devkit git cleanup --base develop --keep 'hotfix/*'
devkit git cleanup --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-y, --yes` | off | Really delete. Cannot be set in the config file |
| `--dry-run` | off | Only list, even with `--yes` or `-i` |
| `-i, --interactive` | off | Choose the branches to delete in a list (needs a terminal) |
| `--base` | detected | The branch others are merged into |
| `--keep` | | Glob patterns of branches never deleted (`*` does not cross `/`) |
| `--gone` | off | Also delete branches whose upstream branch was deleted, even if not merged |
| `--fetch` | off | Run `git fetch --all --prune` first (needs the network) |

## Which branches

**The base** is the branch `origin/HEAD` points at; without one, the first
of `main`, `master`, `trunk` and `develop` that exists locally, then on
`origin`. `--base` overrides it.

**Merged** means the branch tip is reachable from the base, or from the
base's upstream (so work merged on the remote counts even if your local
`main` is behind).

**Gone** branches had an upstream that was deleted on the remote, which is
what usually happens after a pull request is squash-merged or rebased. Their
commits are not in the base, so they are only included with `--gone`;
without it, the command tells you how many there are. Use `--fetch` so Git
knows which upstreams are gone.

**Never deleted:**

- the base branch and the current branch;
- branches checked out in another worktree;
- branches that point at the same commit as the base (they have no commits
  of their own yet, so they may be new);
- `main`, `master`, `develop`, `dev`, `trunk`, `release/*` and anything
  matching `--keep`;
- remote branches.

## Safety

- Without `--yes`, nothing is deleted. `--yes` in the config file is ignored
  with a warning.
- Each branch is deleted only if it still points at the commit that was
  checked (the deletion is atomic), so a branch that moves in between is
  kept and reported.
- The output lists each branch's commit. To restore a deleted branch:
  `git branch <name> <commit>`. Git also keeps the commits until garbage
  collection.

## Output

```
merged   feature/login   4f2a9c1e0b
gone     fix/typo        91be0d2a77  (not merged into main)
skipped  wip             c0ffee1234  (checked out in /home/ana/src/app-wip)
2 branches would be deleted (base: main). Nothing was deleted; run again with --yes to delete them.
```

The summary goes to stderr. After `--yes` it reads
`deleted 2 branches; restore one with: git branch <name> <commit>`.

With `--json`:

```json
{
  "base": "main",
  "current": "main",
  "branches": [
    {"name": "feature/login", "commit": "4f2a9c1e0b...", "reason": "merged", "status": "planned"},
    {"name": "wip", "commit": "c0ffee1234...", "reason": "merged", "status": "skipped", "note": "checked out in /home/ana/src/app-wip"}
  ],
  "gone_unmerged": 1,
  "dry_run": true,
  "planned": 1,
  "deleted": 0,
  "skipped": 1,
  "failed": 0
}
```

`reason` is `merged` or `gone`; `status` is `planned` (preview), `deleted`,
`skipped` or `failed`, with a `note`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | The preview was shown, or every branch was deleted |
| 1 | A branch could not be deleted, `git fetch` failed, or the directory does not exist |
| 2 | Not a Git repository, no commits yet, a missing or undetectable base, a bad `--keep` pattern, or `-i` without a terminal |
| 3 | `git` is not installed |

## Platform notes

Needs Git 2.24 or newer.
