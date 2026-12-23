# genthemefields

`cmd/genthemefields` generates the theme field decoders and the theme token
list from glimmer's Go types.

## How to run

```
genthemefields [-themeconfig-out path] [-themefields-out path]
```

Flags (from source):
- `-themeconfig-out` — output file for the typed decoders and the
  `*render.Style` path resolver, default `app/themeconfig/fields_gen.go`.
- `-themefields-out` — output file for the `theme.Tokens` field list and
  typed readers, default `app/themefields/fields_gen.go`.

Run from the repository root or through the `go generate` directive beside
either output.

## Reads and writes

Reads glimmer's `theme.Tokens`, `render.Style` and `theme.Theme` types with
`go/packages`. Writes generated Go files. Does not need the server.
