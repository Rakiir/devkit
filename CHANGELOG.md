# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Phase 6, the rest of the command catalog:
  - `net ip`: local addresses with scope and the primary one; `--public`
    asks a web service for the public address.
  - `net dns`: A, AAAA, CNAME, MX, TXT, NS, SRV and PTR records, from the
    system resolver or `--server`.
  - `net ping`: TCP connect time to a host and port, with loss and
    min/avg/max; no privileges needed.
  - `net ssl`: a server's certificate, chain, protocol and trust, with
    `--min-days` to fail on certificates about to expire.
  - `git changelog`: Markdown changelog since the last tag, grouped by
    Conventional Commits type, with breaking changes first.
  - `git worktree`: work trees with branch and state; `--prune --yes`
    removes records of deleted ones.
  - `file size`: what takes the space in a folder, largest first.
  - `file duplicates`: files with identical content and the space wasted;
    read-only.
  - `file diff`: unified diff of two files (`-w`, `-U`, stdin) or a
    comparison of two folders; exits 1 when they differ.
  - `data yaml`: format and validate YAML keeping comments, convert YAML
    to JSON (`--to-json`) and JSON to YAML.
  - `data xml`: format and validate XML, keeping mixed content as is.
  - `data jwt`: decode a JWT and, with `--key`, verify HS, RS, PS, ES and
    EdDSA signatures and expiry.
  - `env versions`: installed versions of about 30 developer tools.
  - `env path`: PATH entries with problems, and `--which` to see which
    executable runs and which are shadowed.
  - `env diff`: compare two .env files, or one with the environment,
    without printing values.
  - `code licenses`: licenses of the project and its installed npm,
    Composer, Python, Go and Rust dependencies, with `--deny`/`--allow`
    policies.

- Phase 5 advanced utilities:
  - `docker disk`: space used by images, containers, volumes and build
    cache, and how much is reclaimable.
  - `docker cleanup`: remove stopped containers, dangling (or with
    `--all-images`, unused) images, unused networks, anonymous volumes
    (`--volumes`) and build cache, by ID and never forced; previews unless
    `--yes`, with `--only`, `--older-than` and `-i`. Named volumes are never
    removed.
  - `docker stats`: one sample of CPU, memory, network and block I/O per
    running container, sortable.
  - `docker shell`: bash or sh in a running container, or a command after
    `--`; containers can be named by part of their name.
  - `docker logs`: tail, follow, `--since`, `--grep` and JSON lines.
  - Interactive selection: a filterable list (Bubble Tea) used when a
    container is not named or ambiguous, and by `docker cleanup -i` and
    `git cleanup -i`. It only appears when stdin and stderr are terminals.
  - `bench`: time commands, with warm-up runs, mean, σ, median, range,
    CPU time and a speed comparison.
- `charm.land/bubbletea/v2` is now a dependency (interactive selection).
- Phase 4 Git and project utilities:
  - `git summary`: branch and upstream, operation in progress, working
    tree changes, stashes, branches, tags, remotes (credentials removed)
    and recent commits.
  - `git cleanup`: delete local branches merged into the base branch;
    previews unless `--yes`, with `--gone` for squash-merged branches,
    `--fetch`, `--keep` and protected names. Prints each commit so a branch
    can be restored.
  - `git backup`: save every branch, tag and stash to a verified bundle
    file, plus a patch of uncommitted changes; never overwrites.
  - `code stats`: lines of code, comments and blanks per language.
  - `code dependencies`: dependencies declared in go.mod, package.json,
    pyproject.toml, requirements files, Pipfile, Cargo.toml, composer.json,
    Gemfile, pom.xml and .NET projects, with lock file detection.
  - `code secrets`: find tokens, private keys and hard-coded passwords,
    masked in the output; exits 1 on findings.
  - `code stats`, `code dependencies` and `code secrets` honor
    `.gitignore` inside a Git repository (`--no-ignore` to read
    everything).
- `file clean --all` also removes `dist`, `out` and `coverage` folders that
  sit beside a project file.
- Release workflow: pushing a `v*` tag publishes a GitHub release with
  archives for six platforms and a `SHA256SUMS` file.
- `github.com/BurntSushi/toml` is now a dependency (pyproject.toml,
  Pipfile and Cargo.toml).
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

### Changed

- `code todo` honors `.gitignore` inside a Git repository, like
  `code stats`, `code dependencies` and `code secrets`; `--no-ignore`
  reads everything.

### Fixed

- Wrong argument counts reported by Cobra ("accepts at most 1 arg(s)")
  are now usage errors with exit code 2 instead of 1.
