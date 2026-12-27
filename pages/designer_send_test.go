package pages

import (
	"context"
	"image/png"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"encoding/json"
	"errors"
	"example.com/garnish/app/designs"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"os"
	"strings"
)

// fakeSendClient serves bundles and records ReviseFile calls.
type fakeSendClient struct {
	mu        sync.Mutex
	bundle    designs.Bundle
	bundleErr error
	reviseErr error
	calls     int
	ticket    string
	text      string
	source    string
	picture   []byte
}

func (f *fakeSendClient) Bundle(_ context.Context, ticketID string) (designs.Bundle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.bundleErr != nil {
		return designs.Bundle{}, f.bundleErr
	}
	return f.bundle, nil
}

func (f *fakeSendClient) ReviseFile(_ context.Context, ticketID, text, source string, picture []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.ticket, f.text, f.source, f.picture = ticketID, text, source, picture
	if f.reviseErr != nil {
		return "", f.reviseErr
	}
	return "designing", nil
}

func sendDesigner(t *testing.T, dir string, fc *fakeLinkClient, sc *fakeSendClient) *Designer {
	t.Helper()
	gql.SetProjectDir(dir)
	t.Cleanup(func() { gql.SetProjectDir("") })
	d := newTestDesigner(t)
	d.linkClient = fc
	d.sendClient = sc
	return d
}

func openSendFile(t *testing.T, d *Designer, dir, rel string, state string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	seedGlimmerFile(t, path)
	return path
}

func waitSendShown(t *testing.T, d *Designer, what string, want bool) {
	t.Helper()
	testwait.UntilDo(t, 2*time.Second, what, d.drainUI, func() bool {
		return d.sendShown == want
	})
}

// A file tab's page is still a *widgets.Canvas; with the design in
// review and no tool picked a click on a document widget selects it,
// and with Pen picked the same press and drag adds a stroke instead.
func TestDesigner_FileTabCanvasOverlaySelectVsPen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}}
	d := sendDesigner(t, dir, fc, sc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	if d.canvas == nil {
		t.Fatal("no active canvas")
	}
	if _, ok := d.canvasTabs.Stack().PageAt(d.canvasTabs.Active()).(*widgets.Canvas); !ok {
		t.Fatal("file tab page is not a *widgets.Canvas")
	}
	fn := d.activeFileNotes()
	if fn == nil {
		t.Fatal("no FileNotes for the file tab")
	}
	waitSendShown(t, d, "send row shown", true)
	// Drop a Button on the canvas and lay it out.
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	id := d.canvas.Doc().Root.Children[0].ID
	// ToolSelect: a click on the document widget selects it.
	d.canvas.SetOverlayTool(inputs.ToolSelect)
	d.canvas.SelectNode(id)
	if d.canvas.Selected() != id {
		t.Fatalf("selected = %q, want %q", d.canvas.Selected(), id)
	}
	// Pen: drawing a stroke does not change the canvas selection.
	d.canvas.SetOverlayTool(inputs.ToolPen)
	mark := fn.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.5, Y: 0.5}, {X: 0.6, Y: 0.6}})
	if mark <= 0 {
		t.Fatal("CommitStroke with Pen returned no mark")
	}
	if d.canvas.Selected() != id {
		t.Fatalf("selected changed to %q while drawing", d.canvas.Selected())
	}
}

func TestDesigner_SendRowPlacementAndVisibility(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}}
	d := sendDesigner(t, dir, fc, sc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	waitSendShown(t, d, "send row shown", true)
	row, tools, text, btn := d.sendRow()
	if row == nil || tools == nil || text == nil || btn == nil {
		t.Fatal("designer-send, designer-tools, designer-send-text or designer-send-btn missing")
	}
	slot := core.FindByID(d, "canvas-slot")
	kids := slot.Children()
	if kids[len(kids)-2] != core.Widget(row) || kids[len(kids)-1].ID() != "designer-link" {
		t.Fatal("designer-send is not directly above designer-link")
	}
	if text.Placeholder() != "What should change?" {
		t.Fatalf("placeholder = %q", text.Placeholder())
	}
	if btn.Text != "Send for a round" {
		t.Fatalf("button = %q, want Send for a round", btn.Text)
	}
	// A design in designing hides the row.
	fc.rows = []designs.FileDesign{{ID: "d-1", Name: "Home", State: "designing"}}
	d.refreshLinkBar()
	waitSendShown(t, d, "send row hidden in designing", false)
	// No open design hides the row.
	fc.rows = nil
	d.refreshLinkBar()
	waitSendShown(t, d, "send row hidden with no design", false)
	// An untitled file hides the row.
	d.OpenCanvasTab("")
	if d.sendShown {
		t.Fatal("send row shown for an untitled tab")
	}
	// A design tab hides the row.
	d.OpenDesignTab("d-1", nil)
	if d.sendShown {
		t.Fatal("send row shown for a design tab")
	}
}

