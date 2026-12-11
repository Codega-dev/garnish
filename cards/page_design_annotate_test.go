package cards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// fakePoster records annotation posts, updates and resolves and answers
// with synthetic ids; the err fields fail the matching call.
type fakePoster struct {
	mu         sync.Mutex
	posts      []fakePost
	updates    []string // id|body of each update
	resolves   []string // comment ids set resolved
	postErr    error
	updateErr  error
	resolveErr error
}

type fakePost struct {
	ticket string
	body   string
	data   map[string]any
}

func (f *fakePoster) PostAnnotation(_ context.Context, ticketID, body string, data map[string]any) (string, error) {
	f.mu.Lock()
	err := f.postErr
	f.mu.Unlock()
	if err != nil {
		return "", err
	}
	return f.post(ticketID, body, data), nil
}

func (f *fakePoster) UpdateAnnotation(_ context.Context, commentID, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updates = append(f.updates, commentID+"|"+body)
	return nil
}

func (f *fakePoster) ResolveAnnotation(_ context.Context, commentID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.resolveErr != nil {
		return f.resolveErr
	}
	f.resolves = append(f.resolves, commentID)
	return nil
}

func (f *fakePoster) updateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.updates)
}

func (f *fakePoster) post(ticketID, body string, data map[string]any) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts = append(f.posts, fakePost{ticket: ticketID, body: body, data: data})
	return fmt.Sprintf("c-%d", len(f.posts))
}

func (f *fakePoster) postCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.posts)
}

func (f *fakePoster) resolveCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.resolves)
}

func (f *fakePoster) lastPost() fakePost {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.posts[len(f.posts)-1]
}

