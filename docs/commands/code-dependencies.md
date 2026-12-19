# code dependencies

List the dependencies declared in project manifests.

## Usage

```
devkit code dependencies [path...] [flags]
devkit code deps [path...] [flags]
```

Finds the project manifests under the given paths (default: the current
directory) and lists each declared dependency with its version or range as
written, its kind, and whether a lock file sits beside the manifest.

The files are only read. No package manager is run and nothing is fetched,
so resolved versions and available updates are not shown.

## Examples

```sh
devkit code dependencies
devkit code deps services/api
devkit code dependencies --json | jq '.manifests[] | select(.lockfile == null) | .path'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--exclude` | | Glob patterns matched against file and directory names |
| `--no-ignore` | off | Also read manifests that `.gitignore` excludes |

Files are selected as in [code stats](code-stats.md): inside a Git
repository, what Git would commit; elsewhere, a walk that skips
`node_modules` and virtual environments.

## Manifests

| Ecosystem | File | Kinds | Lock files looked for |
| --- | --- | --- | --- |
| `go` | `go.mod` | runtime, indirect (`// indirect`) | `go.sum` |
| `npm` | `package.json` | runtime, dev, peer, optional | `package-lock.json`, `npm-shrinkwrap.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock`, `bun.lockb` |
| `pypi` | `pyproject.toml` | runtime (`[project]`), optional (extras), dev (`[dependency-groups]`), Poetry groups | `uv.lock`, `poetry.lock`, `pdm.lock`, `pylock.toml` |
| `pypi` | `requirements*.txt` | runtime, or dev when the name mentions dev, test, lint or doc | |
| `pypi` | `Pipfile` | runtime, dev | `Pipfile.lock` |
| `cargo` | `Cargo.toml` | runtime, dev, build, workspace | `Cargo.lock` |
| `composer` | `composer.json` | runtime, dev (`php` and `ext-*` are left out) | `composer.lock` |
| `rubygems` | `Gemfile` | runtime, dev (`group :development`/`:test`) | `Gemfile.lock` |
| `maven` | `pom.xml` | runtime, dev (`test` scope), build (`provided`), optional | |
| `nuget` | `*.csproj`, `*.fsproj`, `*.vbproj` | runtime, build (`PrivateAssets="all"`) | `packages.lock.json` |

`version` is what the manifest says: a version, a range (`^18.2.0`,
`>=2,<3`), `git: <url>`, `path: <dir>` or `workspace`, or empty when none
is given. Maven `${property}` versions are shown unresolved. The Gemfile is
Ruby code; only plain `gem "name", "version"` lines are read.

## Output

```
web/package.json  (npm, locked by package-lock.json)
  react   ^18.2.0
  vite    ^5.0.0   dev

api/requirements.txt  (pypi)
  flask   ==3.0.0
3 dependencies in 2 manifests (2 runtime, 1 dev)
```

`no lock file` is shown for Go, npm, Cargo, Composer and Bundler manifests
that have dependencies but no lock file beside them. The summary goes to
stderr.

With `--json`:

```json
{
  "manifests": [
    {
      "path": "web/package.json",
      "ecosystem": "npm",
      "lockfile": "package-lock.json",
      "dependencies": [
        {"name": "react", "version": "^18.2.0", "kind": "runtime"},
        {"name": "vite", "version": "^5.0.0", "kind": "dev"}
      ]
    }
  ],
  "counts": {"runtime": 2, "dev": 1},
  "total": 3
}
```

A manifest that cannot be parsed has an `error` field and no dependencies.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, even when no manifests are found |
| 1 | A path does not exist, or a manifest could not be read or parsed (the others are still listed) |
| 2 | A bad `--exclude` pattern |
