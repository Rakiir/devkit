# code licenses

List the license of a project and of its installed dependencies, and
enforce a license policy.

## Usage

```
devkit code licenses [dir] [flags]
```

Reads the project's license from its license files (`LICENSE`, `LICENCE`,
`COPYING`, `UNLICENSE`, with any extension) and from the `license` field of
`package.json`, `composer.json`, `Cargo.toml` and `pyproject.toml`.

Dependencies are read from what is already installed:

| Ecosystem | Where |
| --- | --- |
| `npm` | `node_modules/*/package.json` and `node_modules/@scope/*/package.json` (`license` field, else a license file) |
| `composer` | `vendor/composer/installed.json` |
| `pypi` | `.venv`, `venv` or `env`: `site-packages/*.dist-info/METADATA` (`License-Expression`, `License`, classifiers, else a license file) |
| `go` | Each module required by `go.mod`, in `vendor/` or the module cache (`GOMODCACHE`, `GOPATH/pkg/mod` or `~/go/pkg/mod`) |
| `cargo` | Each registry crate of `Cargo.lock`, in the Cargo registry (`CARGO_HOME` or `~/.cargo`) |

**Nothing is downloaded and no package manager is run.** Install the
dependencies first (`npm install`, `go mod download`, ...). When a manifest
declares dependencies that are not installed, a warning says so; a Go module
or crate missing from the cache is listed as `UNKNOWN (not downloaded)`.

License texts are recognized by their wording: MIT, Apache-2.0,
BSD-2-Clause, BSD-3-Clause, ISC, 0BSD, MPL-2.0, EPL, GPL-2.0, GPL-3.0,
LGPL, AGPL-3.0, Unlicense, CC0-1.0, BSL-1.0, Zlib and a few more. An
`SPDX-License-Identifier:` line wins. Anything else is `UNKNOWN`. This is
an aid for reviews, not legal advice.

## Policies

`--deny` and `--allow` take SPDX identifiers or globs (`GPL-*`), compared
without regard to case; `-only` and `-or-later` suffixes are ignored, so
`GPL-3.0` also matches `GPL-3.0-or-later`.

- An expression such as `MIT OR GPL-3.0` passes when one alternative
  passes; `MIT AND GPL-3.0` needs both.
- With `--allow`, any other license fails, and so does `UNKNOWN`.
- With `--deny` only, `UNKNOWN` passes.

The command exits with code 1 when a dependency breaks the policy, so it
can guard a CI job.

## Examples

```sh
devkit code licenses
devkit code licenses --deny 'GPL-*,AGPL-*'
devkit code licenses --allow MIT,Apache-2.0,'BSD-*',ISC --only npm
devkit code licenses -q --deny 'AGPL-*'     # only the violations
devkit code licenses --json | jq '.counts'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--deny` | | Fail on these licenses |
| `--allow` | | Fail on any license but these (`UNKNOWN` fails too) |
| `--only` | all | Only these ecosystems: `npm`, `composer`, `pypi`, `go`, `cargo` |

## Output

```
project  MIT  (LICENSE)

go   github.com/spf13/cobra      v1.10.2  Apache-2.0
go   github.com/BurntSushi/toml  v1.6.0   MIT
npm  left-pad                    1.3.0    WTFPL       not in the allowed licenses
```

A summary such as `23 dependencies: 16 MIT, 4 BSD-3-Clause, 2 Apache-2.0,
1 UNKNOWN` goes to stderr. With `--quiet`, only dependencies that break the
policy are listed.

With `--json`:

```json
{
  "project": [{ "license": "MIT", "source": "LICENSE" }],
  "packages": [
    {
      "name": "github.com/spf13/cobra",
      "version": "v1.10.2",
      "ecosystem": "go",
      "license": "Apache-2.0",
      "source": "/home/me/go/pkg/mod/github.com/spf13/cobra@v1.10.2/LICENSE.txt"
    }
  ],
  "counts": { "Apache-2.0": 1 },
  "unknown": 0,
  "violations": 0,
  "not_installed": []
}
```

A package that breaks the policy has a `violation` field. `not_installed`
lists ecosystems declared by a manifest but not installed.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, and no dependency breaks the policy |
| 1 | A dependency breaks `--deny` or `--allow`, or the directory does not exist |
| 2 | An invalid pattern or ecosystem |
