# garnish / pages / configure-data

The Configure binding dialog authors a binding: a modal, step-by-step flow
that connects a widget — or an embedded table block in a document — to a
project data source. The designer canvas, the inspector, and the wiki editor
all open this one dialog (`ConfigureBinding` in `pages/configure_binding.go`)
for every bindable target, from rows collections to toolbars.

Which binding flow a widget opens is decided by the widget's own catalog
declaration, not by a list of type names here.

<!-- Repo-side source for the server page garnish/pages/configure-data.md.
     Edit HERE and push with kbupload.
     The sibling folder configure-data/ holds the golden screens. -->

## Do not extend this wizard

A new binding shape gets its own wizard: `pages/<name>.glimmer.go` plus
`pages/<name>.go`, a narrow context struct, its own shot and its own kb
page. It is never another branch in `configure_data`. Extract only what
repeats, such as `pages/wizard_shell.go`. Route to the wizard by the
widget's `catalog.Widget.DataShape`, never by a list of type names.
`ConfigureSeries` is the example to follow.

## Entry points and targets

The wizard opens from the canvas context menu ("Configure data…"), from the
inspector's gear on a data-capable widget, and from the gear on an omni-table
block in the wiki editor. A widget that cannot accept data is never offered
the wizard. Reopening it on a configured target shows the existing
configuration; it never starts fresh over a live binding.

One `ConfigureBinding` dialog serves every target below. The target decides
which steps appear (steps a target cannot use are absent, never disabled); an
omni-table fence block in a document is the one exception — a document, not a
canvas node — and keeps its own table-block flow (Source · Bind · Filter).
Tabs keeps its per-tab flow outside the dialog: each tab page carries its own
sub-binding.

The matrix is generated from `bindStepTable` (`pages/bind_targets.go`) —
`TestBindMatrix_MatchesKB` regenerates it and fails when this page differs,
so the page cannot drift from the table:

<!-- bind-matrix:begin -->
| Target kind | Examples | Steps |
|---|---|---|
| Rows collection | Tree, Table, List | Source (Omni · function · manual) · Filter (Conditions) · Bind (Columns) · Actions (Row actions) |
| Option list | ComboBox, RadioButton, Checkbox, ButtonGroup Segmented | Source (Omni · function · manual) · Filter (Conditions) · Bind (Option label) |
| Value sink | Label, Badge (aggregate of a query) | Source (Omni · aggregate) · Filter (Conditions) |
| Item template | Container stamping a template per row | Source (Omni · function · manual) · Filter (Conditions) · Bind (Template) · Actions (Row actions) |
| Board | Kanban (lanes flow) | Source (Omni · function) · Filter (Conditions) · Bind (Cards & Lanes) · Actions (Moves) |
| Graph | Graph (nodes plus edges) | Source (Omni · function · manual) · Filter (Constants) · Bind (Nodes · Pins · Edges) |
| Diagram | Diagram (classes plus associations) | Source (Omni · function · manual) · Filter (Constants) · Bind (Classes · Associations) |
| Chart | Chart (bucketed time series) | Source (Omni series) · Filter (Slice) · Bind (Window & Plot) |
| Tabs | TabView (per-tab binding) | Source (Omni · function · manual) · Pages (Per-tab binding) |
| Stepper | Stepper (steps sync to a ticket workflow) | Source (Ticket workflow) · Steps (Rail & record) |
| Field list | Condition (fields with kinds, no rows) | Source (Omni table) · Fields (Fields) |
| Button rail | ButtonGroup (each row labels one button) | Source (Omni · function · manual) · Filter (Conditions) · Bind (Button label) · Actions (Button actions) |
| Toolbar bar | Toolbar (sections managed, edited inline, wired per section) | Sections (Bar sections) · Content (Section content) · Actions (Section actions) |
| Notification feed | NotificationList | Source (Notifications table) · Filter (Audience & conditions) · Bind (Notice fields) · Actions (Notice actions) |
| Event feed | Timeline (one event per row) | Source (Omni table) · Filter (Conditions) · Bind (Event fields) |
<!-- bind-matrix:end -->

## The flow

1. **Source** — where the data comes from: a server table, a shared standalone
   list, or a Go function. A value sink also picks its aggregate here (count
   of rows by default, or sum/average of a column). Switching source kind
   never silently destroys an existing binding. Every step carries Done, which
   only closes the wizard.