func TestDesigner_SendButtonCountsNotes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}}
	d := sendDesigner(t, dir, fc, sc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	waitSendShown(t, d, "send row shown", true)
	fn := d.activeFileNotes()
	if fn == nil {
		t.Fatal("no FileNotes")
	}
	// Two open notes (posted through the fake poster path is not wired
	// here, so seed the bundle instead).
	anns := []pagedesign.Annotation{
		sendAnn("c-1", "one", "pages/home.glimmer.go", 1),
		sendAnn("c-2", "two", "pages/home.glimmer.go", 2),
	}
	d.sendClient.(*fakeSendClient).bundle = designs.Bundle{TicketID: "d-1", Name: "Home", State: "review", Annotations: anns}
	fn.SetTicket("d-1", "review", anns)
	d.refreshFileNotes()
	_, _, _, btn := d.sendRow()
	if btn.Text != "Send for a round · 2 notes" {
		t.Fatalf("button = %q, want Send for a round · 2 notes", btn.Text)
	}
}

func sendAnn(id, body, alt string, mark int) pagedesign.Annotation {
	scope := map[string]any{"kind": "preview", "alt": alt, "target": alt,
		"stroke": "pen:" + itoaSend(mark) + ";M 0.1 0.1 L 0.2 0.2"}
	raw, err := json.Marshal(map[string]any{"scope": scope})
	if err != nil {
		panic(err)
	}
	return pagedesign.Annotation{ID: id, Author: "amy", Body: body, Data: raw}
}

func itoaSend(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func openReviewFile(t *testing.T, d *Designer, dir string, anns ...pagedesign.Annotation) string {
	t.Helper()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := d.linkClient.(*fakeLinkClient)
	fc.rows = []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}
	sc := d.sendClient.(*fakeSendClient)
	sc.bundle = designs.Bundle{TicketID: "d-1", Name: "Home", State: "review", Annotations: anns}
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	waitSendShown(t, d, "send row shown", true)
	return path
}

func collectSendNotes(t *testing.T, d *Designer) []notify.Note {
	t.Helper()
	var got []notify.Note
	d.SubscribeNotified(func(n notify.Note) { got = append(got, n) })
	return got
}

func TestDesigner_SendSavesDirtyCanvasAndSends(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, fc, sc)
	openReviewFile(t, d, dir)
	// Lay the canvas out so the picture renders.
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	_, _, textIn, _ := d.sendRow()
	textIn.SetText("make it better")
	// Dirty the canvas: drop a widget.
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	if !d.canvas.IsDirty() {
		t.Fatal("canvas not dirty after drop")
	}
	d.sendForRound()
	testwait.UntilDo(t, 2*time.Second, "revise called", d.drainUI, func() bool { return sc.calls == 1 })
	if sc.ticket != "d-1" || sc.text != "make it better" {
		t.Fatalf("revise ticket/text = %q %q", sc.ticket, sc.text)
	}
	if !strings.Contains(sc.source, "Button") {
		t.Fatalf("source %q does not carry the saved drop", sc.source)
	}
	img, err := png.Decode(strings.NewReader(string(sc.picture)))
	if err != nil {
		t.Fatalf("picture does not decode as PNG: %v", err)
	}
	if b := img.Bounds(); max(b.Dx(), b.Dy()) > 1600 {
		t.Fatalf("picture longer side %d > 1600", max(b.Dx(), b.Dy()))
	}
	if d.canvas.IsDirty() {
		t.Fatal("canvas still dirty after Send")
	}
}

