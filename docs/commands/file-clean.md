# file clean

Remove common build artifacts and caches.

## Usage

```
devkit file clean [dir] [flags]
```

Walks the directory (default: the current one) and lists the build
artifacts and caches it finds, with sizes. **Nothing is removed without
`--yes`** (or `-y`): run the command once to see the list, then again with
`--yes` to delete.

## Examples

```sh
devkit file clean                         # preview
devkit file clean --yes                   # delete
devkit file clean ~/src --only python,rust -y
devkit file clean --node --venv           # include dependencies in the preview
devkit file clean --all                   # include dist, out and coverage
devkit file clean --exclude vendored --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-y, --yes` | off | Really remove. Cannot be set in the config file |
| `--dry-run` | off | Only list, even with `--yes` |
| `--only` | all default kinds | Limit to these kinds (see below), comma-separated |
| `--node` | off | Also remove `node_modules` folders that sit beside a `package.json` |
| `--venv` | off | Also remove `.venv` and `venv` folders that hold a `pyvenv.cfg` |
| `--all` | off | Also remove `dist`, `out` and `coverage` folders that sit beside a project file |
| `--exclude` | | Glob patterns on names; matching files and folders are neither removed nor entered |

## What is removed

A folder is only removed when its name matches **and** the project file it
belongs to sits beside it, so your own folder that happens to be called
`build`, `bin` or `target` is left alone.

| Kind | Removes | Only when beside |
| --- | --- | --- |
| `node` | `.next`, `.nuxt`, `.turbo`, `.parcel-cache`, `.svelte-kit`, `node_modules/.cache` | `package.json` |
| `python` | `__pycache__`, `.pytest_cache`, `.mypy_cache`, `.ruff_cache`, `.tox` | anywhere |
| `rust` | `target` | `Cargo.toml` |
| `maven` | `target` | `pom.xml` |
| `gradle` | `build`, `.gradle` | `build.gradle`, `build.gradle.kts`, `settings.gradle` or `settings.gradle.kts` |
| `dotnet` | `bin`, `obj` | a `*.csproj`, `*.fsproj` or `*.vbproj` |
| `os` | `.DS_Store` and `Thumbs.db` files | anywhere |
| `node_modules` (`--node`) | `node_modules` | `package.json` |
| `venv` (`--venv`) | `.venv`, `venv` | a `pyvenv.cfg` inside |
| `output` (`--all`) | `dist`, `out`, `coverage` | a project file: `package.json`, `pyproject.toml`, `setup.py`, `setup.cfg`, `Cargo.toml`, `go.mod`, `pom.xml`, `build.gradle[.kts]`, `settings.gradle[.kts]`, `composer.json`, `Gemfile`, `mix.exs`, `pubspec.yaml`, `CMakeLists.txt`, `deno.json`, a `*.csproj`, `*.fsproj`, `*.vbproj` or `*.sln` |

`dist`, `out` and `coverage` are only removed with `--all`, because projects
sometimes commit them. Inside a Git repository a folder that holds tracked
files is skipped even then. `--all` does not turn on `--node` or `--venv`.
Go keeps no build output in the project, and its global caches are out of
scope.

## Safety

- Without `--yes`, nothing is deleted. `--yes` in the config file is ignored
  with a warning.
- The filesystem root and your home directory are refused.
- Symbolic links and Windows junctions are never followed and never removed;
  a link with a matching name is listed as skipped.
- `.git` is never entered, nor are `node_modules` trees (which hold their
  own build folders) or virtual environments.
- Every target is checked to lie inside the directory before anything is
  deleted, and checked again just before deletion to still be a real folder
  (or file), not a link.
- Inside a Git repository, a folder that holds tracked files is skipped, so a
  committed `build` folder survives. This needs `git` on `PATH`; without it
  the check is skipped.
- A target that cannot be removed (for example a file in use on Windows) is
  reported and the others are still removed.

## Output

```
412.1 MiB  node    web/.next
 18.0 KiB  python  api/pkg/__pycache__
  skipped  gradle  api/build (contains files tracked by git)
2 items, 412.1 MiB. Nothing was removed; run again with --yes to remove them.
```

The last line goes to stderr; after `--yes` it reads
`removed 2 items, freed 412.1 MiB`.

With `--json`:

```json
{
  "root": ".",
  "dry_run": true,
  "targets": [
    {"path": "web/.next", "kind": "node", "size": 432109568, "files": 5210, "status": "planned"},
    {"path": "api/build", "kind": "gradle", "size": 0, "files": 0, "status": "skipped", "reason": "contains files tracked by git"}
  ],
  "total_size": 432109568,
  "planned": 1,
  "removed": 0,
  "skipped": 1,
  "failed": 0
}
```

`status` is `planned` (preview), `removed`, `skipped` or `failed` (with a
`reason`). `size` is in bytes; `total_size` covers planned or removed
targets.

## Exit codes

| Code | When |
| --- | --- |
| 0 | The preview was shown, or every target was removed |
| 1 | The directory does not exist or cannot be read, or a target could not be removed |
| 2 | The filesystem root or home directory, a path that is not a directory, more than one directory, an unknown `--only` kind or a bad `--exclude` pattern |
