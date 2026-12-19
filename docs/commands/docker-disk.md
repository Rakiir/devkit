# docker disk

Show the disk space Docker uses.

## Usage

```
devkit docker disk
```

Lists the space used by images, containers, local volumes and the build
cache, and how much of it is reclaimable: not used by a running or existing
container. Read-only. Needs the `docker` CLI and a reachable daemon; it uses
whatever context or `DOCKER_HOST` your `docker` command uses.

## Output

```
Type           Total  Active       Size  Reclaimable
Images            12       4    3.1 GiB      2.2 GiB
Containers         6       2   48.0 MiB     40.1 MiB
Local Volumes      3       1  512.0 MiB    201.3 MiB
Build Cache       40       0    1.4 GiB      1.4 GiB
Total                           5.0 GiB      3.8 GiB
run 'devkit docker cleanup' to see what can be removed
```

Sizes use powers of 1024. The hint goes to stderr. With `--json`:

```json
{
  "types": [
    {"type": "Images", "total": 12, "active": 4, "size": 3328599654, "reclaimable": 2362232012}
  ],
  "size": 5368709120,
  "reclaimable": 4080218931
}
```

Sizes are in bytes, converted from the rounded values Docker reports.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | A docker command failed |
| 2 | Unexpected arguments |
| 3 | `docker` is not installed or the daemon cannot be reached |
