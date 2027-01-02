// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/languages_pane.glimmer.go go run ./cmd/garnish
package wikipage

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
func (languagesPane *LanguagesPane) Build() {
	languagesPane.SetLayout(layout.NewVerticalLayout(0))
	languagesPane.SetStretch(1, 1)
	wiki_languages_paper := inputs.NewContainer("wiki-languages-paper")
	catalog.ApplyVariant(wiki_languages_paper, "Container", "Plain")
	wiki_languages_paper.SetLayout(layout.NewVerticalLayout(0))
	wiki_languages_paper.SetShape(render.Sharp)
	wiki_languages_paper.Fill = theme.ColorValue{Token: "Surface"}
	wiki_languages_paper.SetStretch(1, 1)
	wiki_languages_head := inputs.NewContainer("wiki-languages-head")
	catalog.ApplyVariant(wiki_languages_head, "Container", "Plain")
	wiki_languages_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_languages_head.SetLayoutCrossAlign(core.AlignCenter)
	wiki_languages_head.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	wiki_languages_head.SetStretch(1, 0)
	wiki_languages_back := inputs.NewButton("wiki-languages-back", "")
	catalog.ApplyVariant(wiki_languages_back, "Button", "Icon")
	wiki_languages_back.SetIconName("arrow_back")
	wiki_languages_back.SetTooltip("Back to the pages")
	wiki_languages_head.AddChild(wiki_languages_back)
	wiki_languages_title := inputs.NewLabel("wiki-languages-title", "Languages")
	wiki_languages_title.Typography = theme.UITextStyleHeadline
	wiki_languages_head.AddChild(wiki_languages_title)
	wiki_languages_draft := inputs.NewComboBox("wiki-languages-draft", []string{"Published pages"})
	wiki_languages_draft.SetSize(theme.TextInputSizeSmall)
	wiki_languages_draft.SetStretch(1, 0)
	wiki_languages_draft.SetMaxSize(theme.Active().Tokens.Space(60), 0)
	wiki_languages_head.AddChild(wiki_languages_draft)
	wiki_languages_paper.AddChild(wiki_languages_head)
	wiki_languages_rule := inputs.NewSeparator("wiki-languages-rule")
	wiki_languages_paper.AddChild(wiki_languages_rule)
	wiki_languages_state := inputs.NewEmptyState("wiki-languages-state")
	wiki_languages_state.SetIcon("hourglass_empty")
	wiki_languages_state.SetTitle("Loading the translations…")
	wiki_languages_state.SetStretch(1, 1)
	wiki_languages_paper.AddChild(wiki_languages_state)
	wiki_languages_served := inputs.NewContainer("wiki-languages-served")
	catalog.ApplyVariant(wiki_languages_served, "Container", "Plain")
	wiki_languages_served.SetLayout(layout.NewVerticalLayout(0))
	wiki_languages_served.SetVisible(false)
	wiki_languages_served.SetStretch(1, 1)
	wiki_languages_paper.AddChild(wiki_languages_served)
	languagesPane.AddChild(wiki_languages_paper)

	// Wires
	wiki_languages_back.SubscribeClicked(func() { languagesPane.back() })
	wiki_languages_draft.SubscribeChanged(func(v inputs.ComboChangeEvent) { languagesPane.picked(v) })
}
