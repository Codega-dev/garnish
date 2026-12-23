# genprojectwidgets

`cmd/genprojectwidgets` regenerates the project widget dispatch tables.

## How to run

```
genprojectwidgets [flags]
```

Flags (from source): `-widgets`, `-cards`, `-pages`, `-widgets-import`,
`-cards-import`, `-pages-import`, `-out`, `-pages-out`, `-glimmer-root`,
`-glimmer-module`, `-garnish-root`, `-garnish-module`.

## Reads and writes

Reads project widget directories; writes `app/projectwidgets/dispatch_generated.go`
and `pages/page_builders_generated.go`. Does not need the server.
