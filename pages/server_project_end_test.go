package pages

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models/variantio"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
)

// slowFiles are files whose writes are answered when the test says so.
type slowFiles struct {
	files.FS
	answers []func()
}

func (s *slowFiles) WriteFile(path string, data []byte, done func(error)) {
	s.answers = append(s.answers, func() { s.FS.WriteFile(path, data, done) })
}

func (s *slowFiles) answer() {
	for _, fn := range s.answers {
		fn()
	}
	s.answers = nil
}

// Whatever of a sign-in still runs when another one takes its place goes on as the person it
// was begun by, until the page is gone, and what is open goes at once. Two tabs of the
// browser do not send each other from one sign-in to the other either.
func TestServerProject_NothingActsForTheNext(t *testing.T) {
	withComboLayers(t)
	var mu sync.Mutex
	asked := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked[r.Header.Get("Authorization")] = true
		http.Error(rw, "no", http.StatusInternalServerError)
	}))
	defer srv.Close()
	w := newWeb(t, "ann")
	w.signIn("ann")
	settings := appsettings.Load()
	settings.ServerURL = srv.URL
	if err := appsettings.Save(settings); err != nil {
		t.Fatal(err)
	}
	w.url = srv.URL

	// A variant without a project and without a page, a box to type in, and a voice command
	// whose text the server is still working out.
	w.editVariant("ann's")
	note := inputs.NewPopover("note", core.NewBaseWidget("anchor"), inputs.NewTextInput("note-text"))
	note.Show()
	log := &voiceChatLog{s: w.MainPage}

	w.key("bea")
	w.Update()
	if n := len(popup.Widgets()); n > 0 {
		t.Errorf("%d popups are still open", n)
	}
	mu.Lock()
	clear(asked)
	mu.Unlock()
	_ = log.Send(t.Context(), "ticket", "hide the button")
	mu.Lock()
	if !asked["Bearer ann"] || asked["Bearer bea"] {
		t.Errorf("the voice command was sent as %v", asked)
	}
	mu.Unlock()
	// The page of ann saves something, as another tab of hers that has not looked yet may.
	if err := appsettings.Save(appsettings.Load()); err != nil {
		t.Fatal(err)
	}
	w.signIn("bea")
	w.nothingOf("ann")
	if w.unsaved || w.MainPage.HasUnsavedChanges() || len(w.d.DirtyCanvasLabels()) > 0 {
		t.Errorf("bea has %q", w.d.DirtyCanvasLabels())
	}
	w.openLab()
	w.edit(homeLabel, "Bea's")
	w.save()
	w.bar("Saved to draft")
	for name, text := range w.omni.Files(w.draft()) {
		if strings.Contains(text, "AnnsOwn") {
			t.Errorf("the variant of ann is in bea's %s", name)
		}
	}
	w.signIn("ann")
	if got := variantSummary(); got != "ann's" || !w.MainPage.HasUnsavedChanges() || w.loads != 2 {
		t.Errorf("ann has the variant %q, loaded %d times", got, w.loads)
	}
}

