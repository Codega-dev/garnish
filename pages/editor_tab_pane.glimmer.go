// Edit this file visually:
//
//	GARNISH_OPEN=pages/editor_tab_pane.glimmer.go go run ./cmd/garnish
package pages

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
	tb := editors.NewUnboundEditorToolbar(editorTabPane.ID() + "-toolbar")
	ed := editors.NewEditor(editorTabPane.ID()+"-doc", nil)
	ed.SetStretch(1, 1)
	editorTabPane.AddChild(tb)
	editorTabPane.AddChild(ed)
}