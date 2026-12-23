# Charts: filter + goal-line authoring in the Configure-chart dialog

Status: in progress (2026-12-15)

Status 2026-09-12: steps 0, 1, 2, 3 and 5 are built and green (see
validators below). Step 4 is design-only, by intent.

## Goal

Bring the Configure-chart dialog to parity with the rows/container
wizards so a user can author, in garnish with no code, everything the
served `DocSeries` format already carries: which slice of a series a
chart draws, and the goal line it draws against. Concretely: a chart on
the canvas gets **"Configure chart…" → Source · Window · Filter · Plot ·
Preview**, where Filter scopes the series (today impossible) and Plot
gains goal-line authoring (modelled but unoffered).

Background: `docs/kb/pages/configure-chart.md` (the existing four-step
flow), `configure-data.md` + `configure-data/items.md` (the rows and
container patterns to follow), `app/models/dataset_series.go` (the
authored model), `app/models/datasetio/bind_series.go` (emit),
`app/panels/panels.go:DocSeries` (the served shape this must stay
expressible in).

## Where charts stand today

What already follows the pattern: gear/menu entry (`bindingWizardLabel`
routes `DataShapeSeries` to `openSeriesWizard`), modal via the shared
`wizardShell`, idempotent seeding (`InferChannels`/`InferSeriesSpec`),
live commit (every edit applies immediately, Done only closes), readable
persisted literals (`seriesSpecLiteral`, `chartLayerLiteral`), emitted
binding (`emitSeriesBinding`: `FrameSource` + rebuilt-per-refresh query
+ layers + `OnAppear` refresh), offline canvas preview.

Two gaps, both load-bearing for objectives:

| Trees / containers | Charts today |
|---|---|
| Filter step: fixed clauses, control/context refs, match count | No filter anywhere: `SeriesSpec` has no filter slot, `SeriesSpec.Query()` builds no `Filter`, `emitSeriesBinding` ignores `ds.Filter`. A chart can never say "only `objectiveId` = X". |
| Goal served as `DocSeries.GoalValue/GoalFrom` | `ChartLayer` models a const rule (`Value` + `Horizontal`) and emit renders it, but the Plot step offers no goal-line control. Row-driven goals have no model slot at all. |

## Step 0 — Confirm the round-trip holds for additions — DONE

Before adding fields, pin what exists: a dataset with `Series` +
`ChartLayers` (including a const rule layer) must survive designer
save → reopen byte-identical — AST read (`Dataset` vars), literal emit,
parse-back. Add the round-trip test first; it guards every step below.
(This is the `TestDataset_FilterOpSearchRoundTrips` pattern from the
rows side, applied to series.)

Landed as: `EmitVar` now writes `Series`/`ChartLayers`, `parse.go`
decodes both, `validDatasets` keeps series datasets targeting charts
(they were silently dropped — a configured chart lost its binding on
save *and* never emitted one), plus round-trip tests at datasetio and
gowrite level.

## Step 1 — Series filter in the model + emit — DONE

Add the filter slot the served format assumes:

- `SeriesSpec.Filter` (or reuse `Dataset.Filter`? — decide in code:
  `Dataset.Filter` is `map[string]Ref` keyed for row clauses with
  widget/control refs; series need at minimum column + const value,
  with row-column refs as the item-template follow-up. Prefer a small
  dedicated `SeriesFilter{Column, Value string}` on `SeriesSpec` so row
  semantics stay out of the row-clause machinery until step 4.)
- `SeriesSpec.Query()` applies it as `Filter: {Column: {_eq: Value}}`.
- `emitSeriesBinding` carries it into the generated query func.
- Literal renderer + parse-back for the new field (step 0's test
  extended).

Landed as: dedicated `SeriesFilter{Column, Value}` (const-only;
row-driven values wait for step 4). `Query()` needs both halves set —
a half filter projects nothing. Emit flows through the existing
`spec.Query(time.Now())` closure with no binding change.

Superseded 2026-10-07 by the tree-filter rework (see Step 2): the slot
is now a canonical predicate string supporting the full rule-editor
tree, still const-only — row-driven values still wait for step 4.

Out of scope: row-driven filter values (per-card `objectiveId` from a
stamped row) — that needs the item-template row context; step 4.

## Step 2 — Filter step in the wizard — DONE, reworked 2026-10-07

Landed as a Filter step between Window and Plot: column picker (every
non-temporal table column — time is the axis, never a slice) plus a
free-text value field, no live-value picker (series have no distinct
scan yet) and no control/context refs (step 4). Either half blank
clears the filter rather than querying column = "". Same commit model
as the other steps; the live preview re-queries and its caption names
the slice.

