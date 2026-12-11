package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// newInspectorBoundTip is the designer-visible constructor for a bound
// row's tooltip. inputs.AttachToolTip wires the hover and focus callbacks
// on the parent, so Build owns the child while behaviour only sets its
// text. The id argument names the tooltip's id for the designer
// (parent.ID()+"_tooltip"); AttachToolTip derives the same id, so the two
// agree by construction.
func newInspectorBoundTip(id string, parent core.Widget) *inputs.ToolTip {
	_ = id
	return inputs.AttachToolTip(parent, "")
}

// InspectorBoundCell is a record-bound property's readonly row: an italic r
// marker plus the value, with a tooltip naming the scope that owns the
// binding. Clicking the row swaps in the bind combo.
//
// The row skeleton (marker, value, tooltip) is declared in
// inspector_boundcell.glimmer.go; this keeps only behaviour. The caller
// binds the row's text, tooltip and click through the setters below.
//
// The card is a Build owner only: Build declares an inner wrap carrying the
// historical ids (id+"-bound" with id+"-mark" + id+"-val"), and Inner
// unwraps it so the row keeps its plain *core.BaseWidget runtime type and
// ids (existing row and pages tests assert both).
type InspectorBoundCell struct {
	*core.BaseWidget

	inner  *core.BaseWidget
	marker *inputs.Label
	val    *inputs.Label
	tip    *inputs.ToolTip
}

// NewInspectorBoundCell builds the row over id: the marker plus the value
// plus its tooltip, all unbound until the host drives them via the setters.
func NewInspectorBoundCell(id string) *InspectorBoundCell {
	c := &InspectorBoundCell{BaseWidget: core.NewBaseWidget(id)}
	c.Build()
	c.inner, _ = core.FindByID(c, id+"-bound").(*core.BaseWidget)
	c.marker, _ = core.FindByID(c, id+"-mark").(*inputs.Label)
	c.val, _ = core.FindByID(c, id+"-val").(*inputs.Label)
	c.tip, _ = core.FindByID(c, id+"-bound_tooltip").(*inputs.ToolTip)
	if c.marker != nil {
		c.marker.TextAttr = &render.TextAttr{Italic: true, Proportional: true}
	}
	return c
}

// Inner unwraps the historical row widget: the inner wrap carrying the
// historical ids, as a plain *core.BaseWidget.
func (c *InspectorBoundCell) Inner() *core.BaseWidget {
	if c.inner != nil {
		return c.inner
	}
	return c.BaseWidget
}

// SetValue sets the bound column/function display text.
func (c *InspectorBoundCell) SetValue(text string) {
	if c.val != nil {
		c.val.SetText(text)
	}
}

// SetTooltip sets the hover text naming the owning scope.
func (c *InspectorBoundCell) SetTooltip(text string) {
	if c.tip != nil {
		c.tip.Text = text
	}
}

// SetOnEdit registers the click that swaps the row for its bind combo.
func (c *InspectorBoundCell) SetOnEdit(fn func()) {
	if c.inner != nil {
		c.inner.Base().OnClick = func(*core.MouseEvent) { fn() }
		return
	}
	c.Base().OnClick = func(*core.MouseEvent) { fn() }
}

// InspectorBoundFuncCell is a ƒ-bound property's readonly row: the ƒ label
// already marks it, so it needs only the value, the tooltip and the
// click-to-edit. The click lives on the row wrapper (as in
// InspectorBoundCell) so the label stays a pure display label.
//
// The row skeleton (value with its nested tooltip) is declared in
// inspector_bound_func_cell.glimmer.go; this keeps only behaviour. Like
// InspectorBoundCell it unwraps an inner wrap carrying the historical ids.
type InspectorBoundFuncCell struct {
	*core.BaseWidget

	inner *core.BaseWidget
	val   *inputs.Label
	tip   *inputs.ToolTip
}

// NewInspectorBoundFuncCell builds the row over id: the value label with
// its nested tooltip, unbound until the host drives it via the setters.
func NewInspectorBoundFuncCell(id string) *InspectorBoundFuncCell {
	c := &InspectorBoundFuncCell{BaseWidget: core.NewBaseWidget(id)}
	c.Build()
	c.inner, _ = core.FindByID(c, id+"-bound").(*core.BaseWidget)
	c.val, _ = core.FindByID(c, id+"-val").(*inputs.Label)
	if c.val != nil {
		c.tip, _ = core.FindByID(c.val, id+"-val_tooltip").(*inputs.ToolTip)
		if c.tip == nil {
			c.tip, _ = core.FindByID(c, id+"-val_tooltip").(*inputs.ToolTip)
		}
	}
	return c
}

// Inner unwraps the historical row widget: the inner wrap carrying the
// historical ids, as a plain *core.BaseWidget.
func (c *InspectorBoundFuncCell) Inner() *core.BaseWidget {
	if c.inner != nil {
		return c.inner
	}
	return c.BaseWidget
}

// SetValue sets the ƒ-bound display text (the ƒ label, unchanged).
func (c *InspectorBoundFuncCell) SetValue(text string) {
	if c.val != nil {
		c.val.SetText(text)
	}
}

// SetTooltip sets the hover text naming the owning scope.
func (c *InspectorBoundFuncCell) SetTooltip(text string) {
	if c.tip != nil {
		c.tip.Text = text
	}
}

// SetOnEdit registers the click that swaps the row for its bind combo.
func (c *InspectorBoundFuncCell) SetOnEdit(fn func()) {
	if c.inner != nil {
		c.inner.Base().OnClick = func(*core.MouseEvent) { fn() }
		return
	}
	c.Base().OnClick = func(*core.MouseEvent) { fn() }
}
