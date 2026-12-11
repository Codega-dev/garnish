package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// HierarchyLevelRow is one depth of the Hierarchy step's level editor:
// position, table picker, parent-link picker (hidden at the root), label
// picker, column picker, read-only toggle, and remove. The row card is
// stamped per level by rebuildHierarchy; the per-row pickers carry their
// own option lists (the fields of that level's table), which no item
// binding can feed, so options, values, and change routes are set per row
// in Go on the row's declared children.
//
// **invariant:** the parent picker exists at every depth and is hidden at
// the root (depth 0); the other children are always visible.
type HierarchyLevelRow struct {
	*inputs.Container
}

// NewHierarchyLevelRow builds the row card with the id scoping its child
// ids (id+"-pos", id+"-table", …).
func NewHierarchyLevelRow(id string) *HierarchyLevelRow {
	row := &HierarchyLevelRow{Container: inputs.NewContainer(id)}
	row.Build()
	return row
}

// Pos is the row's position label.
func (r *HierarchyLevelRow) Pos() *inputs.Label {
	return core.FindByID(r, r.ID()+"-pos").(*inputs.Label)
}

// Table is the row's table picker.
func (r *HierarchyLevelRow) Table() *inputs.ComboBox {
	return core.FindByID(r, r.ID()+"-table").(*inputs.ComboBox)
}

// ParentField is the row's parent-field picker (hidden at the root).
func (r *HierarchyLevelRow) ParentField() *inputs.ComboBox {
	return core.FindByID(r, r.ID()+"-parent").(*inputs.ComboBox)
}

// Label is the row's label picker.
func (r *HierarchyLevelRow) Label() *inputs.ComboBox {
	return core.FindByID(r, r.ID()+"-label").(*inputs.ComboBox)
}

// Columns is the row's column picker.
func (r *HierarchyLevelRow) Columns() *inputs.ComboBox {
	return core.FindByID(r, r.ID()+"-columns").(*inputs.ComboBox)
}

// ReadOnly is the row's read-only toggle.
func (r *HierarchyLevelRow) ReadOnly() *inputs.Checkbox {
	return core.FindByID(r, r.ID()+"-readonly").(*inputs.Checkbox)
}

// Remove is the row's remove button.
func (r *HierarchyLevelRow) Remove() *inputs.Button {
	return core.FindByID(r, r.ID()+"-remove").(*inputs.Button)
}
