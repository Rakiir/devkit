# data xml

Format and validate XML.

## Usage

```
devkit data xml [file | -] [flags]
```

Reads a file, or stdin when no file or `-` is given, checks that it is
well-formed and pretty-prints it. Invalid XML is reported with its line, and
the command exits with code 1.

Well-formed means: one root element, matching start and end tags, quoted
attributes that are not repeated, and only the five predefined entities
(`&amp;`, `&lt;`, `&gt;`, `&quot;`, `&apos;`) plus character references.
DTDs and XML Schemas are not checked.

What is kept: the XML declaration, the DOCTYPE, comments, processing
instructions, attribute order and namespace prefixes. Elements that hold
only other elements are indented; an element that holds text (mixed
content such as `<p>Hello <b>you</b></p>`) is written exactly as it was, so
significant whitespace never changes. Empty elements become `<name/>`.
CDATA sections are written as escaped text, which has the same meaning.

## Examples

```sh
devkit data xml pom.xml
devkit data xml feed.xml --indent 4
devkit data xml --compact layout.xml
devkit data xml --check sitemap.xml
curl -s https://example.com/feed.xml | devkit data xml
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--indent` | `2` | Spaces per level |
| `--tab` | off | Indent with tabs |
| `-c, --compact` | off | Remove whitespace between elements |
| `--check` | off | Only validate; print the verdict |

## Output

```xml
<?xml version="1.0" encoding="UTF-8"?>
<project>
  <modelVersion>4.0.0</modelVersion>
  <dependencies/>
</project>
```

`--json` only changes `--check`, which prints
`{"valid": true, "documents": 1}`.

## Exit codes

| Code | When |
| --- | --- |
| 0 | Success |
| 1 | Invalid XML, or the file cannot be read |
| 2 | Invalid flags, or stdin is a terminal with no file given |
