package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/testutil"
)

// boardNote is one stored open note on a board for fixtures.
func boardNote(id, board, body string, mark int, pts ...inputs.Point) pagedesign.Annotation {
	if len(pts) == 0 {
		pts = []inputs.Point{{X: 0.1 * float64(mark), Y: 0.2}, {X: 0.1*float64(mark) + 0.05, Y: 0.3}}
	}
	return annComment(id, "amy", body, BoardScope(board), mark, inputs.ToolPen, pts, nil, false)
}

// notedBundle has two open notes on the light board and none on the dark.
func notedBundle() designs.Bundle {
	b := widgetBundle()
	b.Picked = "tile-light"
	b.Annotations = []pagedesign.Annotation{
		boardNote("c-1", "tile-light", "bigger number", 1),
		boardNote("c-2", "tile-light", "less padding", 2),
	}
	return b
}

func revisedCalls(f *fakeDesignClient) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.revised...)
}

// Each board tab shows a count badge of that board's open notes, none at
// zero; the Brief tab never has one. A remove drops the count at once, and
// Revise names every board's open notes.
func TestDesignBoardView_TabBadgesCountOpenNotes(t *testing.T) {
	v, _, poster := testBoardView(t, notedBundle())
	if got := v.TabBadgeCount("tile-light"); got != 2 {
		t.Fatalf("light badge = %d, want 2", got)
	}
	if got := v.TabBadgeCount("tile-dark"); got != 0 {
		t.Fatalf("dark badge = %d, want none", got)
	}
	idx := v.tabs.IndexOfTabKey("tile-dark")
	if v.tabs.TabBadge(idx) != nil {
		t.Fatal("a board with no notes carries a badge")
	}
	if v.tabs.TabBadge(v.tabs.IndexOfTabKey(briefTabKey)) != nil {
		t.Fatal("the Brief tab carries a badge")
	}
	if got := v.reviseBtn.Text; got != "Revise · 2 notes" {
		t.Fatalf("revise label = %q", got)
	}
	// A reseed (the same bundle again) keeps the badges.
	v.SetBundle("w-1", notedBundle())
	if got := v.TabBadgeCount("tile-light"); got != 2 {
		t.Fatalf("light badge after reseed = %d, want 2", got)
	}
	v.OpenNote(1)
	v.RemoveNote()
	if got := v.TabBadgeCount("tile-light"); got != 1 {
		t.Fatalf("light badge after remove = %d, want 1", got)
	}
	if got := v.reviseBtn.Text; got != "Revise · 1 note" {
		t.Fatalf("revise label = %q", got)
	}
	waitPump(t, v.update, func() bool { return poster.resolveCount() == 1 })
	if got := v.TabBadgeCount("tile-light"); got != 1 {
		t.Fatalf("light badge after the resolve landed = %d, want 1", got)
	}
	v.EraseMark(2)
	waitPump(t, v.update, func() bool { return poster.resolveCount() == 2 })
	if got := v.TabBadgeCount("tile-light"); got != 0 || v.reviseBtn.Text != "Revise" {
		t.Fatalf("badge = %d label = %q, want none and plain Revise", got, v.reviseBtn.Text)
	}
}

// Revise with an empty text goes ahead when the design has an open note
// or the brief changed since the last round; with neither it says there
// is nothing to send and calls nothing.
func TestDesignBoardView_ReviseSendsNotesWithEmptyText(t *testing.T) {
	v, fake, _ := testBoardView(t, notedBundle())
	v.Revise()
	waitPump(t, v.update, func() bool { return len(revisedCalls(fake)) == 1 })
	if got := revisedCalls(fake)[0]; got != "w-1|" {
		t.Fatalf("revise = %q, want an empty text", got)
	}

	b := widgetBundle()
	b.BriefChanged = true
	v2, fake2, _ := testBoardView(t, b)
	v2.Revise()
	waitPump(t, v2.update, func() bool { return len(revisedCalls(fake2)) == 1 })
	if got := revisedCalls(fake2)[0]; got != "w-1|" {
		t.Fatalf("revise = %q, want an empty text", got)
	}

	v3, fake3, _ := testBoardView(t, widgetBundle())
	if got := v3.reviseBtn.Text; got != "Revise" {
		t.Fatalf("label = %q, want Revise with no notes", got)
	}
	v3.Revise()
	v3.update()
	if n := len(revisedCalls(fake3)); n != 0 {
		t.Fatalf("revises = %d, want none with nothing to send", n)
	}
	if got := v3.Status(); got != nothingToSend {
		t.Fatalf("status = %q", got)
	}
	if v3.Running() {
		t.Fatal("a refused Revise left the view running")
	}
}

