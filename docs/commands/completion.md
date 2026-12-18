# completion

Generate a shell completion script. Provided by Cobra.

## Usage

```
devkit completion bash
devkit completion zsh
devkit completion fish
devkit completion powershell
```

Run `devkit completion <shell> --help` for installation instructions for each
shell.

The script is generated for the logical command name. With
`DEVKIT_COMMAND=mytools`, the script completes `mytools` and calls `mytools`
to fetch completions, so that name must run DevKit. See
[../command-name.md](../command-name.md).

## Exit codes

0 on success, 2 for an unknown shell.