2. **Filter** — which rows show: conditions naming a field, a comparison, and
   where the value comes from — a fixed value (picked from live values for
   enum and relation fields), another control, or a context value. The step
   reports how many rows currently match. The target's own column filters
   are not conditions here: a bound table hands its filters and sort to its
   source, which applies them over the whole table alongside these
   conditions (glimmer's bound-filter contract). Derived and record-scope
   clauses the page itself sets are no longer hidden here. **Read-only rows.**
   They show as read-only caption rows (id `fl-ro-<field>`) after the editable
   rows — after the Notifications audience card and before Add condition — with
   no edit or remove control and wording fixed by `DescribeNonEditableRef`,
   e.g. `State is in: category = done when sw (set by the page)` or
   `Record scope: the open record's id (known at runtime)`.
   **Editable category clause.** A Derived clause whose predicates are all ungated
   `category = <value>` under `_in` with no Source operand shows instead as
   one editable row: id `fl-dc-<field>`, labelled "State is in category",
   with one checkbox per workflowStates category (open, in_progress, done, dropped).
   The row sits after the editable rows and before the read-only rows.
   Checking or unchecking writes one category predicate per checked box
   and refreshes the count. Unchecking every box removes the clause, so the
   target lists every state, and the row shows
   "No state filter: this clause is removed, so every state lists". When there is no such clause but the
   dataset has a `stateId` column, the row still shows with every box
   unchecked and the note "No state filter: every state lists"; checking a
   box adds the clause back. Any other Derived shape (another field, a gate,
   a Source operand, `_nin`) and record-scope clauses stay read-only. Saving
   regenerates the binding with the union workflow-state lookup
   (`NewWorkflowStateIDsForKinds(…, nil, nil)`), so the change applies at
   runtime. It keeps the hand-written comment above the dataset var and the
   page's "keep it on regen" statements. **Untouched
   entries.** They still persist unchanged, and Add condition never takes
   their field. **The count.** "N rows match" applies Derived `stateId`
   clauses resolved through the tickets page's union workflow-state lookup;
   it excludes unresolved Derived clauses and record-scope clauses, with one
   note — `excludes N page-set clauses that are not resolved or depend on the open record`.
   Editable clauses do not contribute to the count, as before.
   The note hides with the count, and chart slice mode shows neither rows nor
   note. **No other changes.** Notifications audience entries and Widget or
   Context clauses hidden on constant-only targets are unchanged.
 3. **Bind** — every field the source offers, as one list, plus any action
   columns. The user includes
   a field, names its column, and shapes its presentation (cell type,
   alignment, width) in place on the row; included rows reorder by drag. The
   same list serves tables (fields → columns), containers (fields → template
   widgets), and option lists (label field). A field backed by an enumeration
   or another table carries that value vocabulary into its column
   automatically. Grid/Outline + column-filter knobs ride here too: they write
   authored props on the target node. There is no Preview step — the canvas
   behind the dialog draws the widget's own `Preview()`, so the result is
   visible while binding.
. **Hierarchy** — a Tree with a query only. Nest rows chains up to four
   levels, each querying its own table: a level below the root names the
   foreign-key field that scopes it to its parent row (the parent's id is read
   from its `ParentValue`, default `id`). Per level the step offers:
   *Label* (the row label), *Columns* (the level's own fields, plain or
   dotted, feeding the tree's shared column slots by position, so a depth
   shows its own table's fields under the same headers; every entry must be a
   field of the level's table, checked against the schema the Bind step uses),
   and *Read-only*. A level that is not read-only writes through the engine's
   `create<Table>` / `update<Table>` / `delete<Table>` mutations, with the
   foreign key filled from the parent row on insert; a read-only level (and a
   lookup level whose parent field is `id`) installs none, so the tree hides
   its Add affordance at that depth. `Columns` and `ReadOnly` emit into the
   dataset's `Levels` literal. Parsing them back on reopen needs `datasetio`'s
   `decodeLevels` to read the two keys (pending).

Steps the target cannot use are absent, not disabled: value sinks have no
Bind step, and a table block is never offered a setting its document cannot
persist. Filters a table block's document carries but the wizard cannot
represent are preserved untouched and reproduced unchanged on save.

## One dialog, many targets

One `ConfigureBinding` dialog serves every folded target. The split is:

- **Shell** (`pages/configure_binding.go` — constructor plus the target/rail
  code; the large step bodies stay in `pages/configure_data.go`) — owns the
  stepper, the nav, the status line and the commit model. It never persists
  anything itself; every panel edit lands on the target's dataset and is
  announced through the panel's `Changed` publisher, which the shell commits
  off.
- **Rail** (`pages/bind_targets.go`) — the hardcoded steps-per-target
  table. A target changes a step's subtitle and its rows, never its name;
  steps a target cannot use are absent, never disabled.
- **Panels** (`cards/bind_*`, `cards/*_bind_panel.go`, `cards/*_steps_panel.go`,
  `cards/*_fields_panel.go`, `cards/*_sections_panel.go`,
  `cards/*_content_panel.go`) — one body per (step, target) pair. Source and
  Filter are shared by every dataset-bound target; a target with its own
  questions gets its own Bind (or Actions) panel. The Source step offers each
  target its subset of origins (`SourceModesFor`): series and field lists need
  omni tables, record scopes add the Ticket-workflow card.

The registry rule: a target joins the dialog by gaining its rows in
`bindPanelFor` — a switch, not reflection — and `shellServes` reports
whether the one dialog serves it end to end (`TestBindPanelFor_Matrix`
proves every step of a served target resolves to a panel). Folded in: rows,
options, value, container (Bind: Template — the stamped widget plus the first
field mapping; Actions: the shared row-behaviour body), button rail (Bind:
Button label plus the manual member list; Actions: the shared body with the
button signals), toolbar (Sections: groups, dividers and embedded widgets in
order with fold policy; Content: the inline member/option editor; Actions:
the shared body rescoped per section — the bar binds no dataset, so its rail
has no Source step), stepper (Source: the Ticket-workflow subset; Steps: the
resolved states plus the record scope), condition (Source: the tables-only
subset; Fields: the columns with kinds), plus Board (Bind: Cards & Lanes;
Actions: Moves), Graph (Bind: Nodes · Pins · Edges), Diagram (Bind: Classes ·
 Associations) and Chart (Filter: Slice mode of the shared panel, a rule
 editor over the series spec; Bind: Window & Plot — omni tables only), plus
 notification feed (Source: the locked Notifications table with a live
 refresh; Filter: the audience card — scope radio plus Hide-dismissed and
 Unread-only switches — over ordinary conditions; Bind: the ten notice
 fields prefilled by name, Title required, mapping onto the node's props;
 Actions: the shared body with the notice signals). Tabs
keeps its per-tab flow outside the dialog.

Rename note: the shell type was `ConfigureData` and is now
`ConfigureBinding` (constructor `NewConfigureBinding`, builder of the same
name). `NewConfigureData` — and the `ConfigureData` type name — stay as
deprecated aliases for one release so external `.glimmer.go` files that name
them keep parsing.

## Commit model

Every edit applies to the target immediately — the page or document updates
live as the user works. Done only closes the wizard; there is no pending
state, no apply/cancel pair, and applying an edit never steals keyboard focus
from the field being typed in.

## Golden screens

One page per target kind, one section per step, each pairing a screenshot with
the **Expect** contract for how that step should look:
[rows](configure-data/rows.md) · [items](configure-data/items.md) ·
[options](configure-data/options.md) · [value](configure-data/value.md) ·
[table blocks](configure-data/fence.md).

## Status (2026-08-10)

The code implements this design. The four-step flow, the single-list Columns
step, and per-row styling landed together; the Display step and the two-pane
Available → Columns drag are gone, along with the cross-pane drag payload they
needed. Fixed in the same pass: the Preview step re-subscribed its view-option
handlers on every commit (they stacked), the column-filters toggle was never
cleared once set, including an already-used field could author a duplicate
column, and the Columns list's header cells rendered blank because an
`Editable` Tree ignores caller-supplied cell widgets.

The cell-type vocabulary is derived from the widget catalog and narrowed to
the bound field, so a text field offers Label / Chip / TextInput and a boolean
offers Checkbox / Switch. A field whose value must be one of a known set — an
enum, or a foreign key's rows — is narrowed harder still, to a badge or a
picker: a free-text cell could hold a value the field cannot take. Choosing
the picker re-derives the value set from the schema, so it works on a design
reopened from generated source.

A rows target can also carry **action columns**: columns bound to no field
that render a Button per row, wired to delete the row, call one of the page's
methods, or open a dialog.

A rows target can also carry **computed columns**: columns bound to no field
that render a registry value function's result per row (a formatted title
from several columns, a label from an id). Added beside the action-column
button; the gear picks the function and maps each arg to a source column.
Functions are offered by return type (text cells take string producers);
args seed from the first type-matching columns. The wizard preview evaluates
calls with runtime invokers where the function provides one.

Not yet done: the per-field mapping onto an item template's widgets is still
implicit — every field binds to the template's first bindable widget.

## Status (2026-09-04)

Since the above was written the container flow became its own three-step
wizard (Data · Widget · Preview, now `pages/configure_binding.go`): the
Widget step picks the row template from a compat-filtered combo of project
widgets, and field→widget mapping is explicit in the inspector rather than
implicit-first-bindable. The "not yet done" note above is superseded for
containers; the rows/option/value/table-block flows are unchanged.

## Status (2026-10-05)

The rows wizard joins the unified dialog vocabulary (`pages/bind_targets.go`):
Source · Filter · Bind · Actions, with the old Columns content on Bind and the
old Behaviour content on Actions. The Preview step is gone — the canvas draws
the widget's own `Preview()`, Grid/Outline + column-filter knobs moved to
Bind, sample snapshots are cut (opening an old layout drops them via
`dropSampleSnapshots`), and every step carries Done. New shared pieces: the
`BindRow` widget (`cards/bind_row.go`) and the hardcoded steps-per-target
table with `NeedsActions`. Not yet done: the other wizards still run their own
shells and Previews; UML methods are deprecated-but-parsed; the WIP cap is
enforced by the Kanban widget before any move action runs.

## Status (2026-10-15)

Board, Graph, Diagram and Chart folded into the one dialog ("One dialog,
many targets" above): each target's Bind step is now a `cards` panel
(`BoardBindPanel` + `BoardMovesPanel`, `GraphBindPanel`,
`DiagramBindPanel`, `ChartBindPanel`), Source and Filter are the shared
panels for all of them — the chart's Filter runs the shared panel's Slice
mode, a series rule editor rather than clause rows — and their wizards are
deleted (`page_builders_generated.go` regenerated). Opening the dialog from
a Chart shows Source · Filter · Bind with the chart's subtitles. The
chart's Source step offers omni tables only. Plan 9 folds in the rest.

## Status (2026-10-15, Plan 9)

The last five wizards folded into the one dialog, and the shell was renamed:
container, button rail, toolbar, stepper and condition all open
`ConfigureBinding` now, and their wizards are deleted
(`page_builders_generated.go` regenerated — it lists `ConfigureBinding`).
The toolbar's rail has no Source step (the bar binds no dataset); the
stepper's and the condition's Source steps offer their subsets through
`SourceModesFor` (workflow card only, tables only). The matrix above is
generated from `bindStepTable` and the test fails when the page drifts.
`NewConfigureData` stays as a deprecated alias for one release. Tabs keeps
its per-tab flow outside the dialog.

## Status (2026-11-16)

The column gear popover offers an **Icon** cell type for a column whose
values the wizard knows: an enum field (its values come from the schema)
or a yes/no field (`true`, `false`). A free-text column has no value list
at design time and is not offered it. Choosing Icon shows one row per
value — the existing icon picker — and stores one entry per value on the
column's `ValueIcons` list with no `CellType`; picking an icon persists in
the document and shows in the wizard preview, and choosing another cell
type removes the list. Reopening the popover shows Icon selected. A value
with no icon shows as text. The list is compile-time data saved in the
column literal of the page's glimmer file.

Each value row also carries glimmer's colour field after the icon picker; its
swatch opens glimmer's colour picker, which offers the theme's colours as well
as a custom one. The pick is stored on that value's entry as `Color`, together
with the icon (a colour picked before an icon stays on the entry and is written
with it). A theme colour follows light and dark; a custom colour does not. A
value nobody coloured writes no colour and draws in the column's text tone —
the field only shows that tone (the `OnSurface` token) as its starting point,
it does not store it.

The popover's **Show header** switch (On by default) hides the column's header
cell when turned Off, which stores `HideTitle` on the column; turning it On
again removes the key, so a default column writes nothing. A hidden header is
for an icon column that needs no word over it. The column stays named and
filterable under its **Header** text, which stays editable — its helper text
reads "Names the column in filters" while the header is hidden. The preview
Tree honours the switch.

## Status (2026-11-30)

The column gear popover offers a **Rich text** cell type for every column
bound to a field: a one-line cell that shows several row fields (glimmer's
`TreeColumn.TextParts`). Like Icon it is a wizard choice, not a stored
`CellType`: picking it removes `CellType`, `ValueIcons` and any cell template
and seeds one Body part for the bound field; picking any other type removes the
parts, and a column that carries parts reopens on Rich text. The **Parts** card
lists one row per part — Field, Style (Body, Strong, Muted, Caption), a
Separator (hidden on the first row, which never draws one) and Move up / Move
down / Remove buttons, each hidden where it cannot act — plus an **Add part**
button and a live one-row preview built from the first preview row (field names
in angle quotes when the host has none). Every edit writes the full list to the
column's `TextParts` map; the column's own `Field` still drives sorting and
filtering, and is set to the first part's field when the column had none. The
list is saved as `TextParts: []inputs.TextPart{...}` in the column literal, and
the rows query selects every part's field even when no column shows it.

## Values

The column gear popover's **Values** card says where a column's values come from
and lets the author style each one. It is the existing binding dialog's column
display popover (`ColumnDisplayForm`), not a wizard of its own. It appears for
the **Icon** and **Status chip** cell types, and for a relation column whatever
the cell type.

**The read-out.** The card opens with an Overline "Values from" and one line,
picked by the field's kind (`ConfigureBinding.valuesSource`). It is text, not a
switch: the field picks the source, so a three-way control would offer choices
that do nothing.

| Field | Line | Buttons |
| --- | --- | --- |
| enum | "Schema enum · table.field · N values · list follows the schema" | none |
| bool | "Yes / no field · true, false" | none |
| text, no list | "Data · not scanned yet" | **Suggest from data** |
| text, pending | "Data · N distinct values in table.field (up to 50) · nothing is saved until you confirm" | **Confirm N values**, Discard |
| text, over the cap | "Data · more than 50 distinct values: a value list does not suit this column" | Discard |
| text, confirmed | "Data · confirmed on 2026-11-27 (N values found)" | Re-scan |
| relation | "Related table · T · styling values from the related table is a later stage" | none, no rows |
| anything else | the card is hidden | none |

**Cell types.** An enum, bool or text column offers **Icon** and **Status chip**
beside its other types. Both go through one helper (`pickValueCellType`): it
keeps the entries already chosen, adds one per value the source fixes, clears
`CellType` and the in-cell Dropdown, and writes `ValueStyle: Chip` (Status chip)
or removes it (Icon). Any other pick removes `ValueIcons`, `ValueStyle` and the
column's `Values` note. A relation offers neither.

**Rows.** Each value row shows the raw value, a **Label** box (placeholder the
value; empty writes no Label), the **Icon** picker, a **Tone** combo whose
options are Status chips (one per tone), a **From** marker ("schema", "data",
"suggested", "seen in data", "not in schema", "not in data") and a live
**preview** chip (label, icon and tone in a Status chip column; the icon alone in an
Icon column). **Color** shows for the Icon type only: in a chip the tone is the
colour. Label and Tone are carried through the form, so opening a column and
changing one icon no longer erases the Labels.

**Enum.** Picking a value cell type fills the rows from the schema in schema
order, each Label made readable ("in_review" becomes "In review") with a neutral
tone, and writes the note `Values{Source: "schema"}`. The list is locked: there
is no Add and no Remove for a value the schema has. A bool is the same with Labels
"Yes" / "No" and no note.

**Text: suggest, confirm, re-scan.** "Suggest from data" reads up to 51 distinct
values through a seam on the dialog's context (`bindingContext.fetchDistinct`,
default `gqlsource.FetchDistinct`) in the background and drains the result on
the UI thread with `Poll`. While it runs the read-out says "Scanning…"; a failure says
"Couldn't read the data: …" and keeps the button. Suggestions are rows marked
"suggested" and **nothing is written** — no ValueIcons, no ValueStyle change, no
note, no undo entry — even for an edit made to a pending row. "Confirm N values"
writes, in one undoable change, the rows as ValueIcons and `Values{Source: "data",
At: today, Rows: N}` (the date comes from `bindingContext.now`). Afterwards a row
can be removed ("Remove from list"), because the list is the author's. "Re-scan"
runs the same read and lists each value the file lacks as an Unmapped row "seen
in data"; it never removes a row (a confirmed value missing from the data is
marked "not in data" and kept).

