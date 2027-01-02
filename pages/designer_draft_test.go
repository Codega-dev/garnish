package pages

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/designs"
	"example.com/garnish/app/pagedesign"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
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
	sc.bundle.DraftBefore, sc.bundle.Draft = edited, strings.Replace(edited, "By hand, twice", "Second round", 1)
	sc.mu.Unlock()
	setState(lc, "review")
	look := func() { d.linkNextPoll = time.Time{}; d.pollLinkBar(); d.drainUI() }
	testwait.UntilDo(t, 5*time.Second, "the new draft", look, func() bool { return dt.state == "review" })
	if got := hello(c); got != "Second round" || c.Locked() || c.IsDirty() {
		t.Errorf("after the round it says %q, locked %v, dirty %v", got, c.Locked(), c.IsDirty())
	}

	undo, _ := core.FindByID(d, "designer-link-undo").(*inputs.Button)
	if undo == nil || !undo.IsVisible() {
		t.Fatal("no way to take the round back")
	}
	undo.TriggerClick()
	testwait.UntilDo(t, 5*time.Second, "the undo", d.drainUI, func() bool { return !dt.saving })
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
	if sc.calls != 0 || !strings.Contains(linkText(t, d), "not saved") || d.canvas.Locked() {
		t.Errorf("%d rounds, %q, locked %v", sc.calls, linkText(t, d), d.canvas.Locked())
	}
}

// An approved draft is there to look at.
func TestDraft_ApprovedIsLocked(t *testing.T) {
	d, _, _, _ := draftDesigner(t, "handoff")
	if !d.canvas.Locked() || !strings.Contains(linkText(t, d), "to look at only") {
		t.Errorf("locked %v, %q", d.canvas.Locked(), linkText(t, d))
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
