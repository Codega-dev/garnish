// Edit this file visually:
//
//	GARNISH_OPEN=cards/wiki_dialog_root.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (wikiDialogRoot *WikiDialogRoot) Build() {
	wikiDialogRoot.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	tree := inputs.NewTree(wikiDialogRoot.ID() + "-tree")
	tree.SuppressHeader = true
	tree.HideRoot = true
	tree.SetStretch(0, 1)
	wikiDialogRoot.AddChild(tree)
	view := NewGlimmerView(wikiDialogRoot.ID() + "-view")
	view.SetStretch(1, 1)
	wikiDialogRoot.AddChild(view)
}
