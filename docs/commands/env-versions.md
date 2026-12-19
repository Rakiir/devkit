# env versions

Show the installed versions of developer tools.

## Usage

```
devkit env versions [tool...] [flags]
```

With no arguments, every known tool that is installed is listed with its
version and its location on `PATH`. `--all` also lists the ones that are not
installed. Known tools:

git, go, node, npm, python, java, rustc, cargo, docker, pip, pnpm, yarn, bun,
deno, ruby, php, perl, dotnet, mvn, kotlin, swift, zig, gcc, clang, make,
cmake, podman, kubectl, helm, terraform, gh and aws.

Named tools are always shown, installed or not. A name that is not in the
list is asked `<name> --version`.

Each tool is only asked for its version (`go version`, `node --version`,
...), in parallel and with a time limit. Nothing is downloaded: Go and Rust
toolchain switching is turned off for the probes, and terraform's update
check is disabled. Nothing named in project files is run.

## Examples

```sh
devkit env versions
devkit env versions go node python
devkit env versions --all --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | off | Also list tools that are not installed |
| `--timeout` | `5s` | Time limit for each tool |

## Output

```
git     2.43.0   /usr/bin/git
go      1.26.0   /usr/local/go/bin/go
node    22.3.0   /home/me/.nvm/versions/node/v22.3.0/bin/node
python  3.12.4   /usr/bin/python3
```

A tool that is found but fails to run shows `does not run: <reason>`.

With `--json`:

```json
{
  "tools": [
    { "name": "go", "found": true, "version": "1.26.0", "path": "/usr/local/go/bin/go" },
    { "name": "ruby", "found": false }
  ]
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | A named tool is not installed or does not run |
| 2 | Invalid tool name or flags |
