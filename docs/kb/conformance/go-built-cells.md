# go-built-cells: rows declare their cells, Go does not build them

The `go-built-cells` conformance rule keeps data-bound widgets visible to
the designer. A designed page keeps its tree in the `.glimmer.go` and its
rows behind a `SetSource` binding — but the sibling `.go` source function
can still hand the table finished widgets: `inputs.Row{Cells:
[]core.Widget{inputs.NewChip(...), inputs.NewAvatar(...), ...}}`. None of
it is visible to the designer, none of it is edited in the canvas, and no
other rule objected: `hand-compose` never sees an `AddChild`, and
`composed-cell` is silent because nothing is hand-painted. The page renders,
the canvas lies. The rule lives in `conformance/gobuiltcells.go`
(registered `go-built-cells`, Blocking, RL weight 0.10).

## What is flagged

Scope: Consumer-tier files (`cards/`, `pages/`, `widgets/`) that are not
`*_shot.go` or `_test.go`, and whose directory contains at least one
`*.glimmer.go`. Only then is the plain `.go` file a companion the scope
reads; directories with no `.glimmer.go` stage programmatic UI by design and
stay out of scope. Tracked reference screens under `cards/refscreens/` are
scanned like any other Consumer tree; their two pre-existing
`startAdornment` / row-`Cells` sites carry reason-bearing ignore directives.

Six shapes are flagged, all in such a companion file:

- a keyed element `Cells: <expr>` in any composite literal, where `<expr>`
  is not the identifier `nil`;
- an assignment `<x>.Cells = <expr>` where `<expr>` is not `nil` (an
  `append(...)` right-hand side counts — it still lands in `Cells`);
- an assignment `<x>.<Field> = <pkg>.New<Name>(...)` where `<pkg>` is the
  file's local name for a glimmer widget package (`inputs`, `menus`,
  `dialogs`, `datetime`, `charts`, `editors`, `files`, `graphs`, `uml`,
  `dock`) and `<Field>` is any exported field (the `StartAdornment` shape);
- an assignment `<x>.CellFor = <expr>` or `<x>.CellFromType = <expr>` where
  `<expr>` is not `nil`: a cell-builder callback handed to a Tree in Go,
  building every cell behind a binding;
- a call `<x>.SetCellFor(<arg>)` where `<arg>` is not `nil`: the same
  callback through the Tree's setter.

**Inside a `.glimmer.go` only `Build()` and the generated `bindData` are exempt** (2026-12-05): a template or helper function there that builds cells is flagged like one in a plain `.go`, because the designer reads `Build()` only. The generated `bindData` assignment `<tree>.Designer.CellFromType = func(...)` written by the data wizard is the sanctioned form and stays unflagged inside `bindData` (see `pages/training.glimmer.go`).

Not flagged: `Cells: nil`, `row.Cells = nil`, `x.CellFor = nil`,
`x.CellFromType = nil`, `x.SetCellFor(nil)`, the same code in a directory
with no `.glimmer.go`, inside `Build()` or the generated `bindData` of a
`.glimmer.go`, in `_shot.go` or `_test.go`, a `Cells` line carrying the
ignore directive, a constructor kept in a local
(`lbl := inputs.NewLabel(...)` never lands in a binding).

An intentionally custom cell opts out with a line-level override, the same
grammar as the other rules:

```go
row.Cells = stamped() // conformance:ignore go-built-cells — <reason>
```

A trailing directive covers its own line; a standalone directive covers the
next line.

## Why constructor counts are the wrong signal

Counting `inputs.New*` calls flags the wrong thing: 562 such calls sit in
123 files under directories holding a `.glimmer.go`, almost all inside
functions the page genuinely needs (dialogs, scaffolds, editors built
outside any binding). The signal is where the widget lands: in a row's
`Cells`, or in a widget-valued field of a designer widget
(`slug.StartAdornment = inputs.NewLabel(...)`). A constructor kept in a
local, passed to a helper, or mounted as static chrome is not a bound cell
and is never flagged.

## The declarative alternative

The compliant home is a column `CellTemplate`: `Widget` names the catalog
widget, an optional `Variant` is the fixed look, `Set` carries fixed data
values, and `Props` binds row data — declared up front where the designer can
see it (see glimmer `../glimmer/docs/kb/widgets/inputs/tree/` and
`../glimmer/inputs/tree_celltemplate.go`). The designer's Build reader and the dataset
codec both round-trip it: `TestTreeColumnCellTemplateRoundTripVariantAndSet`
and `TestTreeColumnCellTemplateRoundTrip` in `app/sourcetrip/`, and
`TestCellTemplate_RoundTripsVariantAndSet` in `app/models/datasetio/`.

## Backlog

The cell-builder shapes are new to the rule, so the sites that existed
before the widening are recorded as exact per-file counts in
`conformance/gobuiltcells_backlog.go` (`goBuiltCellHookBacklog`): nine
files, twelve findings. The three `Cells` shapes carry no backlog and
stay Blocking. `TestGoBuiltCellHookBacklogExact` fails on a finding in an
unlisted file, on a count above its entry, on an entry whose file has no
hook finding any more, and on an entry higher than the actual count. The
backlog only shrinks: fix a site by declaring the column's cell as a
`CellTemplate` in the glimmer file and lower or delete its entry. Never
add or raise an entry. `widgets/canvas_hooks.go` builds the designer
canvas's preview cells from the edited document.

## Severity

The three `Cells` shapes are always Blocking — cells are declared up
front (a column `CellTemplate` or a stamped container template); a file
that builds cells behind a binding fails the gate until its cells move
into a `CellTemplate`. A cell-builder finding within its file's backlog
entry is Advisory; one in a file with no entry, or past its entry, is
Blocking, with a message prefix saying the backlog may not grow.

## Gate

`go test ./conformance/ -run 'TestCheckGoBuiltCells'` covers the flagged
forms, the not-flagged forms (nil `Cells`, nil hooks, directory without a
`.glimmer.go`, the `.glimmer.go` itself, `_shot.go`, `_test.go`, local
variable), the reference-screens scan
(`TestCheckGoBuiltCells_scansRefscreens`), the ignore directive, that
every finding is Blocking (`TestCheckGoBuiltCells_everyFindingBlocks`),
the hook severity split (`TestCheckGoBuiltCells_hookSeverity`,
`TestCheckGoBuiltCells_cellsShapesStayBlocking`), and the exact backlog
(`TestGoBuiltCellHookBacklogExact`). The full-tier `go test
./conformance/...` run proves the live tree has no finding.
