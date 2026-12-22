# design-bundle

`cmd/design-bundle` builds a design bundle (HTML + assets) from garnish
designs.

## How to run

```
design-bundle [-out dir] [-shots dirs] [-requirements file] [-tokens-json path]
```

Flags (from source):
- `-out` — output directory (recreated on every run), default `design-bundle`.
- `-shots` — comma-separated widget-shots directories; missing ones are skipped.
- `-requirements` — optional markdown file copied to specs/requirements.md.
- `-tokens-json` — write the Claude Design tokens.json to this path and exit.

## Reads and writes

Reads design data and shots; writes the bundle under `-out`. Does not need
the server.