// A note box open when Revise is clicked closes by the close rule and the
// revise waits for that save.
func TestDesignBoardView_ReviseSavesOpenNoteFirst(t *testing.T) {
	v, fake, poster := testBoardView(t, widgetBundle())
	v.Measure(render.Constraints{MaxW: 1200, MaxH: 4000})
	v.Layout(render.Rect{W: 1200, H: 4000})
	seen := -1
	fake.onRevise = func() { seen = poster.postCount() }
	v.CommitStroke(inputs.ToolBox, []inputs.Point{{X: 0.2, Y: 0.2}, {X: 0.5, Y: 0.5}})
	v.SetNoteText("the delta is too small")
	v.Revise()
	if open, _ := v.NoteOpen(); open {
		t.Fatal("Revise left the note box open")
	}
	waitPump(t, v.update, func() bool { return len(revisedCalls(fake)) == 1 })
	if seen != 1 {
		t.Fatalf("posts when the revise was sent = %d, want the note saved first", seen)
	}
	if got := revisedCalls(fake)[0]; got != "w-1|" {
		t.Fatalf("revise = %q", got)
	}
}

// A failed note save stops the revise.
func TestDesignBoardView_ReviseNotSentWhenNoteSaveFails(t *testing.T) {
	v, fake, poster := testBoardView(t, widgetBundle())
	v.Measure(render.Constraints{MaxW: 1200, MaxH: 4000})
	v.Layout(render.Rect{W: 1200, H: 4000})
	poster.postErr = errorString("offline")
	v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.2, Y: 0.2}, {X: 0.5, Y: 0.5}})
	v.SetNoteText("x")
	v.Revise()
	waitPump(t, v.update, func() bool { return strings.Contains(v.Status(), "Revise was not sent") })
	if n := len(revisedCalls(fake)); n != 0 {
		t.Fatalf("revises = %d, want none", n)
	}
	if v.Running() {
		t.Fatal("view still running after the refused revise")
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

// The caption under the brief editor shows only while the brief changed
// since the last round; a brief save reloads the bundle so it is current.
func TestDesignBoardView_BriefChangedCaption(t *testing.T) {
	v, _, _ := testBoardView(t, widgetBundle())
	if v.BriefChangedShown() {
		t.Fatal("caption shows with BriefChanged false")
	}
	typeBrief(v, " Bigger.")
	v.SaveBrief()
	waitPump(t, v.update, func() bool { return v.BriefChangedShown() })
	if !v.Ticket().BriefChanged {
		t.Fatal("the bundle was not reloaded after the brief save")
	}
	b := widgetBundle()
	b.BriefChanged = true
	v2, _, _ := testBoardView(t, b)
	if !v2.BriefChangedShown() {
		t.Fatal("caption hidden with BriefChanged true")
	}
}

// Outside review, and while a round runs, the tools are absent and no
// note box opens.
func TestDesignBoardView_NoNoteOutsideReviewOrRunning(t *testing.T) {
	b := notedBundle()
	b.State = "handoff"
	v, _, _ := testBoardView(t, b)
	if v.toolRow.Base().IsVisible() || v.OpenNote(1) {
		t.Fatal("tools or a note box outside review")
	}
	if v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.3, Y: 0.3}}) != 0 {
		t.Fatal("a mark was taken outside review")
	}
	r := notedBundle()
	r.Running = &designs.Running{State: "designing", Step: "round"}
	w, _, _ := testBoardView(t, r)
	if w.toolRow.Base().IsVisible() || w.OpenNote(1) {
		t.Fatal("tools or a note box while a round runs")
	}
	// A round starting closes an open box.
	x, _, _ := testBoardView(t, notedBundle())
	if !x.OpenNote(1) {
		t.Fatal("no note box in review")
	}
	x.SetBundle("w-1", r)
	if open, _ := x.NoteOpen(); open {
		t.Fatal("the box stayed open once a round runs")
	}
}

