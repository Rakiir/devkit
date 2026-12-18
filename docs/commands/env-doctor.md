# env doctor

Diagnose the development environment.

## Usage

```
devkit env doctor [dir] [flags]
```

Runs a fixed list of read-only checks and reports each as `ok`, `warn` or
`fail`. `dir` (default: the current directory) is where project files are
read from.

## Examples

```sh
devkit env doctor
devkit env doctor ~/src/app --require go,node,docker
devkit env doctor -v          # also list tools that are not installed
devkit env doctor --json | jq '.checks[] | select(.status != "ok")'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--require` | | Tools that must be installed. A missing required tool fails; other missing tools are skipped. Names outside the list below are probed with `<name> --version` |
| `--timeout` | `5s` | Time limit for each probe |

## Checks

| Group | What is checked | Result |
| --- | --- | --- |
| tools | `git`, `go`, `node`, `npm`, `python` (`python3`, `python`, or `py` on Windows), `java`, `rustc`, `cargo` and `docker` on `PATH`, and their versions | `ok` when found; `skip` when missing (shown with `--verbose`); `fail` when a required tool is missing; `warn` when it is found but does not run |
| project | Versions asked for by `go.mod` (`go` line), `.nvmrc`, `.node-version`, `package.json` (`engines.node`, npm range syntax), `.python-version` and `.tool-versions` (`nodejs`, `golang`, `python`, `rust`) | `fail` when the tool is missing or the wrong version; `warn` for an older Go that will download the right toolchain by itself |
| path | `PATH` entries that do not exist, are not directories, are empty, or repeat (case-insensitively on Windows) | `warn` |
| git | Whether `user.name` and `user.email` are set. The values are never shown | `warn` when either is missing |
| docker | Whether the Docker daemon answers, when `docker` is installed | `warn` when it does not, or `fail` with `--require docker` |

Version files ask for a version prefix: `.nvmrc` with `20` matches any
20.x, and `.python-version` with `3.12` matches any 3.12.x. `go.mod` asks for
at least the given version.

## Safety

- Only fixed commands run: `<tool> --version` (or `go version`,
  `java -version`), `git config --get`, and `docker version`. Nothing named
  in project files is ever run.
- Probes run with `GOTOOLCHAIN=local` and `RUSTUP_AUTO_INSTALL=0`, so a check
  never downloads a toolchain.
- No environment variable values are printed. Bad `PATH` entries are shown,
  since they are directory names.

## Output

```
ok    tools    git 2.43.0
ok    tools    go 1.26.0
fail  project  go.mod needs go 1.27, found 1.26.0
warn  path     PATH entry does not exist: /opt/old/bin
ok    git      git user.name and user.email are set
```

A summary such as `8 ok, 1 warning, 1 failure` goes to stderr. With
`--quiet`, only problems are listed.

With `--json`:

```json
{
  "dir": ".",
  "checks": [
    {"id": "tool.go", "group": "tools", "status": "ok", "message": "go 1.26.0", "version": "1.26.0", "path": "/usr/local/go/bin/go"},
    {"id": "project.go", "group": "project", "status": "fail", "message": "go.mod needs go 1.27, found 1.26.0", "version": "1.26.0"},
    {"id": "path.missing", "group": "path", "status": "warn", "message": "PATH entry does not exist", "path": "/opt/old/bin"}
  ],
  "summary": {"ok": 8, "warn": 1, "fail": 1, "skip": 4}
}
```

Check ids are stable: `tool.<name>`, `project.<tool>`, `path.missing`,
`path.not_dir`, `path.duplicate`, `path.empty_entry`, `path.empty`,
`path.ok`, `git.identity` and `docker.daemon`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | No check failed (warnings are fine) |
| 1 | At least one check failed, or `dir` does not exist |
| 2 | `dir` is not a directory, or an invalid `--require` or `--timeout` |
