package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// noteBoardPNG returns a small valid board image so the board design view
// paints its overlay and can open a note box on a mark.
func noteBoardPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode board png: %v", err)
	}
	return buf.Bytes()
}

// noteBoardBundle is a widget design with two titled boards and its stored
// open notes.
func noteBoardBundle(t *testing.T, id, name string, anns ...pagedesign.Annotation) designs.Bundle {
	t.Helper()
	png := noteBoardPNG(t)
	return designs.Bundle{
		TicketID: id, Name: name, Kind: "widget", State: "review",
		Boards: []designs.Board{
			{ID: "tile-light", Title: "Light", W: 4, H: 4, PNG: png},
			{ID: "tile-dark", Title: "Dark", W: 4, H: 4, PNG: png},
		},
		Annotations: anns,
	}
}

// noteBoardAnn builds one stored board-note annotation on board.
func noteBoardAnn(boardID, id, body string, mark int) pagedesign.Annotation {
	scope := map[string]any{
		"kind": "board", "alt": boardID, "target": boardID,
		"stroke": fmt.Sprintf("pen:%d;M 0.1 0.1 L 0.2 0.2", mark),
	}
	raw, err := json.Marshal(map[string]any{"scope": scope})
	if err != nil {
		panic(err)
	}
	return pagedesign.Annotation{ID: id, Author: "amy", Body: body, Data: raw}
}

// openNotesDesign opens a board design tab and loads its bundle through the
// offline fake, returning the active panel once its notes are listed.
func openNotesDesign(t *testing.T, d *Designer, id string, b designs.Bundle) *cards.DesignTicketPanel {
	t.Helper()
	row := designTestRow(id, b.Name, "widget", b.State)
	panel := openOfflineDesign(t, d, id, row, b)
	panel.SetRecordID(id)
	testwait.Until(t, 2*time.Second, "design "+id+" loaded", func() bool {
		d.pumpDesignTabs()
		return panel.Opened(id) && panel.Board().Base().IsVisible() && len(panel.OpenNotes()) == len(b.Annotations)
	})
	return panel
}

// notesListRows returns the NotesList's stamped row cards and their text
// labels in order.
func notesListRows(t *testing.T, list *cards.NotesList) ([]core.Widget, []string) {
	t.Helper()
	rowsBox, _ := core.FindByID(list, "design-notes-rows").(*inputs.Container)
	if rowsBox == nil {
		t.Fatal("NotesList has no design-notes-rows")
	}
	rows := rowsBox.Children()
	texts := make([]string, 0, len(rows))
	for _, row := range rows {
		lbl, _ := core.FindByID(row, "design-notes-row-text").(*inputs.Label)
		if lbl == nil {
			t.Fatalf("notes row %v has no text label", row.ID())
		}
		texts = append(texts, lbl.Text)
	}
	return rows, texts
}

