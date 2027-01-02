package pages

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

const draftPage = `package pages

import (
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays the page out.
func (home *Home) Build() {
	home.SetLayout(layout.NewVerticalLayout(0))
	hello := inputs.NewLabel("hello", "From the model")
	home.AddChild(hello)
	ask := dialogs.NewDialog("ask")
	sure := inputs.NewLabel("sure", "Sure?")
	ask.AddChild(sure)
	home.AddChild(ask)
}
`

// draftDesigner has the page home with a draft design in the given state, and its draft
// open.
func draftDesigner(t *testing.T, state string) (*Designer, *fakeLinkClient, *fakeSendClient, string) {
	t.Helper()
	dir := t.TempDir()
	page := filepath.Join(dir, "pages", "home.glimmer.go")
	seedGlimmerFile(t, page)
	des := designs.FileDesign{ID: "d-1", Name: "Home", State: state, Executor: designs.ExecutorDraft, File: "pages/home.glimmer.go", Repo: "x"}
	lc := &fakeLinkClient{rows: []designs.FileDesign{des}, byID: map[string]designs.FileDesign{"d-1": des}}
	sc := &fakeSendClient{bundle: designs.Bundle{TicketID: "d-1", Name: "Home", State: state, Repo: "x", File: des.File,
		Draft: draftPage, DraftBefore: strings.Replace(draftPage, "From the model", "Before the round", 1), DraftSamples: json.RawMessage(`{"gone":[["a"]]}`),
		Annotations: []pagedesign.Annotation{{ID: "n1", Body: "Too busy", Data: json.RawMessage(`{"scope":{"kind":"board","alt":"draft","target":"draft","stroke":"box 1 0.1,0.1 0.3,0.2"}}`)}}}}
	d := sendDesigner(t, dir, lc, sc)
	d.OpenCanvasTab(page)
	waitLink(t, d, "the page's design", func() bool { return linkText(t, d) == "Design: Home · "+state })
	if d.sendShown {
		t.Error("the page itself can be sent, which starts the design over")
	}
	d.linkActionFn()
	testwait.UntilDo(t, 5*time.Second, "the draft", d.drainUI, func() bool { return d.draftOf(d.canvas) != nil })
	return d, lc, sc, page
}

func setState(lc *fakeLinkClient, state string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	des := lc.byID["d-1"]
	des.State = state
	lc.byID["d-1"] = des
}

func (f *fakeSendClient) draft() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bundle.Draft
}

func hello(c *widgets.Canvas) string {
	return core.FindByID(c, "hello").(*inputs.Label).Text
}

func setHello(c *widgets.Canvas, text string) {
	c.Doc().FindByID("hello").Props["Text"] = text
	c.FireMutate()
}

// The person edits the draft, saves it, sends it and sees the model's answer; the page of
// the project stays as it is all along.
func TestDraft_EditSendAndUndo(t *testing.T) {
	d, lc, sc, page := draftDesigner(t, "review")
	c, dt := d.canvas, d.draftOf(d.canvas)
	was, _ := os.ReadFile(page)
	waitSendShown(t, d, "the send row", true)

	testwait.UntilDo(t, 5*time.Second, "the picture's note", d.drainUI, func() bool { return len(d.activeFileNotes().OpenNotes()) == 1 })
	if n := d.activeFileNotes().OpenNotes()[0]; n.Text != "Too busy" {
		t.Errorf("the note is %+v", n)
	}
	setHello(c, "By hand")
	if got := linkText(t, d); !strings.Contains(got, "not saved") {
		t.Errorf("with edits the bar says %q", got)
	}
	if err := d.saveCanvasAt(d.canvasIndex(c)); err != nil {
		t.Fatal(err)
	}
	testwait.UntilDo(t, 5*time.Second, "the save", d.drainUI, func() bool { return !dt.saving })
	if !strings.Contains(sc.draft(), `"By hand"`) || c.IsDirty() {
		t.Fatalf("saved, dirty %v:\n%s", c.IsDirty(), sc.draft())
	}

	setHello(c, "By hand, twice") // not saved: sending saves it first
	setState(lc, "designing")
	d.sendForRound()
	testwait.UntilDo(t, 5*time.Second, "the round", d.drainUI, func() bool { sc.mu.Lock(); defer sc.mu.Unlock(); return sc.calls == 1 })
	if !strings.Contains(sc.draft(), `"By hand, twice"`) || sc.source != "" {
		t.Errorf("the round has source %q and draft:\n%s", sc.source, sc.draft())
	}
	if !c.Locked() || c.Undo() || c.Delete("hello") {
		t.Error("the draft can be edited while the model works on it")
	}

	edited := sc.draft()
	sc.mu.Lock()
	sc.bundle.DraftLost = []string{`gone: hello := inputs.NewLabel("hello", "By hand, twice")`}
	sc.bundle.DraftBefore, sc.bundle.Draft = edited, strings.Replace(edited, "By hand, twice", "Second round", 1)
	sc.mu.Unlock()
	setState(lc, "review")
	var told string
	d.statusChanged.Subscribe(func(n notify.Note) { told = n.Text })
	look := func() { d.linkNextPoll = time.Time{}; d.pollLinkBar(); d.drainUI() }
	testwait.UntilDo(t, 5*time.Second, "the new draft", look, func() bool { return dt.state == "review" })
	if got := hello(c); got != "Second round" || c.Locked() || c.IsDirty() {
		t.Errorf("after the round it says %q, locked %v, dirty %v", got, c.Locked(), c.IsDirty())
	}

	if got := linkText(t, d); got != "The round overrode hello" {
		t.Errorf("after the round the bar says %q", got)
	}
	if told != "The round overrode hello" {
		t.Errorf("after the round the notification says %q", told)
	}

	undo, _ := core.FindByID(d, "designer-link-undo").(*inputs.Button)
	if undo == nil || !undo.IsVisible() {
		t.Fatal("no way to take the round back")
	}
	undo.TriggerClick()
	testwait.UntilDo(t, 5*time.Second, "the undo", d.drainUI, func() bool { return !dt.saving })
	if got := linkText(t, d); got != "Saved" {
		t.Errorf("after the undo the bar says %q", got)
	}
	if got := hello(c); got != "By hand, twice" || sc.draft() != edited {
		t.Errorf("after the undo it says %q and the server has:\n%s", got, sc.draft())
	}
	if now, _ := os.ReadFile(page); string(now) != string(was) {
		t.Errorf("the project's page changed:\n%s", now)
	}
	root := draftRoot(c.Path, dt.file)
	d.removeCanvasTab(d.canvasIndex(c))
	if _, err := os.Stat(root); !os.IsNotExist(err) || len(d.drafts) != 0 {
		t.Errorf("the closed draft left %v, %d", err, len(d.drafts))
	}
}

