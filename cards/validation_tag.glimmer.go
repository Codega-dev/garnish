package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (validationTag *ValidationTag) Build() {
	validationTag.SetLayout(layout.NewHorizontalLayout(0))
	chip := inputs.NewChip(validationTag.ID()+"-chip", "")
	catalog.ApplyVariant(chip, "Chip", "Outlined")
	chip.SetVisible(false)
	chip.Deletable = true
	validationTag.AddChild(chip)
	pchip := core.NewBaseWidget(validationTag.ID() + "-pchip")
	pchip.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pchip.SetVisible(false)
	plbl := inputs.NewLabel(validationTag.ID()+"-plbl", "")
	pchip.AddChild(plbl)
	pval := inputs.NewTextInput(validationTag.ID() + "-pval")
	pchip.AddChild(pval)
	pdel := inputs.NewButton(validationTag.ID()+"-pdel", "")
	catalog.ApplyVariant(pdel, "Button", "Icon")
	pdel.SetIconName("close")
	pdel.SetTooltip("Remove")
	pchip.AddChild(pdel)
	validationTag.AddChild(pchip)

	// Wires
	chip.SubscribeDeleted(func() { validationTag.onRemoveClicked() })
	pval.SubscribeChanged(func(v string) { validationTag.onValueEdited(v) })
	pdel.SubscribeClicked(func() { validationTag.onRemoveClicked() })
}
