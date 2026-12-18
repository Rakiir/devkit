# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Phase 1 foundation:
  - Cobra application with `version`, `config path`, `config show` and
    `completion` commands.
  - Configurable logical command name through `DEVKIT_COMMAND`, used in help,
    examples, errors and shell completions.
  - Global flags `--help`, `--version`, `--verbose`, `--quiet`, `--json` and
    `--no-color`.
  - Optional YAML configuration file with precedence flags > environment >
    file > defaults, including per-command flag defaults.
  - Human-readable and JSON output, structured JSON errors, and `slog`
    diagnostics on stderr.
  - Exit codes 0 (success), 1 (general), 2 (usage) and 3 (environment).
  - Version metadata from `-ldflags` or Go build info.
  - CI on Linux, macOS and Windows, and cross-compiled builds for
    linux, darwin and windows on amd64 and arm64.