Reworked 2026-10-07 into the tree filter: the step now hosts glimmer's
RuleEditor (All/Any/None over Condition leaves, the same widget the
table funnel edits) over a predicate.Schema built from the same
non-temporal columns. `SeriesSpec.Filter` changed from
`SeriesFilter{Column, Value}` to a canonical predicate string, lowered
by `models.SeriesFilterMap` to the endpoint's `<Table>Filter`
(`_and`/`_or`/`_not` plus per-column operators); legacy
`&models.SeriesFilter{…}` literals migrate on parse. A single equality
still serves as the legacy column + value pair; richer trees serve as
`DocSeries.FilterExpr`. Draft leaves prune at projection, so a
half-added condition never voids the finished ones.

Value lists 2026-10-07: text columns offer their queried distinct
values through glimmer's `predicate.OptionSource` (closed Choice
picker; free text while warming, offline, or past the cap), backed by
`gqlsource.DistinctOptionSource` over the table's GroupedBy query. The
chart wizard is the first consumer; the funnel and other Condition
hosts can attach the same source later with no model changes.

Driven values 2026-10-07: a leaf value may name a live widget output
(`pluginPicker.value`), stored as a JSON object in the leaf's Val, so a
chart follows a picker or a selection with no parallel refs map. The
`Condition` value picker offers the page's string outputs beside consts
(glimmer `ValueSource` seam); the step's When-empty picker sets drop
(draw whole) vs skip (blank chart) per driven leaf. Emit resolves
through registry accessors with subscriptions that re-query + refresh,
failing closed on unknown widgets/outputs; rename/delete walk the
predicate JSON like the rows refs. The plugins health charts are driven
by `Tree1`'s selected row name. (An intermediate `pluginPicker` combo
driver was removed: it duplicated roster selection as extra chrome, the
Table-driven flow covers it, and hand-added nodes do not survive
designer rewrites of Build.)
Row-driven (per-card) values stay step 4's work: same predicate shape,
a row-context resolver instead of a widget one.

Row columns 2026-10-07: a row output (`selectedRow`, `activatedRow`,
`actionRow`) expands into one value source per bound column of its
table ("Tree1 selectedRow name"), backed by new `Tree.SelectedRowField`
/ `ActivatedRowField` / `ActionRowField` display-text accessors. The
stored leaf pins the column; emit renders the field reader, and the
canvas preview, served renderer, and summaries resolve the same way
through one shared live-widget reader. Keys remain the default
(columnless) entry.