// What is edited after the question about unsaved work is asked about too.
func TestServerProject_EditsAfterTheQuestion(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
	w.withFiles()
	slow := &slowFiles{FS: w.files}
	w.signIn("ann")
	w.openLab()
	left := 0
	next := func() { left++ }

	// While a file is being saved.
	w.openText(w.filesPage.docs, "/a.md")
	w.filesPage.docs.UseFS(slow, "/")
	w.server.leave(next)
	ask := w.question("unsaved-close-confirm")
	says := func() string { return core.FindByID(ask, "unsaved-close-confirm-body").(*inputs.Label).Text }
	save := core.FindByID(ask, "unsaved-close-save").(*inputs.Button)
	save.TriggerClick()
	if !strings.HasPrefix(says(), "Saving /a.md") {
		t.Errorf("while it saves it says %q", says())
	}
	w.edit(homeLabel, "Later")
	slow.answer()
	if !ask.IsOpen() || !strings.Contains(says(), "still not saved: main_widget") || left > 0 || w.server.leaving {
		t.Errorf("open %v, it says %q, left %d", ask.IsOpen(), says(), left)
	}
	ask.Close()

	// While the Wiki saves, whose own question comes last.
	w.d.dropEdits()
	w.openText(w.wikiPage.page.Docs(), "/b.md")
	w.server.leave(next)
	core.FindByID(w.wikiPage, "wiki-ask-ok").(*inputs.Button).TriggerClick()
	w.untitled("Later still")
	w.wikiPage.page.Update()
	if left > 0 || w.server.leaving || w.untitledText() != "Later still" {
		t.Fatalf("left %d, untitled %q", left, w.untitledText())
	}
	core.FindByID(w.question("unsaved-close-confirm"), "unsaved-close-discard").(*inputs.Button).TriggerClick()
	w.until("the end", func() bool { return left == 1 })
	if len(w.held("ann")) > 0 {
		t.Errorf("held although it was given up: %q", w.held("ann"))
	}
	// The key is still there, so the page goes on with it.
	w.until("the project again", func() bool { return !w.server.coming && w.server.host.State().User != "" })
	if w.gone || w.covered() != "" {
		t.Error("the page went")
	}
}

// The dialog is one and the same each time it asks, so a save that was started from a
// question the person then cancelled does not answer the next one.
func TestServerProject_LateSaveLeavesTheNextQuestion(t *testing.T) {
	overlays(t)
	w := newWeb(t, "ann")
	w.withFiles()
	slow := &slowFiles{FS: w.files}
	w.signIn("ann")
	w.openText(w.filesPage.docs, "/a.md")
	w.filesPage.docs.UseFS(slow, "/")
	exits := 0
	ask := func() *dialogs.Dialog {
		w.MainPage.ConfirmUnsavedClose(func() { exits++ })
		return w.question("unsaved-close-confirm")
	}
	click := func(dlg *dialogs.Dialog, id string) {
		core.FindByID(dlg, id).(*inputs.Button).TriggerClick()
	}

	first := ask()
	click(first, "unsaved-close-save")
	click(first, "unsaved-close-cancel")
	second := ask()
	slow.answer()
	if !second.IsOpen() || exits > 0 {
		t.Errorf("the late save answered the second question: open %v, %d exits", second.IsOpen(), exits)
	}
	click(second, "unsaved-close-discard")
	if exits != 1 {
		t.Errorf("%d exits after Discard, want 1", exits)
	}
}

