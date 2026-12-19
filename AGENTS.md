# DevKit: AI Agent Development Instructions

This file is the source of truth for anyone, human or AI agent, working on
this repository. Read it fully before making changes.

## Current state

- **Phases 1 to 6 are implemented**: foundation, universal, environment,
  Git and project utilities, Docker, interactive selection and
  benchmarking, then the rest of the command catalog of section 4 (network
  diagnostics, `git changelog`/`worktree`, `file size`/`duplicates`/`diff`,
  `data yaml`/`xml`/`jwt`, `env versions`/`path`/`diff`, `code licenses`).
  See [CHANGELOG.md](CHANGELOG.md).
- Pushing a `v*` tag publishes a GitHub release with binaries
  (`.github/workflows/release.yml`).
- Next up: nothing is scheduled. New commands must answer the question in
  section 14.

## Repository layout

```
cmd/devkit/          main package: wires the process (args, env, stdio) into internal/cli
internal/cli/        Cobra commands, global flags, settings resolution, error rendering
internal/config/     config file location, YAML parsing, precedence resolution
internal/output/     Printer: human vs JSON results, stderr diagnostics, colors, slog logger
internal/clierr/     structured errors and exit codes
internal/buildinfo/  version metadata (ldflags + debug.BuildInfo)
internal/data/       logic for `data` commands (uuid, timestamp, jsonfmt, yamlfmt, xmlfmt, codec, jwt)
internal/file/       logic for `file` commands (hash, large, size, dupes, diff, clean)
internal/code/       logic for `code` commands (todo, stats, deps, secrets, licenses)
internal/git/        logic for `git` commands (summary, cleanup, backup, changelog, worktree); repo runs git, gittest builds test repos
internal/srcfiles/   lists a project's files, honoring .gitignore inside a Git repository
internal/docker/     docker CLI client and parsing (cleanup in docker/cleanup, fakes in docker/dockertest)
internal/tui/picker/ Bubble Tea list for interactive selection (only when stdin and stderr are terminals)
internal/bench/      timing for the bench command
internal/netutil/    logic for `net` commands (ipaddr, dnslookup, tcping, port, httpcheck, sslcheck)
internal/env/        logic for `env` commands (doctor and its tool versions, envcheck, pathenv, envdiff)
internal/dotenv/     parser for .env files
internal/fsutil/     helpers shared by commands that walk directory trees
docs/                user documentation, one file per command under docs/commands/
```

## How to add a command

1. Put the business logic in its own package (for example `internal/data/uuid`)
   with plain Go functions and types. It must not import Cobra.
2. Add the Cobra wiring in `internal/cli/<namespace>.go` as a method on `*app`,
   so it can reach `a.printer`, `a.name` and `a.examples(...)`. Create the
   namespace with `groupCommand(...)` if it does not exist yet.
3. Write results through `a.printer.Result(data, humanFunc)`. Return errors;
   never print them yourself. Read a value-or-stdin input with
   `a.readInput(args, ...)` (it refuses to wait on a terminal), and write
   exact bytes (decoded or binary data) to `a.printer.RawStdout()`. Use
   `a.env.Now` instead of `time.Now` so tests can fix the clock. Use `clierr.Usage` for bad input (exit 2) and
   `clierr.Environment` for missing tools or a broken environment (exit 3).
4. Destructive commands list what they would do and act only with
   `--yes`/`-y`; mark such flags with `noConfig(...)` so the config file
   cannot set them. Platform-specific code goes in `_linux.go`,
   `_windows.go` (or build-tagged) files that return the same types, with
   parsers kept in untagged files so they are tested on every OS.
5. Use `a.examples(...)` for the `Example` field. Never write the literal
   program name in help text: it comes from `DEVKIT_COMMAND`.
6. Use `cmd.Context()` for anything cancelable or slow.
7. Do not define `PersistentPreRun(E)` on subcommands: it would replace the
   root hook that loads configuration.
8. Add tests for the logic package and for the CLI wiring (see
   `internal/cli/cli_test.go` for the in-process harness).
9. Add `docs/commands/<namespace>-<command>.md` and update the README and
   CHANGELOG.

Checks to run before every commit:

```sh
gofmt -l .        # must print nothing
go vet ./...
go test -race ./...
GOOS=windows go vet ./... && GOOS=darwin go vet ./...
```

---

# Specification

## 1. Project Overview

Develop a cross-platform command-line toolkit called DevKit (working name).

The goal is to create a collection of universally useful developer utilities
that eliminate common annoyances, automate repetitive tasks, and simplify
everyday development workflows.

This is a general-purpose developer toolbox, not exclusively a DevOps tool. It
should be useful regardless of programming language, framework, operating
system, or project.

### Core Principles

- Prioritize practical, frequently encountered problems.
- Prefer simplicity over unnecessary complexity.
- Minimize external dependencies.
- Provide intuitive commands and helpful error messages.
- Support automation, scripting, and terminal pipelines.
- Never perform destructive operations without explicit user intent.
- Favor cross-platform implementations.
- Build a cohesive toolkit rather than unrelated scripts.

