# glimmerize

`cmd/glimmerize` lifts a hand-written widget into a `.glimmer.go` file or
checks an existing one.

## How to run

```
glimmerize -dir pkg -type Type [-out dir] [-w] [-check] [-debug]
```

Flags (from source): `-dir`, `-type`, `-out`, `-w`, `-check`, `-debug`.

## Reads and writes

Reads a package directory; writes rewritten files under `-out` or in place
with `-w`. Does not need the server.
