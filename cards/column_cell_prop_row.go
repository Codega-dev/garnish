package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ColumnCellPropRow is one stamped prop → field mapping row of the column
// display form's CellPropsBox: the Prop combo, the Field combo and the Close
// button, declared in column_cell_prop_row.glimmer.go. Bind replaces the
// design-time sample option lists with the row's own.
//
// **invariant:** no signal reaches the form before Bind has returned (the
// option and selection writes Bind makes are not edits)
// **invariant:** a card is bound once; the form re-stamps every row on each
// structural edit
type ColumnCellPropRow struct {
	*inputs.Container
	form       *ColumnDisplayForm
	row        *cellPropRow
	propCombo  *inputs.ComboBox
	fieldCombo *inputs.ComboBox
	remove     *inputs.Button
}

// NewColumnCellPropRow builds the row over id and resolves its widgets.
func NewColumnCellPropRow(id string) *ColumnCellPropRow {
	r := &ColumnCellPropRow{Container: inputs.NewContainer(id)}
	r.Build()
	r.propCombo, _ = core.FindByID(r, id+"-name").(*inputs.ComboBox)
	r.fieldCombo, _ = core.FindByID(r, id+"-field").(*inputs.ComboBox)
	r.remove, _ = core.FindByID(r, id+"-remove").(*inputs.Button)
	return r
}

// Bind loads the row for prop: the Prop combo offers the row's own prop
// first, then every still-unmapped bindable prop; the Field combo offers the
// row fields beside its own mapped one — a stored field the table no longer
// offers stays selectable so it is never silently dropped. The writes are
// not edits; they precede the row's binding.
func (r *ColumnCellPropRow) Bind(form *ColumnDisplayForm, prop string) {
	field := form.cellProps[prop]
	// The row's own prop heads the options (a stored prop the widget
	// no longer declares still shows what will be pruned on the next
	// pick), followed by every still-unmapped bindable prop — a prop
	// maps one field, so mapped ones are not offered twice.
	propOpts := []string{prop}
	for _, p := range form.cellPropNames {
		if p != prop {
			if _, mapped := form.cellProps[p]; !mapped {
				propOpts = append(propOpts, p)
			}
		}
	}
	fieldOpts := append([]string(nil), form.cellFields...)
	if field != "" && indexOfString(fieldOpts, field) < 0 {
		fieldOpts = append(fieldOpts, field)
	}
	r.propCombo.SetOptions(propOpts)
	r.propCombo.Selected = 0
	r.fieldCombo.SetOptions(fieldOpts)
	r.fieldCombo.Selected = indexOfString(fieldOpts, field)
	r.form = form
	r.row = &cellPropRow{prop: prop, propCombo: r.propCombo, fieldCombo: r.fieldCombo}
}

// The handlers below are connected as wires in Build(); each is inert until
// Bind has returned.

func (r *ColumnCellPropRow) onPropPicked(ev inputs.ComboChangeEvent) {
	if r.row == nil {
		return
	}
	r.form.retargetCellProp(r.row, ev.Value)
}

func (r *ColumnCellPropRow) onFieldPicked(ev inputs.ComboChangeEvent) {
	if r.row == nil {
		return
	}
	r.form.remapCellProp(r.row, ev.Value)
}

func (r *ColumnCellPropRow) onRemove() {
	if r.row == nil {
		return
	}
	r.form.removeCellProp(r.row)
}
