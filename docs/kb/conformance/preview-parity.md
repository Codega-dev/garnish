# Preview parity: the file against the constructor

The designer and `cmd/page-render` show a page by parsing its `.glimmer.go`
and materializing the document; the app runs the compiled `Build()`.
`pagecheck.CheckPreviewParity` (`conformance/pagecheck/parity.go`, rule
`preview-parity` in `conformance/pagerules.go`) compares the two: the file
against what the card's constructor builds. It stays **Advisory**.

For every registered card the preview is built from the file:
`cards.Materialize` builds a registered root as a shell and fills it from
the document's children (the same root rule the canvas uses), hiding what
the file declares hidden.

## What is compared

`CheckPreviewParity(compiled, doc, reg, name)` materializes `doc` with
`cards.Materialize` — the same path the designer shows — indexes both trees
by non-empty widget id with the same full walk (`walkAll`: `AllChildren`
where a widget offers it, `Children()` otherwise, so hidden subtrees are
indexed on both sides), and reports one finding per difference for every id
present in both trees:

- the concrete type (`%T`), except the document root's own id;
- `Base().IsVisible()`, except for a nested project card (see below);
- the displayed text of the text-bearing types, but only when the compiled
  widget is visible (a hidden widget shows no text): `Label.Text`,
  `Button.Label.Text`, `Chip.Label.Text` (via its embedded `Button`), and
  the FAB's extended label through `ExtendedLabel()`.

A finding is fixed in the file, by declaring the state the constructor
leaves (glimmer `../glimmer/docs/kb/glimmer-files-and-catalog.md`): a widget that
exists only some of the time is declared hidden in `Build()` and shown by
behaviour.

The messages name the fix, with the document name in `File`:

- `widget <id>: the constructor leaves it hidden but the file declares it shown; declare it hidden in Build() with SetVisible(false)`.
- `widget <id>: the file declares it hidden but the constructor shows it; remove SetVisible(false) from Build() or stop showing it in the constructor`.
- `widget <id>: the constructor leaves the text %q but the file declares %q; declare in Build() the text the constructor leaves`.
- type differences keep the `compiled page has ... but the designer preview has ...` form.

## What is skipped and why

- **The root type.** The preview root is a shell by design, so the concrete
  type of `doc.Root.ID` is never compared. Its visibility and text still
  are.
- **The text of a hidden widget.** Displayed text is compared only when the
  compiled widget is visible.
- **The visibility of a nested project card.** A card embedded as a child
  of another card's `Build()` (in this tree, `DesignTicketPanel`'s
  `PageDesignView` and `DesignBoardView`) is an opaque atom to the file
  pipeline: the reader keeps only its bare constructor line and drops the
  statements after it, so the file cannot declare its visibility and its
  shown state is host behaviour the constructor owns. The comparison skips
  its visibility; type and text are still compared. No `SetVisible(false)`
  line is kept for it in the file: such a line does not round-trip, so
  `glimmer-roundtrip` stays canonical without it.
- **Ids ending in `_tooltip`.** The materializer stamps tooltip scaffolding
  (`<id>_tooltip`) the compiled page never builds; comparing it would flag
  the scaffolding, not the page.
- **Ids present in only one tree.** Compiled-only ids are widgets Go builds
  at run time — `go-built-cells` and `hand-compose` already police those —
  and preview-only ids are materializer scaffolding. Either side alone is
  not a disagreement.
- **A nil preview.** Nothing registered for the root type, or a headless
  panic in materialization, is "not checkable here", not a parity result —
  the same guard convention as `CheckDocument`.

## How a page test calls it

`CheckGlimmerFileParity(path, compiled)` parses the file with a fresh
registry (project widgets resolved the way the live app resolves them) and
runs the comparison. A page package's own test calls it with its
constructor's result:

```go
findings, err := pagecheck.CheckGlimmerFileParity("cards/workflow_state_card.glimmer.go", NewWorkflowStateCard())
```

## The sweep and its backlog

`TestRegisteredCardsMatchTheirPreview`
(`conformance/pagecheck/parity_sweep_test.go`, full tier — skipped under
`-short`) runs `CheckGlimmerFileParity` over every `cards/*.glimmer.go`
whose `Build` receiver is a key of `projectwidgets.Builders` or one of the
14 bind panels in `panelBuilders`, using the same resolution as the live
sweep (`liveBuilderForFile`), constructing each card headless inside
`guard`. A constructor that panics headless is skipped and counted, as is a
file with an unregistered receiver, and the skipped files are logged.

Per-file finding counts are compared with `parityBacklog`
(`conformance/pagecheck/parity_backlog.go`, keys are repo-relative files):
a rise, any finding with no entry, a fall (lower the entry) and an entry
whose file is gone each fail. The backlog lists the one seeded file
(`cards/access_request.glimmer.go`: 2 — `cardCurrent` and `cardStatus`
are hidden by the constructor's empty state but declared shown in
`Build()`; declaring them hidden there is the fix, not a new entry).
What the file cannot declare (a nested card's visibility, skipped above)
is not judged. Never add an entry.

## Known blind spot: the pages package

`pages/` receivers register through the `pages` package, which `pagecheck`
does not import (cgo/ebiten weight would drag the display loop into the
headless checker), so their constructors are unreachable here and the sweep
covers `cards/` only. A page that needs the check calls
`CheckGlimmerFileParity` from its own package test, where its constructor
is in scope.
