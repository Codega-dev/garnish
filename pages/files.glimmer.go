// Edit this file visually:
//
//	GARNISH_OPEN=pages/files.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (files_ *Files) Build() {
	files_.SetLayout(layout.NewVerticalLayout(0))
	files_.SetStretch(1, 1)
	docs := newFilesDocs()
	files_.AddChild(docs)
}
