# docker cleanup

Remove stopped containers, unused images and other leftovers.

## Usage

```
devkit docker cleanup [flags]
```

Lists Docker resources that nothing uses. **Nothing is removed without
`--yes`** (or `-y`): run the command once to see the list, then again with
`--yes`. With `--interactive` (`-i`) you choose the items in a list instead
(all start selected), and pressing enter removes the ones you chose.

Unlike `docker system prune`, it removes exactly the items it listed, by
ID, and never forces.

## Examples

```sh
devkit docker cleanup                       # preview
devkit docker cleanup --yes
devkit docker cleanup -i                    # choose in a list
devkit docker cleanup --all-images --older-than 7d -y
devkit docker cleanup --only containers,images --json
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-y, --yes` | off | Really remove. Cannot be set in the config file |
| `--dry-run` | off | Only list, even with `--yes` or `-i` |
| `-i, --interactive` | off | Choose what to remove in a list (needs a terminal) |
| `--all-images` | off | Also remove tagged images that no remaining container uses |
| `--volumes` | off | Also remove unused anonymous volumes, and those of removed containers |
| `--only` | all | Limit to these kinds: `containers`, `images`, `networks`, `volumes`, `build-cache` |
| `--older-than` | | Keep anything created more recently, for example `24h` or `7d` (not volumes) |

## What is removed

| Kind | Default | With flags |
| --- | --- | --- |
| `containers` | Stopped containers: exited, created or dead. Never running or paused ones | |
| `images` | Dangling images (untagged layers left by rebuilds) | `--all-images`: every image no remaining container uses (it must be pulled or built again) |
| `networks` | Custom networks no container is connected to | |
| `volumes` | Nothing | `--volumes`: unused anonymous volumes |
| `build-cache` | The builder cache | `--older-than` limits it to older entries |

**Named volumes are never removed.** They usually hold data such as a
database. The command tells you how many unused ones there are; remove one
yourself with `docker volume rm <name>` if you are sure.

## Safety

- Without `--yes` or a choice made with `-i`, nothing is removed. `--yes` in
  the config file is ignored with a warning.
- Items are removed one by one by ID, without `--force`. If a container was
  started since the preview, or a new container uses an image, Docker
  refuses and the item is reported as failed; the others are still removed.
- Running containers are never touched.

## Output

```
containers   7ef7aafc2573  old-migration                Exited (0) 3 days ago
images       c148a16b2015  <none>              12.4 MiB
networks     da77cb62d910  test_default
build-cache  -             build cache          1.4 GiB
4 items (1.4 GiB or more). Nothing was removed; run again with --yes to remove them.
```

Sizes are known for images and the build cache only, so the total is a
lower bound. With `--json`:

```json
{
  "items": [
    {"kind": "containers", "id": "7ef7aafc2573", "name": "old-migration", "created": "2026-12-16T10:00:00Z", "status": "planned", "note": "Exited (0) 3 days ago"},
    {"kind": "images", "id": "c148a16b2015", "name": "<none>", "size": 13002342, "created": "2026-12-01T10:00:00Z", "status": "planned"}
  ],
  "named_volumes_kept": 1,
  "dry_run": true,
  "size": 13002342,
  "planned": 2,
  "removed": 0,
  "failed": 0
}
```

`status` is `planned` (preview), `removed` or `failed` (with a `note`).

## Exit codes

| Code | When |
| --- | --- |
| 0 | The preview was shown, or every item was removed |
| 1 | An item could not be removed, a docker command failed, or the list was canceled |
| 2 | An unknown `--only` kind, a bad `--older-than`, or `-i` without a terminal |
| 3 | `docker` is not installed or the daemon cannot be reached |
