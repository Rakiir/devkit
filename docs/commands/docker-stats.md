# docker stats

Show CPU, memory, network and disk use of running containers.

## Usage

```
devkit docker stats [container...] [--sort cpu|mem|name]
```

Takes one sample of every running container (or the named ones) and
prints it as a table, busiest first. Unlike `docker stats`, it does not
keep refreshing, so it works in scripts.

## Examples

```sh
devkit docker stats
devkit docker stats web db --sort mem
devkit docker stats --json | jq '.[] | select(.mem_percent > 80) | .name'
```

## Output

```
Name             CPU                  Memory  Mem %        Net rx/tx    Block r/w  PIDs
app-worker-1   38.2%  512.0 MiB / 15.7 GiB   3.2%  1.2 MiB / 88 KiB  0 B / 4 KiB    12
app-db-1        2.1%  210.4 MiB / 15.7 GiB   1.3%  640 KiB / 1 MiB   2 MiB / 9 MiB  31
```

Memory is shown against the container's limit (the host's memory when it
has none). Network and block I/O are totals since the container started.
With `--json`, an array of objects with `id`, `name`, `cpu_percent`,
`mem_usage`, `mem_limit`, `mem_percent`, `net_rx`, `net_tx`, `block_read`,
`block_write` (bytes) and `pids`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success, including when no containers are running |
| 1 | A docker command failed, for example an unknown container |
| 2 | A bad `--sort` value |
| 3 | `docker` is not installed or the daemon cannot be reached |