**Unmapped rows.** On open, for an enum, every schema value the file lacks is a
row marked "schema, new" with no editors and a **Map** button; a file entry the
schema no longer has stays, marked "not in schema", with "Remove from list". For
a text column with a `data` note the popover runs one background read on open and
lists values the file lacks as Unmapped rows "seen in data" with **Add to list**;
if the read fails no rows are added and "Couldn't check the data for new values"
shows under the read-out. Opening never writes the document.

**The Choice editor follows the list.** Whenever the list changes through this
card (confirm, Map, Add to list, Remove, the enum prefill) and the column's
`Editor.Kind` is Choice, `Editor.Options` becomes the list's values in order, in
the same change. In the Editing card a column with a list shows its Choice options
read-only as chips with the caption "From the column's values"; a column with no
list keeps the static chip input.

**The filter follows without garnish code.** An enum column's `FilterSource`
snapshot is refreshed on save as before and a text column keeps its live distinct
filter; glimmer decorates both from `ValueIcons`, so the filter shows the same
chips, mapped values first.

### Later stage (not built)

Values and styling from a related table (the related table's own label, tone and
icon fields), labels in omni's enum syntax, "Allow other values", and live drift
notices.

## Status (2026-12-01)

The column gear popover has a **Total** picker after Sizing (None, Sum, Count,
Average, Min, Max; offered for every column, since Count suits text too), with
the caption "Shown when the table's Totals row is on." A pick writes the
column map key `Aggregate` (deleted for None), the preview column carries it,
and the glimmer file saves it as `Aggregate: inputs.AggregateSum` in the column
literal (omitted for None). Seeding the form never emits. The Totals switch
itself is a Tree setting in the inspector (`ShowTotals`, `TotalsLabel`, with
`ActionsReveal` and the `Empty*` fields); see glimmer's
`../glimmer/docs/kb/widgets/inputs/tree/totals.md`.