// annComment builds one stored annotation comment for fixtures, in the shape
// the bundle carries an anchored comment: the anchor's scope (with its encoded
// stroke) and widget ids, plus the comment's resolution once resolved.
func annComment(id, author, body string, scope AnnotationScope, mark int, tool inputs.OverlayTool, pts []inputs.Point, ids []string, resolved bool) pagedesign.Annotation {
	flat := make([][]float64, 0, len(pts))
	for _, p := range pts {
		flat = append(flat, []float64{p.X, p.Y})
	}
	anchor := scope.anchorMap()
	anchor["stroke"] = encodeStroke(annotationToolName(tool), mark, flat)
	doc := map[string]any{"scope": anchor, "widget_ids": ids}
	if resolved {
		doc["resolution"] = "resolved"
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return pagedesign.Annotation{ID: id, Author: author, Body: body, Data: raw}
}

func layoutTestView(v *PageDesignView) {
	// Tall enough that the vertical stack fits without squeezing the
	// overlay: stroke resolution needs a real ContentRect.
	const w, h = 1200, 4000
	v.Measure(render.Constraints{MaxW: w, MaxH: h})
	v.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
}

func findWidgetByID(root core.Widget, id string) core.Widget {
	if root == nil {
		return nil
	}
	if root.ID() == id {
		return root
	}
	for _, c := range root.Children() {
		if found := findWidgetByID(c, id); found != nil {
			return found
		}
	}
	return nil
}

// normCenter returns the centre of the named live-tree widget in the
// overlay's normalised coordinates.
func normCenter(t *testing.T, v *PageDesignView, id string) inputs.Point {
	t.Helper()
	content := v.Overlay().Content()
	if content == nil {
		t.Fatal("no live tree under the overlay")
	}
	w := findWidgetByID(content, id)
	if w == nil {
		t.Fatalf("widget %q not in the live tree", id)
	}
	b := w.Bounds()
	cr := v.Overlay().ContentRect()
	if cr.W <= 0 || cr.H <= 0 {
		t.Fatal("overlay has no content rect — layout first")
	}
	return inputs.Point{
		X: (float64(b.X+b.W/2) - float64(cr.X)) / float64(cr.W),
		Y: (float64(b.Y+b.H/2) - float64(cr.Y)) / float64(cr.H),
	}
}

func testAnnotateView(t *testing.T, b pagedesign.Bundle, state string) (*PageDesignView, *fakePoster) {
	t.Helper()
	v, _ := testPageView(t, b)
	fake := &fakePoster{}
	v.SetPoster(fake)
	if state != "" {
		v.SetTicket("d-1", state, b)
	}
	layoutTestView(v)
	return v, fake
}

// A mark over one widget is stored at once with no text and no note box:
// one comment whose anchor carries scope widget + that id, the mark, the
// stroke and widget_ids. Clicking it opens the box with a caption naming
// the widget; Save writes the text through UpdateAnnotation.
func TestAnnotate_StrokeOverOneWidgetPostsWidgetScopeWithoutABox(t *testing.T) {
	v, fake := testAnnotateView(t, fixtureBundle(), "")
	at := normCenter(t, v, "ok")
	mark := v.CommitStroke(inputs.ToolPen, []inputs.Point{at})
	if mark <= 0 {
		t.Fatal("CommitStroke returned no mark")
	}
	if open, _ := v.NoteOpen(); open {
		t.Fatal("a drawn mark opened the note box — it must store without one")
	}
	waitPump(t, v.update, func() bool { return fake.postCount() == 1 && len(v.Annotations()) == 1 })
	got := fake.lastPost()
	if got.body != "" || got.ticket != "d-1" {
		t.Fatalf("post = %+v, want an empty body on d-1", got)
	}
	scope, _ := got.data["scope"].(map[string]any)
	if scope["kind"] != "widget" || scope["target"] != "ok" || scope["alt"] != "alt1" {
		t.Fatalf("scope = %v, want widget + ok", scope)
	}
	if m, _ := got.data["mark"].(int); m != mark {
		t.Fatalf("mark = %v, want %d", got.data["mark"], mark)
	}
	ids, _ := got.data["widget_ids"].([]string)
	if len(ids) != 1 || ids[0] != "ok" {
		t.Fatalf("widget_ids = %v, want [ok]", got.data["widget_ids"])
	}
	stroke, _ := got.data["stroke"].(map[string]any)
	if stroke["tool"] != "pen" {
		t.Fatalf("stroke = %v, want the pen tool", got.data["stroke"])
	}
	if strokes := v.Overlay().Strokes(); len(strokes) != 1 || strokes[0].Mark != mark {
		t.Fatalf("strokes = %+v, want the stored mark", strokes)
	}
	// A click on the mark opens its box.
	if !v.OpenNote(mark) {
		t.Fatal("the stored mark opened no note box")
	}
	card := v.NoteCard()
	if card.Text() != "" || card.Caption() != "Note 1 · ok" || !card.RemoveShown() {
		t.Fatalf("box = %q %q remove=%v, want empty, Note 1 · ok, Remove", card.Text(), card.Caption(), card.RemoveShown())
	}
	v.SetNoteText("this button label is wrong")
	v.SaveNote()
	if open, _ := v.NoteOpen(); open {
		t.Fatal("Save left the note box open")
	}
	waitPump(t, v.update, func() bool { return fake.updateCount() == 1 && v.Annotations()[0].Body == "this button label is wrong" })
	if got := fake.updates[0]; got != "c-1|this button label is wrong" {
		t.Fatalf("update = %q", got)
	}
	if fake.postCount() != 1 {
		t.Fatalf("posts = %d, want 1", fake.postCount())
	}
}

// A box over three widgets carries all three and is stored with preview
// scope.
func TestAnnotate_BoxOverThreeWidgetsPostsPreviewScope(t *testing.T) {
	b := fixtureBundle()
	b.Alts[0].Source = `package pagedesigntest

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (root *Alt1) Build() {
	a := inputs.NewLabel("wa", "Alpha")
	root.AddChild(a)
	c := inputs.NewLabel("wb", "Beta")
	root.AddChild(c)
	d := inputs.NewLabel("wc", "Gamma")
	root.AddChild(d)
}
`
	v, fake := testAnnotateView(t, b, "")
	mark := v.CommitStroke(inputs.ToolBox, []inputs.Point{{X: 0.02, Y: 0.02}, {X: 0.98, Y: 0.98}})
	if mark <= 0 {
		t.Fatal("CommitStroke returned no mark")
	}
	waitPump(t, v.update, func() bool { return fake.postCount() == 1 && len(v.Annotations()) == 1 })
	v.OpenNote(mark)
	if c := v.NoteCard().Caption(); c != "Note 1 · whole preview" {
		t.Fatalf("caption = %q, want the whole preview for a three-widget box", c)
	}
	got := fake.lastPost()
	scope, _ := got.data["scope"].(map[string]any)
	if scope["kind"] != "preview" {
		t.Fatalf("scope = %v, want preview", scope)
	}
	ids, _ := got.data["widget_ids"].([]string)
	if len(ids) != 3 {
		t.Fatalf("widget_ids = %v, want the three widgets", got.data["widget_ids"])
	}
}

// Every drawn mark is kept, text or not: each posts once with an empty
// body and stays on the overlay, and no box opens.
func TestAnnotate_MarksWithoutTextAreKept(t *testing.T) {
	v, fake := testAnnotateView(t, fixtureBundle(), "")
	m1 := v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}})
	m2 := v.CommitStroke(inputs.ToolBox, []inputs.Point{{X: 0.5, Y: 0.5}, {X: 0.6, Y: 0.6}})
	m3 := v.CommitStroke(inputs.ToolArrow, []inputs.Point{{X: 0.3, Y: 0.7}, {X: 0.4, Y: 0.8}})
	if !(m1 < m2 && m2 < m3) {
		t.Fatalf("marks = %d %d %d, want increasing", m1, m2, m3)
	}
	waitPump(t, v.update, func() bool { return fake.postCount() == 3 && len(v.Annotations()) == 3 })
	for _, p := range fake.posts {
		if p.body != "" {
			t.Fatalf("body = %q, want empty", p.body)
		}
	}
	if got := len(v.Overlay().Strokes()); got != 3 {
		t.Fatalf("strokes = %d, want all three marks kept", got)
	}
	if open, _ := v.NoteOpen(); open {
		t.Fatal("drawing opened a note box")
	}
}

