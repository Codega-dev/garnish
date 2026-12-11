package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (bindRow *BindRow) Build() {
	bindRow.SetLayout(layout.NewVerticalLayout(0))
	bind_box := inputs.NewContainer("bind-box")
	catalog.ApplyVariant(bind_box, "Container", "Outlined")
	bind_box.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	bind_box.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(1), Bottom: theme.Active().Tokens.Space(1)}})
	bind_role := inputs.NewLabel("bind-role", "")
	bind_role.Typography = theme.UITextStyleLabel
	bind_role.SetMinSize(theme.Active().Tokens.Space(30), 0)
	bind_box.AddChild(bind_role)
	bind_value := inputs.NewLabel("bind-value", "")
	bind_value.Typography = theme.UITextStyleBody
	bind_value.SetStretch(1, 0)
	bind_box.AddChild(bind_value)
	bind_chip := inputs.NewLabel("bind-chip", "")
	bind_chip.Typography = theme.UITextStyleCaption
	bind_box.AddChild(bind_chip)
	bind_prov := inputs.NewLabel("bind-prov", "")
	bind_prov.Typography = theme.UITextStyleCaption
	bind_box.AddChild(bind_prov)
	bind_menu := inputs.NewButton("bind-menu", "")
	catalog.ApplyVariant(bind_menu, "Button", "Icon")
	bind_menu.SetIconName("expand_more")
	bind_menu.SetTooltip("Choose value")
	bind_box.AddChild(bind_menu)
	bindRow.AddChild(bind_box)
}