// Stop gives back the draft to edit, and what was asked.
func TestDraft_Stop(t *testing.T) {
	d, lc, sc, _ := draftDesigner(t, "review")
	c, dt := d.canvas, d.draftOf(d.canvas)
	waitSendShown(t, d, "the send row", true)
	_, _, textIn, _ := d.sendRow()
	textIn.SetText("Less busy")
	setState(lc, "designing")
	d.sendForRound()
	testwait.UntilDo(t, 5*time.Second, "the round", d.drainUI, func() bool { return c.Locked() && textIn.Text() == "" })
	_, _, btn := d.linkBar()
	if btn.Text != "Stop" {
		t.Fatalf("while the model works the button says %q", btn.Text)
	}
	btn.TriggerClick()
	setState(lc, "review")
	look := func() { d.linkNextPoll = time.Time{}; d.pollLinkBar(); d.drainUI() }
	testwait.UntilDo(t, 5*time.Second, "the draft back", look, func() bool { return dt.state == "review" })
	if sc.stops != 1 || c.Locked() || textIn.Text() != "Less busy" {
		t.Errorf("%d stops, locked %v, text %q", sc.stops, c.Locked(), textIn.Text())
	}
}

// A save that the server refuses is said, and starts no round.
func TestDraft_RefusedSave(t *testing.T) {
	d, _, sc, _ := draftDesigner(t, "review")
	dt := d.draftOf(d.canvas)
	waitSendShown(t, d, "the send row", true)
	sc.mu.Lock()
	sc.saveErr = errors.New("it does not draw")
	sc.mu.Unlock()
	setHello(d.canvas, "By hand")
	d.sendForRound()
	testwait.UntilDo(t, 5*time.Second, "the refusal", d.drainUI, func() bool { return dt.failed != "" })
	if sc.calls != 0 || !strings.Contains(linkText(t, d), "Not saved") || d.canvas.Locked() {
		t.Errorf("%d rounds, %q, locked %v", sc.calls, linkText(t, d), d.canvas.Locked())
	}
}

// An approved draft is there to look at, until the person takes it back to edit. No round
// runs for that.
func TestDraft_ApprovedReopens(t *testing.T) {
	d, lc, sc, _ := draftDesigner(t, "handoff")
	c, dt := d.canvas, d.draftOf(d.canvas)
	again, _ := core.FindByID(d, "designer-link-reopen").(*inputs.Button)
	if !c.Locked() || !strings.Contains(linkText(t, d), "to look at only") || again == nil || !again.IsVisible() {
		t.Fatalf("locked %v, %q, button %v", c.Locked(), linkText(t, d), again)
	}
	setState(lc, "review")
	again.TriggerClick()
	testwait.UntilDo(t, 5*time.Second, "the draft open for editing", d.drainUI, func() bool { return dt.state == "review" })
	if sc.reopens != 1 || sc.calls != 0 || c.Locked() || again.IsVisible() || !d.sendShown {
		t.Errorf("%d reopened, %d rounds, locked %v, button %v, send row %v", sc.reopens, sc.calls, c.Locked(), again.IsVisible(), d.sendShown)
	}
}

