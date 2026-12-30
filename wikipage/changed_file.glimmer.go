// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/changed_file.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (changedFile *ChangedFile) Build() {
	changedFile.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	changedFile.SetStretch(1, 0)
	wiki_change_page := inputs.NewLink("wiki-change-page", "")
	wiki_change_page.Truncate = inputs.TruncateEllipsis
	changedFile.AddChild(wiki_change_page)
	wiki_change_what := inputs.NewLabel("wiki-change-what", "")
	wiki_change_what.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	wiki_change_what.Typography = theme.UITextStyleCaption
	wiki_change_what.Wrap = true
	wiki_change_what.SetStretch(1, 0)
	changedFile.AddChild(wiki_change_what)
	wiki_change_box := inputs.NewContainer("wiki-change-box")
	catalog.ApplyVariant(wiki_change_box, "Container", "Plain")
	wiki_change_box.SetLayout(layout.NewVerticalLayout(0))
	wiki_change_box.SetVisible(false)
	wiki_change_box.Fill = theme.ColorValue{Token: "Surface"}
	wiki_change_box.BorderColor = theme.ColorValue{Token: "OutlineVariant"}
	wiki_change_box.BorderWidth = theme.DimValue{Literal: 1}
	wiki_change_box.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.InsetUnitMd), Right: theme.Active().Tokens.Space(theme.InsetUnitMd), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_change_box.SetStretch(1, 0)
	wiki_change_text := editors.NewEditor("wiki-change-text", nil)
	wiki_change_text.SetEditable(false)
	wiki_change_text.SetVariant(theme.EditorPage)
	wiki_change_text.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.GapUnitTight), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	wiki_change_text.SetStretch(1, 0)
	wiki_change_box.AddChild(wiki_change_text)
	changedFile.AddChild(wiki_change_box)

	// Wires
	wiki_change_page.SubscribeClicked(func() { changedFile.open() })
}
