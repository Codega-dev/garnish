package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// InspectorBindBoolCell is a bool property's value cell when the host offers
// bind options for it: the static checkbox beside a column picker, so one
// row owns both the literal and the binding. The checkbox writes the static
// bool through its commit; picking a bool column or ƒ binds, clearing
// unbinds.
//
// The row skeleton (checkbox + picker) is declared in
// inspector_bind_bool_cell.glimmer.go; this keeps only behaviour. The caller binds
// the row's widgets (checked state, options, current pick, commits) through
// the setters below — per-row variability rides those arguments, so the
// inspector carries no composition exemption for its rows.
//
// The card is a Build owner only: Build declares an inner wrap carrying the
// historical ids (id+"-boolbind" with id+"-static" + id+"-bind"), and Inner
// unwraps it so the row keeps its plain *core.BaseWidget runtime type and
// ids (existing row and pages tests assert both).
type InspectorBindBoolCell struct {
	*core.BaseWidget

	inner *core.BaseWidget
	check *inputs.Checkbox
	pick  *inputs.ComboBox
}

// NewInspectorBindBoolCell builds the cell over id: the checkbox plus the
// column picker, both unbound until the host drives them via the setters.
func NewInspectorBindBoolCell(id string) *InspectorBindBoolCell {
	c := &InspectorBindBoolCell{BaseWidget: core.NewBaseWidget(id)}
	c.Build()
	c.inner, _ = core.FindByID(c, id+"-boolbind").(*core.BaseWidget)
	c.check, _ = core.FindByID(c, id+"-static").(*inputs.Checkbox)
	c.pick, _ = core.FindByID(c, id+"-bind").(*inputs.ComboBox)
	if c.pick != nil {
		c.pick.SetComboVariant(inputs.ComboAutocomplete)
		c.pick.GroupBy = bindOptionGroup
		c.pick.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	return c
}

// Inner unwraps the historical row widget: the inner wrap carrying the
// historical ids, as a plain *core.BaseWidget.
func (c *InspectorBindBoolCell) Inner() *core.BaseWidget {
	if c.inner != nil {
		return c.inner
	}
	return c.BaseWidget
}

// SetChecked loads the static checkbox state without publishing.
func (c *InspectorBindBoolCell) SetChecked(checked bool) {
	if c.check == nil {
		return
	}
	if checked {
		c.check.Selected = map[int]bool{0: true}
	} else {
		c.check.Selected = map[int]bool{}
	}
	c.check.Repaint()
}

// SubscribeCheck registers fn for static checkbox toggles.
func (c *InspectorBindBoolCell) SubscribeCheck(fn func(bool)) func() {
	if c.check == nil {
		return func() {}
	}
	return c.check.SubscribeChanged(func(sel []int) { fn(len(sel) > 0 && sel[0] == 0) })
}

// SetOptions loads the picker's column/ƒ options.
func (c *InspectorBindBoolCell) SetOptions(opts []string) {
	if c.pick != nil {
		c.pick.SetOptions(opts)
	}
}

// SetPickValue seeds the picker with the current binding ("" when unbound).
func (c *InspectorBindBoolCell) SetPickValue(v string) {
	if c.pick != nil {
		c.pick.SetValue(v)
	}
}

// SubscribePick registers fn for picker commits.
func (c *InspectorBindBoolCell) SubscribePick(fn func(value string)) func() {
	if c.pick == nil {
		return func() {}
	}
	return c.pick.SubscribeChanged(func(ev inputs.ComboChangeEvent) { fn(ev.Value) })
}