## Record bindings: write-back and access

A record binding fills its field widgets from one row and, since Epic
1190.3, writes back. Every record binding gets this — no opt-in, no
per-binding switch.

**Write-back.** For every bound field whose target widget has a bind output
with a change subscription, the generated binding listens for the change. A
change made by the person writes that one field — the field's write field
(the `writeFieldFor` rule: a relation field commits its foreign key, a
dotted display path or a function writes nothing) and the new value — through
`RecordSource.Update`, off the UI goroutine. A change the binding itself
caused by applying a row writes nothing. On success the scope's row takes
the new value and `SubscribeRecordChanged` listeners hear it. On failure the
stored row is applied again, so the input shows the old value, and the
failure is published through `SubscribeRecordWriteFailed` with the field and
the server's message — the refusal rule: a refused edit never leaves the
input showing a value the server did not accept.

**Access.** After each row is applied, each bound field's widget is set with
`SetAccess`: write when its write field is in the row's `writable`, read
otherwise; a bound field with no write field is always read; when the row
carries no `_access`, a field with a write field is write. A transitions
field offers only `gqlsource.AllowedMoves` (the moves the row allows) and is
read when none is left.

## Status (2026-12-09)

Bug 9799e95a: Derived and record-scope clauses the page sets now show in the
Filter step as read-only caption rows (id `fl-ro-<field>`, worded by
`DescribeNonEditableRef`) instead of being hidden — they still persist
unchanged, and Add condition never takes their field — and the match count
applies the resolved Derived `stateId` clauses, excluding unresolved Derived
and record-scope clauses behind a note that hides with the count.
A Derived category clause is the exception: it is edited in place as category checkboxes, and an absent clause can be restored from the same row (see the Filter step).

## Requirements

```omni-table
query: table
table: requirements
columns: [title, origin, coverageState]
hierarchy: parentId
insertDefaults: {"component": "garnish/pages/configure-data"}
filter: {"component": {"_in": ["garnish", "garnish/pages", "garnish/pages/configure-data"]}}
```
