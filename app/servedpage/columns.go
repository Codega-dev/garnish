package servedpage

import (
	"maps"
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Column is a column of a Tree that the handler names, for a table whose columns are not
// known when the page is written. A page that knows them declares them.
type Column struct {
	Title string `json:"title"`
	Field string `json:"field"` // of the rows' records
	// Chip shows a chip in each cell, for a value that is an object: "label", "color" (a
	// name of glimmer's, "Success") and "tip". A chip can be clicked, for the signal
	// RowAction.
	Chip bool `json:"chip"`
	// Stretch gives the column what room is left. The others are as wide as what is in them.
	Stretch bool `json:"stretch"`
}

// setColumns gives the tree the columns of an answer. An answer without any leaves those
// that the page declares.
func setColumns(tree *inputs.Tree, columns []Column) {
	if len(columns) == 0 {
		return
	}
	out := make([]inputs.TreeColumn, len(columns))
	for i, c := range columns {
		out[i] = inputs.TreeColumn{Title: c.Title, Field: c.Field, Sizing: inputs.ColumnContent}
		if c.Stretch {
			out[i].Sizing = inputs.ColumnStretch
		}
		if c.Chip {
			out[i].CellTemplate = &inputs.CellTemplate{Widget: "Chip", Variant: "Soft", Props: map[string]string{
				"Label": c.Field + ".label", "Color": c.Field + ".color", "Tooltip": c.Field + ".tip",
				"ChipSize": chipSize, "Clickable": chipClick}}
		}
	}
	if !slices.EqualFunc(out, tree.Columns(), func(a, b inputs.TreeColumn) bool {
		return a.Title == b.Title && a.Field == b.Field && a.Sizing == b.Sizing && (a.CellTemplate == nil) == (b.CellTemplate == nil)
	}) {
		tree.SetColumns(out)
	}
}

// The features of the chips in cells, which a CellTemplate takes from the row alone.
const chipSize, chipClick = "servedpage.chip_size", "servedpage.chip_click"

// recordOf is a row's record as the Tree gets it.
func recordOf(record map[string]any, columns []Column) map[string]any {
	if !slices.ContainsFunc(columns, func(c Column) bool { return c.Chip }) {
		return record
	}
	out := maps.Clone(record)
	if out == nil {
		out = map[string]any{}
	}
	out["servedpage"] = map[string]any{"chip_size": "Small", "chip_click": true}
	return out
}

// connectCell connects the RowAction of a Tree, which is about a cell: its columns are
// those of the cell's own value, and then those of the row.
func (s *scope) connectCell(w Wire, sender core.Widget) bool {
	tree, ok := sender.(*inputs.Tree)
	if !ok || w.Signal != "RowAction" {
		return false
	}
	tree.SubscribeRowAction(func(ev inputs.RowActionEvent) {
		if ev.Row.Node == nil {
			return
		}
		columns := maps.Clone(ev.Row.Node.Record)
		if columns == nil {
			columns = map[string]any{}
		}
		if all := tree.Columns(); ev.Col >= 0 && ev.Col < len(all) {
			if cell, ok := columns[all[ev.Col].Field].(map[string]any); ok {
				maps.Copy(columns, cell)
			}
		}
		s.cell = ev.Cell
		s.run(w, &inputs.RowActivated{Key: ev.Row.Key, Label: ev.Row.Label, Node: &inputs.TreeNode{Record: columns}})
		s.cell = nil
	})
	return true
}
