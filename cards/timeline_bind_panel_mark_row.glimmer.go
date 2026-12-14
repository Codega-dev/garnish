package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (timelineMarkRow *TimelineMarkRow) Build() {
	timelineMarkRow.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	top := inputs.NewContainer(timelineMarkRow.ID() + "-top")
	top.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	top.SetLayoutCrossAlign(core.AlignCenter)
	value := inputs.NewLabel(timelineMarkRow.ID()+"-value", "")
	top.AddChild(value)
	picker := inputs.NewComboBox(timelineMarkRow.ID()+"-picker", []string{"check_circle"})
	picker.SetComboVariant(inputs.ComboAutocomplete)
	picker.SetSize(theme.TextInputSizeSmall)
	top.AddChild(picker)
	tone := inputs.NewComboBox(timelineMarkRow.ID()+"-tone", []string{"Neutral"})
	tone.SortOptions = false
	tone.SetSize(theme.TextInputSizeSmall)
	top.AddChild(tone)
	timelineMarkRow.AddChild(top)

	// Wires
	picker.SubscribeChanged(func(v inputs.ComboChangeEvent) { timelineMarkRow.onIconPicked(v) })
	tone.SubscribeChanged(func(v inputs.ComboChangeEvent) { timelineMarkRow.onTonePicked(v) })
}
