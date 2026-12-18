# Custom command name

DevKit's help, usage examples, error messages and shell completions use a
*logical* command name. It is `devkit` by default and can be changed with the
`DEVKIT_COMMAND` environment variable:

```sh
export DEVKIT_COMMAND=mytools
mytools --help        # help now says "mytools"
```

The value must start with a letter or digit and contain only letters, digits,
`.`, `_` and `-`. An invalid value is ignored with a warning and `devkit` is
used.

## The binary is not renamed

`DEVKIT_COMMAND` only changes what DevKit *prints*. The installed executable
keeps its file name (for example `devkit` or `devkit.exe`). To run DevKit as
`mytools`, make that name point at the binary in one of these ways.

`devkit version --verbose` (or `--json`) shows both names: `name` is the
logical name and `executable` is the physical file name.

### Symlink (Linux, macOS)

```sh
ln -s "$(command -v devkit)" ~/.local/bin/mytools
export DEVKIT_COMMAND=mytools   # in ~/.bashrc, ~/.zshrc, ...
```

### Alias or function (bash, zsh)

```sh
export DEVKIT_COMMAND=mytools
alias mytools=devkit
# or
mytools() { devkit "$@"; }
```

### fish

```fish
set -gx DEVKIT_COMMAND mytools
function mytools; devkit $argv; end
funcsave mytools
```

### PowerShell (Windows)

```powershell
# In $PROFILE
$env:DEVKIT_COMMAND = "mytools"
Set-Alias mytools devkit
```

### Copy or hard link (Windows cmd)

```bat
mklink /H C:\tools\mytools.exe C:\tools\devkit.exe
setx DEVKIT_COMMAND mytools
```

## Shell completions

Completion scripts register themselves for the logical name. Generate them
with `DEVKIT_COMMAND` set and make sure that name runs DevKit (as above):

```sh
DEVKIT_COMMAND=mytools devkit completion bash > ~/.local/share/bash-completion/completions/mytools
```

The completion script calls the logical name to fetch completions, so the
alias, symlink or function must exist in the shell where you press Tab, and
`DEVKIT_COMMAND` should be exported there too.
