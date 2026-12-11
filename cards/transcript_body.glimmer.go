// Edit this file visually:
//
//	GARNISH_OPEN=cards/transcript_body.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (transcriptBody *TranscriptBody) Build() {
	transcriptBody.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	status := inputs.NewLabel(transcriptBody.ID()+"-status", "Loading transcript…")
	status.Wrap = true
	transcriptBody.AddChild(status)
	editor := editors.NewEditor(transcriptBody.ID()+"-editor", nil)
	editor.SetVisible(false)
	editor.MinRows = 12
	editor.MaxRows = 28
	editor.SetEditable(false)
	transcriptBody.AddChild(editor)
}
