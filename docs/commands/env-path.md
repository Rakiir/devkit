# env path

Inspect the entries of `PATH`, and find which program runs for a name.

## Usage

```
devkit env path [flags]
```

Lists the `PATH` entries in the order they are searched, each with a status:

| Status | Meaning |
| --- | --- |
| `ok` | An existing folder |
| `missing` | The folder does not exist |
| `not_dir` | The entry is a file, not a folder |
| `duplicate of N` | Entry N is the same folder, so this one is never used |
| `empty` | An empty entry, which means the current directory on Unix |

`--which NAME` lists every executable called `NAME` in `PATH` order. The
first one runs when you type `NAME`; the others are shadowed by it. This is
the quickest way to see why the wrong version of a tool runs. On Windows,
the extensions in `PATHEXT` are tried, and names are compared without
regard to case. On Linux and macOS, only files with an execute bit count.

## Examples

```sh
devkit env path
devkit env path -q               # only the problems
devkit env path --which python
devkit env path --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-w, --which` | | List every executable with this name, in `PATH` order |

## Output

```
1  ok              /home/me/.local/bin
2  missing         /opt/old-sdk/bin
3  ok              /usr/local/bin
4  duplicate of 1  /home/me/.local/bin
```

```
runs      /home/me/.pyenv/shims/python  (PATH entry 1)
shadowed  /usr/bin/python  (PATH entry 3)
```

With `--quiet`, only entries with problems are listed.

With `--json`:

```json
{
  "entries": [
    { "index": 1, "dir": "/home/me/.local/bin", "status": "ok" },
    { "index": 4, "dir": "/home/me/.local/bin", "status": "duplicate", "duplicate_of": 1 }
  ],
  "problems": 1,
  "which": {
    "name": "python",
    "matches": [{ "path": "/home/me/.pyenv/shims/python", "entry": 1 }]
  }
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, even when entries have problems |
| 1 | `--which` found no executable with that name |
| 2 | `--which` was given a path instead of a name |

Use [`env doctor`](env-doctor.md) for a pass/fail check of `PATH`.