// Drawing while a box is open closes it by the close rule (saving its
// text) and opens none on the new mark.
func TestAnnotate_DrawClosesTheOpenBox(t *testing.T) {
	v, fake := testAnnotateView(t, fixtureBundle(), "")
	m1 := v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}})
	waitPump(t, v.update, func() bool { return len(v.Annotations()) == 1 })
	v.OpenNote(m1)
	v.SetNoteText("first")
	v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.5, Y: 0.5}, {X: 0.6, Y: 0.6}})
	if open, _ := v.NoteOpen(); open {
		t.Fatal("a box is open after drawing")
	}
	waitPump(t, v.update, func() bool { return fake.updateCount() == 1 && fake.postCount() == 2 })
	if fake.updates[0] != "c-1|first" {
		t.Fatalf("update = %q, want the first box saved", fake.updates[0])
	}
}

// A stored note opens with its text and Remove; an edit saves through
// UpdateAnnotation with the comment id and the new body; unchanged text
// makes no call.
func TestAnnotate_StoredNoteEditsThroughUpdate(t *testing.T) {
	b := fixtureBundle()
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "first", PreviewScope("alt1"), 1, inputs.ToolPen,
			[]inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}, nil, false),
	}
	v, fake := testAnnotateView(t, b, "")
	if !v.OpenNote(1) {
		t.Fatal("the stored mark opened no note box")
	}
	if card := v.NoteCard(); card.Text() != "first" || !card.RemoveShown() {
		t.Fatalf("box = %q remove=%v, want the stored text and Remove", card.Text(), card.RemoveShown())
	}
	v.SaveNote()
	v.update()
	if fake.updateCount() != 0 || fake.postCount() != 0 {
		t.Fatal("saving unchanged text made a call")
	}
	v.OpenNote(1)
	v.SetNoteText("first, but bigger")
	v.SaveNote()
	waitPump(t, v.update, func() bool { return fake.updateCount() == 1 && v.Annotations()[0].Body == "first, but bigger" })
	if got := fake.updates[0]; got != "c-1|first, but bigger" {
		t.Fatalf("update = %q", got)
	}
	// Emptying a stored note saves the empty text: the mark stays.
	v.OpenNote(1)
	v.SetNoteText("")
	v.CloseNote()
	waitPump(t, v.update, func() bool { return fake.updateCount() == 2 && v.Annotations()[0].Body == "" })
	if fake.updates[1] != "c-1|" || fake.resolveCount() != 0 {
		t.Fatalf("updates = %v resolves = %d, want the empty text saved", fake.updates, fake.resolveCount())
	}
	// Escape reverts a stored note's text.
	v.OpenNote(1)
	v.SetNoteText("never sent")
	v.DiscardNote()
	v.OpenNote(1)
	if got := v.NoteCard().Text(); got != "" {
		t.Fatalf("after Escape text = %q, want the stored text", got)
	}
}

