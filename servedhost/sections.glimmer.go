// Edit this file visually:
//
//	GARNISH_OPEN=servedhost/sections.glimmer.go go run ./cmd/garnish
package servedhost

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (sections *Sections) Build() {
	sections.SetLayout(layout.NewVerticalLayout(0))
	sections.SetStyle(&render.Style{BackgroundColorToken: "token:Theme/Surface"})
	sections.SetStretch(1, 1)
	sections_head := inputs.NewContainer("sections-head")
	catalog.ApplyVariant(sections_head, "Container", "Plain")
	sections_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	sections_head.SetLayoutCrossAlign(core.AlignCenter)
	sections_head.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	sections_head.SetStretch(1, 0)
	sections_back := inputs.NewButton("sections-back", "")
	catalog.ApplyVariant(sections_back, "Button", "Icon")
	sections_back.SetIconName("arrow_back")
	sections_back.SetTooltip("Back")
	sections_head.AddChild(sections_back)
	sections_title := inputs.NewLabel("sections-title", "")
	sections_title.Typography = theme.UITextStyleHeadline
	sections_title.SetStretch(1, 0)
	sections_head.AddChild(sections_title)
	sections_again := inputs.NewButton("sections-again", "")
	catalog.ApplyVariant(sections_again, "Button", "Icon")
	sections_again.SetIconName("refresh")
	sections_again.SetTooltip("Ask the server again")
	sections_head.AddChild(sections_again)
	sections.AddChild(sections_head)
	sections_rule := inputs.NewSeparator("sections-rule")
	sections.AddChild(sections_rule)
	sections_scroll := inputs.NewContainer("sections-scroll")
	catalog.ApplyVariant(sections_scroll, "Container", "Plain")
	sections_scroll.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	sections_scroll.OverflowY = inputs.OverflowAuto
	sections_scroll.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitLg), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitLg)}})
	sections_scroll.SetStretch(1, 1)
	sections.AddChild(sections_scroll)

	// Wires
	sections_back.SubscribeClicked(func() { sections.back() })
	sections_again.SubscribeClicked(func() { sections.refresh() })
}