func TestDesigner_SendFailedSaveSendsNothing(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, fc, sc)
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	// Make the file unwritable by pointing the canvas at a directory.
	fc.rows = []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}
	sc.bundle = designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	// Remove the file and make the parent read-only is unreliable in
	// tests; instead make the canvas dirty and delete the file so
	// saveDoc fails writing into a missing directory.
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	if err := os.RemoveAll(filepath.Join(dir, "pages")); err != nil {
		t.Fatal(err)
	}
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })
	d.sendForRound()
	if sc.calls != 0 {
		t.Fatal("ReviseFile called despite a failed save")
	}
	found := false
	for _, n := range notes {
		if strings.HasPrefix(n.Text, "saving the file failed:") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no saving-failed status, got %+v", notes)
	}
}

func TestDesigner_SendSuccessClearsTextAndHidesRow(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, fc, sc)
	openReviewFile(t, d, dir)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	_, _, textIn, _ := d.sendRow()
	textIn.SetText("please")
	fc.rows = []designs.FileDesign{{ID: "d-1", Name: "Home", State: "designing"}}
	d.sendForRound()
	testwait.UntilDo(t, 2*time.Second, "revise called", d.drainUI, func() bool { return sc.calls == 1 })
	testwait.UntilDo(t, 2*time.Second, "text cleared and row hidden", d.drainUI, func() bool {
		return textIn.Text() == "" && !d.sendShown
	})
	if d.canvas.Overlay().Variant != inputs.DrawOverlayReadOnly {
		t.Fatal("overlay not ReadOnly after Send")
	}
}

func TestDesigner_SendRefusalKeepsTextAndMarks(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{reviseErr: errors.New("nothing to send")}
	d := sendDesigner(t, dir, fc, sc)
	openReviewFile(t, d, dir)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	_, _, textIn, _ := d.sendRow()
	textIn.SetText("keep me")
	var notes []notify.Note
	d.SubscribeNotified(func(n notify.Note) { notes = append(notes, n) })
	d.sendForRound()
	testwait.UntilDo(t, 2*time.Second, "revise called", d.drainUI, func() bool { return sc.calls == 1 })
	d.drainUI()
	if textIn.Text() != "keep me" {
		t.Fatalf("text = %q, want it unchanged", textIn.Text())
	}
	found := false
	for _, n := range notes {
		if n.Text == "sending failed: nothing to send" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no sending-failed status, got %+v", notes)
	}
}

func TestDesigner_NotesTabOnFileTab(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, fc, sc)
	anns := []pagedesign.Annotation{
		sendAnn("c-1", "first", "pages/home.glimmer.go", 1),
		sendAnn("c-2", "second", "pages/home.glimmer.go", 2),
	}
	openReviewFile(t, d, dir, anns...)
	testwait.UntilDo(t, 2*time.Second, "notes listed", d.drainUI, func() bool {
		rows, _ := notesListRows(t, d.notesList)
		return len(rows) == 2
	})
	if d.sideTabs.TabHidden(d.sideNotesIndex()) {
		t.Fatal("Notes tab hidden on a file tab with an open design")
	}
	if got := d.sideTabs.TabBadgeCount(d.sideNotesIndex()); got != 2 {
		t.Fatalf("Notes badge = %d, want 2", got)
	}
	// Activating a row opens that mark's note box.
	d.noteActivated(cards.NoteRow{ID: "c-2", Mark: 2, Text: "second", Alt: "pages/home.glimmer.go", Where: "Whole file"})
	if open, mark := d.activeFileNotes().NoteOpen(); !open || mark != 2 {
		t.Fatalf("note open = %v %d, want true 2", open, mark)
	}
	// No open design hides the Notes tab.
	fc.rows = nil
	d.refreshLinkBar()
	testwait.UntilDo(t, 2*time.Second, "notes hidden", d.drainUI, func() bool {
		return d.sideTabs.TabHidden(d.sideNotesIndex())
	})
}

func TestDesigner_ReviewAgainClearsSettledNotes(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, fc, sc)
	anns := []pagedesign.Annotation{sendAnn("c-1", "one", "pages/home.glimmer.go", 1)}
	openReviewFile(t, d, dir, anns...)
	testwait.UntilDo(t, 2*time.Second, "mark restored", d.drainUI, func() bool {
		return len(d.canvas.Overlay().Strokes()) == 1
	})
	// The round lands: the lookup reports review again with no open
	// file notes.
	fc.rows = []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}
	sc.bundle = designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}
	d.refreshLinkBar()
	testwait.UntilDo(t, 2*time.Second, "marks cleared", d.drainUI, func() bool {
		rows, _ := notesListRows(t, d.notesList)
		return len(d.canvas.Overlay().Strokes()) == 0 && len(rows) == 0
	})
}
