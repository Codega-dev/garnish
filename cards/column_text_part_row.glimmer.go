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
	field := inputs.NewComboBox(columnTextPartRow.ID()+"-field", []string{"subject"})
	field.SetLabel("Field")
	field.SetSize(theme.TextInputSizeSmall)
	columnTextPartRow.AddChild(field)
	style := inputs.NewComboBox(columnTextPartRow.ID()+"-style", []string{"Body", "Strong", "Muted", "Caption"})
	style.SetLabel("Style")
	style.SetSize(theme.TextInputSizeSmall)
	columnTextPartRow.AddChild(style)
	separator := inputs.NewTextInput(columnTextPartRow.ID() + "-separator")
	separator.SetLabel("Separator")
	separator.SetPlaceholder("gap")
	separator.SetSize(theme.TextInputSizeSmall)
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
	field.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnTextPartRow.onFieldPicked(v) })
	style.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnTextPartRow.onStylePicked(v) })
	separator.SubscribeChanged(func(v string) { columnTextPartRow.onSeparatorTyped(v) })
	up.SubscribeClicked(func() { columnTextPartRow.onUp() })
	down.SubscribeClicked(func() { columnTextPartRow.onDown() })
	remove.SubscribeClicked(func() { columnTextPartRow.onRemove() })
}
