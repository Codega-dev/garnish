// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/repo_picker.glimmer.go go run ./cmd/garnish
package wikipage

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
func (repoPicker *RepoPicker) Build() {
	repoPicker.SetLayout(layout.NewVerticalLayout(0))
	repoPicker.SetStretch(1, 0)
	wiki_repo_row := inputs.NewContainer("wiki-repo-row")
	catalog.ApplyVariant(wiki_repo_row, "Container", "Plain")
	wiki_repo_row.SetLayout(layout.NewVerticalLayout(0))
	wiki_repo_row.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	wiki_repo_row.SetStretch(1, 0)
	wiki_repo_pick := inputs.NewComboBox("wiki-repo-pick", []string{})
	wiki_repo_pick.SortOptions = false
	wiki_repo_pick.SetSize(theme.TextInputSizeSmall)
	wiki_repo_pick.SetStretch(1, 0)
	wiki_repo_row.AddChild(wiki_repo_pick)
	repoPicker.AddChild(wiki_repo_row)

	// Wires
	wiki_repo_pick.SubscribeChanged(func(_ inputs.ComboChangeEvent) { repoPicker.picked() })
}
