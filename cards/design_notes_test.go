package cards

import (
	"context"
	"reflect"
	"testing"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/inputs"
)

// OpenNotes lists the design's open notes in board tab order then mark
// order, with the board's title as Where; removing a note runs the
// notes-changed subscriber and leaves the board badges and the Revise
// label counting the remaining notes.
func TestDesignTicketPanel_OpenNotesBoardOrderAndRemove(t *testing.T) {
	useLightTheme()
	b := notedBundle()
	b.Picked = "tile-light"
	b.Annotations = append(b.Annotations, boardNote("c-3", "tile-dark", "too dark", 3))
	p := NewDesignTicketPanel()
	poster := &fakePoster{}
	p.Board().SetPoster(poster)
	p.SetDesignBundleFor(func(context.Context, string) (designs.Bundle, bool) { return b, true })

	var seen [][]NoteRow
	p.SubscribeNotesChanged(func() { seen = append(seen, p.OpenNotes()) })

	p.SetRow(boardRow("widget"))
	waitPump(t, p.update, func() bool {
		return p.Board().Base().IsVisible() && len(p.OpenNotes()) == 3
	})
	want := []NoteRow{
		{ID: "c-1", Mark: 1, Text: "bigger number", Alt: "tile-light", Where: "Light"},
		{ID: "c-2", Mark: 2, Text: "less padding", Alt: "tile-light", Where: "Light"},
		{ID: "c-3", Mark: 3, Text: "too dark", Alt: "tile-dark", Where: "Dark"},
	}
	if got := p.OpenNotes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("OpenNotes = %+v, want %+v", got, want)
	}
	if len(seen) == 0 {
		t.Fatal("the notes-changed subscriber did not run after the bundle load")
	}

	board := p.Board()
	if !board.OpenNote(2) {
		t.Fatal("could not open note 2")
	}
	board.RemoveNote()
	if len(p.OpenNotes()) != 2 {
		t.Fatalf("OpenNotes after removing one = %d rows, want 2", len(p.OpenNotes()))
	}
	waitPump(t, p.update, func() bool {
		return poster.resolveCount() == 1 && len(p.OpenNotes()) == 2
	})
	if len(seen) < 2 {
		t.Fatalf("notes-changed subscriber ran %d times, want a run after the remove", len(seen))
	}
	if got := seen[len(seen)-1]; len(got) != 2 {
		t.Fatalf("subscriber saw %d open notes after the remove, want 2", len(got))
	}
	if got := board.TabBadgeCount("tile-light"); got != 1 {
		t.Fatalf("light badge = %d, want 1", got)
	}
	if got := board.TabBadgeCount("tile-dark"); got != 1 {
		t.Fatalf("dark badge = %d, want 1", got)
	}
	if got := board.reviseBtn.Text; got != "Revise · 2 notes" {
		t.Fatalf("revise label = %q, want Revise · 2 notes", got)
	}
}

// A page design's open notes name the widget id for a widget note and
// "Whole preview" for a preview note, in alternative order then mark.
func TestDesignTicketPanel_OpenNotesPageWhere(t *testing.T) {
	useLightTheme()
	b := fixtureBundle()
	pts := []inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}
	b.Annotations = []pagedesign.Annotation{
		annComment("c-p", "amy", "whole", PreviewScope("alt1"), 2, inputs.ToolArrow, pts, nil, false),
		annComment("c-w", "amy", "fix ok", AnnotationScope{Kind: "widget", Alt: "alt1", Target: "ok"}, 1, inputs.ToolPen, pts, []string{"ok"}, false),
		annComment("c-a2", "amy", "second alt", PreviewScope("alt2"), 1, inputs.ToolArrow, pts, nil, false),
	}
	p := NewDesignTicketPanel()
	p.ShowPageRound("d-1", b)
	want := []NoteRow{
		{ID: "c-w", Mark: 1, Text: "fix ok", Alt: "alt1", Where: "ok"},
		{ID: "c-p", Mark: 2, Text: "whole", Alt: "alt1", Where: "Whole preview"},
		{ID: "c-a2", Mark: 1, Text: "second alt", Alt: "alt2", Where: "Whole preview"},
	}
	if got := p.OpenNotes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("OpenNotes = %+v, want %+v", got, want)
	}
}

// ShowNote selects the note's board tab and opens its mark's note box
// with the stored text; an unknown mark returns false and changes nothing.
func TestDesignTicketPanel_ShowNoteSelectsBoardAndOpensBox(t *testing.T) {
	useLightTheme()
	b := notedBundle()
	b.Picked = "tile-light"
	b.Annotations = append(b.Annotations, boardNote("c-3", "tile-dark", "too dark", 3))
	p := NewDesignTicketPanel()
	p.showBoards("w-1", b)
	board := p.Board()
	if got := board.Picked(); got != "tile-light" {
		t.Fatalf("picked = %q, want the first board open", got)
	}
	if !p.ShowNote("tile-dark", 3) {
		t.Fatal("ShowNote returned false for a stored open note")
	}
	if got := board.Picked(); got != "tile-dark" {
		t.Fatalf("picked after ShowNote = %q, want tile-dark", got)
	}
	if got := board.tabs.Active(); got != board.tabs.IndexOfTabKey("tile-dark") {
		t.Fatalf("active tab = %d, want the tile-dark tab", got)
	}
	if open, mark := board.NoteOpen(); !open || mark != 3 {
		t.Fatalf("note box open=%v on %d, want mark 3", open, mark)
	}
	if got := board.NoteCard().Text(); got != "too dark" {
		t.Fatalf("note text = %q, want too dark", got)
	}

	beforePicked := board.Picked()
	beforeActive := board.tabs.Active()
	beforeOpen, beforeMark := board.NoteOpen()
	if p.ShowNote("tile-dark", 99) {
		t.Fatal("ShowNote returned true for an unknown mark")
	}
	if got := board.Picked(); got != beforePicked {
		t.Fatalf("unknown mark changed picked to %q", got)
	}
	if got := board.tabs.Active(); got != beforeActive {
		t.Fatalf("unknown mark changed the active tab to %d", got)
	}
	if open, mark := board.NoteOpen(); open != beforeOpen || mark != beforeMark {
		t.Fatalf("unknown mark changed the note box to open=%v mark=%d", open, mark)
	}
	// The same mark on the wrong board has no open note either.
	if p.ShowNote("tile-light", 3) {
		t.Fatal("ShowNote returned true for a mark on another board")
	}
	board.CloseNote()
}