## 2. Technology Stack

Use:

- Language: Go
- CLI Framework: Cobra
- Terminal Styling: Lip Gloss
- Interactive Terminal UI: Bubble Tea, when appropriate
- Testing: Go standard testing package
- CI/CD: GitHub Actions

Prefer Go standard library functionality whenever practical. Introduce
third-party dependencies only when they provide meaningful benefits.

The application must compile into standalone executables without requiring an
external runtime.

## 3. Cross-Platform Support

Support:

- Windows
- Linux
- macOS

Avoid platform-specific implementations whenever possible.

When platform-specific functionality is necessary:

- Isolate implementations.
- Use Go build constraints where appropriate.
- Provide equivalent functionality across platforms whenever practical.
- Document platform limitations.

Verify builds for all supported platforms through automated CI.

## 4. CLI Architecture

Use Cobra with a modular command structure.

Organize commands into logical namespaces:

```
devkit
├── git
│   ├── cleanup
│   ├── summary
│   ├── backup
│   ├── changelog
│   └── worktree
├── file
│   ├── size
│   ├── large
│   ├── duplicates
│   ├── clean
│   ├── hash
│   └── diff
├── net
│   ├── ip
│   ├── dns
│   ├── ping
│   ├── http
│   ├── port
│   └── ssl
├── data
│   ├── json
│   ├── yaml
│   ├── xml
│   ├── base64
│   ├── url
│   ├── timestamp
│   ├── uuid
│   └── jwt
├── docker
│   ├── cleanup
│   ├── stats
│   ├── shell
│   ├── logs
│   └── disk
├── env
│   ├── check
│   ├── doctor
│   ├── versions
│   ├── path
│   └── diff
└── code
    ├── todo
    ├── stats
    ├── secrets
    ├── dependencies
    └── licenses
```

This is an initial organizational structure, not a rigid requirement. Commands
may be added or reorganized as the project evolves.

Each command should have its own implementation, documentation, and tests.

Keep CLI presentation and argument parsing separate from business logic.
Command implementations should be independently testable without requiring
Cobra.

## 5. Configurable Executable Name

Critical requirement: The logical CLI command name must be configurable through
an environment variable.

Default command name: `devkit`

Environment variable: `DEVKIT_COMMAND=mytools`

When configured, help text, usage examples, error messages, and shell
completions should use "mytools" instead of "devkit".

Example:

```
mytools git cleanup
mytools data uuid
mytools env doctor
```

### Implementation Requirements

- Use `DEVKIT_COMMAND` to determine the logical command name.
- Default to `devkit` when unset or empty.
- Read the variable at application startup.
- Derive all user-facing command references from one shared configuration
  value.
- Do not hardcode "devkit" into help text, examples, or generated completions.
- Ensure shell completion generation uses the configured name.

Important: Changing an environment variable does not rename an installed
executable. The implementation must distinguish the physical executable
filename from its logical command name.

Document how users can create an alias, symlink, or shell function when the
configured name differs from the installed binary name.

## 6. Global CLI Conventions

Implement the following global flags where applicable:

- `--help`: Display documentation.
- `--version`: Display application version.
- `--verbose`: Enable diagnostic output.
- `--quiet`: Suppress nonessential output.
- `--json`: Produce machine-readable JSON.
- `--no-color`: Disable terminal colors.

### Output Standards

Human-readable output should be concise, consistent, and easy to scan.

JSON output must:

- Be valid JSON.
- Avoid decorative formatting.
- Use predictable field names.
- Provide structured errors where appropriate.

### Exit Codes

Establish consistent exit codes:

- `0`: Success.
- `1`: General error.
- `2`: Invalid arguments or usage.
- `3`: External dependency or environment failure.

Document additional codes when necessary.

### Input/Output

Where practical, commands should support:

- Reading from stdin.
- Writing results to stdout.
- Writing errors and diagnostics to stderr.
- Unix-style piping and composition.

Avoid requiring interactive input in noninteractive environments.

## 7. Configuration

Support an optional user-level YAML configuration file.

Locations:

- Linux/macOS: `~/.config/devkit/config.yaml`
- Windows: `%APPDATA%/devkit/config.yaml`

Support preferences such as:

- Default output format.
- Color preferences.
- Verbosity.
- Command-specific defaults.

Configuration precedence:

1. Explicit command-line arguments.
2. Environment variables.
3. Configuration file.
4. Built-in defaults.

The application must work without a configuration file.

## 8. Development Roadmap

Implement features incrementally. Do not attempt to build the entire command
catalog simultaneously.

### Phase 1: Foundation (done)

- Cobra application structure.
- Version management.
- Configurable command name.
- Global flags.
- Configuration loading.
- Logging and error handling.
- Human-readable and JSON output.
- Cross-platform builds.
- Automated tests.

### Phase 2: Universal Utilities (done)