Field reads 2026-10-07: `SelectedRowField` falls back to the row's own
record when no column binds the field, so Title-only designed columns
(Tree1's) still resolve. Without this, a column-pinned filter on such a
tree resolved empty and skip-blanked every chart. Verified against the
reported empty-charts session.

Refresh 2026-10-07: roster clicks set the picker silently (no
subscription fires) and the charts' auto-refresh loop only remakes the
range, so the page re-resolves driven chart filters explicitly on every
selection change, preserving the live window. The designer save owns
`.glimmer.go` Build: hand-added nodes (the picker row) do not survive
it - designer chrome belongs in the designer.

Field bindings 2026-10-07 (no alias, per decision): source-connected
trees bind their columns by default - `Source.Columns()` (and the
hierarchical source) fills empty `TreeColumn.Field` from the dataset
field, preserving hand-set bindings, titles, widths and cell types.
Funnel refs, row schemas and field reads are field-keyed on bound
trees from here on; Title-keyed stored refs are NOT aliased and will
read invalid - rename and fix-as-found. Static trees are untouched.
Corpus check: no Title-keyed predicate refs outside test fixtures
(glimmer column/filter/ruleeditor tests); funnel rules are session-only
anyway. Per-row `When` strings in variant/doc files are the residual
risk and stay valid only where their refs already match field names.

Window authority 2026-10-07: the plugins page hand-wiring overwrote
every chart window (initial, refresh loop, appear, picker gestures)
from the shared range picker, so the wizard's authored range never
reached the charts. The picker stays the live authority (both charts
must read the same moment); the authored range now seeds the picker's
span once at wire-up instead.

## Step 3 — Goal-line authoring in the Plot step — DONE

Landed as a const "Goal line" value field: setting it upserts a
`{Mark: rule, Value}` layer (no Horizontal flag — unset means a
horizontal line at the value; Horizontal marks an instant), empty clears
it, unparsable input changes nothing (the rebuild mirroring reverts the
control), and zero is a goal. Channel/mark/uncertainty edits and
aggregate rebinds skip rule layers — a rule has no channels, and
stamping a mark onto it would convert the goal into data. Row-driven
goals stay in step 4's design; no control reads from a row that is
not there. Goal lines paint dotted red globally (ThresholdLine).

## Step 4 — Row context (per-card charts) — DESIGNED, not built

Status: design only. Const filters/goals (steps 1–3) cover manually
placed charts; this step covers charts *stamped per row* (one objectives
card per objective), whose filter and goal must read from the row. Do
not add the model fields below until the item-template chart seam
exists to consume them — dead model slots are worse than none.

Goal: a manually-built objectives page does what `BindSamples` does in
code today — one chart per row, filtered to that row's slice, goal from
that row's target — with ref shapes matching the served `DocSeries`
field-for-field, so a future cards.describe translates authored pages
without a second mapping.

Shapes (mirroring served validation: two sources for one knob is a
rejection, never a precedence rule):

- `SeriesSpec.Filter` gains `From string` (row column). `Value` and
  `From` are exclusive: both set fails closed at emit/validate, the
  same way served validation rejects "both a const filter and a row
  filter". Empty both keeps today's whole-series behavior.
- `ChartLayer` gains `GoalFrom string` (row column) beside `Value`.
  Both set fails closed; neither set on a rule layer fails the emit
  loudly (a valueless rule is unreachable from the wizard, so reaching
  emit means hand-edited damage). The wizard never authors a rule
  without exactly one source.
- Runtime: the item-template closure binds one chart per stamped
  instance — filter from `Row.Record[From]`, goal layer value from
  `Row.Record[GoalFrom]`. A row missing either paints no filter/goal
  for that instance (never another row's slice or line — the same
  no-cross-paint rule the served renderer follows).

Build order when this is scheduled:

1. Item-template chart seam: confirm a stamped template can host a
   chart instance per row at all (today `ItemBindings` feed label-like
   inputs; a chart needs a per-instance query + source). If the seam
   needs new machinery, that is the step's real cost — the ref shapes
   above are cheap.
2. Wizard: Filter step gains a "from row" value source beside the
   const field (the rows Filter step's control/context refs are the
   pattern); Plot goal gains a row-column picker beside the const
   value. Unbound (no row in scope) authors consts only — a chart on a
   plain canvas must not offer row refs that resolve nowhere.
3. Emit + parse for the new fields; per-row stamping tests with
   distinct filters/goals per instance plus the missing-value omission
   case; shots of the row-ref controls.

## Step 5 — Authored → served bridge — DONE

A `SeriesFromDataset` constructor (`app/panels/bridge.go`, beside the
`GlimmerView` renderer) projecting an authored series dataset onto
`panels.DocSeries`: target, scope, query field, filter, span, bucket,
aggregate, goal. No handler, no consumer — just the projection plus a
round-trip test (authored → served → rendered equals compiled). This is
what #2's cards.describe will call.

Span/bucket cross as expressions (`DocSeries.Span`/`Bucket`, winning
over the day/hour ints when parseable) so the projection never
truncates "6h" into days. Validation rejects unparsable expressions;
the renderer falls back to the numeric/default. The const rule layer
becomes `GoalValue`; row knobs stay empty without a scope, and the
title stays empty (an authored title is a widget prop, not dataset
state).

## Docs, shots, requirements — DONE

- `docs/kb/pages/configure-chart.md`: Filter step + goal-line Expect
  lines; new `widget-shots` scenes (`garnish-configure-series-filter*`,
  goal-line plot) following the items-assets pattern.
- Requirements rows under `garnish/pages/configure-chart` per step.
- Plan log: `docs/plans/objectives.md` step notes updated when steps
  land.

## Validators (per step)

```sh
go build ./... && go vet ./pages/ ./app/models/... ./app/panels/
go test ./pages/ -run 'TestConfigureSeries' -count=1
go test ./app/models/datasetio/ ./app/panels/ -count=1
go run ./cmd/glimmer-roundtrip -q pages/configure_series.glimmer.go
../mci/mci.exe symcheck pages/configure_series.go
```

## Open questions (one answered in build)

1. ~~`Dataset.Filter` reuse vs dedicated `SeriesFilter`~~ — decided:
   dedicated `SeriesFilter{Column, Value}`; the row-clause ref
   machinery does not apply to bucketed series, and row-driven values
   get their own ref shape in step 4.
2. Whether the Window step's relative-only ranges stay sufficient once
   filtered charts invite "compare this objective across windows" —
   likely yes; absolute ranges stay out (existing kb refusal stands).
3. Per-layer marks (kb "not yet done") interact with goal layers only
   by sharing the layer list; no work here, just don't regress it.
