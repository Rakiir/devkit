# config

Inspect configuration. See [../configuration.md](../configuration.md) for the
file format and precedence rules.

## config path

Print the location of the configuration file.

```
devkit config path
devkit config path --json
```

Human output is the path on stdout. When the file does not exist, a note is
printed on stderr (hidden by `--quiet`).

```json
{ "path": "/home/me/.config/devkit/config.yaml", "exists": false }
```

## config show

Show the effective global settings and where each one came from (`flag`,
`env`, `file` or `default`).

```
devkit config show
devkit config show --json
```

```
config            /home/me/.config/devkit/config.yaml (not found)
output            human (default)
color             auto (default)
verbosity         normal (default)
command defaults  0 command(s)
```

```json
{
  "config_path": "/home/me/.config/devkit/config.yaml",
  "config_exists": false,
  "output": "json",
  "color": "auto",
  "verbosity": "normal",
  "sources": { "color": "default", "output": "flag", "verbosity": "default" },
  "commands": {}
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | The config file cannot be read or is invalid, or a `DEVKIT_*` variable has an invalid value |
| 2 | Unknown subcommand or extra arguments |
