package pages

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/widgets"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

// These tests are about the rule that no tab closes with edits unless they are kept or the
// person gave them up, and that nobody else sees them.

// overlays has the test's dialogs known to overlay.Widgets.
func overlays(t *testing.T) {
	d := dispatch.NewDispatcher()
	d.AttachOverlayLayer(overlay.NewLayer())
	was := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(was) })
}

// noSignIn removes the sign-in as another tab does, or a server that no longer takes it.
func (w *web) noSignIn() {
	w.t.Helper()
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1"}); err != nil {
		w.t.Fatal(err)
	}
	w.Update()
	if w.d.projectRoot != "" || w.tabs() != 0 {
		w.t.Errorf("the first frame without a sign-in shows project %q and %d tabs", w.d.projectRoot, w.tabs())
	}
	w.until("the end of the sign-in", func() bool { return !w.server.coming && !w.server.stale })
}

// The server stops taking the key while the project is open and nobody asks for anything:
// the next look at the server ends the sign-in, and the edits are kept.
func TestServerProject_KeyIsRevoked(t *testing.T) {
	overlays(t)
	defer authstate.Reset()
	w := newWeb(t)
	w.signIn("ann")
	w.openLab()
	w.edit(homeLabel, "Mine")
	w.revoked.Store("ann")
	w.until("the end of the sign-in", func() bool { return !appsettings.Load().HasDataToken() && w.server.token == "" && !w.server.coming })
	w.nothingOf("ann")

	// She signs in again, with another key, and a late answer about the old one comes.
	authstate.Reset() // as cmd/garnish does
	who := w.server.seam.who
	w.server.seam.who = func(ctx context.Context, token string) (string, error) { return who(ctx, "ann") }
	w.signIn("ann again")
	authstate.FailKey("ann")
	w.until("the edits", func() bool { return w.tabs() == 1 && w.entry() != nil && w.entry().IsDirty() })
	if got := w.text(w.entry(), homeLabel); got != "Mine" || !appsettings.Load().HasDataToken() {
		t.Errorf("the page says %q, signed in %v", got, appsettings.Load().HasDataToken())
	}
}

func (w *web) tabs() int { return w.d.canvasTabs.Stack().Count() }

// entry is the tab of the entry page, nil when there is none.
func (w *web) entry() *widgets.Canvas {
	return w.d.canvasOf(filepath.Join(w.d.projectRoot, "pages/main_widget.glimmer.go"))
}

func (w *web) text(c *widgets.Canvas, node string) string {
	w.t.Helper()
	n := c.Doc().FindByID(node)
	if n == nil {
		w.t.Fatalf("no %s", node)
	}
	s, _ := n.Props["text"].(string)
	return s
}

// untitled begins a page with one label, which says text.
func (w *web) untitled(text string) *widgets.Canvas {
	w.t.Helper()
	w.d.OpenCanvasTab("")
	c := w.d.canvas
	c.Instantiate("Label", map[string]any{"text": text}, c.Doc().Root.ID, 0)
	c.FireMutate()
	return c
}

func (w *web) untitledText() string {
	text := ""
	w.d.eachCanvas(func(_ int, c *widgets.Canvas) {
		if c.Path == "" && c.IsDirty() && len(c.Doc().Root.Children) > 0 {
			text, _ = c.Doc().Root.Children[0].Props["text"].(string)
		}
	})
	return text
}

func (w *web) nothingOf(who string) {
	w.t.Helper()
	line := core.FindByID(w, topBarServerID).(*inputs.Button)
	if w.d.projectRoot != "" || w.tabs() != 0 || w.menu("Close project") != nil || strings.Contains(w.notes(), "main_widget") {
		w.t.Errorf("%s's work is there: project %q, %d tabs, the bar says %q, notes %q", who, w.d.projectRoot, w.tabs(), line.Text, w.notes())
	}
	for _, v := range catalog.CustomVariants() {
		if v.Name == "AnnsOwn" {
			w.t.Errorf("%s's variant is there", who)
		}
	}
}