// Remove resolves the comment and takes the mark off the overlay at once;
// the Erase tool on a stored mark does the same.
func TestAnnotate_RemoveAndEraseResolve(t *testing.T) {
	b := fixtureBundle()
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "one", PreviewScope("alt1"), 1, inputs.ToolPen,
			[]inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}, nil, false),
		annComment("c-2", "amy", "two", PreviewScope("alt1"), 2, inputs.ToolPen,
			[]inputs.Point{{X: 0.5, Y: 0.5}, {X: 0.6, Y: 0.6}}, nil, false),
	}
	v, fake := testAnnotateView(t, b, "")
	v.OpenNote(1)
	v.RemoveNote()
	for _, s := range v.Overlay().Strokes() {
		if s.Mark == 1 {
			t.Fatal("mark 1 still on the overlay right after Remove")
		}
	}
	if open, _ := v.NoteOpen(); open {
		t.Fatal("Remove left the box open")
	}
	waitPump(t, v.update, func() bool { return fake.resolveCount() == 1 })
	if fake.resolves[0] != "c-1" {
		t.Fatalf("resolves = %v", fake.resolves)
	}
	v.EraseMark(2)
	waitPump(t, v.update, func() bool { return fake.resolveCount() == 2 })
	if fake.resolves[1] != "c-2" {
		t.Fatalf("resolves = %v", fake.resolves)
	}
	if got := v.Overlay().Strokes(); len(got) != 0 {
		t.Fatalf("strokes = %+v, want none after removing both", got)
	}
	// Erasing a freshly drawn mark resolves the note it stored.
	m := v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.3, Y: 0.3}, {X: 0.4, Y: 0.4}})
	waitPump(t, v.update, func() bool { return fake.postCount() == 1 && len(v.Annotations()) == 3 })
	v.OpenNote(m)
	v.EraseMark(m)
	waitPump(t, v.update, func() bool { return fake.resolveCount() == 3 })
	if len(v.Overlay().Strokes()) != 0 {
		t.Fatalf("strokes = %d, want the erased mark gone", len(v.Overlay().Strokes()))
	}
	if open, _ := v.NoteOpen(); open {
		t.Fatal("erasing the open mark left its box open")
	}
}

