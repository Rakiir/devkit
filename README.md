# DevKit

DevKit is a cross-platform command-line toolkit of everyday developer
utilities. It runs on Linux, macOS and Windows as a single binary with no
runtime to install.

> **Status:** the foundation is in place (global flags, configuration, JSON
> output, exit codes, shell completions). The first utilities (`data uuid`,
> `data timestamp`, `data json`, ...) are next. See [CHANGELOG.md](CHANGELOG.md).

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

Prebuilt binaries for every platform are attached to each CI run as artifacts.

## Usage

```sh
devkit --help              # list commands
devkit version             # print the version
devkit version --json      # machine-readable output
devkit config show         # effective settings and where each came from
devkit completion bash     # shell completion script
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
- Commands: [version](docs/commands/version.md),
  [config](docs/commands/config.md),
  [completion](docs/commands/completion.md)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Agents and contributors should read
[AGENTS.md](AGENTS.md) for the full specification and roadmap.

## License

[MIT](LICENSE)