func TestServerProject_SignInEndsWithEdits(t *testing.T) {
	overlays(t)
	w := newWeb(t)
	w.signIn("ann")
	w.openLab()
	root, page := w.server.seam.root, w.omni.Files("")[entryPage]
	w.edit(homeLabel, "Mine")
	w.untitled("Begun")
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "AnnsOwn"})
	w.d.closeCanvasTab(0)
	if len(overlay.Widgets()) != 1 {
		t.Fatal("no question about the tab")
	}

	// Somebody else signs in, in another tab of the browser.
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1", APIKey: "bea"}); err != nil {
		t.Fatal(err)
	}
	w.Update()
	w.nothingOf("ann")
	for _, o := range overlay.Widgets() {
		if d, ok := o.(*dialogs.Dialog); ok {
			t.Errorf("dialog %s is still open", d.ID())
		}
	}
	w.signIn2("bea")
	w.nothingOf("ann")
	if left, _ := os.ReadDir(root); len(left) > 0 {
		t.Errorf("bea's copy has %v", left)
	}
	if len(w.omni.Drafts()) > 0 {
		t.Error("edits that were not saved were sent")
	}

	// The page changes meanwhile. Ann has the edits back as edits, and is asked when they clash.
	w.omni.Push("", theirs(page, "Welcome to your new project", "Theirs"))
	w.signIn2("ann")
	w.until("the tabs", func() bool { return w.tabs() == 2 })
	c := w.entry()
	if got := w.text(c, homeLabel); got != "Mine" || !c.IsDirty() || w.untitledText() != "Begun" || w.tabs() != 2 {
		t.Fatalf("ann has %q, dirty %v, untitled %q, %d tabs", got, c.IsDirty(), w.untitledText(), w.tabs())
	}
	if _, ok := glimcat.LookupVariant("Label", "AnnsOwn"); !ok {
		t.Error("the variant is gone")
	}
	if !strings.Contains(w.notes(), "Your edits of main_widget.glimmer.go, an untitled page are back.") {
		t.Errorf("notes %q", w.notes())
	}
	if _, err := os.Stat(filepath.Join(root, "edits.json")); !os.IsNotExist(err) {
		t.Errorf("the edits are still put away: %v", err)
	}
	if !c.Undo() || c.IsDirty() || w.text(c, homeLabel) != "Welcome to your new project" || !c.Redo() || !c.IsDirty() {
		t.Error("Undo does not lead to the page without the edits")
	}
	if err := os.WriteFile(c.Path, []byte(strings.Replace(page, "Welcome to your new project", "Theirs", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	w.d.canvasTabs.Select(w.d.canvasIndex(c))
	w.save()
	files := w.server.dialog("server-files-dialog")
	if !files.IsOpen() || !strings.Contains(string(w.server.filed.theirs), `"Theirs"`) || !strings.Contains(string(w.server.filed.mine), `"Mine"`) {
		t.Fatalf("no question, notes %q", w.notes())
	}

	// The sign-in ends while the question is there, by itself this time.
	w.noSignIn()
	if files.IsOpen() || !strings.Contains(w.notes(), "Not on the server yet: 2 changes") {
		t.Errorf("dialog open %v, notes %q", files.IsOpen(), w.notes())
	}
	w.signIn2("ann")
	w.until("the tabs", func() bool { return w.tabs() == 2 })
	c = w.entry()
	w.d.canvasTabs.Select(w.d.canvasIndex(c))
	w.save()
	if !files.IsOpen() {
		t.Fatalf("the clash is forgotten, notes %q", w.notes())
	}
	w.server.settle(true)
	w.bar("Saved to draft")
	if !w.has(w.draft(), `"Mine"`)() {
		t.Error("what the person kept is not in the draft")
	}

	// A page is discarded or deleted under a tab with edits.
	w.edit(homeLabel, "Later")
	w.omni.Discard(w.draft())
	w.bar("The draft is gone")
	if !c.IsDirty() || w.text(c, homeLabel) != "Later" {
		t.Error("the draft's end took the edits along")
	}
	if err := os.Remove(c.Path); err != nil {
		t.Fatal(err)
	}
	w.d.filesChanged([]projectsync.FileChange{{Path: entryPage, File: c.Path}})
	if w.d.canvasIndex(c) < 0 || !c.IsDirty() {
		t.Fatal("the file's end took the edits along")
	}
	w.noSignIn()
	w.signIn2("ann")
	w.until("the page without a file", func() bool {
		c = w.entry()
		return c != nil && c.IsDirty()
	})
	if got := w.text(c, homeLabel); got != "Later" {
		t.Errorf("it says %q", got)
	}
}

// Where the browser stores nothing, or the page cannot be written, the edits stay in the tab
// of the browser, which must not be closed then.
func TestServerProject_EditsThatCannotBeStored(t *testing.T) {
	w := newWeb(t)
	w.untitled("Before")
	w.signIn("ann")
	if w.untitledText() != "Before" || w.tabs() != 1 {
		t.Fatal("the page that was begun before the sign-in is gone")
	}
	w.openLab()
	w.noStore.Store(true)
	w.edit(homeLabel, "Mine")
	w.noSignIn()
	if !strings.Contains(w.notes(), "Neither sent nor stored: 2 changes only in this tab") {
		t.Errorf("notes %q", w.notes())
	}
	w.nothingOf("ann")
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1", APIKey: "bea"}); err != nil {
		t.Fatal(err)
	}
	w.bar("No projects")
	if why := w.menu("No projects").Detail; !strings.Contains(why, "whoever was signed in before") {
		t.Errorf("bea is told %q", why)
	}
	w.nothingOf("ann")
	w.signIn2("ann")
	if w.entry() == nil || w.text(w.entry(), homeLabel) != "Mine" || w.untitledText() != "Before" {
		t.Fatalf("%d tabs, untitled %q", w.tabs(), w.untitledText())
	}

	// Two widgets of one name: no save takes such a page.
	w.noStore.Store(false)
	w.d.canvasTabs.Select(w.d.canvasIndex(w.entry()))
	w.entry().Doc().FindByID(settingsLabel).ID = homeLabel
	w.noSignIn()
	if !w.unsaved || !strings.Contains(w.notes(), "Edits that could not be stored: 1 page only in this tab") {
		t.Errorf("unsaved %v, notes %q", w.unsaved, w.notes())
	}
	w.signIn2("bea")
	w.nothingOf("ann")
	if !w.unsaved {
		t.Error("the browser may close the tab without a question")
	}
	w.signIn2("ann")
	if w.entry() == nil || w.text(w.entry(), homeLabel) != "Mine" || w.untitledText() != "Before" || len(w.server.held) > 0 {
		t.Fatalf("%d tabs, untitled %q, held %d", w.tabs(), w.untitledText(), len(w.server.held))
	}

	// Another tab of the browser has the copy: there is nowhere to put a page.
	w.d.dropEdits()
	w.noSignIn()
	w.otherTab.Store(true)
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1", APIKey: "ann"}); err != nil {
		t.Fatal(err)
	}
	w.bar("Open in another tab")
	c := w.untitled("Second tab")
	w.server.retry = w.server.retry.Add(-retryAfter)
	w.until("another try", func() bool { return !w.server.coming })
	if w.d.canvas != c || !c.IsDirty() {
		t.Error("trying again took the page away")
	}
	w.noSignIn()
	if !w.unsaved {
		t.Error("the browser may close the tab without a question")
	}
	w.otherTab.Store(false)
	w.signIn2("bea")
	w.nothingOf("ann")
	w.signIn2("ann")
	if w.untitledText() != "Second tab" {
		t.Errorf("ann has %q", w.untitledText())
	}
}

