# DevKit

DevKit is a cross-platform command-line toolkit of everyday developer
utilities. It runs on Linux, macOS and Windows as a single binary with no
runtime to install.

> **Status:** the foundation (global flags, configuration, JSON output, exit
> codes, shell completions), universal, environment, Git, project and Docker
> utilities, interactive selection and benchmarking are in place. See
> [CHANGELOG.md](CHANGELOG.md).

## Install

With Go 1.26 or newer:

```sh
go install github.com/Rakiir/devkit/cmd/devkit@latest
```

Or build from a clone:

```sh
git clone https://github.com/Rakiir/devkit
cd devkit
go build -o devkit ./cmd/devkit      # devkit.exe on Windows
```

Prebuilt binaries for Linux, macOS and Windows (amd64 and arm64) are attached
to each [release](https://github.com/Rakiir/devkit/releases), with a
`SHA256SUMS` file to check them against:

```sh
devkit file hash devkit_0.4.0_linux_amd64.tar.gz --verify <sum from SHA256SUMS>
```

## Usage

```sh
devkit --help              # list commands
devkit version             # print the version
devkit version --json      # machine-readable output
devkit config show         # effective settings and where each came from
devkit completion bash     # shell completion script
```

### Commands

| Command | What it does |
| --- | --- |
| [`data uuid`](docs/commands/data-uuid.md) | Generate UUIDs (v4, or time-ordered v7) |
| [`data timestamp`](docs/commands/data-timestamp.md) | Convert between Unix timestamps and dates |
| [`data json`](docs/commands/data-json.md) | Format and validate JSON |
| [`data base64`](docs/commands/data-base64.md) | Encode or decode Base64 |
| [`data url`](docs/commands/data-url.md) | Encode or decode URL percent-encoding |
| [`file hash`](docs/commands/file-hash.md) | Calculate and verify file checksums |
| [`file large`](docs/commands/file-large.md) | Find the largest files |
| [`file clean`](docs/commands/file-clean.md) | Remove build artifacts and caches (previews unless `--yes`) |
| [`code todo`](docs/commands/code-todo.md) | Find TODO, FIXME, HACK and XXX comments |
| [`code stats`](docs/commands/code-stats.md) | Count lines of code, comments and blanks per language |
| [`code dependencies`](docs/commands/code-dependencies.md) | List dependencies declared in project manifests |
| [`code secrets`](docs/commands/code-secrets.md) | Find credentials committed to source files |
| [`git summary`](docs/commands/git-summary.md) | Overview of a repository: branch, changes, stashes, recent commits |
| [`git cleanup`](docs/commands/git-cleanup.md) | Delete merged local branches (previews unless `--yes`) |
| [`git backup`](docs/commands/git-backup.md) | Save a repository to a single bundle file |
| [`docker disk`](docs/commands/docker-disk.md) | Disk space used by images, containers, volumes and build cache |
| [`docker cleanup`](docs/commands/docker-cleanup.md) | Remove stopped containers, unused images and more (previews unless `--yes`) |
| [`docker stats`](docs/commands/docker-stats.md) | One-shot CPU, memory and I/O table of running containers |
| [`docker shell`](docs/commands/docker-shell.md) | Open a shell in a container, picked from a list if not named |
| [`docker logs`](docs/commands/docker-logs.md) | Show, follow and grep a container's logs |
| [`bench`](docs/commands/bench.md) | Time commands and compare them |
| [`net port`](docs/commands/net-port.md) | Identify (and optionally stop) processes occupying ports |
| [`net http`](docs/commands/net-http.md) | Test an HTTP endpoint: status, timings, redirects, TLS |
| [`env doctor`](docs/commands/env-doctor.md) | Diagnose tools, project versions, PATH, Git and Docker |
| [`env check`](docs/commands/env-check.md) | Check that required environment variables are set |
| [`config`](docs/commands/config.md) | Inspect configuration |
| [`version`](docs/commands/version.md) | Print version information |
| [`completion`](docs/commands/completion.md) | Generate shell completion scripts |

```sh
devkit data uuid -n 3
devkit data timestamp 1700000000
curl -s https://api.example.com/items | devkit data json
devkit data base64 -d aGVsbG8=
devkit file hash release.tar.gz --verify 5891b5b5...
devkit file large ~ --min-size 500MB
devkit code todo src
devkit net port 3000
devkit net http localhost:8080/health --expect 200
devkit env doctor
devkit env check
devkit file clean            # then: devkit file clean --yes
devkit git summary
devkit git cleanup           # then: devkit git cleanup --yes
devkit git backup -o ~/backups
devkit code stats
devkit code dependencies
devkit code secrets
devkit docker disk
devkit docker cleanup        # then: devkit docker cleanup --yes, or -i to pick
devkit docker shell web
devkit docker logs api -f --grep error
devkit bench "npm run build" "pnpm build"
```

### Global flags

| Flag | Effect |
| --- | --- |
| `-h, --help` | Show help for any command |
| `--version` | Print the version (root command only) |
| `-v, --verbose` | Diagnostic output on stderr |
| `-q, --quiet` | Suppress nonessential output |
| `--json` | Machine-readable JSON on stdout (errors as JSON on stderr) |
| `--no-color` | Disable colors (`NO_COLOR` is honored too) |

Results go to stdout; errors and diagnostics go to stderr. See
[docs/output.md](docs/output.md).

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General error (including an invalid config file) |
| 2 | Invalid arguments or usage |
| 3 | External dependency or environment failure |

See [docs/exit-codes.md](docs/exit-codes.md).

### Configuration

DevKit works without a config file. To set defaults, create
`~/.config/devkit/config.yaml` (Linux and macOS) or
`%APPDATA%\devkit\config.yaml` (Windows):

```yaml
output: human        # human | json
color: auto          # auto | always | never
verbosity: normal    # quiet | normal | verbose
commands:            # default flag values per command
  data.uuid:
    count: 5
```

Precedence is flags, then environment variables, then the file, then built-in
defaults. See [docs/configuration.md](docs/configuration.md).

### Using another command name

Set `DEVKIT_COMMAND` to change the name shown in help, examples, errors and
shell completions:

```sh
export DEVKIT_COMMAND=mytools
```

This does not rename the installed binary. Make the new name runnable with an
alias, symlink or shell function; see
[docs/command-name.md](docs/command-name.md).

## Documentation

- [Configuration](docs/configuration.md)
- [Output and logging](docs/output.md)
- [Exit codes](docs/exit-codes.md)
- [Custom command name](docs/command-name.md)
- Commands: see the [table above](#commands), or
  [version](docs/commands/version.md),
  [config](docs/commands/config.md),
  [completion](docs/commands/completion.md)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Agents and contributors should read
[AGENTS.md](AGENTS.md) for the full specification and roadmap.

## License

[MIT](LICENSE)