Prioritize:

1. `data uuid` - Generate UUIDs.
2. `data timestamp` - Convert Unix timestamps and dates.
3. `data json` - Format and validate JSON.
4. `data base64` - Encode/decode Base64.
5. `data url` - Encode/decode URLs.
6. `file hash` - Calculate file checksums.
7. `file large` - Find large files.
8. `code todo` - Find TODO, FIXME, HACK, and XXX comments.

### Phase 3: Environment Utilities (done)

1. `net port` - Identify processes occupying ports.
2. `env doctor` - Diagnose development environments.
3. `env check` - Validate environment variables.
4. `net http` - Test HTTP endpoints.
5. `file clean` - Remove common build artifacts and caches.

### Phase 4: Git and Project Utilities (done)

1. `git summary` - Overview of a repository.
2. `git cleanup` - Delete merged local branches.
3. `git backup` - Save a repository to a bundle file.
4. `code stats` - Count lines of code per language.
5. `code dependencies` - List declared dependencies.
6. `code secrets` - Find committed credentials.
7. `file clean --all` - Also remove `dist`, `out` and `coverage`.
8. Release workflow: binaries attached to a GitHub release for each tag.

### Phase 5: Advanced Utilities (done)

1. `docker disk`, `docker cleanup`, `docker stats`, `docker shell`,
   `docker logs` - Docker management through the docker CLI.
2. Interactive selection: a filterable picker for `docker shell`,
   `docker logs`, `docker cleanup -i` and `git cleanup -i`.
3. `bench` - Time and compare commands.

### Phase 6: Remaining Catalog (done)

1. `net ip`, `net dns`, `net ping` (TCP), `net ssl` - Network diagnostics.
2. `git changelog`, `git worktree`.
3. `file size`, `file duplicates`, `file diff`.
4. `data yaml`, `data xml`, `data jwt`.
5. `env versions`, `env path`, `env diff`.
6. `code licenses`, and `code todo` honoring `.gitignore`.

## 9. Safety Requirements

Safety is especially important for filesystem, Git, Docker, and
process-management commands.

- Require explicit user intent for destructive operations.
- Provide `--dry-run` wherever practical.
- Never silently overwrite existing files.
- Never delete files outside the intended target scope.
- Clearly identify what will be modified or removed.
- Never expose secrets in terminal output.
- Avoid printing environment variable values during diagnostics.
- Never automatically execute commands discovered in project files.
- Validate user-provided paths and inputs.

Commands that terminate processes, delete files, remove branches, or clean
Docker resources must make their scope explicit.

## 10. Testing Requirements

Every command must have automated tests.

Cover:

- Normal operation.
- Invalid input.
- Missing dependencies.
- Missing files.
- Permission errors.
- Platform-specific behavior.
- JSON output.
- Exit codes.
- Destructive operation safeguards.

Prefer isolated unit tests. Add integration tests where necessary.

A command is not complete until its tests pass.

## 11. Documentation

Maintain:

- `README.md`: Overview, installation, and basic usage.
- `CONTRIBUTING.md`: Development and contribution guidelines.
- `CHANGELOG.md`: Version history.
- `docs/`: Detailed command documentation.
- `LICENSE`: Project licensing terms.

Every command must document:

- Description and purpose.
- Usage examples.
- Arguments and flags.
- Expected output.
- Exit code behavior.
- Platform limitations, if applicable.

Keep documentation synchronized with implementation changes.

## 12. Code Quality

Follow standard Go conventions.

Additional requirements:

- Keep functions small and focused.
- Avoid unnecessary abstractions.
- Separate CLI presentation from business logic.
- Reuse shared functionality.
- Avoid global mutable state.
- Use `context.Context` for cancelable or time-sensitive operations.
- Handle errors explicitly.
- Use structured error types where beneficial.
- Run `gofmt` and `go vet`.
- Maintain meaningful test coverage.
- Keep dependencies minimal and up to date.

Do not introduce abstractions to solve hypothetical future problems.

## 13. AI Agent Development Workflow

When working on this project:

1. Inspect the existing repository before making changes.
2. Read existing documentation and agent instructions.
3. Understand the architecture before introducing new patterns.
4. Implement one logical feature at a time.
5. Write tests alongside implementation.
6. Run formatting, tests, and static analysis.
7. Verify cross-platform compilation for platform-sensitive changes.
8. Update documentation.
9. Summarize changes and outstanding issues.

Do not rewrite working infrastructure without a compelling reason.

Do not introduce unrelated features or breaking changes without justification
and documentation.

When requirements are ambiguous, choose the simplest implementation consistent
with this specification.

## 14. Long-Term Vision

The goal is a mature, reliable, cross-platform developer toolkit containing
dozens of practical commands.

The experience should feel cohesive and polished, with a consistent interface
and predictable behavior.

Prioritize quality, usability, maintainability, and portability over the
number of commands.

Every addition should answer one question:

**Does this make a developer's everyday work meaningfully easier?**
