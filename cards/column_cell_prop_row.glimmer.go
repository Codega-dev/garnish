package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnCellPropRow *ColumnCellPropRow) Build() {
	columnCellPropRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	name := inputs.NewComboBox(columnCellPropRow.ID()+"-name", []string{"Value"})
	name.SetLabel("Prop")
	name.SetSize(theme.TextInputSizeSmall)
	columnCellPropRow.AddChild(name)
	field := inputs.NewComboBox(columnCellPropRow.ID()+"-field", []string{"pct"})
	field.SetLabel("Field")
	field.SetSize(theme.TextInputSizeSmall)
	columnCellPropRow.AddChild(field)
	remove := inputs.NewButton(columnCellPropRow.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Close")
	remove.SetIconName("close")
	remove.SetTooltip("Remove")
	columnCellPropRow.AddChild(remove)

	// Wires
	name.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnCellPropRow.onPropPicked(v) })
	field.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnCellPropRow.onFieldPicked(v) })
	remove.SubscribeClicked(func() { columnCellPropRow.onRemove() })
}
