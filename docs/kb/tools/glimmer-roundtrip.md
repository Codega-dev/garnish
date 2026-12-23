# glimmer-roundtrip

`cmd/glimmer-roundtrip` checks or rewrites `.glimmer.go` files to canonical
form.

## How to run

```
glimmer-roundtrip [-w] [-q] [-explain]
```

Flags (from source): `-w`, `-q`, `-explain`.

## Reads and writes

Reads `.glimmer.go` files; rewrites with `-w`. Does not need the server.
