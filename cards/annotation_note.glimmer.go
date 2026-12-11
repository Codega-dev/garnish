// Edit this file visually:
//
//	GARNISH_OPEN=cards/annotation_note.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (annotationNote *AnnotationNote) Build() {
	annotationNote.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	note_caption := inputs.NewLabel("note-caption", "Note")
	note_caption.Typography = theme.UITextStyleCaption
	annotationNote.AddChild(note_caption)
	note_text := inputs.NewTextInput("note-text")
	note_text.SetPlaceholder("What should change here?")
	note_text.SetStretch(1, 0)
	annotationNote.AddChild(note_text)
	note_actions := inputs.NewContainer("note-actions")
	catalog.ApplyVariant(note_actions, "Container", "Plain")
	note_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	note_actions.SetStretch(1, 0)
	note_spacer := inputs.NewSpacer("note-spacer")
	note_actions.AddChild(note_spacer)
	note_remove := inputs.NewButton("note-remove", "Remove")
	catalog.ApplyVariant(note_remove, "Button", "Text")
	note_actions.AddChild(note_remove)
	note_save := inputs.NewButton("note-save", "Save")
	catalog.ApplyVariant(note_save, "Button", "Filled")
	note_actions.AddChild(note_save)
	annotationNote.AddChild(note_actions)
}
