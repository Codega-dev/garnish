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
func (columnTextPartRow *ColumnTextPartRow) Build() {
	columnTextPartRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	fieldCombo := inputs.NewComboBox(columnTextPartRow.ID()+"-field", []string{"subject"})
	fieldCombo.SetLabel("Field")
	fieldCombo.SetSize(theme.TextInputSizeSmall)
	columnTextPartRow.AddChild(fieldCombo)
	styleCombo := inputs.NewComboBox(columnTextPartRow.ID()+"-style", []string{"Body", "Strong", "Muted", "Caption"})
	styleCombo.SetLabel("Style")
	styleCombo.SetSize(theme.TextInputSizeSmall)
	columnTextPartRow.AddChild(styleCombo)
	separator := inputs.NewTextInput(columnTextPartRow.ID() + "-separator")
	separator.SetLabel("Separator")
	separator.SetSize(theme.TextInputSizeSmall)
	separator.SetPlaceholder("gap")
	columnTextPartRow.AddChild(separator)
	up := inputs.NewButton(columnTextPartRow.ID()+"-up", "")
	catalog.ApplyVariant(up, "Button", "Icon")
	up.SetIconName("arrow_upward")
	up.SetTooltip("Move up")
	columnTextPartRow.AddChild(up)
	down := inputs.NewButton(columnTextPartRow.ID()+"-down", "")
	catalog.ApplyVariant(down, "Button", "Icon")
	down.SetIconName("arrow_downward")
	down.SetTooltip("Move down")
	columnTextPartRow.AddChild(down)
	remove := inputs.NewButton(columnTextPartRow.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Close")
	remove.SetIconName("close")
	remove.SetTooltip("Remove")
	columnTextPartRow.AddChild(remove)

	// Wires
	fieldCombo.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnTextPartRow.onFieldPicked(v) })
	styleCombo.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnTextPartRow.onStylePicked(v) })
	separator.SubscribeChanged(func(v string) { columnTextPartRow.onSeparatorTyped(v) })
	up.SubscribeClicked(func() { columnTextPartRow.onUp() })
	down.SubscribeClicked(func() { columnTextPartRow.onDown() })
	remove.SubscribeClicked(func() { columnTextPartRow.onRemove() })
}
