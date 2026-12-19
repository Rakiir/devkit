# Configuration

DevKit works without any configuration. A YAML file can set defaults.

## File location

| Platform | Path |
| --- | --- |
| Linux, macOS | `$XDG_CONFIG_HOME/devkit/config.yaml`, or `~/.config/devkit/config.yaml` when `XDG_CONFIG_HOME` is unset |
| Windows | `%APPDATA%\devkit\config.yaml` |
| Any | the path in `DEVKIT_CONFIG`, when set |

Run `devkit config path` to print the path in use.

## Format

```yaml
# Default output format: human | json
output: human

# Colors: auto | always | never
color: auto

# Verbosity: quiet | normal | verbose
verbosity: normal

# Default flag values per command. Keys are the command path without the
# program name, joined with dots. Only a command's own flags can be set here.
commands:
  data.uuid:
    count: 5
  file.large:
    min-size: 100MB
    exclude: [node_modules, .git]   # lists become comma-separated values
```

Unknown top-level keys and invalid values are errors, so typos are reported.
An unknown flag under `commands` prints a warning and is ignored. Flags that
confirm a destructive action (`file clean --yes`, `git cleanup --yes`,
`docker cleanup --yes`, `net port --kill` and `--yes`) can only be given on the command line; in the
config file they are ignored with a warning.

## Environment variables

| Variable | Values | Overrides |
| --- | --- | --- |
| `DEVKIT_OUTPUT` | `human`, `json` | `output` |
| `DEVKIT_COLOR` | `auto`, `always`, `never` | `color` |
| `NO_COLOR` | any non-empty value | `color` (sets `never`; `DEVKIT_COLOR` wins if both are set) |
| `DEVKIT_VERBOSITY` | `quiet`, `normal`, `verbose` | `verbosity` |
| `DEVKIT_CONFIG` | a file path | the file location |
| `DEVKIT_COMMAND` | a command name | the displayed program name; see [command-name.md](command-name.md) |

## Precedence

Highest first:

1. Command-line flags (`--json`, `--no-color`, `--verbose`, `--quiet`, and
   command flags)
2. Environment variables
3. The configuration file
4. Built-in defaults (`human`, `auto`, `normal`)

`devkit config show` prints each effective setting with its source.

## Errors

A file that cannot be read or parsed, or an environment variable with an
invalid value, stops the command with exit code 1 and an error naming the
problem. A missing file is not an error.