// The Notes tab sits between Variants and Chat, shows only with a design
// tab active, lists and badges the active design's open notes, swaps on a
// design-tab change, and activating a row jumps to that note.
func TestDesigner_NotesTabFollowsActiveDesign(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	d := newTestDesigner(t)
	tabs := d.sideTabs
	if tabs == nil {
		t.Fatal("no side tabs")
	}
	notesIdx, variantsIdx, chatIdx := -1, -1, -1
	for i := 0; i < tabs.RailLen(); i++ {
		btn := tabs.HeaderButton(i)
		if btn == nil {
			continue
		}
		switch btn.Text {
		case "Notes":
			notesIdx = i
		case "Variants":
			variantsIdx = i
		case "Chat":
			chatIdx = i
		}
	}
	if notesIdx < 0 || variantsIdx < 0 || chatIdx < 0 {
		t.Fatalf("side tabs missing Notes/Variants/Chat: notes=%d variants=%d chat=%d", notesIdx, variantsIdx, chatIdx)
	}
	if notesIdx != variantsIdx+1 || chatIdx != notesIdx+1 {
		t.Fatalf("Notes tab at %d, want after Variants (%d) and before Chat (%d)", notesIdx, variantsIdx, chatIdx)
	}
	// Boot is a file tab: Notes is hidden.
	if !tabs.TabHidden(notesIdx) {
		t.Fatal("Notes tab shown with a file tab active")
	}
	// No tab open: Notes stays hidden.
	for d.canvasTabs.Stack().Count() > 0 {
		d.removeCanvasTab(d.canvasTabs.Stack().Count() - 1)
	}
	if !tabs.TabHidden(notesIdx) {
		t.Fatal("Notes tab shown with no tab open")
	}

	b1 := noteBoardBundle(t, "w-1", "stat tile",
		noteBoardAnn("tile-light", "c-1", "first", 1),
		noteBoardAnn("tile-dark", "c-2", "dark note", 2),
	)
	p1 := openNotesDesign(t, d, "w-1", b1)
	if tabs.TabHidden(notesIdx) {
		t.Fatal("Notes tab hidden with a design tab active")
	}
	list, _ := core.FindByID(d, "design-notes").(*cards.NotesList)
	if list == nil {
		t.Fatal("designer has no design-notes NotesList")
	}
	if _, texts := notesListRows(t, list); len(texts) != 2 || texts[0] != "first" || texts[1] != "dark note" {
		t.Fatalf("first design's notes rows = %v, want [first dark note]", texts)
	}
	if got := tabs.TabBadgeCount(notesIdx); got != 2 {
		t.Fatalf("Notes badge count = %d, want 2", got)
	}
	if badge := tabs.TabBadge(notesIdx); badge == nil || badge.Count != 2 {
		t.Fatalf("Notes badge = %v, want count 2", badge)
	}

	b2 := noteBoardBundle(t, "w-2", "other tile",
		noteBoardAnn("tile-dark", "c-3", "other design", 1),
	)
	openNotesDesign(t, d, "w-2", b2)
	if _, texts := notesListRows(t, list); len(texts) != 1 || texts[0] != "other design" {
		t.Fatalf("second design's notes rows = %v, want [other design]", texts)
	}
	if got := tabs.TabBadgeCount(notesIdx); got != 1 {
		t.Fatalf("Notes badge after design swap = %d, want 1", got)
	}

	// Switch back to the first design tab: the list swaps to its notes.
	d.OpenDesignTab("w-1", designTestRow("w-1", "stat tile", "widget", "review"))
	if _, texts := notesListRows(t, list); len(texts) != 2 || texts[0] != "first" || texts[1] != "dark note" {
		t.Fatalf("notes rows after switching back = %v, want [first dark note]", texts)
	}
	if got := tabs.TabBadgeCount(notesIdx); got != 2 {
		t.Fatalf("Notes badge after switching back = %d, want 2", got)
	}

	// Activating the dark-board row selects that board and opens its mark.
	rows, _ := notesListRows(t, list)
	var dark core.Widget
	for _, row := range rows {
		lbl, _ := core.FindByID(row, "design-notes-row-text").(*inputs.Label)
		if lbl != nil && lbl.Text == "dark note" {
			dark = row
			break
		}
	}
	if dark == nil {
		t.Fatal("no row for the dark-board note")
	}
	card, ok := dark.(*inputs.Card)
	if !ok {
		t.Fatalf("notes row is %T, want *inputs.Card", dark)
	}
	card.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft})
	if got := p1.Board().Picked(); got != "tile-dark" {
		t.Fatalf("picked board after row activation = %q, want tile-dark", got)
	}
	if open, mark := p1.Board().NoteOpen(); !open || mark != 2 {
		t.Fatalf("note box after row activation: open=%v mark=%d, want mark 2", open, mark)
	}
	if got := p1.Board().NoteCard().Text(); got != "dark note" {
		t.Fatalf("opened note text = %q, want dark note", got)
	}
	p1.Board().CloseNote()

	// A design with no notes: still shown, no badge, empty list.
	b3 := noteBoardBundle(t, "w-3", "empty design")
	openNotesDesign(t, d, "w-3", b3)
	if tabs.TabHidden(notesIdx) {
		t.Fatal("Notes tab hidden on a design tab with no notes")
	}
	if got := tabs.TabBadgeCount(notesIdx); got != 0 {
		t.Fatalf("Notes badge count with no notes = %d, want 0", got)
	}
	if badge := tabs.TabBadge(notesIdx); badge != nil {
		t.Fatalf("Notes tab has a badge at zero notes: %+v", badge)
	}
	if rows, texts := notesListRows(t, list); len(rows) != 0 || len(texts) != 0 {
		t.Fatalf("notes rows with no notes = %v", texts)
	}
	empty, _ := core.FindByID(list, "design-notes-empty").(*inputs.Label)
	caption, _ := core.FindByID(list, "design-notes-caption").(*inputs.Label)
	if empty == nil || !empty.Base().IsVisible() {
		t.Fatal("empty label hidden with no notes")
	}
	if caption != nil && caption.Base().IsVisible() {
		t.Fatal("caption visible with no notes")
	}

	// Back on a file tab: Notes hides again.
	d.OpenCanvasTab("")
	if !tabs.TabHidden(notesIdx) {
		t.Fatal("Notes tab shown again on a file tab")
	}
}
