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
	propCombo := inputs.NewComboBox(columnCellPropRow.ID()+"-name", []string{"Value"})
	propCombo.SetLabel("Prop")
	propCombo.SetSize(theme.TextInputSizeSmall)
	columnCellPropRow.AddChild(propCombo)
	fieldCombo := inputs.NewComboBox(columnCellPropRow.ID()+"-field", []string{"pct"})
	fieldCombo.SetLabel("Field")
	fieldCombo.SetSize(theme.TextInputSizeSmall)
	columnCellPropRow.AddChild(fieldCombo)
	remove := inputs.NewButton(columnCellPropRow.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Close")
	remove.SetIconName("close")
	remove.SetTooltip("Remove")
	columnCellPropRow.AddChild(remove)

	// Wires
	propCombo.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnCellPropRow.onPropPicked(v) })
	fieldCombo.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnCellPropRow.onFieldPicked(v) })
	remove.SubscribeClicked(func() { columnCellPropRow.onRemove() })
}
