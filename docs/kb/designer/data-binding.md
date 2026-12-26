# garnish / designer / data-binding

Binding a widget to server data: the Source step (table, function call, or
standalone), the Filter step, and the per-target Bind and Actions steps of
the one Configure-data dialog. See also
[user tables](user-tables.md): when the bound table lives in a fragment the
caller may alter, the Table header itself can add, rename, and delete
columns, and the Source step can create a server table.

<!-- Repo-side source for the server page garnish/designer/data-binding.md.
     Edit HERE and push with kbupload. -->

## Source

A rows widget binds one server table (its GraphQL query field), a `func()
data.PagedSource[data.Row]` function call, or a standalone list. The server
schema is authoritative — the table list and the column pickers read the
live DSL through `/schema/dsl` and `/schema/describe` — with the local
`.dsl` as the offline fallback. A name the server cannot see is never
stripped; it is corrected on the next connected edit.

## Row access

`gqlsource.Source` asks the server what the caller may change on each row.
When the row type carries `_access { writable delete moves }`, the source
learns that through the introspection it already does for filter and order
push-down, cached the same way, and adds `_access` to the selection; a
server without the field gets the query byte for byte as before. When a row
carries the answer, the source fills the `data.Row`: each bound column's
`FieldAccess` is write when the column's write field — the foreign key for
a relation column, the field itself otherwise — is in `writable` and read
otherwise; a column with no write field is read; an empty `writable` makes
the row read; `delete` false sets `NoDelete`. A row with no answer is left
as before. The Tree renders a read column as text and a read row with no
delete affordance, so a column the caller may not change is not live.

Transitions dropdowns narrow the same way: the emitter wraps a transitions
cache's `For(cur)` in `gqlsource.AllowedMoves(n.Record, …)`, keeping only
the options whose value is in the row's `moves` (unchanged when the record
carries no `_access`). A board's `KanbanTransitionMoves` offers a card
only the moves in its record's `moves`, and a card with an empty
`writable` is read-only and cannot be dragged.

## Columns

The Columns step ticks the fields the widget shows, in order. Each column
reads its cell from its bound field; the Display step chooses the cell
widget per the field's type (a foreign key offers its joined fields as
relationship paths; an enum or foreign key offers the in-cell dropdown).
The binding, the authored Columns prop, and action-wire cases stay
index-aligned through every add, remove, and reorder.

Editing is per column, authored in the
[Editing card](editing-and-validation.md): a column is editable if and only if it declares an
`Editor` (`TreeColumn.Editor`, an `inputs.CellEditor`), and the widget's
`Editable` flag only covers a tree with no declared columns. The generated
mutator commits by Field, not by index: `bindData` emits a `gqlsource.Mutator`
whose `UpdateByField` closure reads a `<target>WriteFields` map from column
Field to the field the mutation sets (a relation dropdown maps to its foreign
key; a column with no Field has no entry and never writes). The Mutator's
`UpdateField` method makes it an `inputs.FieldUpdater`, and `gqlsource.Staging`
implements it too, so a column dragged in garnish or at run time
(`ReorderableColumns`) keeps writing its own field. An index-keyed `Update`
remains, translating the index through the dataset's field order, for a column
that declares no Field (the tree then calls `UpdateCell`) and for hand-written
mutators. The Editable resolver in `gowrite` (`nodeHasColumnEditor`) is true
for a node whose Columns prop has an Editor on any column, or a column-less
node whose `Editable` is set.