// A failed remove puts the mark back and says why; a failed save keeps the
// mark and its text for another try.
func TestAnnotate_FailuresKeepMarkAndSayWhy(t *testing.T) {
	b := fixtureBundle()
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "one", PreviewScope("alt1"), 1, inputs.ToolPen,
			[]inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}, nil, false),
	}
	v, fake := testAnnotateView(t, b, "")
	fake.resolveErr = errors.New("server down")
	v.OpenNote(1)
	v.RemoveNote()
	waitPump(t, v.update, func() bool { return strings.Contains(v.Status(), "removing the note failed: server down") })
	if got := v.Overlay().Strokes(); len(got) != 1 || got[0].Mark != 1 {
		t.Fatalf("strokes = %+v, want mark 1 back", got)
	}
	v.EraseMark(1)
	waitPump(t, v.update, func() bool { return len(v.Overlay().Strokes()) == 1 })

	fake.postErr = errors.New("no network")
	m := v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.5, Y: 0.5}, {X: 0.6, Y: 0.6}})
	waitPump(t, v.update, func() bool { return strings.Contains(v.Status(), "saving the note failed: no network") })
	found := false
	for _, s := range v.Overlay().Strokes() {
		found = found || s.Mark == m
	}
	if !found {
		t.Fatal("a failed save took the mark away")
	}
	// The unsaved mark opens a box; a failed save there keeps the text.
	if !v.OpenNote(m) || v.NoteCard().RemoveShown() {
		t.Fatal("the unsaved mark opened no box, or offered Remove")
	}
	v.SetNoteText("try me again")
	v.SaveNote()
	waitPump(t, v.update, func() bool {
		v.mu.Lock()
		defer v.mu.Unlock()
		for _, p := range v.strokes {
			if p.stroke.Mark == m && !p.posting {
				return true
			}
		}
		return false
	})
	if !v.OpenNote(m) || v.NoteCard().Text() != "try me again" {
		t.Fatalf("reopened text = %q, want the typed text", v.NoteCard().Text())
	}
	fake.postErr = nil
	v.SaveNote()
	waitPump(t, v.update, func() bool { return fake.postCount() == 1 && len(v.Annotations()) == 2 })
}

// Outside review, and while a round runs, the overlay takes no input, the
// tools are absent and no note box opens.
func TestAnnotate_NoNoteOutsideReviewOrWhileRunning(t *testing.T) {
	b := fixtureBundle()
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "fix this", PreviewScope("alt1"), 1, inputs.ToolPen,
			[]inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}, nil, false),
	}
	v, _ := testAnnotateView(t, b, "building")
	if got := v.Overlay().Variant; got != inputs.DrawOverlayReadOnly {
		t.Fatalf("overlay variant = %v, want ReadOnly after review", got)
	}
	if v.toolRow.Base().IsVisible() {
		t.Error("tool group visible after review — it must be absent")
	}
	if v.OpenNote(1) {
		t.Error("a note box opened after review")
	}
	if v.CommitStroke(inputs.ToolPen, []inputs.Point{{X: 0.4, Y: 0.4}}) != 0 {
		t.Error("a mark was taken after review")
	}
	// ...while the same design in review takes input.
	w, _ := testAnnotateView(t, b, "review")
	if got := w.Overlay().Variant; got != inputs.DrawOverlayOverlay {
		t.Fatalf("overlay variant = %v, want Overlay in review", got)
	}
	if !w.toolRow.Base().IsVisible() {
		t.Error("tool group absent in review — it must be present")
	}
	if !w.OpenNote(1) {
		t.Fatal("no note box in review")
	}
	// A round starting closes the box and takes the tools away.
	w.mu.Lock()
	w.busy = true
	w.applyBusyLocked()
	w.mu.Unlock()
	if open, _ := w.NoteOpen(); open {
		t.Error("the note box stayed open with a round running")
	}
	if w.toolRow.Base().IsVisible() || w.OpenNote(1) {
		t.Error("tools or a note box while a round runs")
	}
}

// Reopening a ticket restores its open notes' marks; a settled note has
// no mark.
func TestAnnotate_ReopenRestoresOpenNotes(t *testing.T) {
	b := fixtureBundle()
	alt := "alt1"
	b.Annotations = []pagedesign.Annotation{
		annComment("c-1", "amy", "first", PreviewScope(alt), 1, inputs.ToolPen,
			[]inputs.Point{{X: 0.1, Y: 0.1}, {X: 0.2, Y: 0.2}}, nil, false),
		annComment("c-2", "bo", "second", AnnotationScope{Kind: "widget", Alt: alt, Target: "ok"}, 2, inputs.ToolArrow,
			[]inputs.Point{{X: 0.3, Y: 0.3}, {X: 0.4, Y: 0.4}}, []string{"ok"}, true),
	}
	v, _ := testAnnotateView(t, b, "")
	v.SetTicket("", "review", b)
	v.SetTicket("d-1", "review", b)
	strokes := v.Overlay().Strokes()
	if len(strokes) != 1 || strokes[0].Mark != 1 {
		t.Fatalf("restored strokes = %+v, want the open note's mark 1 only", strokes)
	}
	if !v.OpenNote(1) || v.NoteCard().Text() != "first" {
		t.Fatal("the restored mark does not open its note")
	}
}

