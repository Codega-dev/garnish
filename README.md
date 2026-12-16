# Garnish

Garnish is a WYSIWYG designer for [Glimmer](../glimmer) UIs.

> **Closed source.** This repository is not part of the Glimmer open-source
> distribution. Source is shared with collaborators only; do not redistribute
> without permission.

## Status

M9 — designer canvas. Drag any palette entry onto the canvas and a live
glimmer widget appears (and a `NodeJSON` lands in the in-memory
document). Click a canvas widget to select it (selection ring overlay);
its properties show up in the right-hand inspector and edits write
back to the document, refreshing the live widget. `File → Export Go`
walks the document and emits a `go/format`-ed source file that
reproduces the tree using glimmer constructors.

**File chooser** — `File → Open`, `File → Save As`, and `File → Export Go`
pop a modal `OpenFileDialog`, and `Open Project` pops a directory picker.
Tests replace the pickers through an unexported seam on `Designer`
instead of opening the modal. The `file.open`, `file.saveAs`, and
`file.exportGo` actions take an optional `path` argument: a non-empty path
is used directly and skips the picker (used by tests and scripted
invocations).

**Live preview** — `F5` (or the `view.preview` command) launches the
active document in `cmd/garnish-preview`, a sibling binary that loads a
single .glimmer.go through `goread` and renders it in its own window.
Because Ebiten allows only one `RunGame` per process, the preview is
spawned as a subprocess — closing the preview window terminates it,
leaving the designer untouched. Unsaved canvases are written to a temp
file before the preview is spawned so the preview always reflects the
current document.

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
