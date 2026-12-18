# version

Print version information.

## Usage

```
devkit version [flags]
devkit --version
```

`devkit --version` and `devkit version` produce the same output and accept the
same global flags.

## Flags

Global flags only. `--quiet` and `--verbose` change the human output.

## Output

| Mode | Output |
| --- | --- |
| default | `devkit v0.1.0` (logical name and version) |
| `--quiet` | `v0.1.0` |
| `--verbose` | aligned list: name, executable, version, commit, date, go, platform |
| `--json` | the object below |

```json
{
  "name": "devkit",
  "executable": "devkit",
  "version": "v0.1.0",
  "commit": "4f2c1d0...",
  "date": "2026-12-18T00:00:00Z",
  "go_version": "go1.26.0",
  "platform": "linux/amd64"
}
```

`name` is the logical name from `DEVKIT_COMMAND`; `executable` is the file
name of the running binary. Local builds report `dev` (or the module version
for `go install`) and take the commit and date from Go's VCS build info when
available; otherwise they are `unknown`.

Release builds set the values with:

```sh
go build -ldflags "-X github.com/Rakiir/devkit/internal/buildinfo.version=v0.1.0 \
  -X github.com/Rakiir/devkit/internal/buildinfo.commit=$(git rev-parse HEAD) \
  -X github.com/Rakiir/devkit/internal/buildinfo.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  ./cmd/devkit
```

## Exit codes

0 on success, 2 if arguments are given.
