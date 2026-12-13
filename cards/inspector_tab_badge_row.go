package cards

import (
	"github.com/ricochet2200/glimmer/core"
)

// InspectorTabBadgeRow is the tab header inspector's "Badge count" row: the
// label, the static number editor and the column picker of the tab's rail
// slot, declared in inspector_tab_badge_row.glimmer.go. The editor and
// picker are the InspectorBindIntCell skeleton — the same row the Fields
// inspector binds — so the row keeps its historical ids (id+"-cell-static"
// + id+"-cell-bind"). Outside a record scope the host hides the picker
// with SetPickerVisible(false) and the row is the plain number editor.
//
// The caller drives the row through the setters below: the seeds and
// commits are plain values and functions, so the row carries no signal
// wiring of its own and the tab-header page carries no composition
// exemption for it.
type InspectorTabBadgeRow struct {
	*core.BaseWidget

	cell *InspectorBindIntCell
}

// NewInspectorTabBadgeRow builds the row with the designer's default id —
// the canvas dispatch instantiates it. The inspector page builds it with
// NewInspectorTabBadgeRowWithID for its own id.
func NewInspectorTabBadgeRow() *InspectorTabBadgeRow {
	return NewInspectorTabBadgeRowWithID("inspectorTabBadgeRow")
}

// NewInspectorTabBadgeRowWithID builds the row over id and resolves the cell.
func NewInspectorTabBadgeRowWithID(id string) *InspectorTabBadgeRow {
	c := &InspectorTabBadgeRow{BaseWidget: core.NewBaseWidget(id)}
	c.Build()
	c.cell, _ = core.FindByID(c, id+"-cell").(*InspectorBindIntCell)
	return c
}

// SetStaticText loads the number editor's text. Call it before SetOnStatic.
func (c *InspectorTabBadgeRow) SetStaticText(text string) {
	if c.cell != nil {
		c.cell.SetStaticText(text)
	}
}

// SetOnStatic registers fn for the number editor's commits (raw text; the
// caller parses, so a blank or half-typed value never writes a bogus int).
func (c *InspectorTabBadgeRow) SetOnStatic(fn func(text string)) {
	if c.cell != nil {
		c.cell.SetOnStatic(fn)
	}
}

// SetOptions loads the picker's column/ƒ options.
func (c *InspectorTabBadgeRow) SetOptions(opts []string) {
	if c.cell != nil {
		c.cell.SetOptions(opts)
	}
}

// SetPickValue seeds the picker with the current binding ("" when unbound).
func (c *InspectorTabBadgeRow) SetPickValue(v string) {
	if c.cell != nil {
		c.cell.SetPickValue(v)
	}
}

// SetOnPick registers fn for the picker's commits (the picked option's
// value; "" when the picker is cleared).
func (c *InspectorTabBadgeRow) SetOnPick(fn func(value string)) {
	if c.cell != nil {
		c.cell.SetOnPick(fn)
	}
}

// SetPickerVisible shows or hides the column picker; the number editor
// always shows. The tab header hides the picker outside a record scope.
func (c *InspectorTabBadgeRow) SetPickerVisible(on bool) {
	if c.cell != nil {
		c.cell.SetPickerVisible(on)
	}
}
