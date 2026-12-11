// Edit this file visually:
//
//	GARNISH_OPEN=cards/table_card.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// At runtime NewTableCard() calls Build() then rebuild(); rebuild()
// reseeds the stamped card host below. The host carries the full card
// chrome (one stamped card per table version); the preview tree inside
// it shows the field grid's declared columns and is swept on the first
// SetSource bind.
func (tableCard *TableCard) Build() {
	tableCard.SetLayout(layout.NewVerticalLayout(0))
	tableCard.SetStretch(1, 0)
	host := inputs.NewContainer(tableCard.ID() + "-host")
	catalog.ApplyVariant(host, "Container", "Plain")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.SetStretch(1, 0)
	uml_fields_preview := inputs.NewTree("uml_fields_preview")
	uml_fields_preview.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "name", Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Type", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "type", Editor: inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"string", "int", "int64", "float64", "bool", "time.Time", "[]byte", "uuid.UUID"}}}, inputs.TreeColumn{Title: "Values", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "enumValues", Editor: inputs.CellEditor{Kind: inputs.EditText}}, inputs.TreeColumn{Title: "Null", Sizing: inputs.ColumnFixed, Width: 32, Field: "nullable", Editor: inputs.CellEditor{Kind: inputs.EditBool}}, inputs.TreeColumn{Title: "Uniq", Sizing: inputs.ColumnFixed, Width: 32, Field: "unique", Editor: inputs.CellEditor{Kind: inputs.EditBool}}, inputs.TreeColumn{Title: "Filter", Sizing: inputs.ColumnFixed, Width: 36, Field: "filter", Editor: inputs.CellEditor{Kind: inputs.EditBool}}, inputs.TreeColumn{Title: "Sort", Sizing: inputs.ColumnFixed, Width: 32, Field: "sort", Editor: inputs.CellEditor{Kind: inputs.EditBool}}, inputs.TreeColumn{Title: "Hide", Sizing: inputs.ColumnFixed, Width: 32, Field: "hidden", Editor: inputs.CellEditor{Kind: inputs.EditBool}}, inputs.TreeColumn{Title: "Default", Sizing: inputs.ColumnContent, MinWidth: 64, Resizable: true, Field: "default", Editor: inputs.CellEditor{Kind: inputs.EditText}}})
	uml_fields_preview.SuppressHierarchy = true
	uml_fields_preview.HideRoot = true
	host.AddChild(uml_fields_preview)
	tableCard.AddChild(host)
}
