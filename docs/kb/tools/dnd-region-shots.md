# dnd-region-shots

`cmd/dnd-region-shots` renders drag-and-drop region verification shots.

## How to run

```
dnd-region-shots [-out dir] [-filter name]
```

Flags (from source):
- `-out` — directory to write the PNGs into.
- `-filter` — render only scenes whose name contains this substring.

## Reads and writes

Writes PNGs under `-out`. Does not need the server.
