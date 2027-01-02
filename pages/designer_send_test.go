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
	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/testutil"
	"os"
	"strings"
)

// fakeSendClient serves bundles and records ReviseFile calls.
type fakeSendClient struct {
	mu        sync.Mutex
	bundle    designs.Bundle
	bundleErr error
	reviseErr error
	saveErr   error
	stops     int
	reopens   int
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

func (f *fakeSendClient) Revise(_ context.Context, ticketID, text, _ string) (string, error) {
	return f.ReviseFile(context.Background(), ticketID, text, "", nil)
}

func (f *fakeSendClient) SaveDraft(_ context.Context, _, from, source string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return f.saveErr
	}
	if from != f.bundle.Draft {
		return errors.New("the draft changed since you opened it")
	}
	f.bundle.Draft = source
	return nil
}

func (f *fakeSendClient) StopDraft(context.Context, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
	return nil
}

func (f *fakeSendClient) ReopenDraft(context.Context, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reopens++
	return f.saveErr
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
// review and no tool picked a real pointer press on a document widget
// selects it in the canvas and the inspector, and with Pen picked a
// real press and drag adds a stroke and leaves the selection alone.
// Gestures run through the production dispatcher (dispatch + testutil),
// exactly as a real mouse drives the overlay and the canvas nodes.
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
	if _, ok := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(d.canvasTabs.Active())); !ok {
		t.Fatal("file tab page is not a *widgets.Canvas")
	}
	fn := d.activeFileNotes()
	if fn == nil {
		t.Fatal("no FileNotes for the file tab")
	}
	waitSendShown(t, d, "send row shown", true)
	// Drop a Button on the canvas and lay it out.
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	id := d.canvas.Doc().Root.Children[0].ID
	// Lay the canvas out first so widget bounds resolve; RunGesture
	// re-lays at the same size each frame.
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	// Run the gestures through the production dispatcher.
	dd := dispatch.NewDispatcher()
	prevDisp := dispatch.SetActiveDispatcher(dd)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prevDisp) })
	dd.AttachDragLayer(dnd.NewController())
	si := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(si)
	t.Cleanup(func() { dispatch.SetInputSource(prevIn) })
	runGesture := func(g testutil.Gesture) {
		t.Helper()
		for _, p := range testutil.RunGesture(t, d.canvas, 800, 600, g, nil, dd, si) {
			t.Error(p)
		}
	}
	centre := func() render.Point {
		t.Helper()
		b := d.canvas.FindCanvasNode(id).Bounds()
		return render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	}
	// ToolSelect: a real click on the document widget selects it in the
	// canvas and, through onCanvasSelect, in the inspector.
	d.canvas.SetOverlayTool(inputs.ToolSelect)
	if d.canvas.Overlay().Variant != inputs.DrawOverlayOverlay {
		t.Fatalf("overlay variant = %v, want Overlay in review", d.canvas.Overlay().Variant)
	}
	runGesture(testutil.ClickGesture(centre()))
	if d.canvas.Selected() != id {
		t.Fatalf("selected = %q, want %q", d.canvas.Selected(), id)
	}
	if got := d.currentSelectedNode(); got == nil || got.ID != id {
		t.Fatalf("inspector selection = %+v, want node %q", got, id)
	}
	// Pen: a real press and drag over the widget draws a stroke and
	// does not change the canvas selection.
	d.canvas.SetOverlayTool(inputs.ToolPen)
	before := len(d.canvas.Overlay().Strokes())
	from := centre()
	runGesture(testutil.DragGesture(from, render.Point{X: from.X + 60, Y: from.Y + 40}, 8))
	// The overlay draws one stroke and the annotator repaints it on
	// its next frame; pump until the stroke is on the overlay.
	testwait.UntilDo(t, 2*time.Second, "stroke posted", func() {
		if fn != nil {
			fn.Update()
		}
	}, func() bool {
		return len(d.canvas.Overlay().Strokes()) > before
	})
	if got := len(d.canvas.Overlay().Strokes()); got < before+1 {
		t.Fatalf("strokes = %d, want at least %d (one drawn with Pen)", got, before+1)
	}
	if d.canvas.Selected() != id {
		t.Fatalf("selected changed to %q while drawing", d.canvas.Selected())
	}
}

