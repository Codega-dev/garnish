# Garnish

Garnish is a WYSIWYG designer for [Glimmer](../glimmer) UIs.

> Licensed under the BSD 3-Clause License. See [LICENSE](LICENSE).

## What garnish is

Garnish is the WYSIWYG designer that consumes
[Glimmer](../glimmer) and builds applications backed by
[Omni](../omni). You describe an interface by arranging widgets on a
canvas; garnish turns the arrangement into a running application. See
[docs/kb/index.md](docs/kb/index.md) for the knowledge base.

## Build / Run

Garnish depends on a local Glimmer checkout. The repo expects Glimmer at
`../glimmer` relative to this directory; `go.mod` has a `replace`
directive that points there.

```sh
go run ./cmd/garnish
```

## Layout

```
cmd/garnish             entry point
app/                    the designer's services
app/nodeops             pure document-node operations shared by widgets/cards
app/omnifs              files.FS backends over omni (transport, not UI)
field/                  reactive Field[T] cell used by generated models
widgets/                painting widgets (Canvas, ColorRamp), Field alias, radius
cards/                  pure composition, including the designer chrome
pages/                  routed full views
conformance/            styling and hygiene gates
docs/kb/                knowledge base
```

## Tests

```sh
go test ./...
```
