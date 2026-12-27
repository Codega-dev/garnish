package pages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/docpage"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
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
	w.key("")
	w.Update()
	w.nothingOf("the person before")
	w.until("the page to go", func() bool { return w.gone })
	if w.unsaved {
		w.t.Error("the browser asks before it loads the page")
	}
}

// The server stops taking the key while the project is open and nobody asks for anything:
// the next look at the server ends the sign-in, and the edits are kept.
func TestServerProject_KeyIsRevoked(t *testing.T) {
	overlays(t)
	defer authstate.Reset()
	w := newWeb(t, "ann")
	w.signIn("ann")
	w.openLab()
	w.edit(homeLabel, "Mine")
	w.revoked.Store("ann")
	w.until("the page to go", func() bool { return w.gone })
	w.nothingOf("ann")
	if appsettings.Load().HasDataToken() || w.loads != 1 || !strings.Contains(w.goodbye, "1 change, kept in this browser") {
		t.Errorf("loaded %d times, goodbye %q", w.loads, w.goodbye)
	}

	// She signs in again with a key that is refused at once as well. That is one more page,
	// which is the one to sign in, and not one after the other.
	authstate.Reset() // as cmd/garnish does
	w.who = func(context.Context, string) (string, error) { return "id of ann", nil }
	w.revoked.Store("ann again")
	w.key("ann again")
	w.until("the page to go again", func() bool { return w.gone && w.loads == 2 })
	testwait.StaysDo(t, 100*time.Millisecond, "the page to sign in", w.Update, func() bool { return w.loads == 2 })
	if got := w.held("ann"); len(got) != 1 {
		t.Errorf("held %q", got)
	}

	// With a good one the edits are back, and a late answer about the old one ends nothing.
	authstate.Reset()
	w.signIn("ann at last")
	authstate.FailKey("ann")
	w.until("the edits", func() bool { return w.tabs() == 1 && w.entry() != nil && w.entry().IsDirty() })
	if got := w.text(w.entry(), homeLabel); got != "Mine" || w.gone || !appsettings.Load().HasDataToken() {
		t.Errorf("the page says %q, signed in %v", got, appsettings.Load().HasDataToken())
	}
	if w.save(); w.entry().IsDirty() {
		t.Fatalf("notes %q", w.notes())
	}
	w.Update()
	if got := w.held("ann"); len(got) != 0 {
		t.Errorf("held still %q", got)
	}
}

// openText opens path in docs and types into it.
func (w *web) openText(docs *docpage.Page, path string) {
	docs.UseFS(w.files, "/")
	docs.SetEditable(true)
	docs.OpenPath(path)
	ed := docs.EditorAt(path)
	ed.InsertText(editors.FirstPosition(ed.Doc), "Mine. ")
}

// withFiles gives the Files page and the Wiki a document each.
func (w *web) withFiles() {
	w.files = files.NewMemFS()
	if err := w.files.Seed(map[string]string{"/a.md": "One.\n\nTwo.\n", "/b.md": "Wiki.\n"}); err != nil {
		w.t.Fatal(err)
	}
}

