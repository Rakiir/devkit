# Contributing to DevKit

Thanks for helping. DevKit aims to be a small number of polished, reliable
commands rather than a large number of rough ones.

## Before you start

Read [AGENTS.md](AGENTS.md). It holds the specification, the roadmap and the
step-by-step recipe for adding a command. Work on one logical feature at a
time, in roadmap order.

## Development setup

You need Go 1.26 or newer. No other tools are required.

```sh
go build ./...
go run ./cmd/devkit --help
```

## Checks

Run all of these before opening a pull request. CI runs the same checks on
Linux, macOS and Windows and cross-compiles for six targets.

```sh
gofmt -l .                     # must print nothing
go vet ./...
go test -race ./...
go mod tidy                    # must not change go.mod or go.sum
GOOS=windows go vet ./...
GOOS=darwin go vet ./...
```

Use `go test -short ./...` to skip the test that builds the real binary.

## Rules of thumb

- Keep business logic out of `internal/cli`. Logic packages must not import
  Cobra and must be testable on their own.
- Never hardcode the program name in user-facing text; use `a.name` or
  `a.examples(...)`.
- Results go to stdout through `Printer.Result`; everything else goes to
  stderr. Every result must have a JSON form.
- Return `clierr` errors with the right exit code instead of printing errors.
- Destructive commands need explicit intent, a `--dry-run` where practical,
  and tests for their safeguards.
- Never print environment variable values or secrets.
- Prefer the standard library. Justify any new dependency in the PR.
- Add documentation in `docs/commands/` and an entry in `CHANGELOG.md`.

## Releasing

1. Move the `[Unreleased]` entries in `CHANGELOG.md` under a new version
   heading and merge that to `main`.
2. Tag the merge commit and push the tag:

   ```sh
   git tag v0.4.0
   git push origin v0.4.0
   ```

The release workflow tests on all three platforms, builds archives for
linux, darwin and windows on amd64 and arm64 with the version stamped in,
and publishes a GitHub release with generated notes and a `SHA256SUMS`
file. Tags with a hyphen (`v0.4.0-rc.1`) become prereleases.

## Commit and PR style

Small, focused commits with a short imperative subject line. A PR should
explain what changed, why, and how it was tested.
