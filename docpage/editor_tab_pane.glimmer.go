// Edit this file visually:
//
//	GARNISH_OPEN=docpage/editor_tab_pane.glimmer.go go run ./cmd/garnish
package docpage

import (
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (editorTabPane *EditorTabPane) Build() {
	editorTabPane.SetLayout(layout.NewVerticalLayout(0))
	editorTabPane.SetStretch(1, 1)
	toolbar := editors.NewUnboundEditorToolbar(editorTabPane.ID() + "-toolbar")
	editorTabPane.AddChild(toolbar)
	doc := editors.NewEditor(editorTabPane.ID()+"-doc", nil)
	doc.SetStretch(1, 1)
	editorTabPane.AddChild(doc)
}
