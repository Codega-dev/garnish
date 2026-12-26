package docpage

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestProseTabPaneSuggestNoteBody checks that the suggest-note notice is
// built in Build() with the body text of editors.SuggestingNote, so the
// literal in prose_tab_pane.glimmer.go cannot drift from glimmer's constant.
func TestProseTabPaneSuggestNoteBody(t *testing.T) {
	p := unmountAtEnd(t, NewProseTabPane("p"))
	note, ok := core.FindByID(p, "p-suggest-note").(*inputs.Notice)
	if !ok {
		t.Fatal("p-suggest-note is not an *inputs.Notice")
	}
	if note.Body != editors.SuggestingNote {
		t.Errorf("p-suggest-note Body = %q, want %q", note.Body, editors.SuggestingNote)
	}
}
