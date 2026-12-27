package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// NotesList shows the count caption and one row per note, reads "No text
// yet" in the caption style for an empty text, shows only the empty label
// with no rows, carries no text input, and publishes the activated row.
func TestNotesList_RowsCaptionEmptyAndNoInput(t *testing.T) {
	useLightTheme()
	list := NewNotesList()
	if got := list.ID(); got != "design-notes" {
		t.Fatalf("root id = %q, want design-notes", got)
	}
	caption, _ := core.FindByID(list, "design-notes-caption").(*inputs.Label)
	rowsBox, _ := core.FindByID(list, "design-notes-rows").(*inputs.Container)
	empty, _ := core.FindByID(list, "design-notes-empty").(*inputs.Label)
	if caption == nil || rowsBox == nil || empty == nil {
		t.Fatal("NotesList is missing its declared caption, rows host or empty label")
	}
	// No rows: no caption, no rows, the one empty label.
	if caption.Base().IsVisible() {
		t.Fatal("caption visible with no notes")
	}
	if rowsBox.Base().IsVisible() || len(rowsBox.Children()) != 0 {
		t.Fatalf("rows host visible or populated with no notes: visible=%v children=%d", rowsBox.Base().IsVisible(), len(rowsBox.Children()))
	}
	if !empty.Base().IsVisible() || empty.Text != "No open notes. Draw on a board to add one." {
		t.Fatalf("empty label = %q visible=%v", empty.Text, empty.Base().IsVisible())
	}

	list.SetNotes([]NoteRow{
		{ID: "c-1", Mark: 1, Text: "first note", Alt: "tile-light", Where: "Light"},
		{ID: "c-2", Mark: 2, Text: "", Alt: "tile-light", Where: "Light"},
		{ID: "c-3", Mark: 3, Text: "third note", Alt: "tile-dark", Where: "Dark"},
	})
	if got := caption.Text; got != "3 open notes" {
		t.Fatalf("caption = %q, want 3 open notes", got)
	}
	if !caption.Base().IsVisible() || !rowsBox.Base().IsVisible() || empty.Base().IsVisible() {
		t.Fatal("three notes did not show the caption and rows and hide the empty label")
	}
	rows := rowsBox.Children()
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	if mark, _ := core.FindByID(rows[0], "design-notes-row-mark").(*inputs.Label); mark == nil || mark.Text != "1" {
		t.Fatalf("first row mark = %v, want 1", mark)
	}
	if where, _ := core.FindByID(rows[2], "design-notes-row-where").(*inputs.Label); where == nil || where.Text != "Dark" {
		t.Fatalf("third row where = %v, want Dark", where)
	}
	emptyText, _ := core.FindByID(rows[1], "design-notes-row-text").(*inputs.Label)
	if emptyText == nil || emptyText.Text != "No text yet" {
		t.Fatalf("empty row text = %v, want No text yet", emptyText)
	}
	if emptyText.Typography != theme.UITextStyleCaption {
		t.Fatalf("empty row text typography = %v, want Caption", emptyText.Typography)
	}
	firstText, _ := core.FindByID(rows[0], "design-notes-row-text").(*inputs.Label)
	if firstText == nil || firstText.Text != "first note" || firstText.Typography == theme.UITextStyleCaption {
		t.Fatalf("first row text = %+v", firstText)
	}

	// No text input anywhere under the card.
	var hasInput func(core.Widget) bool
	hasInput = func(w core.Widget) bool {
		if _, ok := w.(*inputs.TextInput); ok {
			return true
		}
		for _, c := range w.Children() {
			if hasInput(c) {
				return true
			}
		}
		return false
	}
	if hasInput(list) {
		t.Fatal("NotesList has a TextInput among its descendants — it is an index, not a composer")
	}

	var got NoteRow
	unsub := list.SubscribeNoteActivated(func(r NoteRow) { got = r })
	card, ok := rows[0].(*inputs.Card)
	if !ok {
		t.Fatalf("row is %T, want *inputs.Card", rows[0])
	}
	card.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft})
	if got.ID != "c-1" || got.Mark != 1 || got.Text != "first note" || got.Alt != "tile-light" || got.Where != "Light" {
		t.Fatalf("activated row = %+v", got)
	}
	unsub()

	// Back to no rows: the empty label again.
	list.SetNotes(nil)
	if caption.Base().IsVisible() || rowsBox.Base().IsVisible() || len(rowsBox.Children()) != 0 {
		t.Fatalf("cleared list still shows caption=%v rows=%v children=%d", caption.Base().IsVisible(), rowsBox.Base().IsVisible(), len(rowsBox.Children()))
	}
	if !empty.Base().IsVisible() {
		t.Fatal("empty label hidden with no rows")
	}
}