// A comment whose resolution is resolved parses as resolved and drops out
// of the board; the stroke column round-trips tool, mark and points.
func TestAnnotate_ParseReadsResolutionAndStroke(t *testing.T) {
	alt := "alt1"
	scope := PreviewScope(alt)
	pts := []inputs.Point{{X: 0.1, Y: 0.25}, {X: 0.5, Y: 0.75}}
	anns := ParseAnnotations([]pagedesign.Annotation{
		annComment("c-1", "amy", "fix this", scope, 3, inputs.ToolArrow, pts, []string{"ok"}, true),
	})
	if len(anns) != 1 || !anns[0].Resolved {
		t.Fatalf("records = %+v, want one resolved", anns)
	}
	if r := anns[0]; r.Mark != 3 || r.Tool != inputs.ToolArrow || len(r.Points) != 2 || r.Points[1] != pts[1] || len(r.WidgetIDs) != 1 {
		t.Fatalf("record = %+v, want mark 3, arrow, both points, one widget", r)
	}
	if got := StrokesForAlt(anns, alt); len(got) != 0 {
		t.Fatalf("strokes = %+v, want none for a settled note", got)
	}
}

// The anchor input the live poster files carries the scope as kind, alt and
// target, the encoded stroke and the space-joined widget ids.
func TestAnnotate_AnchorInputColumns(t *testing.T) {
	scope := AnnotationScope{Kind: "widget", Alt: "alt1", Target: "ok"}
	anchor := AnnotationData(scope, 2, inputs.ToolPen, []inputs.Point{{X: 0.1, Y: 0.2}, {X: 0.3, Y: 0.4}}, []string{"ok", "cancel"})
	in := anchorInput("g-1", "c-7", anchor)
	if in["commentId"] != "c-7" || in["groupId"] != "g-1" || in["kind"] != "widget" || in["alt"] != "alt1" || in["target"] != "ok" {
		t.Fatalf("input = %v", in)
	}
	if in["stroke"] != "pen:2;M 0.1 0.2 L 0.3 0.4" || in["widgetIds"] != "ok cancel" {
		t.Fatalf("stroke/widgetIds = %v / %v", in["stroke"], in["widgetIds"])
	}
}

// Switching alternatives restores that alternative's strokes.
func TestAnnotate_SwitchingAlternativesRestoresStrokes(t *testing.T) {
	b := fixtureBundle()
	mk := func(alt string, mark int) pagedesign.Annotation {
		return annComment("c-"+alt, "amy", "on "+alt, PreviewScope(alt), mark, inputs.ToolPen,
			[]inputs.Point{{X: 0.1, Y: 0.1}}, nil, false)
	}
	b.Annotations = []pagedesign.Annotation{mk("alt1", 1), mk("alt2", 7)}
	v, _ := testAnnotateView(t, b, "")
	if got := len(v.Overlay().Strokes()); got != 1 {
		t.Fatalf("strokes = %d, want alt1's one", got)
	}
	v.PickAlternative("alt2")
	strokes := v.Overlay().Strokes()
	if len(strokes) != 1 || strokes[0].Mark != 7 {
		t.Fatalf("strokes = %+v, want alt2's mark 7", strokes)
	}
	if !v.OpenNote(7) || v.NoteCard().Text() != "on alt2" {
		t.Fatalf("note on mark 7 = %q, want alt2's note", v.NoteCard().Text())
	}
	if v.OpenNote(1) {
		t.Fatal("alt1's mark 1 opened a note while alt2 is picked")
	}
}
