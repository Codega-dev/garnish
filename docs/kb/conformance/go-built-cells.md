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

Three shapes are flagged, all in such a companion file:

- a keyed element `Cells: <expr>` in any composite literal, where `<expr>`
  is not the identifier `nil`;
- an assignment `<x>.Cells = <expr>` where `<expr>` is not `nil` (an
  `append(...)` right-hand side counts — it still lands in `Cells`);
- an assignment `<x>.<Field> = <pkg>.New<Name>(...)` where `<pkg>` is the
  file's local name for a glimmer widget package (`inputs`, `menus`,
  `dialogs`, `datetime`, `charts`, `editors`, `files`, `graphs`, `uml`,
  `dock`) and `<Field>` is any exported field (the `StartAdornment` shape).

**Inside a `.glimmer.go` only `Build()` and the generated `bindData` are exempt** (2026-12-05): a template or helper function there that builds cells is flagged like one in a plain `.go`, because the designer reads `Build()` only.

Not flagged: `Cells: nil`, `row.Cells = nil`, the same code in a directory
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

## Severity

Every finding is Blocking — there is no backlog and no advisory branch.
Cells are declared up front (a column `CellTemplate` or a stamped
container template); a file that builds cells behind a binding fails the
gate until its cells move into a `CellTemplate`.

## Gate

`go test ./conformance/ -run 'TestCheckGoBuiltCells'` covers the flagged
forms, the not-flagged forms (nil `Cells`, directory without a
`.glimmer.go`, the `.glimmer.go` itself, `_shot.go`, `_test.go`, local
variable), the reference-screens scan
(`TestCheckGoBuiltCells_scansRefscreens`), the ignore directive, and that
every finding is Blocking (`TestCheckGoBuiltCells_everyFindingBlocks`).
The full-tier `go test ./conformance/...` run proves the live tree has
no finding.