// saveThatClashesInNewPage: a page that is not a file yet has nothing to go back to.
func saveThatClashesInNewPage(t *testing.T, w *web) {
	w.openLab()
	dir := filepath.Join(w.d.projectRoot, "pages")
	theirs := func(name, summary string) {
		src := "package pages\n\nimport \"github.com/ricochet2200/glimmer/catalog\"\n\nfunc init() {\n\tcatalog.RegisterVariant(catalog.Variant{Base: \"Label\", Name: \"" + name + "\", Summary: \"" + summary + "\"})\n}\n"
		if err := w.d.tabs.step(func() error { return os.WriteFile(filepath.Join(dir, variantio.FileName), []byte(src), 0o644) }); err != nil {
			t.Fatal(err)
		}
	}
	dialog := w.server.dialog("server-files-dialog")
	stays := func(when string, c *widgets.Canvas, path string) {
		t.Helper()
		if dialog.IsOpen() || w.d.canvasIndex(c) < 0 || !c.IsDirty() || c.Path != path {
			t.Fatalf("%s: tab %d at %q, dirty %v, notes %q", when, w.d.canvasIndex(c), c.Path, c.IsDirty(), w.notes())
		}
	}

	// An untitled page, whose variants somebody else has made too.
	first := w.untitled("First")
	w.editVariant("mine")
	theirs("AnnsOwn", "theirs")
	w.save()
	if !dialog.IsOpen() {
		t.Fatalf("no question, notes %q", w.notes())
	}
	w.server.settle(false)
	stays("their variants", first, "")
	if w.untitledText() != "First" {
		t.Errorf("the page says %q", w.untitledText())
	}
	w.save()
	if b, _ := os.ReadFile(first.Path); filepath.Base(first.Path) != "untitled.glimmer.go" || !strings.Contains(string(b), `"First"`) || variantSummary() != "theirs" {
		t.Errorf("saved at %q, the variant is %q, notes %q", first.Path, variantSummary(), w.notes())
	}

	// Save As under a new name.
	was := first.Path
	first.Doc().Root.Children[0].Props["text"] = "First again"
	first.FireMutate()
	w.editVariant("mine")
	theirs("AnnsOwn", "theirs again")
	w.d.SaveAs(filepath.Join(dir, "named.glimmer.go"), w.env.Notify)
	w.server.settle(false)
	stays("Save As", first, was)
	w.d.SaveAs(filepath.Join(dir, "named.glimmer.go"), w.env.Notify)
	if filepath.Base(first.Path) != "named.glimmer.go" || first.IsDirty() {
		t.Errorf("saved at %q, notes %q", first.Path, w.notes())
	}

	// Two untitled pages, of which the first is not saved: the second gets the name, and the
	// first another one.
	if err := os.Remove(was); err != nil {
		t.Fatal(err)
	}
	second, third := w.untitled("Second"), w.untitled("Third")
	w.d.canvasTabs.Select(w.d.canvasIndex(second))
	step := w.d.tabs.step
	w.d.tabs.step = func(fn func() error) error {
		return step(func() error { // somebody else's page comes after the name was chosen
			if err := os.WriteFile(was, []byte("package pages\n\n// Theirs\n"), 0o644); err != nil {
				return err
			}
			return fn()
		})
	}
	w.save()
	w.d.tabs.step = step
	if b, _ := os.ReadFile(was); !dialog.IsOpen() || !strings.Contains(string(b), "// Theirs") {
		t.Fatalf("question %v, the file is\n%s", dialog.IsOpen(), b)
	}
	w.server.settle(false)
	stays("a page of that name", second, "")
	w.d.canvasTabs.Select(w.d.canvasIndex(third))
	w.save()
	w.d.canvasTabs.Select(w.d.canvasIndex(second))
	w.save()
	names := []string{filepath.Base(second.Path), filepath.Base(third.Path)}
	b2, _ := os.ReadFile(second.Path)
	b3, _ := os.ReadFile(third.Path)
	if !slices.Equal(names, []string{"untitled_3.glimmer.go", "untitled_2.glimmer.go"}) || !strings.Contains(string(b2), `"Second"`) || !strings.Contains(string(b3), `"Third"`) {
		t.Errorf("saved at %q, notes %q", names, w.notes())
	}
	if err := w.server.host.CloseProject(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// The page to sign in is loaded anew when another tab has signed in, and once only.
func TestAuthPage_AnotherTabSignsIn(t *testing.T) {
	seedTestSettings(t, appsettings.Settings{ServerURL: "http://127.0.0.1:1"})
	loads, was := 0, reloadPage
	reloadPage = func(string) { loads++ }
	t.Cleanup(func() { reloadPage = was })
	unpin := appsettings.PinKey("")
	defer func() { unpin() }()
	p := unmountAtEnd(t, NewAuthPage(nil))
	p.Update()
	if loads != 0 {
		t.Error("loaded anew for nothing")
	}
	unpin()
	if err := appsettings.Save(appsettings.Settings{ServerURL: "http://127.0.0.1:1", APIKey: "ann"}); err != nil {
		t.Fatal(err)
	}
	unpin = appsettings.PinKey("")
	p.Update()
	p.Update()
	if loads != 1 {
		t.Errorf("loaded %d times", loads)
	}
}