// A mark stays where it was drawn relative to the document root when
// the canvas scrolls and when the pane resizes: the overlay holds the
// document root, so stroke points are normalised against the content
// rectangle, and MarkRect follows the root through layout.
func TestDesigner_FileNoteMarkStaysRelativeToDocumentRoot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, path)
	fc := &fakeLinkClient{rows: []designs.FileDesign{{ID: "d-1", Name: "Home", State: "review"}}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: "review"}}
	d := sendDesigner(t, dir, fc, sc)
	d.OpenCanvasTab(path)
	waitLink(t, d, "design named", func() bool { return linkText(t, d) == "Design: Home · review" })
	waitSendShown(t, d, "send row shown", true)
	// Build a long document with a scrolled container inside it, so
	// the canvas itself scrolls: a mark drawn on the document must
	// stay put relative to the document root, not to the viewport.
	doc := d.canvas.Doc()
	var kids []models.NodeJSON
	for i := 0; i < 12; i++ {
		kids = append(kids, models.NodeJSON{Type: "Button", ID: "b" + itoaSend(i)})
	}
	doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "scroller",
		Props:    map[string]interface{}{"layout": "Vertical", "spacing": 4, "OverflowY": "OverflowAuto"},
		Children: kids,
	}}
	d.canvas.Reset(doc)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 150})
	ov := d.canvas.Overlay()
	if ov == nil {
		t.Fatal("no overlay")
	}
	if ov.ContentRect().W <= 0 {
		t.Fatal("overlay has no laid-out content rect")
	}
	// Scroll the document's scroller: the mark is drawn after the
	// scroll, at a normalised position in the document.
	scroller, ok := d.canvas.FindCanvasNode("scroller").Widget.(interface {
		ScrollOffset() (x, y int)
		ScrollTo(x, y int)
	})
	if !ok {
		t.Fatal("scroller is not scrollable")
	}
	scroller.ScrollTo(0, 80)
	if _, y := scroller.ScrollOffset(); y == 0 {
		t.Fatal("ScrollTo had no effect")
	}
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 150})
	// Draw a mark over the document root with the real Pen tool.
	d.canvas.SetOverlayTool(inputs.ToolPen)
	mark := d.activeFileNotes().CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.25, Y: 0.25}, {X: 0.5, Y: 0.4}})
	if mark <= 0 {
		t.Fatal("CommitStroke with Pen returned no mark")
	}
	rel := func() render.Point {
		t.Helper()
		r, ok := ov.MarkRect(mark)
		if !ok {
			t.Fatalf("no MarkRect for mark %d", mark)
		}
		cr := ov.ContentRect()
		return render.Point{X: r.X - cr.X, Y: r.Y - cr.Y}
	}
	wantRel := rel()
	if wantRel.X < 0 || wantRel.Y < 0 {
		t.Fatalf("mark rect %+v outside content rect %+v", wantRel, ov.ContentRect())
	}
	// Scroll the canvas further: the mark's offset from the content
	// rect's origin must not move with the viewport.
	scroller.ScrollTo(0, 160)
	if _, y := scroller.ScrollOffset(); y == 0 {
		t.Fatal("ScrollTo had no effect on second scroll")
	}
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 150})
	if got := rel(); got != wantRel {
		t.Fatalf("after scroll, mark offset from content origin = %+v, want %+v", got, wantRel)
	}
	// Resize the pane: the mark keeps its normalised position, so its
	// offset from the content origin scales with the content rect.
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	cr := ov.ContentRect()
	want := render.Point{X: int(0.25 * float64(cr.W)), Y: int(0.25 * float64(cr.H))}
	// MarkRect is the badge, whose centre sits at the first stroke
	// point; allow the badge radius of slack on each axis.
	if got := rel(); got.X < want.X-24 || got.X > want.X+24 || got.Y < want.Y-24 || got.Y > want.Y+24 {
		t.Fatalf("after resize, mark offset = %+v, want near %+v (content rect %+v)", got, want, cr)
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
	if btn.Text != "Send with 2 notes" {
		t.Fatalf("button = %q, want Send with 2 notes", btn.Text)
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

// Send closes an open note box first and waits for its save before
// ReviseFile runs. The fake poster's update blocks until released, so
// ReviseFile can only be called after the box closed and the save
// landed; the typed text is in the poster by then.
func TestDesigner_SendSavesOpenNoteFirst(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{}
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, fc, sc)
	anns := []pagedesign.Annotation{sendAnn("c-1", "old text", "pages/home.glimmer.go", 1)}
	openReviewFile(t, d, dir, anns...)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	fn := d.activeFileNotes()
	if fn == nil {
		t.Fatal("no FileNotes")
	}
	poster := &blockingPoster{release: make(chan struct{})}
	fn.SetPoster(poster)
	testwait.UntilDo(t, 2*time.Second, "mark restored", d.drainUI, func() bool {
		return len(d.canvas.Overlay().Strokes()) == 1
	})
	if !fn.OpenNote(1) {
		open, mark := fn.NoteOpen()
		t.Fatalf("OpenNote failed: open=%v mark=%d review=%v", open, mark, fn.IsReview())
	}
	fn.SetNoteText("edited text")
	_, _, textIn, _ := d.sendRow()
	textIn.SetText("send me")
	d.sendForRound()
	// No save and no ReviseFile while the note save is blocked.
	testwait.StaysDo(t, 100*time.Millisecond, "no ReviseFile before the note save", d.drainUI, func() bool {
		return sc.calls == 0
	})
	close(poster.release)
	testwait.UntilDo(t, 2*time.Second, "revise called", d.frame, func() bool { return sc.calls == 1 })
	if len(poster.updates) != 1 || poster.updates[0] != "c-1|edited text" {
		t.Fatalf("note updates = %v, want the edited note saved first", poster.updates)
	}
}

type blockingPoster struct {
	mu      sync.Mutex
	updates []string
	release chan struct{}
}

func (p *blockingPoster) PostAnnotation(_ context.Context, _, _ string, _ map[string]any) (string, error) {
	return "c-new", nil
}
func (p *blockingPoster) UpdateAnnotation(_ context.Context, id, body string) error {
	<-p.release
	p.mu.Lock()
	p.updates = append(p.updates, id+"|"+body)
	p.mu.Unlock()
	return nil
}
func (p *blockingPoster) ResolveAnnotation(_ context.Context, _ string) error { return nil }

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
	testwait.UntilDo(t, 2*time.Second, "saving-failed status", d.drainUI, func() bool {
		for _, n := range notes {
			if strings.HasPrefix(n.Text, "saving the file failed:") {
				return true
			}
		}
		return false
	})
	if sc.calls != 0 {
		t.Fatal("ReviseFile called despite a failed save")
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
		t.Fatal("overlay not ReadOnly straight after Send, before the lookup")
	}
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
	if got := len(d.canvas.Overlay().Strokes()); got != 0 {
		t.Fatalf("marks changed on refusal: %d strokes", got)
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

// The notes of a design stay with their page, whichever tabs are closed before it: Send goes
// to the ticket they are bound to.
func TestDesigner_NotesStayWithTheirTab(t *testing.T) {
	dir := t.TempDir()
	fc := &fakeLinkClient{byFile: map[string][]designs.FileDesign{}}
	d := sendDesigner(t, dir, fc, &fakeSendClient{})
	var tabs []*widgets.Canvas
	names := []string{"plain", "a", "b", "c", "d"} // plain has no design, so no notes
	for _, name := range names {
		path := filepath.Join(dir, "pages", name+".glimmer.go")
		seedGlimmerFile(t, path)
		if name != "plain" {
			fc.byFile["pages/"+name+".glimmer.go"] = []designs.FileDesign{{ID: "id-" + name, Name: name, State: "review"}}
		}
		d.OpenCanvasTab(path)
		if name != "plain" {
			waitLink(t, d, "design of "+name, func() bool { return linkText(t, d) == "Design: "+name+" · review" })
		}
		tabs = append(tabs, d.canvas)
	}
	check := func(when string) {
		t.Helper()
		for i, c := range tabs {
			at := d.canvasIndex(c)
			if at < 0 || names[i] == "plain" {
				continue
			}
			d.canvasTabs.Select(at)
			if fn := d.activeFileNotes(); fn == nil || fn.TicketID() != "id-"+names[i] {
				t.Errorf("%s: %s has the notes %v", when, names[i], fn)
			}
		}
	}
	check("all open")
	d.removeCanvas(tabs[0])
	check("without a tab that has no notes")
	d.removeCanvas(tabs[1])
	check("without one that has")
	if len(d.fileNotes) != 3 {
		t.Errorf("%d tabs have notes", len(d.fileNotes))
	}
}

// What is edited while the round is being sent is not in it, and not saved.
func TestDesigner_EditsDuringSendStayUnsaved(t *testing.T) {
	dir := t.TempDir()
	sc := &fakeSendClient{}
	d := sendDesigner(t, dir, &fakeLinkClient{}, sc)
	path := openReviewFile(t, d, dir)
	d.canvas.Layout(render.Rect{W: 800, H: 600})
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	d.sendForRound()
	d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Checkbox"})
	testwait.UntilDo(t, 2*time.Second, "revise called", d.drainUI, func() bool {
		sc.mu.Lock()
		defer sc.mu.Unlock()
		return sc.calls == 1
	})
	d.drainUI()
	saved, _ := os.ReadFile(path)
	if !d.canvas.IsDirty() || strings.Contains(sc.source, "Checkbox") || sc.source != string(saved) {
		t.Errorf("dirty %v, sent:\n%s", d.canvas.IsDirty(), sc.source)
	}
}