A column whose values the wizard knows — an enum field, a yes/no field —
can show an icon for each value instead of text. The list lives on the
column itself (`TreeColumn.ValueIcons`, authored in the column literal of
the page's glimmer file beside Header and Alignment); a value with no icon
shows as text. Sorting, filtering and copying keep reading the value —
only the drawn cell changes. An entry may also carry a `Color`
(`ValueIcon.Color`, a canonical `theme.ColorValue` literal — a theme token or a
literal colour — written only when set), and the column may set
`TreeColumn.HideTitle` (written only when true) to blank its header cell while
`Title` keeps naming it in the filter bar. Both round-trip through the glimmer
file with the other column fields. `TreeColumn.RowIcon` (written only when
true) makes the column's value icons lead each row in their tone. Color is not
used there.

A column bound to a field can instead show a **Rich text** cell: several row
fields on one line, each with a text style (Body, Strong, Muted, Caption) and an
optional separator (`TreeColumn.TextParts`, written in the column literal as
`TextParts: []inputs.TextPart{...}`). The Display step's column popover picks
and orders the parts. The query selects every part's field with the rows, even a
field no column shows; sorting, filtering and copying keep reading the column's
own field.

A column may also carry a **Total** (`TreeColumn.Aggregate`, set from the
Display step's Total picker): when the Tree's `ShowTotals` is on, the totals
row reduces that column over the complete set the source holds, not only the
rows loaded on screen. See glimmer's `../glimmer/docs/kb/widgets/inputs/tree/totals.md`.

A used field the live schema no longer carries reads **missing** — rename
and delete drift from the UML page or another designer surface here. The
badge is the mark: untick to drop, or re-point through the canvas column
kebab. An unreachable schema leaves every badge blank instead.

## Where a column's values came from

A column's value list lives in the file as literals: `ValueIcons` (with
`Label` and `Tone`) and, for a Choice editor, `Editor.Options`. Those literals
are the runtime truth. Beside them the Data section may record where the list
came from: `ColumnBinding.Values`, a `models.ColumnValues{Source, At, Rows}`
emitted as `Values: &models.ColumnValues{...}`.

- `Source: "schema"` — the list is an enum field's values; `At` and `Rows`
  are empty.
- `Source: "data"` — the author confirmed the distinct values a scan
  returned; `At` is the confirm date (`YYYY-MM-DD`) and `Rows` how many
  distinct values the scan found.

The note is design-time only: the designer reads it to say "from schema" or
"confirmed from data on 2026-11-27" and to look for drift when the binding
dialog opens. Glimmer and generated code never read it. Absent means
unknown (no migration writes one); nil emits nothing, so existing datasets
stay byte-identical. A `Func` or `Action` column with `Values` is a
validation error.

The binding dialog's column popover reads and writes this note: see
[Values](../pages/configure-data.md#values) for the read-out, the
suggest / confirm / re-scan flow and the Unmapped rows.

## Line style

A chart binds through a series dataset (`Dataset.Series` plus
`ChartLayers`), never through category + value rows. In the dialog's Plot
section a "Line" picker (Solid, Dashed, Dotted) appears beside the mark
while the mark is Line or Area, and applies to every data layer (goal rules
are skipped). It is stored as `ChartLayer.Stroke` — `"dashed"` or
`"dotted"`; solid is the empty default and is not written — and the
generated `chart.Layers` line writes `Stroke: charts.StrokeDashed` or
`charts.StrokeDotted`. glimmer draws the legend swatch dashed to match.

## Pie and donut

The mark picker offers "Pie" and "Donut". Both write `Mark: "arc"`;
`ChartLayer.InnerRadius` is 0 for a pie and the value of glimmer's Donut
recipe (0.68, read from `charts.LookupChartVariant`) for a donut, and
reopening the dialog reads the pair back to Pie or Donut. The generated
line writes `charts.MarkArc` and `InnerRadius` when non-zero.

Slices come from "Split by": the layer has no string X, so glimmer draws
one sector per series valued by the sum of its Y, and each value of the
Split by column is one slice. With no Split by the chart is one slice and
the help asks for one. Slices are summed, so only the additive aggregates,
Count and Sum, are offered while an arc is chosen; a primary of any other
reduction switches to Count with a note saying why. A donut's centre shows
the total of its slices; a pie has none. The uncertainty and level pickers
are hidden, since an arc has no band.

## Event feed

A Timeline binds one event per row through a Timeline dataset
(`Dataset.Timeline`, a `models.TimelineSpec`), never through column rows.
The spec maps the event's slots to the table's fields — `ActorField`,
`ActionField`, `TargetField`, `TitleField`, `BodyField`, `TimeField`, and
the `MarkField` whose value routes the event's mark — and `Marks` is the
value list: one `inputs.ValueIcon` per mark value, carrying the value, its
icon, and its tone. A mark's colour is its tone: a hand-written `Color` on
a mark entry is a validation error, not a silent drop.

The binding emits a rows source projecting the spec's fields plus a
`gqlsource.TimelineAdapter` over the spec; the adapter turns each row's
Record into a `inputs.TimelineEvent`. The projection is pure: an event with
no actor is a system event, one with an actor a comment; the time field
reads as unix seconds from an RFC 3339 string or a number of seconds, and
anything else leaves the event without a time; a mark value matches an
entry case-insensitively, whitespace ignored, and an entry with no icon
draws nothing. The feed reads a table source only — a function-backed feed
is refused — and its Bind step maps the event fields, not columns.
