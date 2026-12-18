# git backup

Save a repository to a single bundle file.

## Usage

```
devkit git backup [dir] [flags]
```

Writes every branch, tag and stash of the repository that contains the
directory (default: the current one) to one
[Git bundle](https://git-scm.com/docs/git-bundle) file, and checks it with
`git bundle verify`. Uncommitted changes to tracked files go beside it in a
`.patch` file. Needs `git` on `PATH`.

## Examples

```sh
devkit git backup                          # next to the repository
devkit git backup -o ~/backups             # into a folder
devkit git backup ~/src/app -o /mnt/usb/app.bundle --no-patch
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-o, --output` | the folder containing the repository | A file name, or an existing folder to put the file in |
| `--no-patch` | off | Do not save uncommitted changes |

The file is named `<repository>-<YYYYMMDD>-<HHMMSS>.bundle` (local time),
and the patch has the same name with `.patch`.

## What is saved

| Saved | Not saved |
| --- | --- |
| All local branches, remote-tracking branches, tags and stashes | Untracked files (the command says how many) |
| Staged and unstaged changes to tracked files (in the `.patch`) | Ignored files, Git config, hooks |

## Restoring

```sh
git clone app-20261218-093000.bundle app
cd app
git apply ../app-20261218-093000.patch    # uncommitted changes, if any
```

## Safety

Existing files are never overwritten: the bundle is written under a
temporary name, verified, then moved into place only if the name is free.
The repository itself is not changed.

## Output

```
warning: 2 untracked files are not included
bundle  /home/ana/src/app-20261218-093000.bundle
size    4.2 MiB
refs    9 (HEAD at 4f2a9c1)
patch   /home/ana/src/app-20261218-093000.patch (1.3 KiB of uncommitted changes)
restore with: git clone "/home/ana/src/app-20261218-093000.bundle" <dir>
```

With `--json`:

```json
{
  "bundle": "/home/ana/src/app-20261218-093000.bundle",
  "size": 4404019,
  "refs": 9,
  "head": "4f2a9c1",
  "patch": "/home/ana/src/app-20261218-093000.patch",
  "patch_size": 1331,
  "untracked": 2
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | The backup was written and verified |
| 1 | The file exists already, the output folder is missing, the repository has no commits, or a git command failed |
| 2 | Not a Git repository, or more than one directory |
| 3 | `git` is not installed |