// What the person edits while a project is being put away is not part of what they gave up.
func TestServerProject_EditsWhileItCloses(t *testing.T) {
	overlays(t)
	w := newWeb(t)
	w.signIn("ann")
	w.openLab()

	// The dialog about a tab means that tab, also when another one closes meanwhile.
	w.d.OpenCanvasTab(w.entry().Path)
	first, second := w.untitled("First"), w.untitled("Second")
	w.d.confirmCloseCanvasTab(first)
	w.d.removeCanvas(w.entry())
	core.FindByID(w.confirm(), "canvas-close-discard").(*inputs.Button).TriggerClick()
	if w.d.canvasIndex(first) >= 0 || w.d.canvasIndex(second) < 0 {
		t.Fatal("the wrong tab was closed")
	}
	w.d.dropEdits()

	// Closing the project.
	w.d.OpenCanvasTab(filepath.Join(w.d.projectRoot, "pages/main_widget.glimmer.go"))
	w.edit(homeLabel, "Saved")
	w.save()
	w.d.canvas.SelectNode(homeLabel)
	asksForOne := core.FindByID(w.d.inspectorChrome, "selectAWidget").Base()
	if w.d.refreshInspector(); asksForOne.IsVisible() {
		t.Fatal("the inspector shows no label")
	}
	w.server.closeProject()
	if w.d.projectRoot != "" || w.tabs() != 0 {
		t.Error("the project can be edited while it closes")
	}
	if !asksForOne.IsVisible() {
		t.Error("the inspector still shows a widget of the closed project")
	}
	w.untitled("Begun meanwhile")
	w.until("the project to close", func() bool { return w.server.host.State().Project == nil && w.server.cancel == nil })
	if w.untitledText() != "Begun meanwhile" {
		t.Error("the page is gone")
	}

	// Opening another one takes that page along; edits of a project that the person did not
	// give up wait in it.
	w.openLab()
	if w.untitledText() != "Begun meanwhile" {
		t.Error("the page is gone after opening")
	}
	w.d.canvasTabs.Select(w.d.canvasIndex(w.entry()))
	w.edit(homeLabel, "Not given up")
	old := ""
	if err := w.server.host.Open(t.Context(), "old", &old); err != nil {
		t.Fatal(err)
	}
	w.server.follow(false)
	if w.entry() != nil || !strings.HasSuffix(w.d.projectRoot, "old") {
		t.Fatalf("project %q", w.d.projectRoot)
	}
	w.until("the edits to be put away", func() bool { return len(w.server.held) == 0 })
	if err := w.server.host.Open(t.Context(), "lab", nil); err != nil {
		t.Fatal(err)
	}
	w.server.follow(false)
	if w.entry() == nil || w.text(w.entry(), homeLabel) != "Not given up" || w.untitledText() != "Begun meanwhile" {
		t.Errorf("%d tabs, untitled %q", w.tabs(), w.untitledText())
	}

	// Work that is given up too late has happened: the Designer goes along.
	w.d.dropEdits()
	w.server.work(func(context.Context) error { return w.server.host.Open(context.Background(), "old", &old) }, func(error) { t.Error("done") })
	w.server.stopWork()
	w.until("the other project", func() bool { return strings.HasSuffix(w.d.projectRoot, "old") })

	// Signing out: what is begun before the end is held for the person.
	w.server.leave(func() { _ = appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1"}) })
	w.untitled("Last")
	w.until("the end of the sign-in", func() bool { return !appsettings.Load().HasDataToken() && !w.server.coming })
	w.signIn2("bea")
	w.nothingOf("ann")
	w.signIn2("ann")
	if w.untitledText() != "Last" {
		t.Errorf("ann has %q", w.untitledText())
	}
}

// confirm is the dialog about closing a tab.
func (w *web) confirm() *dialogs.Dialog {
	for _, o := range overlay.Widgets() {
		if d, ok := o.(*dialogs.Dialog); ok && d.ID() == "canvas-close-confirm" {
			return d
		}
	}
	w.t.Fatal("no question about the tab")
	return nil
}

// The variants of a folder are shared by its tabs. What one tab changed in them stays when
// another tab is loaded, and it is kept with that tab's edits.
func TestServerProject_EditsOfVariants(t *testing.T) {
	w := newWeb(t)
	file := func(summary string) string {
		src, err := variantio.EmitChecked(variantio.Package{Name: "screens"}, []catalog.Variant{{Base: "Label", Name: "AnnsOwn", Summary: summary}})
		if err != nil {
			t.Fatal(err)
		}
		return string(src)
	}
	theirs := strings.Replace(file("theirs"), "package screens", "package pages", 1)
	page := w.omni.Files("")[entryPage]
	a := strings.Replace(strings.Replace(page, "mainWidget *MainWidget", "mainWidget *A", 1), "package pages", "package screens", 1)
	w.omni.Push("", map[string]string{"lab/screens/a.glimmer.go": a, "lab/screens/b.glimmer.go": strings.Replace(a, "*A)", "*B)", 1),
		"lab/screens/" + variantio.FileName: file("server"), "lab/pages/" + variantio.FileName: theirs})
	w.signIn("ann")
	w.openLab()
	summary := func() string {
		for _, v := range catalog.CustomVariants() {
			if v.Name == "AnnsOwn" {
				return v.Summary
			}
		}
		return "none"
	}
	dir := filepath.Join(w.d.projectRoot, "screens")
	w.d.OpenCanvasTab(filepath.Join(dir, "a.glimmer.go"))
	if summary() != "server" {
		t.Fatalf("the variant is %q", summary())
	}
	w.edit(homeLabel, "Mine")
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "AnnsOwn", Summary: "mine"})
	w.d.OpenCanvasTab(filepath.Join(dir, "b.glimmer.go"))
	if err := w.d.reloadCanvas(w.d.canvas); err != nil || summary() != "mine" {
		t.Fatalf("another tab made the variant %q, %v", summary(), err)
	}

	w.signIn2("bea")
	w.nothingOf("ann")
	w.signIn2("ann")
	c := w.d.canvasOf(filepath.Join(dir, "a.glimmer.go"))
	if c == nil || !c.IsDirty() || summary() != "mine" {
		t.Fatalf("ann has %v, the variant is %q", c, summary())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, variantio.FileName)); string(b) != file("server") {
		t.Error("the file is another one without a save")
	}
	w.save()
	if b, _ := os.ReadFile(filepath.Join(dir, variantio.FileName)); string(b) != file("mine") {
		t.Errorf("notes %q, saved:\n%s", w.notes(), b)
	}

	// A save of a page beside variants that it does not change sends none.
	w.d.OpenCanvasTab(filepath.Join(w.d.projectRoot, "pages/main_widget.glimmer.go"))
	w.edit(homeLabel, "Mine")
	w.save()
	w.until("the page to be sent", func() bool { return w.has(w.draft(), `"Mine"`)() })
	if got := w.omni.Files(w.draft())["lab/pages/"+variantio.FileName]; got != theirs {
		t.Errorf("the server has\n%s", got)
	}
}