// What is begun while the server has not said yet whose the sign-in is belongs to the holder
// of that sign-in, and not to whoever signs in next. The same goes for text in the Files
// page and the Wiki.
func TestServerProject_AnotherPersonBeforeTheFirstIsKnown(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
	who, ask := w.who, make(chan bool)
	var asked atomic.Bool
	slow := func(ctx context.Context, token string) (string, error) {
		asked.Store(true)
		if token == "ann" && !<-ask {
			return "", errors.New("offline")
		}
		return who(ctx, token)
	}
	w.who, w.server.seam.who = slow, slow
	w.untitled("Begun")
	w.withFiles()
	w.openText(w.filesPage.docs, "/a.md")
	w.openText(w.wikiPage.page.Docs(), "/b.md")
	w.Update()

	testwait.Until(t, 5*time.Second, "the first question", asked.Load)
	annsShell := w.MainPage
	w.key("bea")
	go func() { // the first is about ann's sign-in, the second about whose the work is
		ask <- false
		ask <- true
	}()
	w.until("the copy of bea", func() bool { return w.server.host.State().User == "id of bea" && !w.server.coming })
	if w.MainPage == annsShell {
		t.Fatal("bea has the shell of ann")
	}
	if open := w.filesPage.docs.OpenPaths(); len(open) > 0 || w.untitledText() != "" || w.wikiPage.page.HasUnsavedChanges() {
		t.Errorf("bea sees %v, the untitled page %q, in the Wiki %v", open, w.untitledText(), w.wikiPage.page.Docs().OpenPaths())
	}
	if w.unsaved || len(w.server.held) != 0 || len(w.held("ann")) != 3 || len(w.held("bea")) != 0 {
		t.Errorf("unsaved %v, held %+v, for ann %q", w.unsaved, w.server.held, w.held("ann"))
	}

	w.key("ann")
	go func() { ask <- true }()
	w.until("ann's text", func() bool {
		return w.server.token == "ann" && w.filesPage.docs.HasUnsavedChanges() && !w.server.coming
	})
	if got := w.filesPage.docs.EditorAt("/a.md").Source(); strings.TrimSpace(got) != "Mine. One.\n\nTwo." || w.untitledText() != "Begun" {
		t.Errorf("ann has %q and the untitled page %q", got, w.untitledText())
	}
	// A save, or giving it up, erases what is held. The Wiki waits for its server, and its
	// text is held until then.
	w.filesPage.docs.SaveAll()
	w.d.dropEdits()
	w.Update()
	if got := w.held("ann"); !slices.Equal(got, []string{"b.md"}) {
		t.Errorf("held %q", got)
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
	if w.d.projectRoot != "" || w.tabs() != 0 || w.menu("Close project") != nil || w.covered() == "" && strings.Contains(w.notes(), "main_widget") {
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
	w := newWeb(t, "ann")
	w.signIn("ann")
	w.openLab()
	root, page := w.server.seam.root, w.omni.Files("")[entryPage]
	w.edit(homeLabel, "Mine")
	w.untitled("Begun")
	w.editVariant("")
	w.d.closeCanvasTab(0)
	if len(overlay.Widgets()) != 1 {
		t.Fatal("no question about the tab")
	}

	// Somebody else signs in, in another tab of the browser.
	w.key("bea")
	w.Update()
	w.nothingOf("ann")
	if text := w.covered(); text == "" {
		t.Error("the shell of ann still shows")
	}
	for _, o := range overlay.Widgets() {
		if d, ok := o.(*dialogs.Dialog); ok {
			t.Errorf("dialog %s is still open", d.ID())
		}
	}
	w.signIn("bea")
	w.nothingOf("ann")
	if left, _ := os.ReadDir(root); len(left) > 0 {
		t.Errorf("bea's copy has %v", left)
	}
	if len(w.omni.Drafts()) > 0 {
		t.Error("edits that were not saved were sent")
	}

	// The page changes meanwhile. Ann has the edits back as edits, and is asked when they clash.
	w.omni.Push("", theirs(page, "Welcome to your new project", "Theirs"))
	w.signIn("ann")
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
	if got := w.held("ann"); len(got) != 2 {
		t.Errorf("held until they are saved: %q", got)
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
	if !files.IsOpen() || !strings.Contains(string(w.server.filed.versions.Theirs), `"Theirs"`) || !strings.Contains(string(w.server.filed.versions.Mine), `"Mine"`) {
		t.Fatalf("no question, notes %q", w.notes())
	}

	// The sign-in ends while the question is there, by itself this time.
	w.noSignIn()
	if files.IsOpen() || !strings.Contains(w.goodbye, "Not on the server yet: 2 changes") {
		t.Errorf("dialog open %v, goodbye %q", files.IsOpen(), w.goodbye)
	}
	w.signIn("ann")
	w.until("the tabs", func() bool { return w.tabs() == 2 })
	c = w.entry()
	w.d.canvasTabs.Select(w.d.canvasIndex(c))
	w.save()
	if !w.server.dialog("server-files-dialog").IsOpen() {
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
	w.signIn("ann")
	w.until("the page without a file", func() bool {
		c = w.entry()
		return c != nil && c.IsDirty()
	})
	if got := w.text(c, homeLabel); got != "Later" {
		t.Errorf("it says %q", got)
	}
}

// blocked checks that the page has not gone, and that whoever sits there next learns no more
// than that work would be lost.
func (w *web) blocked(why string) {
	w.t.Helper()
	button := core.FindByID(w, "page-end-reload").(*inputs.Button)
	w.until("the question: "+why, button.IsVisible)
	loads := w.loads
	testwait.StaysDo(w.t, 50*time.Millisecond, why, w.Update, func() bool { return w.loads == loads && !w.gone })
	text := w.covered()
	if !strings.Contains(text, "is lost when the page is loaded again") || !w.unsaved {
		w.t.Errorf("%s: it says %q, the browser asks %v", why, text, w.unsaved)
	}
	for _, private := range []string{"ann", "Mine", "main_widget", "Lab"} {
		if strings.Contains(text+button.Text, private) {
			w.t.Errorf("%s: %q names %s", why, text, private)
		}
	}
	w.nothingOf("ann")
}

// Where the browser stores nothing, or the page cannot be written, the browser does not go on
// by itself, and nobody sees what it is about.
func TestServerProject_EditsThatCannotBeStored(t *testing.T) {
	w := newWeb(t, "ann")
	w.signIn("ann")
	w.openLab()
	w.edit(homeLabel, "Mine")
	w.store.full.Store(true)
	w.key("")
	w.blocked("no room")
	w.key("bea")
	w.blocked("no room, and bea has signed in")
	core.FindByID(w, "page-end-reload").(*inputs.Button).TriggerClick()
	if !w.gone || w.unsaved {
		t.Errorf("gone %v, the browser asks %v", w.gone, w.unsaved)
	}
	w.store.full.Store(false)

	// A change that was saved and not sent, in a private window.
	w.signIn("ann")
	w.openLab()
	w.omni.Offline(true)
	w.edit(homeLabel, "Mine")
	w.save()
	w.bar("1 change waiting")
	w.noStore.Store(true)
	w.key("bea")
	w.blocked("nothing is stored")
	w.noStore.Store(false)
	w.omni.Offline(false)
	core.FindByID(w, "page-end-reload").(*inputs.Button).TriggerClick()

	// Two widgets of one name: no save takes such a page.
	w.signIn("ann")
	if w.d.projectRoot == "" {
		w.openLab()
	}
	w.entry().Doc().FindByID(settingsLabel).ID = homeLabel
	w.edit(homeLabel, "Mine")
	w.key("bea")
	w.blocked("the page cannot be written")
	core.FindByID(w, "page-end-reload").(*inputs.Button).TriggerClick()

	// Another tab of the browser has the copy. This one can hold a page all the same, and the
	// next page brings it back once it has the copy itself.
	w.otherTab.Store(true)
	w.key("ann")
	w.bar("Open in another tab")
	c := w.untitled("Second tab")
	w.server.retry = time.Time{}
	w.Update()
	w.until("another try", func() bool { return !w.server.coming })
	if w.d.canvas != c || !c.IsDirty() {
		t.Error("trying again took the page away")
	}
	w.noSignIn()
	if got := w.held("ann"); len(got) != 1 {
		t.Errorf("held %q", got)
	}
	w.otherTab.Store(false)

	// The browser cannot read Ann's copy. Nothing opens, and nothing erases it.
	copied := filepath.Join(filepath.Dir(w.server.seam.root), "repo id of ann")
	if err := errorsOf(os.MkdirAll(copied, 0o755), os.WriteFile(filepath.Join(copied, "mark"), nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	w.unreadable.Store(true)
	w.key("ann")
	w.bar("Projects cannot be read")
	w.server.showOpenDialog()
	w.until("the list", func() bool { return !w.server.open.loading })
	if note := w.server.find("server-open-note").(*inputs.Label).Text; !strings.Contains(note, "Nothing in it was changed. Try again") || w.server.button("server-open-ok").Enabled {
		t.Errorf("the dialog says %q", note)
	}
	w.server.closeOpen()
	if !exists(filepath.Join(copied, "mark")) {
		t.Error("ann's copy is erased")
	}
	w.unreadable.Store(false)
	w.choose("Try again")
	w.until("ann's page", func() bool { return w.untitledText() == "Second tab" && w.server.host.State().User != "" })
	if !exists(filepath.Join(w.server.seam.root, "mark")) {
		t.Error("it is not ann's copy")
	}
}

// What the person edits while a project is being put away is not part of what they gave up.
func TestServerProject_EditsWhileItCloses(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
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
	w.refusesOutside()

	w.edit(homeLabel, "Saved")
	for word, ask := range map[string]func(){"Close project": w.server.closeProject, "Switch version": w.server.switchVersion,
		"Switch project": w.server.showOpenDialog, "Create a project": w.server.newProject} {
		ask()
		d := w.question("project-switch-confirm")
		if d.Title != word+" without saving?" || word == "Close project" && !strings.Contains(core.FindByID(d, "project-switch-discard").(*inputs.Button).Text, "close") {
			t.Errorf("%s asks %q", word, d.Title)
		}
		d.Close()
	}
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
	if got := w.held("ann"); !slices.Contains(got, "main_widget.glimmer.go") || w.server.onlyInTab() > 0 {
		t.Errorf("held %q", got)
	}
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
	w.server.leave(func() { w.key("") })
	w.untitled("Last")
	w.until("the page to go", func() bool { return w.gone })
	w.signIn("bea")
	w.nothingOf("ann")
	w.signIn("ann")
	if w.untitledText() != "Last" {
		t.Errorf("ann has %q", w.untitledText())
	}
}

// confirm is the dialog about closing a tab.
func (w *web) confirm() *dialogs.Dialog {
	w.t.Helper()
	return w.question("canvas-close-confirm")
}

// question is the open dialog with that id.
func (w *web) question(id string) *dialogs.Dialog {
	w.t.Helper()
	for _, o := range overlay.Widgets() {
		if d, ok := o.(*dialogs.Dialog); ok && d.ID() == id {
			return d
		}
	}
	w.t.Fatalf("no %s", id)
	return nil
}

// editVariant is an edit in the Variants tab.
func (w *web) editVariant(summary string) {
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "AnnsOwn", Summary: summary})
	w.d.variantsPanel.OnChange()
}

func variantSummary() string {
	if v, ok := glimcat.LookupVariant("Label", "AnnsOwn"); ok {
		return v.Summary
	}
	return "none"
}

// Variants are unsaved on their own account: it says so, and nothing loses them, when no page
// has edits. They count for the folder they are of, not for the tab in front.
func TestServerProject_UnsavedVariants(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
	page := w.omni.Files("")[entryPage]
	w.omni.Push("", map[string]string{"lab/screens/a.glimmer.go": strings.Replace(strings.Replace(page, "mainWidget *MainWidget", "mainWidget *A", 1), "package pages", "package screens", 1)})
	w.signIn("ann")
	w.openLab()
	c := w.entry()
	marked := func() (out []string) {
		w.d.eachCanvas(func(i int, c *widgets.Canvas) {
			if w.d.canvasTabs.TabBadge(i).IsVisible() {
				out = append(out, filepath.Base(filepath.Dir(c.Path)))
			}
		})
		return out
	}
	inFile := func(dir, summary string) {
		t.Helper()
		b, _ := os.ReadFile(filepath.Join(w.d.projectRoot, dir, variantio.FileName))
		if !strings.Contains(string(b), `Summary: "`+summary+`"`) {
			t.Errorf("%s has not %q:\n%s", dir, summary, b)
		}
	}
	unsaved := func(when string) {
		t.Helper()
		w.Update()
		if labels := w.d.DirtyCanvasLabels(); c.IsDirty() || !w.MainPage.HasUnsavedChanges() || !w.unsaved || len(labels) != 1 || labels[0] != "variants of pages" {
			t.Errorf("%s: the page is dirty %v, the browser is told %v, the names are %q", when, c.IsDirty(), w.unsaved, labels)
		}
		if got := marked(); len(got) != 1 || got[0] != "pages" {
			t.Errorf("%s: marked are %q", when, got)
		}
	}

	before := c.Doc().Clone()
	w.edit(homeLabel, "Mine")
	c.RecordSnapshot(before)
	w.editVariant("one")
	c.Undo()
	unsaved("after Undo")
	w.d.closeCanvasTab(0)
	w.confirm().Close() // it is the only tab of the folder
	if n, failures := w.d.SaveAllCanvases(); n != 1 || len(failures) > 0 {
		t.Errorf("Save All saved %d, %q", n, failures)
	}
	inFile("pages", "one")
	if w.MainPage.HasUnsavedChanges() || len(marked()) > 0 {
		t.Errorf("unsaved after Save All: %q, marked %q", w.d.DirtyCanvasLabels(), marked())
	}

	// They are held for the person as the edits of a page are.
	w.editVariant("two")
	w.signIn("bea")
	w.nothingOf("ann")
	w.signIn("ann")
	if c = w.entry(); c == nil || variantSummary() != "two" {
		t.Fatalf("ann has the page %v and the variant %q", c, variantSummary())
	}
	unsaved("back again")
	inFile("pages", "one")

	// Each folder has its own; what is edited is those of the tab in front.
	screen := filepath.Join(w.d.projectRoot, "screens/a.glimmer.go")
	w.d.OpenCanvasTab(screen)
	unsaved("beside another folder")
	if got := variantSummary(); got != "none" {
		t.Errorf("the other folder shows the variant %q", got)
	}
	w.d.OpenCanvasTab(c.Path)
	if got := variantSummary(); got != "two" {
		t.Errorf("back in front, the page has the variant %q", got)
	}
	w.editVariant("three")
	unsaved("in front again")
	w.d.OpenCanvasTab(screen)
	w.editVariant("of the screens")
	if got := marked(); len(got) != 2 || c.IsDirty() || w.d.canvasOf(screen).IsDirty() {
		t.Errorf("marked are %q", got)
	}
	if n, failures := w.d.SaveAllCanvases(); n != 2 || len(failures) > 0 {
		t.Errorf("Save All saved %d, %q", n, failures)
	}
	inFile("pages", "three")
	inFile("screens", "of the screens")

	// Discarding takes them back.
	w.editVariant("four")
	w.d.closeCanvasTab(w.d.canvasIndex(w.d.canvasOf(screen)))
	core.FindByID(w.confirm(), "canvas-close-discard").(*inputs.Button).TriggerClick()
	if w.d.HasUnsavedChanges() || w.d.canvasOf(screen) != nil {
		t.Errorf("after Discard: unsaved %q", w.d.DirtyCanvasLabels())
	}
	w.d.OpenCanvasTab(screen)
	if got := variantSummary(); got != "of the screens" {
		t.Errorf("after Discard the variant is %q", got)
	}
}

// The variants of a folder are shared by its tabs. What one tab changed in them stays when
// another tab is loaded, and it is kept with that tab's edits.
func TestServerProject_EditsOfVariants(t *testing.T) {
	w := newWeb(t, "ann")
	file := func(summary string) string {
		src, err := variantio.EmitChecked(variantio.Package{Name: "screens"}, []catalog.Variant{{Base: "Label", Name: "AnnsOwn", Summary: summary}})
		if err != nil {
			t.Fatal(err)
		}
		return string(src)
	}
	summary := variantSummary
	theirs := strings.Replace(file("theirs"), "package screens", "package pages", 1)
	page := w.omni.Files("")[entryPage]
	a := strings.Replace(strings.Replace(page, "mainWidget *MainWidget", "mainWidget *A", 1), "package pages", "package screens", 1)
	w.omni.Push("", map[string]string{"lab/screens/a.glimmer.go": a, "lab/screens/b.glimmer.go": strings.Replace(a, "*A)", "*B)", 1),
		"lab/screens/" + variantio.FileName: file("server"), "lab/pages/" + variantio.FileName: theirs})
	w.signIn("ann")
	w.openLab()
	dir := filepath.Join(w.d.projectRoot, "screens")
	w.d.OpenCanvasTab(filepath.Join(dir, "a.glimmer.go"))
	if summary() != "server" {
		t.Fatalf("the variant is %q", summary())
	}
	w.edit(homeLabel, "Mine")
	w.editVariant("mine")
	w.d.OpenCanvasTab(filepath.Join(dir, "b.glimmer.go"))
	if err := w.d.reloadCanvas(w.d.canvas); err != nil || summary() != "mine" {
		t.Fatalf("another tab made the variant %q, %v", summary(), err)
	}

	w.signIn("bea")
	w.nothingOf("ann")
	w.signIn("ann")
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

// refusesOutside writes in every way to places that are not in the open project. Nothing
// would send that, and signing out would erase it.
func (w *web) refusesOutside() {
	w.t.Helper()
	dir, x := w.d.projectRoot, w.d.explorer
	beside, away, link := filepath.Dir(dir), w.t.TempDir(), filepath.Join(dir, "pages/link")
	if err := os.Symlink(away, link); err != nil {
		w.t.Fatal(err)
	}
	defer os.Remove(link)
	list := func() (all []string) {
		for _, at := range []string{beside, away} {
			entries, _ := os.ReadDir(at)
			for _, f := range entries {
				all = append(all, filepath.Join(at, f.Name()))
			}
		}
		return all
	}
	page, before, active := w.tab().Path, list(), w.d.canvasTabs.Active()
	mine := files.FileEntry{Path: page, Name: filepath.Base(page)}
	for _, to := range []string{beside, away, link, dir + "/..", dir + "/pages/../.."} {
		name := to + "/stray" + docExt
		w.d.SaveAs(name, w.env.Notify)
		w.d.Export(name, w.env.Notify)
		_, _, err := w.d.createPage(to, NewPageChoice{Name: "stray", Kind: NewPageBlank})
		for what, err := range map[string]error{"a page": err, "a file": x.OnNewFile(to, "stray.txt"), "a page's file": x.OnNewFile(to, "stray"+docExt),
			"a folder": x.OnNewFolder(to, "stray"), "a dialog's folder": pickerMkdir(to, "stray"), "a move": x.OnMove([]files.FileEntry{mine}, to)} {
			if err == nil {
				w.t.Errorf("%s in %s is no error", what, to)
			}
		}
	}
	if err := x.OnRename(mine, "../../stray"+docExt); err == nil {
		w.t.Error("a rename out of the project is no error")
	}
	if got := list(); !slices.Equal(got, before) {
		w.t.Errorf("written: %q, before %q", got, before)
	}
	if w.tab().Path != page || !exists(page) || w.d.canvasTabs.Active() != active {
		w.t.Errorf("the tab is at %s", w.tab().Path)
	}
	if !strings.Contains(w.notes(), "Not saved: this place is not in the project") || strings.Contains(w.notes(), "stray"+docExt+" in this") {
		w.t.Errorf("notes %q", w.notes())
	}
	w.d.SaveAs(dir+"/pages/../pages/main_widget"+docExt, w.env.Notify)
	if w.tab().Path != page {
		w.t.Errorf("inside, but at %s", w.tab().Path)
	}
	if err := x.OnNewFolder(dir, "inside"); err != nil {
		w.t.Error(err)
	}
}
