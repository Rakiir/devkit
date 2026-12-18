# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Phase 3 environment utilities:
  - `net port`: list the processes listening on ports on Linux (`/proc`),
    Windows (system socket tables) and macOS (`lsof`), with `--kill` to stop
    them (needs `--yes`).
  - `env doctor`: check installed tools and versions, versions required by
    `go.mod`, `.nvmrc`, `package.json` and other project files, `PATH`
    problems, Git identity and the Docker daemon.
  - `env check`: check that the variables in `.env.example` (or named on
    the command line) are set, without printing values.
  - `net http`: send a request and report status, timings, redirects and
    the TLS certificate, with credentials redacted.
  - `file clean`: remove build artifacts and caches that sit beside their
    project file; previews unless `--yes`, with `--node` and `--venv` for
    dependencies.
- Flags that express explicit intent (`--yes`, `--kill`) cannot be set in
  the config file; they are ignored there with a warning.
- `golang.org/x/sys` is now a direct dependency (Windows socket tables).
- Phase 2 universal utilities:
  - `data uuid`: generate version 4 or time-ordered version 7 UUIDs.
  - `data timestamp`: convert Unix timestamps (unit auto-detected) and
    dates in common layouts, in any time zone.
  - `data json`: pretty-print, compact, sort keys and validate JSON,
    including newline-delimited JSON, with line and column in errors.
  - `data base64`: encode and decode Base64 (standard or URL-safe,
    lenient decoding, binary-safe output).
  - `data url`: percent-encode and decode in component, form or path mode.
  - `file hash`: checksums with MD5, SHA-1, SHA-2 and SHA-3, in
    `sha256sum`-compatible output, with `--verify`.
  - `file large`: list the largest files with size filters and exclusions.
  - `code todo`: find TODO, FIXME, HACK and XXX comments, with authors.
- `Printer.RawStdout` for commands that write exact bytes.
- `Env.Now`, an injectable clock for commands that use the current time.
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

### Fixed

- Wrong argument counts reported by Cobra ("accepts at most 1 arg(s)")
  are now usage errors with exit code 2 instead of 1.
