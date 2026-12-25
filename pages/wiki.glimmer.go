// Edit this file visually:
//
//	GARNISH_OPEN=pages/wiki.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (wiki *Wiki) Build() {
	wiki.SetLayout(layout.NewVerticalLayout(0))
	wiki.SetStretch(1, 1)
	page := newWikiPage()
	wiki.AddChild(page)
}
