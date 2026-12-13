package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// InspectorBindIntCell is a whole-number property's value cell when the host
// offers bind options for it: the static number editor beside a column
// picker, so one row owns both the literal and the binding. Typing a number
// writes the static int through its commit; picking an int column or ƒ
// binds, clearing unbinds.
//
// The row skeleton (number editor + picker) and its signal wires are
// declared in inspector_bind_int_cell.glimmer.go; this keeps only
// behaviour. The caller hands the row its seeds and commits (static text,
// options, current pick, callbacks) through the setters below — per-row
// variability rides those arguments, so the inspector carries no
// composition exemption for its rows.
//
// The card is a Build owner only: Build declares an inner wrap carrying the
// historical ids (id+"-intbind" with id+"-static" + id+"-bind"), and Inner
// unwraps it so the row keeps its plain *core.BaseWidget runtime type and
// ids (existing row and pages tests assert both).
type InspectorBindIntCell struct {
	*core.BaseWidget

	inner      *core.BaseWidget
	static     *inputs.TextInput
	pick       *inputs.ComboBox
	onStaticFn func(text string)
	onPickFn   func(value string)
}

// NewInspectorBindIntCell builds the cell over id: the number editor plus
// the column picker, both unbound until the host drives them via the
// setters.
func NewInspectorBindIntCell(id string) *InspectorBindIntCell {
	c := &InspectorBindIntCell{BaseWidget: core.NewBaseWidget(id)}
	c.Build()
	c.inner, _ = core.FindByID(c, id+"-intbind").(*core.BaseWidget)
	c.static, _ = core.FindByID(c, id+"-static").(*inputs.TextInput)
	c.pick, _ = core.FindByID(c, id+"-bind").(*inputs.ComboBox)
	if c.static != nil {
		c.static.SetSize(theme.TextInputSizeSmall)
		c.static.Align = inputs.TextAlignRight
	}
	if c.pick != nil {
		c.pick.SetComboVariant(inputs.ComboAutocomplete)
		c.pick.GroupBy = bindOptionGroup
		c.pick.Trigger().SetSize(theme.TextInputSizeSmall)
	}
	return c
}

// Inner unwraps the historical row widget: the inner wrap carrying the
// historical ids, as a plain *core.BaseWidget.
func (c *InspectorBindIntCell) Inner() *core.BaseWidget {
	if c.inner != nil {
		return c.inner
	}
	return c.BaseWidget
}

// SetStaticText loads the static number editor's text. Call it before
// SetOnStatic: the editor's wire (declared in Build) fires on every
// SetText, so a seed loaded after the commit is registered would fire a
// spurious static write. A seed loaded while the commit is nil never
// reaches it.
func (c *InspectorBindIntCell) SetStaticText(text string) {
	if c.static != nil {
		c.static.SetText(text)
	}
}

// SetOnStatic registers fn for static number edits (raw text; the caller
// parses, so a blank or half-typed value never writes a bogus int).
func (c *InspectorBindIntCell) SetOnStatic(fn func(text string)) {
	c.onStaticFn = fn
}

// SetOptions loads the picker's column/ƒ options.
func (c *InspectorBindIntCell) SetOptions(opts []string) {
	if c.pick != nil {
		c.pick.SetOptions(opts)
	}
}

// SetPickValue seeds the picker with the current binding ("" when unbound).
func (c *InspectorBindIntCell) SetPickValue(v string) {
	if c.pick != nil {
		c.pick.SetValue(v)
	}
}

// SetOnPick registers fn for picker commits (the picked option's value;
// "" when the picker is cleared).
func (c *InspectorBindIntCell) SetOnPick(fn func(value string)) {
	c.onPickFn = fn
}

// SetPickerVisible shows or hides the column picker; the static number
// editor always shows.
func (c *InspectorBindIntCell) SetPickerVisible(on bool) {
	if c.pick != nil {
		c.pick.SetVisible(on)
	}
}

// The handlers below are connected as wires in Build(); each is inert
// until the caller registers its commit through the setters above.
func (c *InspectorBindIntCell) onStatic(text string) {
	if c.onStaticFn != nil {
		c.onStaticFn(text)
	}
}

func (c *InspectorBindIntCell) onPick(ev inputs.ComboChangeEvent) {
	if c.onPickFn != nil {
		c.onPickFn(ev.Value)
	}
}
