package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ColumnTextPartRow is one stamped Rich text part row of the column display
// form's TextPartsBox: the Field combo, the Style combo, the Separator box
// and the Move up / Move down / Remove buttons, declared in
// column_text_part_row.glimmer.go. Bind replaces the design-time sample
// option lists with the part's own and hides each control that cannot act.
//
// **invariant:** no signal reaches the form before Bind has returned (the
// option and selection writes Bind makes are not edits)
// **invariant:** a card is bound once; the form re-stamps every row on each
// structural edit
type ColumnTextPartRow struct {
	*inputs.Container
	form       *ColumnDisplayForm
	idx        int
	bound      bool
	fieldCombo *inputs.ComboBox
	styleCombo *inputs.ComboBox
	separator  *inputs.TextInput
	up         *inputs.Button
	down       *inputs.Button
	remove     *inputs.Button
}

// NewColumnTextPartRow builds the row over id and resolves its widgets.
func NewColumnTextPartRow(id string) *ColumnTextPartRow {
	r := &ColumnTextPartRow{Container: inputs.NewContainer(id)}
	r.Build()
	r.fieldCombo, _ = core.FindByID(r, id+"-field").(*inputs.ComboBox)
	r.styleCombo, _ = core.FindByID(r, id+"-style").(*inputs.ComboBox)
	r.separator, _ = core.FindByID(r, id+"-separator").(*inputs.TextInput)
	r.up, _ = core.FindByID(r, id+"-up").(*inputs.Button)
	r.down, _ = core.FindByID(r, id+"-down").(*inputs.Button)
	r.remove, _ = core.FindByID(r, id+"-remove").(*inputs.Button)
	return r
}

// Bind loads the row for part idx: the Field combo offers the table's row
// fields beside the part's own — a stored field the table no longer offers
// stays selectable so it is never silently dropped — and the Style combo the
// part's style. Each control hides where it cannot act: no Separator or Move
// up on the first row, no Move down on the last, no Remove on the only part.
// A row past the part list hides itself. The writes are not edits; they
// precede the row's binding.
func (r *ColumnTextPartRow) Bind(form *ColumnDisplayForm, idx int) {
	parts := form.textParts
	if idx >= len(parts) {
		r.SetVisible(false)
		return
	}
	part := parts[idx]
	fieldOpts := append([]string(nil), form.partFields...)
	if part.Field != "" && indexOfString(fieldOpts, part.Field) < 0 {
		fieldOpts = append(fieldOpts, part.Field)
	}
	r.fieldCombo.SetOptions(fieldOpts)
	r.fieldCombo.Selected = indexOfString(fieldOpts, part.Field)
	r.styleCombo.Selected = max(indexOfString(textPartStyleOptions, part.Style), 0)
	r.separator.SetText(part.Separator)
	r.separator.SetVisible(idx > 0)
	r.up.SetVisible(idx > 0)
	r.down.SetVisible(idx < len(parts)-1)
	r.remove.SetVisible(len(parts) > 1)
	r.form, r.idx, r.bound = form, idx, true
}

// The handlers below are connected as wires in Build(); each is inert until
// Bind has returned.

func (r *ColumnTextPartRow) onFieldPicked(ev inputs.ComboChangeEvent) {
	if !r.bound {
		return
	}
	r.form.setTextPartField(r.idx, ev.Value)
}

func (r *ColumnTextPartRow) onStylePicked(ev inputs.ComboChangeEvent) {
	if !r.bound {
		return
	}
	r.form.setTextPartStyle(r.idx, ev.Value)
}

func (r *ColumnTextPartRow) onSeparatorTyped(s string) {
	if !r.bound {
		return
	}
	r.form.setTextPartSeparator(r.idx, s)
}

func (r *ColumnTextPartRow) onUp() {
	if !r.bound {
		return
	}
	r.form.moveTextPart(r.idx, -1)
}

func (r *ColumnTextPartRow) onDown() {
	if !r.bound {
		return
	}
	r.form.moveTextPart(r.idx, 1)
}

func (r *ColumnTextPartRow) onRemove() {
	if !r.bound {
		return
	}
	r.form.removeTextPart(r.idx)
}
