# data url

Encode or decode URL percent-encoding.

## Usage

```
devkit data url [value | -] [flags]
```

The input is the argument, or stdin when there is none (or it is `-`). One
trailing newline is removed from stdin, so `echo "a b" | devkit data url`
gives `a%20b`.

## Modes

| Mode | Spaces | Escapes | Use for |
| --- | --- | --- | --- |
| `component` (default) | `%20` | everything but letters, digits and `-._~` | any part of a URL, like JavaScript's `encodeURIComponent` |
| `form` | `+` | same as component | HTML form bodies and query strings (`application/x-www-form-urlencoded`) |
| `path` | `%20` | `/`, `?`, `;`, `,`, `%`, spaces and non-ASCII; keeps `&`, `=`, `+`, `@`, `:` | one path segment |

When decoding, only `form` mode turns `+` into a space.

## Examples

```sh
devkit data url "name=Jane Doe&x=1"         # name%3DJane%20Doe%26x%3D1
devkit data url -d 'caf%C3%A9%20au%20lait'   # café au lait
devkit data url --mode form 'a b'            # a+b
devkit data url -d --mode form 'q=a+b'       # q=a b
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-d, --decode` | off | Decode instead of encode |
| `--mode` | `component` | `component`, `form` or `path` |

## Output

The result and a newline. With `--json`:

```json
{
  "mode": "decode",
  "result": "café au lait"
}
```

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | Invalid percent-encoding when decoding |
| 2 | Unknown `--mode`, more than one value, or stdin is a terminal with no value |
