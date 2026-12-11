# garnish / designer / field-conditions

Every inspector field takes conditions, in place — there is no separate Rules
table. A field row owns its own ordered list of *when → value* rows ending in
**otherwise**, and reads top-down exactly as it evaluates: first match wins.
The model and runtime are glimmer's — see glimmer's
[Field conditions](../../../../glimmer/docs/kb/field-conditions.md).

<!-- Repo-side source for the server page garnish/designer/field-conditions.md.
     Edit HERE and push with kbupload. -->

## In the inspector

- A plain field shows a faint **⊕** after its name. A field with no
  conditions is exactly today's row.
- **⊕** adds a condition that starts out choosing the field's current value, so
  the page looks identical until the condition names a field.
- A conditional field expands: per condition, a **when** row (the reading —
  click it to edit the condition or move it up or down) and a **use** row (the
  field's own editor, for the value the condition chooses); then the pinned
  **otherwise** row, holding the plain value.
- A condition is removed by clearing its field (the field picker's ✕), and a
  condition closed without a field is dropped. Only when there is a single
  field to compare — the picker is then hidden — does the editor show a
  **Remove** button.
- Removing the last condition returns the field to the plain row — its value
  was never touched.

**What a condition can compare** depends on where the field lives:

- a widget-level field (Visible, Enabled, Text, Fill…) compares **other
  widgets' values** (every catalog output: `statusPick.value`,
  `tickets.selectedRow`…) and, inside a record scope, **the record's columns**
  (`record.status`, typed from the server schema);
- a per-row field (a table's Row fill, Row text color, Row visible) compares
  **the row's columns** and its selected / hovered / disabled state.

Anything the provider does not list cannot be picked.

**Visible** appears on every widget except the page root. Off hides the widget
in the built app; the canvas keeps showing it so it stays selectable.

A checkbox's `checked` is a condition input too: "Visible when apply-discount
checked is on" (see [editing and validation](editing-and-validation.md)).

## In the Variants tab

A variant's **per-row** fields take conditions the same way (the old Rules
table appears only for a variant still carrying legacy rules). Widget-level
fields don't: a variant cannot know the page's widgets or record. Every
instance using the variant evaluates its per-row conditions, and the canvas
table previews them.

## On disk

Each instance list is a var in the page's sibling `.go` file, and a generated
`bindConditions()` (called last in `Build`, after `bindRecords` / `bindData`)
wires them:

```go
var TicketsSaveBtnEnabledConditions = models.FieldConditions{
	Target: "saveBtn",
	Field:  "Enabled",
	Rows: []catalog.Conditional{
		{When: `v2:{"op":"eq","ref":"statusPick.value","val":"locked"}`, Value: "false"},
	},
}
```

Per-row lists go to the widget (`SetRowConditionals`); widget-level lists are
bound with `conditions.Bind` and re-evaluated whenever a widget they read
changes, or their record scope moves. Renaming a widget rewrites the conditions
that read it; deleting a widget drops the conditions on it.
