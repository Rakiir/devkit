# docker shell

Open a shell in a running container.

## Usage

```
devkit docker shell [container] [flags] [-- command...]
```

Starts `bash` in the container when the image has it, otherwise `sh`.
After `--`, runs that command instead (with stdin attached, so pipes work).

## Choosing the container

The container can be given as:

- its exact name;
- an ID prefix (3 characters or more);
- part of its name: `web` finds `myapp-web-1`, the name Docker Compose gives.

Without a container, or when several match, a list appears to pick from
(type to filter, enter to choose, esc to cancel). When only one container
is running it is used. Outside a terminal there is no list: the command
fails and names the candidates.

## Examples

```sh
devkit docker shell                     # pick from a list
devkit docker shell web
devkit docker shell db --user postgres
devkit docker shell web --shell zsh
devkit docker shell web -- env
echo 'select 1' | devkit docker shell db -- psql -U postgres
```

## Flags

| Flag | Description |
| --- | --- |
| `--shell` | Shell to start instead of bash/sh |
| `-u, --user` | User to run as (name or `uid[:gid]`) |
| `-w, --workdir` | Working directory inside the container |

A terminal (`-t`) is allocated when stdin and stdout are terminals.

## Exit codes

| Code | When |
| --- | --- |
| 0 | The shell ended (its own exit status is not passed on), or the command succeeded |
| 1 | The command after `--` failed, the image has no shell, or the list was canceled |
| 2 | No or several matching containers outside a terminal, or more than one container named |
| 3 | `docker` is not installed or the daemon cannot be reached |
