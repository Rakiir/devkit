# bench

Time commands and compare them.

## Usage

```
devkit bench [flags] <command>...
devkit bench [flags] -- <program> [args...]
```

Runs each command several times and reports the mean and standard
deviation, the median and range, and the mean user and system CPU time.
With several commands, a summary says how many times faster the fastest one
is than each of the others.

- Each quoted argument is one command line, run through the shell
  (`sh -c` on Linux and macOS, `cmd /C` on Windows).
- After `--`, the rest is one program and its arguments, run without a
  shell. This keeps the shell's start-up time (a few milliseconds) out of
  the measurement.

Only run commands you trust: they run exactly as given, as many times as
asked.

## Examples

```sh
devkit bench "sleep 0.1"
devkit bench -r 20 "grep -r TODO ." "rg TODO"
devkit bench --warmup 2 -- go build ./...
devkit bench "npm test" --ignore-failure --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-r, --runs` | 10 | Timed runs per command |
| `-w, --warmup` | 1 | Untimed runs first, to fill caches |
| `--ignore-failure` | off | Keep timing when a run exits with a non-zero code |
| `--show-output` | off | Show the commands' output (on stderr); otherwise it is discarded |

## Output

```
grep -r TODO .
  time    412.3 ms ± 8.1 ms  (mean ± σ, 10 runs)
  range   401.0 ms … 428.7 ms  (median 410.9 ms)
  cpu     user 180.2 ms, system 225.4 ms  (mean)

rg TODO
  time    38.4 ms ± 1.2 ms  (mean ± σ, 10 runs)
  range   36.9 ms … 40.8 ms  (median 38.1 ms)
  cpu     user 61.0 ms, system 40.3 ms  (mean)

rg TODO is the fastest:
  10.74 ± 0.40 times faster than grep -r TODO .
```

Progress lines (`benchmark 1/2: ...`) go to stderr. With `--json`, times are
in seconds:

```json
{
  "results": [
    {"command": "rg TODO", "runs": 10, "mean": 0.0384, "stddev": 0.0012, "median": 0.0381,
     "min": 0.0369, "max": 0.0408, "user": 0.061, "system": 0.0403, "times": [0.0381, ...], "failures": 0}
  ],
  "fastest": "rg TODO",
  "comparison": [{"command": "grep -r TODO .", "ratio": 10.74, "stddev": 0.40}]
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Every command was timed |
| 1 | A run exited with a non-zero code (without `--ignore-failure`), or the benchmark was interrupted |
| 2 | No command, a bad `--runs` or `--warmup`, or both quoted commands and `--` |
| 3 | The program after `--` was not found |

## Platform notes

CPU times come from the operating system. On Windows, child processes of
`cmd /C` may not be fully counted.