// Switching boards shows that board's marks only, and closes an open box
// by the close rule; reopening the ticket restores the open notes' marks.
func TestDesignBoardView_SwitchingBoardsShowsItsMarks(t *testing.T) {
	b := notedBundle()
	b.Annotations = append(b.Annotations, boardNote("c-3", "tile-dark", "too dark", 3))
	v, _, poster := testBoardView(t, b)
	marks := func() []int {
		var out []int
		for _, s := range v.Overlay().Strokes() {
			out = append(out, s.Mark)
		}
		return out
	}
	if got := marks(); len(got) != 2 {
		t.Fatalf("light marks = %v, want 1 and 2", got)
	}
	v.OpenNote(1)
	v.SetNoteText("bigger number, bolder")
	v.PickBoard("tile-dark")
	if got := marks(); len(got) != 1 || got[0] != 3 {
		t.Fatalf("dark marks = %v, want 3", got)
	}
	if open, _ := v.NoteOpen(); open {
		t.Fatal("the box stayed open across the board switch")
	}
	waitPump(t, v.update, func() bool { return poster.updateCount() == 1 })
	v.SetBundle("", designs.Bundle{})
	v.SetBundle("w-1", b)
	if got := marks(); len(got) != 2 {
		t.Fatalf("reopened marks = %v, want the light board's two", got)
	}
}

// ---- pointer-driven, on a rendered view ---------------------------------

const noteWinW, noteWinH = 1200, 1400

// noteGestureEnv installs a dispatcher with a popup layer and a script
// input for real pointer events.
func noteGestureEnv(t *testing.T) (*dispatch.Dispatcher, *dispatch.ScriptInput) {
	t.Helper()
	d := dispatch.NewDispatcher()
	prevD := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prevD) })
	d.AttachPopupLayer(popup.NewLayer())
	si := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(si)
	t.Cleanup(func() { dispatch.SetInputSource(prevIn) })
	d.AttachDragLayer(dnd.NewController())
	return d, si
}

func gMove(x, y int) testutil.Step { return testutil.Step{Kind: testutil.GestureMove, X: x, Y: y} }
func gPress(x, y int) testutil.Step {
	return testutil.Step{Kind: testutil.GesturePress, X: x, Y: y}
}
func gRelease(x, y int) testutil.Step {
	return testutil.Step{Kind: testutil.GestureRelease, X: x, Y: y}
}
func gClick(x, y int) []testutil.Step {
	return []testutil.Step{gMove(x, y), gPress(x, y), gRelease(x, y)}
}

func runNoteGesture(t *testing.T, v *DesignBoardView, d *dispatch.Dispatcher, si *dispatch.ScriptInput, steps ...testutil.Step) {
	t.Helper()
	for _, p := range testutil.RunGesture(t, v, noteWinW, noteWinH, testutil.Gesture{Steps: steps}, nil, d, si) {
		t.Error(p)
	}
}

func onPopupLayer(p core.Widget) bool {
	for _, w := range popup.Widgets() {
		if w == p {
			return true
		}
	}
	return false
}

// checkBesideMark asserts the open popup sits next to the mark's badge
// (directly below or above it, overlapping it horizontally) and inside the
// window.
func checkBesideMark(t *testing.T, pop *inputs.Popover, mark render.Rect) {
	t.Helper()
	pr := pop.Bounds()
	if pr.W <= 0 || pr.H <= 0 {
		t.Fatalf("popup rect %+v is empty", pr)
	}
	if pr.X < 0 || pr.Y < 0 || pr.Right() > noteWinW || pr.Bottom() > noteWinH {
		t.Fatalf("popup %+v leaves the %dx%d window", pr, noteWinW, noteWinH)
	}
	below := pr.Y == mark.Bottom()
	above := pr.Bottom() == mark.Y
	if !below && !above {
		t.Fatalf("popup %+v is not beside the mark %+v", pr, mark)
	}
	if pr.X > mark.Right() || pr.Right() < mark.X {
		t.Fatalf("popup %+v does not line up with the mark %+v", pr, mark)
	}
}

