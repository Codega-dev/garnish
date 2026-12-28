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
- **Ids present in only one tree.** Ids only in the running tree are
  `undeclared-running`'s findings (see below); ids only in the preview are
  materializer scaffolding and stay skipped.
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

## undeclared-running: what the running tree has that the file does not declare

`CheckUndeclaredRunning` (`conformance/pagecheck/undeclared.go`, rule
`undeclared-running`, Advisory) takes the same inputs as
`CheckPreviewParity` and builds the preview the same way
(`cards.Materialize`), but reports the shapes `preview-parity` skips —
the running tree is the result, and the result is what this check judges.
One finding per:

- **a running-only widget:** an id in the constructor-built tree that the
  preview does not have. The message says to declare the widget in `Build()`
  (hidden with `SetVisible(false)` when it is only sometimes shown).
- **extra children:** a widget whose id is in both trees and that has more
  direct children in the constructor-built tree than in the preview. The
  message names the parent id and the extra children by id, or by type
  where they have no id, and says to declare the extra children in `Build()`.
  A child already reported as a running-only widget is not counted here again.
- **a Go cell builder:** a table or list whose id is in both trees and
  whose cell-builder callback (`Tree.CellFor`, and the list's renderer set
  through `SetCellFor`) is set in the constructor-built tree and not set in
  the preview. The message says to declare the column's cell as a
  `CellTemplate`. Comparing with the preview, not with nil, keeps a
  callback a glimmer widget installs on itself out of the findings.

What it does not compare, and why:

- **Below a widget that takes its rows from a data source** (Tree, Table,
  List, Kanban and any other widget glimmer gives a source to). Rows
  differ by nature between a running page and a preview; how their cells
  are made is what the third finding judges.
- **Below a document-driven widget** — a widget whose content is a
  document the user edits or reads: the designer canvas
  (`*widgets.Canvas`), the materialized glimmer view
  (`*cards.GlimmerView`), a doc or wiki body (`*editors.Editor`), a chat
  transcript (`*inputs.Chat`). Their subtrees are built from the document
  itself, not from `Build()` statements, so they are not declared
  child-by-child. The map is `documentDrivenTypes` in `undeclared.go`,
  listing only the types the cards sweep actually meets; a test fails on
  an entry whose type no longer exists.
- **Below a nested registered widget** — a widget whose concrete type is a
  registered project widget with its own `.glimmer.go` and which is not the
  root being checked (`isNestedRegisteredWidget` in `undeclared.go`). The
  nested widget itself is still judged, but its internals are compared on
  their own by the pages or cards sweep against their own file. Walking
  below it here would double-count those internals against the host file —
  and, for a shell that hosts pages, make the host's count depend on which
  pages the shell currently hosts.
- **Ids ending in `_tooltip`** (materializer scaffolding), and **anything
  when the preview is nil or a walk panics**, as with `preview-parity`.

The sweep runs it beside `CheckGlimmerFileParity`, with the same files,
builders, skip rules and tier, and compares per-file counts with
`undeclaredBacklog` (`conformance/pagecheck/undeclared_backlog.go`, kept
apart from `parityBacklog`): a rise, a finding in an unlisted file, a
fallen count and an entry for a gone file all fail. Never add or raise an
entry; an entry shrinks when the widget is declared in the file. Seeded
from a real run: 42 findings over 13 files. The five files with the
highest counts: `cards/access_request.glimmer.go` (6),
`cards/inspector.glimmer.go` (6), `cards/training_generating.glimmer.go`
(6), `cards/workflow_state_panel.glimmer.go` (6),
`cards/design_board_view.glimmer.go` (4) — tied with
`cards/page_design_view.glimmer.go` (4).

## The sweep and its empty backlog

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
whose file is gone each fail. The backlog is
empty: every finding the comparison can judge is fixed in its file, and
what the file cannot declare (a nested card's visibility, skipped above)
is not judged, so the sweep reports nothing. Never add an entry.

## The pages sweep

`pagecheck` does not import `pages` (cgo/ebiten weight would drag the
display loop into the headless checker), so the pages sweep runs from a
test inside package `pages` itself:
`TestRegisteredPagesMatchTheirPreview` (`pages/pagecheck_parity_test.go`,
full tier — skipped under `-short`, run alone with
`go test ./pages -run TestRegisteredPagesMatchTheirPreview -v`). It takes
every `pages/*.glimmer.go` whose `Build` receiver is a registered builder
(the same resolution `sweepLivePages` uses), builds the page with its
constructor, and runs both `CheckGlimmerFileParity` and
`CheckGlimmerFileUndeclaredRunning` on it. A page whose constructor panics
headless or builds nil is skipped and logged with the reason. The test
fails when it compared no page at all.

Two exact per-file backlogs live beside it in package `pages`
(`pages/pagecheck_parity_backlog_test.go`): `pagesParityBacklog` for
preview-parity and `pagesUndeclaredBacklog` for undeclared-running, each
compared with the `compareToBacklog` contract — a count above its entry, a
finding in an unlisted file, a count below its entry and an entry for a
file that is gone all fail. Both were seeded once from the first run of
the pages sweep, because pages had never been compared with their files
before, and both may only shrink. The cards' `parityBacklog` stays empty.

Measured at seeding: 42 pages compared. Preview-parity: 46 findings over
4 files — `theme_page.glimmer.go` (33), `training.glimmer.go` (8),
`board.glimmer.go` (4), `plugins.glimmer.go` (1). Undeclared-running:
1860 findings over 15 files. The five pages with the highest
undeclared-running counts: `main_page.glimmer.go` (1649),
`new_page_dialog.glimmer.go` (70), `configure_binding.glimmer.go` (51),
`workflow.glimmer.go` (35), `gpu_queue.glimmer.go` (25). The known case:
`access_people.glimmer.go` (1) — `NewAccessPeople` sets `CellFor` on
`people-tree`, so the sweep reports that table for as long as that is so.

After the nested-registered-widget skip (see above), the undeclared-running
counts were re-measured and `pagesUndeclaredBacklog` reseeded — the
`main_page` entry's first seed counted the internals of every page the main
shell hosts, which was not the same on every run. Measured now: 42 pages
compared, 331 findings over 15 files. The five pages with the highest
undeclared-running counts: `new_page_dialog.glimmer.go` (70),
`configure_binding.glimmer.go` (51), `main_page.glimmer.go` (44),
`gpu_queue.glimmer.go` (25), `access_role_editor.glimmer.go` (8). The
`pagesParityBacklog` totals are unchanged: 46 findings over 4 files.
