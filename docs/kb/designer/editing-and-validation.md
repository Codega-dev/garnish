# garnish / designer / editing-and-validation

How a designed table's cells become editable and how a form field refuses
bad input: the column **Editing card** and the inspector's **Validation**
block. Both write props the `.glimmer.go` file round-trips as plain struct
literals and setter calls, so nothing here is designer-only.

<!-- Repo-side source for the server page garnish/designer/editing-and-validation.md.
     Edit HERE and push with kbupload. -->

## The Editing card

A column is editable if and only if it declares an `Editor`
(`TreeColumn.Editor`, an `inputs.CellEditor`); the card edits that value.
It has one change event carrying the whole `inputs.CellEditor`.

| Editor | Rows shown |
| --- | --- |
| None (read-only) | only the caption "No editor: the cell is read-only." |
| Text | Error message, Required |
| Number | Min, Max, Step side by side, Error message, Required |
| Choice | Options (chips) under the caption "Static list", Error message, Required |
| Checkbox | nothing more: a checkbox is never empty |

- **Options** are chips: Enter adds one, the chip's ✕ removes it. The list is
  static; options that come from a data source arrive with the enum-inference
  topic, so no "Static list / Data source" switch is drawn (a switch with one
  usable segment would be a dead control).
- **Min, Max, Step.** A blank box means no bound: it writes `HasMin` /
  `HasMax` false. A typed `0` is a real bound (`Min: 0, HasMin: true` written
  as `HasMin: true`). Step blank or not positive means no step.
- **Error message.** The box's placeholder previews the default message
  `CellEditor.Check` shows for the current settings ("Must be at least 1",
  "Must be a multiple of 5", "Pick one of the options", "Required"). Typing
  replaces every default for the column.
- Switching the kind starts the new kind clean: bounds do not survive under a
  Choice.

The saved column reads
`Editor: inputs.CellEditor{Kind: inputs.EditNumber, Min: 1, HasMin: true}`;
None deletes the key.

### Two entry points

1. **The binding dialog.** The column popover of the Display step
   (`ColumnDisplayForm`) has an **Editing** section hosting the card; an edit
   is a `ColumnDisplayChange{Field: "Editor"}` that the dialog writes into the
   Columns prop.
2. **The canvas.** Every canvas table with declared columns has an
   **Editing…** item in its column menu, which opens the card in a popover.
   The edit is one undoable Columns-prop write. A schema-bound table shows the
   item beside Hide column and Delete from server…; the canvas owns the item
   (`Canvas.ColumnEditingMenuItems`) and the schema hook appends to it.

### The Editable row

The generic Tree row **Edit labels in place** (`Editable`) only covers a tree
with no declared columns. The inspector hides it when the table has a Columns
prop (it would do nothing there); a list without columns keeps it.

## The Validation block

Any widget whose catalog carries `ValidationMessage` is a form field. Its
inspector groups three rows under a **Validation** heading after its other
Features:

- **Required** — the field refuses an empty value.
- **Error message** — replaces the default; the placeholder is the default
  ("{Label} is required").
- **Validate on** — a segmented **Save** / **Blur and save** control.

They write the generic props (`Required`, `ValidationMessage`, `ValidateOn`),
which are the `SetRequired`, `SetValidationMessage` and `SetValidateOn` calls
in the file.

## A condition on a checkbox

A checkbox's `checked` is a condition input: in a field's condition editor pick
"apply-discount checked" and "is on" to make another field visible only while
the box is ticked. The generated `bindConditions` subscribes with
`SubscribeChanged(func([]int) { notify() })`; the `[]int` payload is written
unqualified (a slice is qualified by its element, so `[]int` stays `[]int`).

See also [data-binding](data-binding.md), [field-conditions](field-conditions.md)
and [roundtrip-write](roundtrip-write.md) (the `Editor` literal).