// A real click at the centre of a stored mark's badge opens the note box
// on the popup layer, next to the mark, inside the window and with the
// focus in its input; Escape discards; a click elsewhere closes.
func TestDesignBoardView_PointerClickOnMarkOpensPopup(t *testing.T) {
	v, _, poster := testBoardView(t, notedBundle())
	d, si := noteGestureEnv(t)
	v.Measure(render.Constraints{MaxW: noteWinW, MaxH: noteWinH})
	v.Layout(render.Rect{W: noteWinW, H: noteWinH})
	mr, ok := v.Overlay().MarkRect(2)
	if !ok {
		t.Fatal("mark 2 has no badge")
	}
	cx, cy := mr.X+mr.W/2, mr.Y+mr.H/2
	runNoteGesture(t, v, d, si, gClick(cx, cy)...)
	if open, on := v.NoteOpen(); !open || on != 2 {
		t.Fatalf("note box open=%v on %d, want mark 2", open, on)
	}
	pop := v.NotePopover()
	if pop == nil || !onPopupLayer(pop) {
		t.Fatal("the note box is not on the popup layer")
	}
	if pop.Content() != core.Widget(v.NoteCard()) {
		t.Fatal("the popup does not hold the view's note card")
	}
	checkBesideMark(t, pop, mr)
	if v.NoteCard().Text() != "less padding" {
		t.Fatalf("text = %q, want the stored note", v.NoteCard().Text())
	}
	if dispatch.Focused() != core.Widget(v.NoteCard().Input()) {
		t.Fatal("the focus is not in the note's input")
	}
	// Nothing moved: a frame keeps the box on its mark.
	v.update()
	if open, _ := v.NoteOpen(); !open {
		t.Fatal("the box closed with its mark in place")
	}
	// Escape reaches the card through the focused input and discards.
	runNoteGesture(t, v, d, si,
		testutil.Step{Kind: testutil.GestureKey, Key: core.KeyEscape},
		testutil.Step{Kind: testutil.GestureKeyUp, Key: core.KeyEscape})
	if open, _ := v.NoteOpen(); open || onPopupLayer(pop) {
		t.Fatal("Escape left the box open")
	}
	// Reopen, type, and click elsewhere: the box closes and saves.
	runNoteGesture(t, v, d, si, gClick(cx, cy)...)
	if open, on := v.NoteOpen(); !open || on != 2 {
		t.Fatalf("reopen: open=%v on %d", open, on)
	}
	v.SetNoteText("less padding, please")
	runNoteGesture(t, v, d, si, gClick(noteWinW-4, 4)...)
	if open, _ := v.NoteOpen(); open {
		t.Fatal("a click elsewhere left the box open")
	}
	if len(popup.Widgets()) != 0 {
		t.Fatal("the popup is still on the layer")
	}
	waitPump(t, v.update, func() bool { return poster.updateCount() == 1 })
}

// A drag with the Pen tool stores the new mark at once with no box open;
// a click on the mark then opens the box beside it with the focus in its
// input, and the mark moving closes the box by the rule.
func TestDesignBoardView_PointerPenDragStoresMarkClickOpensPopup(t *testing.T) {
	v, _, poster := testBoardView(t, widgetBundle())
	d, si := noteGestureEnv(t)
	v.Measure(render.Constraints{MaxW: noteWinW, MaxH: noteWinH})
	v.Layout(render.Rect{W: noteWinW, H: noteWinH})
	cr := v.Overlay().ContentRect()
	x0, y0 := cr.X+cr.W/4, cr.Y+cr.H/4
	x1, y1 := cr.X+cr.W/2, cr.Y+cr.H/2
	runNoteGesture(t, v, d, si, gMove(x0, y0), gPress(x0, y0), gMove((x0+x1)/2, (y0+y1)/2), gMove(x1, y1), gRelease(x1, y1))
	if open, _ := v.NoteOpen(); open {
		t.Fatal("drawing opened the note box")
	}
	waitPump(t, v.update, func() bool { return poster.postCount() == 1 && len(v.Annotations()) == 1 })
	if got := v.Overlay().Strokes(); len(got) != 1 || got[0].Mark != 1 {
		t.Fatalf("strokes = %+v, want the new mark kept", got)
	}
	mr, ok := v.Overlay().MarkRect(1)
	if !ok {
		t.Fatal("the new mark has no badge")
	}
	sr := dispatch.WidgetToScreenRect(v.Overlay(), mr).Rect()
	runNoteGesture(t, v, d, si, gClick(sr.X+sr.W/2, sr.Y+sr.H/2)...)
	open, mark := v.NoteOpen()
	if !open || mark != 1 {
		t.Fatalf("note box open=%v on %d, want the clicked mark 1", open, mark)
	}
	pop := v.NotePopover()
	if pop == nil || !onPopupLayer(pop) {
		t.Fatal("the note box is not on the popup layer")
	}
	checkBesideMark(t, pop, mr)
	if dispatch.Focused() != core.Widget(v.NoteCard().Input()) {
		t.Fatal("the focus is not in the note's input")
	}
	// The mark moving (a different layout) closes the box by the rule and
	// keeps the mark.
	v.Layout(render.Rect{Y: 40, W: noteWinW, H: noteWinH})
	v.update()
	if open, _ := v.NoteOpen(); open {
		t.Fatal("the box stayed open after its mark moved")
	}
	if got := len(v.Overlay().Strokes()); got != 1 {
		t.Fatalf("strokes = %d, want the stored mark kept", got)
	}
	if poster.postCount() != 1 || poster.updateCount() != 0 {
		t.Fatal("closing an untouched box made a call")
	}
}
