package cards

import (
	"image/color"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (columnValueRow *ColumnValueRow) Build() {
	columnValueRow.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	top := inputs.NewContainer(columnValueRow.ID() + "-top")
	top.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	top.SetLayoutCrossAlign(core.AlignCenter)
	value := inputs.NewLabel(columnValueRow.ID()+"-value", "true")
	value.SetFixedSize(theme.Active().Tokens.Space(22), 0)
	top.AddChild(value)
	label := inputs.NewTextInput(columnValueRow.ID() + "-label")
	label.SetSize(theme.TextInputSizeSmall)
	label.SetFixedSize(theme.Active().Tokens.Space(26), 0)
	top.AddChild(label)
	picker := inputs.NewComboBox(columnValueRow.ID()+"-picker", []string{"check_circle"})
	picker.SetComboVariant(inputs.ComboAutocomplete)
	picker.SetSize(theme.TextInputSizeSmall)
	picker.SetFixedSize(theme.Active().Tokens.Space(34), 0)
	top.AddChild(picker)
	tone := inputs.NewComboBox(columnValueRow.ID()+"-tone", []string{"Neutral"})
	tone.SortOptions = false
	tone.SetSize(theme.TextInputSizeSmall)
	tone.SetFixedSize(theme.Active().Tokens.Space(28), 0)
	top.AddChild(tone)
	colorField := inputs.NewColorField(columnValueRow.ID() + "-colorField")
	catalog.ApplyVariant(colorField, "ColorField", "Bare")
	colorField.SetFixedSize(theme.Active().Tokens.Space(32), 0)
	top.AddChild(colorField)
	columnValueRow.AddChild(top)
	bottom := inputs.NewContainer(columnValueRow.ID() + "-bottom")
	bottom.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	bottom.SetLayoutCrossAlign(core.AlignCenter)
	preview := inputs.NewChip(columnValueRow.ID()+"-preview", "")
	catalog.ApplyVariant(preview, "Chip", "Soft")
	preview.SetChipSize(inputs.ChipSizeSmall)
	bottom.AddChild(preview)
	from := inputs.NewLabel(columnValueRow.ID()+"-from", "schema")
	from.Typography = theme.UITextStyleCaption
	bottom.AddChild(from)
	map_ := inputs.NewButton(columnValueRow.ID()+"-map", "Map")
	catalog.ApplyVariant(map_, "Button", "Text")
	bottom.AddChild(map_)
	remove := inputs.NewButton(columnValueRow.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Close")
	remove.SetIconName("close")
	remove.SetTooltip("Remove from list")
	bottom.AddChild(remove)
	columnValueRow.AddChild(bottom)

	// Wires
	label.SubscribeChanged(func(v string) { columnValueRow.onLabelTyped(v) })
	picker.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnValueRow.onIconPicked(v) })
	tone.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnValueRow.onTonePicked(v) })
	colorField.SubscribeChanged(func(v color.RGBA) { columnValueRow.onColorPicked(v) })
	map_.SubscribeClicked(func() { columnValueRow.onMap() })
	remove.SubscribeClicked(func() { columnValueRow.onRemove() })
}
