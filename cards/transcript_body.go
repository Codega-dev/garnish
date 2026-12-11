package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// TranscriptBody is the Transcript dialog's body: a loading status line and
// a read-only plain-text editor, both declared in Build. It shows the status
// until the transcript arrives (ShowText) or the read fails (ShowError); the
// dialog is per open, so each open builds a fresh body.
//
// **invariant:** exactly one of the status and the editor is visible.
type TranscriptBody struct {
	*core.BaseWidget
	status *inputs.Label
	editor *editors.Editor
}

// NewTranscriptBody builds the body with the loading status showing.
func NewTranscriptBody(id string) *TranscriptBody {
	b := &TranscriptBody{BaseWidget: core.NewBaseWidget(id)}
	b.Build()
	b.status = core.FindByID(b, id+"-status").(*inputs.Label)
	b.editor = core.FindByID(b, id+"-editor").(*editors.Editor)
	// Plain text: a transcript is not authored markdown and must not be linted.
	b.editor.SetFlavor(editors.PlainTextFlavor{})
	return b
}

// ShowError replaces the loading line with msg; the editor stays hidden.
func (b *TranscriptBody) ShowError(msg string) {
	b.status.SetText(msg)
	b.status.SetVisible(true)
	b.editor.SetVisible(false)
}

// ShowText shows text in the read-only editor and hides the status line.
func (b *TranscriptBody) ShowText(text string) {
	b.editor.SetSource(text)
	b.status.SetVisible(false)
	b.editor.SetVisible(true)
}
