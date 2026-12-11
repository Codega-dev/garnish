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
	name := inputs.NewLabel(columnValueRow.ID()+"-value", "true")
	name.SetFixedSize(theme.Active().Tokens.Space(22), 0)
	top.AddChild(name)
	labelBox := inputs.NewTextInput(columnValueRow.ID() + "-label")
	labelBox.SetSize(theme.TextInputSizeSmall)
	labelBox.SetFixedSize(theme.Active().Tokens.Space(26), 0)
	top.AddChild(labelBox)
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
	swatch := inputs.NewColorField(columnValueRow.ID() + "-color")
	catalog.ApplyVariant(swatch, "ColorField", "Bare")
	swatch.SetFixedSize(theme.Active().Tokens.Space(32), 0)
	top.AddChild(swatch)
	columnValueRow.AddChild(top)
	bottom := inputs.NewContainer(columnValueRow.ID() + "-bottom")
	bottom.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	bottom.SetLayoutCrossAlign(core.AlignCenter)
	preview := inputs.NewChip(columnValueRow.ID()+"-preview", "")
	catalog.ApplyVariant(preview, "Chip", "Soft")
	preview.ChipSize = inputs.ChipSizeSmall
	bottom.AddChild(preview)
	from := inputs.NewLabel(columnValueRow.ID()+"-from", "schema")
	from.Typography = theme.UITextStyleCaption
	bottom.AddChild(from)
	mapButton := inputs.NewButton(columnValueRow.ID()+"-map", "Map")
	catalog.ApplyVariant(mapButton, "Button", "Text")
	bottom.AddChild(mapButton)
	remove := inputs.NewButton(columnValueRow.ID()+"-remove", "")
	catalog.ApplyVariant(remove, "Button", "Close")
	remove.SetIconName("close")
	remove.SetTooltip("Remove from list")
	bottom.AddChild(remove)
	columnValueRow.AddChild(bottom)

	// Wires
	labelBox.SubscribeChanged(func(v string) { columnValueRow.onLabelTyped(v) })
	picker.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnValueRow.onIconPicked(v) })
	tone.SubscribeChanged(func(v inputs.ComboChangeEvent) { columnValueRow.onTonePicked(v) })
	swatch.SubscribeChanged(func(v color.RGBA) { columnValueRow.onColorPicked(v) })
	mapButton.SubscribeClicked(func() { columnValueRow.onMap() })
	remove.SubscribeClicked(func() { columnValueRow.onRemove() })
}
