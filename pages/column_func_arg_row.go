package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ColumnFuncArgRow is one argument of a computed column's function: its
// name and the column that feeds it. The row card is stamped per argument
// by openColumnFunc; options and change route are set per row in Go.
type ColumnFuncArgRow struct {
	*inputs.Container
}

// NewColumnFuncArgRow builds the row card with the id scoping its child
// ids (id+"-name", id+"-pick").
func NewColumnFuncArgRow(id string) *ColumnFuncArgRow {
	row := &ColumnFuncArgRow{Container: inputs.NewContainer(id)}
	row.Build()
	return row
}

// Name is the argument's name label.
func (r *ColumnFuncArgRow) Name() *inputs.Label {
	return core.FindByID(r, r.ID()+"-name").(*inputs.Label)
}

// Pick is the column picker for this argument.
func (r *ColumnFuncArgRow) Pick() *inputs.ComboBox {
	return core.FindByID(r, r.ID()+"-pick").(*inputs.ComboBox)
}