func TestLostNames(t *testing.T) {
	for want, lines := range map[string][]string{
		"the page":           {"gone: // a remark"},
		"ok btn and title":   {`gone: ok_btn := inputs.NewButton("ok-btn", "Send")`, `back: ok_btn.SetVisible(false)`, `gone: title.Text = "x"`},
		"title":              {"gone: page.AddChild(title)"},
		"a, b, c and 2 more": {"gone: a.X()", "gone: b.X()", "gone: c.X()", "gone: d.X()", "gone: e.X()"},
	} {
		if got := lostNames(lines); got != want {
			t.Errorf("%q says %q, want %q", lines, got, want)
		}
	}
}

// A page shows at its own width, smaller where there is no room, and what the pointer and
// the notes meet on the screen is what is there on the page.
func TestDraft_FullWidthScaled(t *testing.T) {
	d, _, sc, _ := draftDesigner(t, "review")
	c := d.canvas
	f, _ := d.canvasTabs.Stack().PageAt(d.canvasTabs.Active()).(*widgets.CanvasFrame)
	if f == nil {
		t.Fatal("the tab has no frame")
	}
	f.Layout(render.Rect{X: 100, Y: 50, W: 600, H: 400})
	if b := c.Bounds(); b.W != 1200 || b.H != 800 || f.Scale() != 0.5 {
		t.Fatalf("in 600x400 the page is %v at %v", b, f.Scale())
	}
	on := c.FindCanvasNode("hello").Bounds()
	at := f.LocalToScreen(render.Point{X: on.X + 4, Y: on.Y + on.H/2})
	if at.X < 100 || at.Y < 50 || at.X > 700 || at.Y > 450 {
		t.Fatalf("the label shows at %v", at)
	}
	hit := dispatch.HitTest(f, render.Point(at))
	for hit != nil && hit.ID() != "canvas_hello" {
		hit = hit.Parent()
	}
	if hit == nil {
		t.Errorf("nothing of the label at %v", at)
	}

	// The note is about the label, wherever the picture had it.
	sc.mu.Lock()
	sc.bundle.Annotations = []pagedesign.Annotation{{ID: "n1", Body: "Too busy", Data: json.RawMessage(
		`{"scope":{"kind":"board","alt":"draft","target":"draft","stroke":"box:1;M 0.4 0.4 L 0.6 0.5;0.4 0.4 0.2 0.1 hello"}}`)}}
	sc.mu.Unlock()
	d.loadFileNotesBundle("d-1")
	fn := d.activeFileNotes()
	marks := func() []inputs.Stroke { fn.Update(); return fn.Overlay().Strokes() }
	testwait.UntilDo(t, 5*time.Second, "the note", d.drainUI, func() bool { return fn.NoteNode(1) == "hello" && len(marks()) == 1 })
	around := func(when string) {
		t.Helper()
		m := marks()
		if len(m) != 1 {
			t.Fatalf("%s: %d marks", when, len(m))
		}
		on, cr := c.FindCanvasNode("hello").Bounds(), fn.Overlay().ContentRect()
		x, y := m[0].Points[1].X*float64(cr.W)+float64(cr.X), m[0].Points[1].Y*float64(cr.H)+float64(cr.Y)
		if math.Abs(x-float64(on.X+on.W)) > 1 || math.Abs(y-float64(on.Y+on.H)) > 1 {
			t.Errorf("%s: the mark ends at %v,%v and the label is %v", when, x, y, on)
		}
	}
	around("on opening")
	f.Layout(render.Rect{X: 100, Y: 50, W: 900, H: 300})
	around("in another size")
	f.Layout(render.Rect{X: 100, Y: 50, W: 1400, H: 300})
	if c.Bounds() != f.Bounds() {
		t.Errorf("with room the page is %v in %v", c.Bounds(), f.Bounds())
	}
	around("at its real size")
	c.ShowPart("ask")
	if got := marks(); len(got) != 0 {
		t.Errorf("with a dialog in its place the page's note still shows: %v", got)
	}
	d.noteActivated(fn.OpenNotes()[0])
	if open, mark := fn.NoteOpen(); !open || mark != 1 || c.ShownPart() != "" {
		t.Errorf("picking the note opens %v %d, showing %q", open, mark, c.ShownPart())
	}
}

// The canvas shows the page or one of its dialogs, and the one with what is selected.
func TestDesigner_ShowsOnePart(t *testing.T) {
	d, _, _, _ := draftDesigner(t, "review")
	c := d.canvas
	choice, _ := core.FindByID(d, "designer-parts-choice").(*inputs.ComboBox)
	visible := func(id string) bool { return c.FindCanvasNode(id).Base().IsVisible() }
	if choice == nil || len(c.Parts()) != 2 || !visible("hello") || visible("ask") {
		t.Fatalf("parts %v, hello %v, ask %v", c.Parts(), visible("hello"), visible("ask"))
	}
	d.partPicked(1)
	if visible("hello") || !visible("ask") {
		t.Error("picking the dialog does not show it alone")
	}
	c.SelectNode("hello")
	if !visible("hello") || visible("ask") || choice.Selected != 0 {
		t.Errorf("selecting on the page shows hello %v, ask %v, choice %d", visible("hello"), visible("ask"), choice.Selected)
	}
}
