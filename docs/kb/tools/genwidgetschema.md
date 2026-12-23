# genwidgetschema

`cmd/genwidgetschema` generates the widget schema file.

## How to run

```
genwidgetschema [-out path]
```

Flags (from source):
- `-out` — output file path, default internal/widgetschema/widgetschema_gen.go.

## Reads and writes

Writes generated Go file. Does not need the server.
