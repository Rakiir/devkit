# file hash

Calculate file checksums.

## Usage

```
devkit file hash [file...] [flags]
```

Hashes each file, or stdin when no file (or `-`) is given. Files are read in
a stream, so large files use little memory.

## Algorithms

`md5`, `sha1`, `sha224`, `sha256` (default), `sha384`, `sha512`, `sha3-256`,
`sha3-512`. Names are case-insensitive and `SHA-256` style works too.

MD5 and SHA-1 are offered only for comparing with published checksums; they
are not safe against deliberate tampering.

## Examples

```sh
devkit file hash go.mod go.sum
devkit file hash -a sha512 release.tar.gz
devkit file hash release.tar.gz --verify 5891b5b522d5df08...
curl -sL https://example.com/file | devkit file hash
devkit file hash *.tar.gz > SHA256SUMS && sha256sum -c SHA256SUMS
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-a, --algorithm` | `sha256` | Hash algorithm |
| `--verify` | | Expected hash for a single file; case and surrounding spaces are ignored |

## Output

The same layout as `sha256sum`, so the output can be checked with it:

```
5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03  hello.txt
```

With `--quiet` only the hashes are printed. With `--verify` the output is
`hello.txt: OK` or `hello.txt: FAILED`.

With `--json`:

```json
{
  "algorithm": "sha256",
  "files": [
    {"path": "hello.txt", "hash": "5891b5b5..."},
    {"path": "missing.txt", "error": "missing.txt: no such file or directory"}
  ]
}
```

With `--verify`, `expected` and `match` are added.

Files that cannot be read (missing, a directory, permission denied) are
reported on stderr and the other files are still hashed.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Every file was hashed (and matched, with `--verify`) |
| 1 | A file could not be read, or `--verify` did not match |
| 2 | Unknown algorithm, `--verify` with more than one file, or stdin is a terminal with no file |
