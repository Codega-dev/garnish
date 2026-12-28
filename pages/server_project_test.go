package pages

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/heldedits"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectfs"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/serverproject"
	"example.com/garnish/app/session"
	"example.com/garnish/internal/fakeomni"
	"example.com/garnish/internal/testconfig"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/render"
)

const entryPage = "lab/pages/main_widget.glimmer.go"

// web is a shell that poses as the browser build, on a server in memory.
type web struct {
	*MainPage
	t       *testing.T
	omni    *fakeomni.Server
	served  atomic.Pointer[fakeomni.Server] // omni, for the server's goroutines
	unsaved bool
	noStore atomic.Bool // the browser does not store files, as in a private window
	// otherTab: another tab of the browser has the copy
	otherTab atomic.Bool
	// unreadable: the browser has the copy, but cannot read it
	unreadable atomic.Bool
	revoked    atomic.Value // the key that the server no longer takes
	d          *Designer
	files      *files.MemFS // what the Files page of each shell shows, nil for nothing
	who        func(ctx context.Context, token string) (string, error)
	known      func(token string) string
	store      heldStore
	mounted    string // whose copy is there
	url        string // of the server for everything but the projects

	loads   int    // how often the browser has loaded the page anew
	gone    bool   // the page went, and the next one has not come: nobody is signed in
	goodbye string // what the page before said then
	unpin   func()
}

// heldStore is the browser's localStorage. All pages share it.
type heldStore struct {
	mu   sync.Mutex
	full atomic.Bool
	data map[string]string
}

func (h *heldStore) Names() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Collect(maps.Keys(h.data))
}

func (h *heldStore) Get(name string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.data[name]
}

func (h *heldStore) Set(name, value string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.full.Load() {
		return errors.New("full")
	}
	h.data[name] = value
	return nil
}

func (h *heldStore) Remove(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.data, name)
}

// firstFiles are the files on the server at the start.
func firstFiles() map[string]string {
	return map[string]string{
		"lab/garnish.json":         `{"version": 1, "name": "Lab orders", "entry": "pages/main_widget.glimmer.go"}`,
		entryPage:                  shellGlimmerTemplate("Rail"),
		"lab/pages/main_widget.go": newProjectMainWidgetGo,
		"old/pages/x.glimmer.go": strings.Replace(shellGlimmerTemplate("Rail"), "mainWidget *MainWidget",
			"mainWidget *X", 1),
		"old/garnish.json": `{"name": "Old"}`,
	}
}

// newWeb is that shell for the sign-in token. Every other sign-in later builds one more.
func newWeb(t *testing.T, token string) *web {
	t.Helper()
	testconfig.Redirect(t)
	forgetVariants() // of the test before
	w := &web{t: t, url: "http://127.0.0.1:1", store: heldStore{data: map[string]string{}},
		who:   func(_ context.Context, token string) (string, error) { return "id of " + token, nil },
		known: func(string) string { return "" }}
	w.serve(fakeomni.New(firstFiles()))
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if key, _ := w.revoked.Load().(string); key != "" && r.Header.Get("Authorization") == "Bearer "+key {
			http.Error(rw, "auth: no such key", http.StatusUnauthorized)
			return
		}
		w.served.Load().ServeHTTP(rw, r)
	}))
	t.Cleanup(srv.Close)
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	seam, browser := newServerSeam, inBrowser
	t.Cleanup(func() { newServerSeam, inBrowser = seam, browser })
	inBrowser = func() bool { return true }
	newServerSeam = func() serverSeam {
		return serverSeam{root: root,
			setUnsaved: func(yes bool) { w.unsaved = yes },
			who:        w.who,
			known:      w.known,
			held:       &w.store,
			reload: func(goodbye string) {
				w.gone, w.goodbye = true, goodbye
				w.loads++
				w.unpin()
				core.FireUnmount(w.MainPage)
				w.server.host.Close()
				if w.mounted != "" {
					_ = w.storage(root).Unmount(context.Background())
				}
				forgetVariants()
			},
			config: func(tabs *tabFiles) serverproject.Config {
				return serverproject.Config{Server: "test", Busy: tabs.Busy, Storage: w.storage(root),
					Remote: func(token func() string) projectsync.Remote {
						return projectRemote(srv.URL, token)
					},
					Tune: func(c *projectsync.Config) {
						c.Settle, c.Debounce, c.ScanEvery, c.PullEvery = time.Millisecond, 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond
					}}
			}}
	}
	t.Cleanup(func() {
		w.unpin()
		_ = appsettings.Save(appsettings.Settings{})
		w.server.host.Close() // it still wrote files when the folder was removed
	})
	w.unpin = func() {}
	w.key(token)
	w.load()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the bar said %+v, notes %q, the page %q", w.server.shown, w.notes(), w.covered())
		}
	})
	return w
}

// load is what the browser does with the page when somebody is signed in.
func (w *web) load() {
	w.t.Helper()
	w.gone, w.unsaved = false, false
	w.unpin = appsettings.PinKey(appsettings.Load().APIKey)
	w.MainPage = newTestShell(w.t)
	w.d = w.designer
	w.d.closeAllCanvases()
	if w.files != nil {
		w.filesPage.docs.UseFS(w.files, "/")
	}
}

// key makes token the stored sign-in, "" for none, as another tab of the browser does.
func (w *web) key(token string) {
	w.t.Helper()
	own := appsettings.Load().APIKey
	w.unpin()
	if err := appsettings.Save(appsettings.Settings{ServerURL: w.url, APIKey: token}); err != nil {
		w.t.Fatal(err)
	}
	if w.MainPage != nil && !w.gone {
		w.unpin = appsettings.PinKey(own)
	}
}

// Update is a frame of the app, or of the page to sign in, which does nothing here.
func (w *web) Update() {
	if w.gone {
		if !appsettings.Load().HasDataToken() {
			return
		}
		w.load()
	}
	w.MainPage.Update()
}

// covered is the text over the shell, "" while the shell shows.
func (w *web) covered() string {
	if c := core.FindByID(w, "page-end").(*inputs.Container); !c.IsVisible() || core.FindByID(w, "main-shell").Base().IsVisible() {
		return ""
	}
	return core.FindByID(w, "page-end-text").(*inputs.Label).Text
}

// held are the edits that are stored for token's person, by the name of their page.
func (w *web) held(token string) (out []string) {
	for _, h := range heldedits.Of(&w.store, "id of "+token) {
		out = append(out, filepath.Base(h.Page))
	}
	return out
}

// storage keeps each person's files in a folder beside root.
func (w *web) storage(root string) serverproject.Storage {
	return serverproject.Storage{Root: root,
		Mount: func(_ context.Context, user string) error {
			if w.otherTab.Load() {
				return projectfs.ErrOtherTab
			}
			if w.unreadable.Load() {
				return projectfs.ErrUnreadable
			}
			w.mounted = user
			_ = os.Remove(root)
			if os.Rename(root+" "+user, root) != nil {
				return errorsOf(os.MkdirAll(root, 0o755), os.Chdir(root))
			}
			return os.Chdir(root) // on a disk it went along with the old folder
		},
		Unmount: func(context.Context) error {
			who := w.mounted
			w.mounted = ""
			return errorsOf(os.Rename(root, root+" "+who), os.Mkdir(root, 0o755), os.Chdir(root))
		},
		Erase: func(context.Context) error {
			w.mounted = ""
			return errorsOf(os.RemoveAll(root), os.Mkdir(root, 0o755), os.Chdir(root))
		},
		SetUnsent: func(bool) {}, Persistent: func() bool { return !w.noStore.Load() },
		LastError: func() error { return nil }, OnStatus: func(func()) func() { return func() {} }}
}

func errorsOf(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// until runs frames until cond holds.
func (w *web) until(what string, cond func() bool) {
	w.t.Helper()
	testwait.UntilDo(w.t, 20*time.Second, what, w.Update, cond)
}

func (w *web) notes() string {
	var out []string
	for _, n := range mainToasts(w.t, w.MainPage) {
		out = append(out, n.Body)
	}
	return strings.Join(out, "|")
}

func (w *web) signIn(token string) {
	w.t.Helper()
	w.key(token)
	w.until("the copy of "+token, func() bool {
		return w.server.token == token && w.server.host.State().User != "" && !w.server.coming
	})
}

// openLab opens the project through the dialog.
func (w *web) openLab() {
	w.t.Helper()
	w.server.showOpenDialog()
	if !w.server.tree("server-open-list").IsVisible() {
		w.t.Error("the dialog grows when the projects come")
	}
	w.until("the projects", func() bool { return len(w.server.open.projects) > 0 })
	w.server.button("server-open-ok").TriggerClick()
	w.until("the project", func() bool { return w.d.projectRoot != "" && !w.server.dialog("server-open-dialog").IsOpen() })
}

func (w *web) tab() *widgets.Canvas {
	w.t.Helper()
	if w.d.canvas == nil {
		w.t.Fatal("no tab")
	}
	return w.d.canvas
}

func (w *web) edit(node, text string) {
	w.t.Helper()
	w.tab().Doc().FindByID(node).Props["text"] = text
	w.tab().FireMutate()
}

func (w *web) save() { w.d.Save(w.env.Notify) }

func (w *web) bar(text string) {
	w.t.Helper()
	w.until("the bar to say "+text, func() bool { return strings.Contains(w.server.shown.Text, text) })
}

func (w *web) draft() string {
	if d := w.omni.Drafts(); len(d) == 1 {
		return d[0]
	}
	return "none"
}

func (w *web) has(id, text string) func() bool {
	return func() bool { return strings.Contains(w.omni.Files(id)[entryPage], text) }
}

func (w *web) menu(label string) *menus.MenuItem {
	btn := core.FindByID(w, topBarServerID).(*inputs.Button)
	for i := range btn.Menu {
		if btn.Menu[i].Label == label {
			return &btn.Menu[i]
		}
	}
	return nil
}

func (w *web) choose(label string) {
	w.t.Helper()
	it := w.menu(label)
	if it == nil {
		w.t.Fatalf("no %q in the menu", label)
	}
	it.OnClick()
}

const homeLabel, settingsLabel = "home-page-label", "settings-page-label"

// theirs is the entry page with somebody else's text in one of its labels.
func theirs(page, was, now string) map[string]string {
	return map[string]string{entryPage: strings.Replace(page, was, now, 1)}
}

// TestServerProject is what one person does without signing out: one part after the other in
// one shell, each on a server and in a copy as at the start (web.reset).
func TestServerProject(t *testing.T) {
	session.EnablePersistence()
	w := newWeb(t, "ann")
	w.signIn("ann")
	for _, part := range []struct {
		name string
		test func(*testing.T, *web)
	}{
		{"FromSignInToPublish", fromSignInToPublish},
		{"SaveThatClashes", saveThatClashes},
		{"SaveThatClashesInNewPage", saveThatClashesInNewPage},
		{"SendThatClashes", sendThatClashes},
		{"ConflictWithTheMainVersion", conflictWithTheMainVersion},
		{"ConflictWhoseAnswerIsRefused", conflictWhoseAnswerIsRefused},
		{"ConflictThatChanges", conflictThatChanges},
		{"OpenMenuStays", openMenuStays},
		{"IgnoredPage", ignoredPage},
		{"NobodyCanTell", nobodyCanTell},
		{"RestoresThePlaceUnlessLinked", restoresThePlaceUnlessLinked},
		{"FirstOpenHasOnlyItsOwnPages", firstOpenHasOnlyItsOwnPages},
		{"SwitchVersion", anotherVersion},
		{"New", newOnTheServer},
		{"OpenDialogSaysWhatIsWrong", openDialogSaysWhatIsWrong},
	} {
		w.reset()
		t.Run(part.name, func(sub *testing.T) {
			w.t = sub
			defer func() { w.t = t }()
			part.test(sub, w)
		})
	}
}

func (w *web) serve(omni *fakeomni.Server) {
	w.omni = omni
	w.served.Store(omni)
}

// reset has w at the start again: the server's files are the first ones, the person's copy
// is empty and nothing is open.
func (w *web) reset() {
	w.t.Helper()
	w.until("the last part to end", func() bool { return !w.server.coming })
	w.server.closeDialogs()
	w.d.dropEdits()
	if err := w.server.host.CloseProject(context.Background()); err != nil {
		w.t.Fatal(err)
	}
	w.server.follow(false)
	w.d.closeAllCanvases()
	w.serve(fakeomni.New(firstFiles()))
	left, _ := filepath.Glob(filepath.Join(w.server.seam.root, "*"))
	for _, f := range append(left, session.Path()) {
		if err := os.RemoveAll(f); err != nil {
			w.t.Fatal(err)
		}
	}
	core.FindByID(w, "main-toasts").(*inputs.NotificationList).Clear()
	forgetVariants()
	w.shell.Select(0)
}

func fromSignInToPublish(t *testing.T, w *web) {
	if btn := core.FindByID(w, topBarServerID).(*inputs.Button); btn.Text != "Open a project…" || !btn.IsVisible() || len(btn.Menu) > 0 {
		t.Errorf("without a project the bar says %q", btn.Text)
	}
	w.openLab()
	w.bar("Main version")
	if len(w.omni.Drafts()) > 0 {
		t.Error("opening made a draft")
	}
	if wd, _ := os.Getwd(); filepath.Base(wd) != "lab" {
		t.Errorf("working in %s", wd)
	}
	if got := core.FindByID(w, topBarProjectID).(*inputs.Button).Text; got != "Lab orders" {
		t.Errorf("the bar names %q", got)
	}

	w.edit(homeLabel, "Hello")
	w.until("the browser to know", func() bool { return w.unsaved })
	if got := core.FindByID(w, topBarServerID).(*inputs.Button).Text; got != "Not saved yet" {
		t.Errorf("with edits the bar says %q", got)
	}
	w.save()
	w.bar("Saved to draft")
	if !w.has(w.draft(), `"Hello"`)() || w.unsaved {
		t.Errorf("drafts %v, unsaved %v", w.omni.Drafts(), w.unsaved)
	}

	// Somebody else changes the draft: a clean tab follows, one with edits keeps them,
	// and its save keeps both.
	page := w.omni.Files(w.draft())[entryPage]
	w.omni.Push(w.draft(), theirs(page, "Edit pages/main_widget.glimmer.go to design your UI", "Theirs 1"))
	w.until("the clean tab", func() bool { return w.tab().Doc().FindByID(settingsLabel).Props["text"] == "Theirs 1" })
	if w.tab().IsDirty() || w.tab().Undo() {
		t.Error("the new version counts as an edit")
	}
	c := w.tab()
	before := w.d.tabs.loaded[c]
	w.edit(homeLabel, "Mine 2")
	page = w.omni.Files(w.draft())[entryPage]
	path := c.Path
	// As if the engine had asked Busy just before the edit.
	if err := os.WriteFile(path, []byte(strings.Replace(page, "Theirs 1", "Theirs 2", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	w.d.filesChanged([]projectsync.FileChange{{Path: entryPage, File: path}})
	if !c.IsDirty() || c.Doc().FindByID(homeLabel).Props["text"] != "Mine 2" || string(w.d.tabs.loaded[c][path]) != string(before[path]) {
		t.Fatal("the edit is gone, or what it is based on")
	}
	w.save()
	w.until("both edits", func() bool { return w.has(w.draft(), `"Mine 2"`)() && w.has(w.draft(), `"Theirs 2"`)() })
	if c.IsDirty() || c.Doc().FindByID(settingsLabel).Props["text"] != "Theirs 2" {
		t.Error("the tab does not show what was saved")
	}

	// A question is about what it names, whatever is open when it is answered.
	w.bar("Saved to draft")
	draft := w.draft()
	for _, ask := range []string{"Publish…", "Discard draft…"} {
		w.choose(ask)
		w.until("the question", w.server.dialog("server-ask-dialog").IsOpen)
		main := ""
		if err := w.server.host.Open(t.Context(), "lab", &main); err != nil {
			t.Fatal(err)
		}
		w.server.button("server-ask-ok").TriggerClick()
		w.until("the answer", func() bool { return !w.server.ask.running })
		if why := w.server.find("server-ask-error").(*inputs.Label).Text; !strings.Contains(why, "Another project or version is open") || w.draft() != draft {
			t.Errorf("%s on another version says %q, the draft is %q", ask, why, w.draft())
		}
		w.server.closeAsk()
		if err := w.server.host.Open(t.Context(), "lab", &draft); err != nil {
			t.Fatal(err)
		}
		w.bar("Saved to draft")
	}

	w.choose("Publish…")
	w.server.button("server-ask-ok").TriggerClick()
	w.until("the dialog to close", func() bool { return !w.server.dialog("server-ask-dialog").IsOpen() })
	w.bar("Main version")
	if !w.has("", `"Mine 2"`)() {
		t.Error("not published")
	}
}

func saveThatClashes(t *testing.T, w *web) {
	const program = "package main\n\nfunc main() {\n\tconst restoredW, restoredH = 800, 600\n\tebiten.SetWindowSize(restoredW, restoredH)\n}\n"
	w.omni.Push("", map[string]string{"lab/configs/window.json": "{}", "lab/cmd/lab/main.go": program})
	w.openLab()
	c := w.tab()
	read := func(file string) string {
		b, _ := os.ReadFile(filepath.Join(w.d.projectRoot, file))
		return string(b)
	}
	other := func(text string) {
		b, _ := os.ReadFile(c.Path)
		w.d.tabs.step(func() error {
			return os.WriteFile(c.Path, []byte(strings.Replace(string(b), c.Doc().FindByID(homeLabel).Props["text"].(string), text, 1)), 0o644)
		})
	}
	other("Theirs")
	w.edit(homeLabel, "Mine")
	w.save()
	files := w.server.dialog("server-files-dialog")
	if !files.IsOpen() || !c.IsDirty() {
		t.Fatalf("dialog open %v, dirty %v", files.IsOpen(), c.IsDirty())
	}
	if b, _ := os.ReadFile(c.Path); !strings.Contains(string(b), `"Theirs"`) {
		t.Error("the refused save wrote over the file")
	}
	if got := read("cmd/lab/main.go"); got != program || read("pages/project_window.go") != "" {
		t.Errorf("the refused save changed the program:\n%s", got)
	}

	// The file changes once more before the person has chosen: "Keep mine" was not about that.
	b, _ := os.ReadFile(c.Path)
	w.d.tabs.step(func() error {
		return os.WriteFile(c.Path, []byte(strings.Replace(string(b), `"Theirs"`, `"Theirs too"`, 1)), 0o644)
	})
	w.server.settle(true)
	note := w.server.find("server-files-note").(*inputs.Label).Text
	if b, _ := os.ReadFile(c.Path); !strings.Contains(string(b), `"Theirs too"`) || !files.IsOpen() || !c.IsDirty() ||
		!strings.Contains(note, "changed again") || !strings.Contains(string(w.server.filed.versions.Theirs), `"Theirs too"`) {
		t.Errorf("keep mine over a version that was not shown: open %v, dirty %v, says %q\n%s", files.IsOpen(), c.IsDirty(), note, b)
	}
	w.server.settle(true)
	if read("cmd/lab/main.go") == program {
		t.Error("the save did not change the program")
	}
	if b, _ := os.ReadFile(c.Path); !strings.Contains(string(b), `"Mine"`) || c.IsDirty() || files.IsOpen() {
		t.Errorf("keep mine: dirty %v, open %v\n%s", c.IsDirty(), files.IsOpen(), b)
	}

	other("Theirs again")
	w.edit(homeLabel, "Mine again")
	w.save()
	w.server.settle(false)
	if got := c.Doc().FindByID(homeLabel).Props["text"]; got != "Theirs again" || c.IsDirty() {
		t.Errorf("use theirs: %v, dirty %v", got, c.IsDirty())
	}

	// The page does not stay without its variants, and the note says so.
	page, variants := read("pages/main_widget.glimmer.go"), filepath.Join(w.d.projectRoot, "pages/variants_gen.go")
	const strange = `package pages

import "github.com/ricochet2200/glimmer/catalog"

func init() {
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "AnnsOwn", Summary: ours})
}
`
	w.d.tabs.step(func() error { return os.WriteFile(variants, []byte(strange), 0o644) })
	if err := w.d.reloadCanvas(c); err != nil {
		t.Fatal(err)
	}
	w.edit(homeLabel, "Not saved")
	w.editVariant("mine")
	w.save()
	if notes := w.notes(); !strings.Contains(notes, "so the page was not either") || strings.Contains(notes, "page saved") {
		t.Errorf("notes %q", notes)
	}
	if read("pages/main_widget.glimmer.go") != page || read("pages/variants_gen.go") != strange || !c.IsDirty() {
		t.Error("the refused save changed a file")
	}
}

func conflictWithTheMainVersion(t *testing.T, w *web) {
	w.openLab()
	page := w.omni.Files("")[entryPage]
	w.edit(homeLabel, "Mine")
	w.save()
	w.bar("Saved to draft")
	w.omni.Push("", theirs(page, "Welcome to your new project", "Theirs"))
	w.Layout(render.Rect{W: 1280, H: 800})
	w.choose("Publish…")
	w.server.button("server-ask-ok").TriggerClick()
	w.bar("1 conflict")
	w.until("the versions", func() bool { return w.server.filed.loaded })
	for _, id := range []string{"server-files-view", "server-files-text"} {
		if b := w.server.find(id).Bounds(); b.W < 100 || b.H < 20 {
			t.Errorf("%s came after the dialog was open and has no room: %+v", id, b)
		}
	}
	if text := string(w.server.filed.versions.Theirs); !strings.Contains(text, `"Theirs"`) || w.server.row().conflict.Path != entryPage {
		t.Errorf("shows %q of %q", text, w.server.row().conflict.Path)
	}
	w.server.settle(true)
	w.bar("Saved to draft")
	w.choose("Publish…")
	w.server.button("server-ask-ok").TriggerClick()
	w.until("it is published", w.has("", `"Mine"`))
}

// The server refuses the merge that an answer makes: the person is told so, and is asked again.
func conflictWhoseAnswerIsRefused(t *testing.T, w *web) {
	w.openLab()
	page := w.omni.Files("")[entryPage]
	w.edit(homeLabel, "Mine")
	w.save()
	w.bar("Saved to draft")
	w.omni.Push("", theirs(page, "Welcome to your new project", "Theirs"))
	publish := func() {
		w.choose("Publish…")
		w.server.button("server-ask-ok").TriggerClick()
	}
	publish()
	w.bar("1 conflict")
	w.until("the versions", func() bool { return w.server.filed.loaded })
	w.server.settle(true)
	w.bar("Saved to draft")
	w.omni.Fail(func(op, _ string) (int, string, string) {
		if op == "git.commit" {
			return 502, "HANDLER_ERROR", "this cannot be merged"
		}
		return 0, "", ""
	})
	publish()
	w.bar("1 conflict")
	w.until("the versions again", func() bool { return w.server.filed.loaded })
	w.omni.Fail(nil)
	if !strings.Contains(w.notes(), "this cannot be merged") {
		t.Errorf("nobody says why: %q", w.notes())
	}
	w.server.settle(true)
	w.bar("Saved to draft")
	publish()
	w.until("it is published", w.has("", `"Mine"`))
}

// Somebody goes on changing the file while the person looks at the conflict: they choose
// between the versions that are there, or nothing happens.
func conflictThatChanges(t *testing.T, w *web) {
	w.openLab()
	page := w.omni.Files("")[entryPage]
	w.edit(homeLabel, "Mine")
	w.save()
	w.bar("Saved to draft")
	draft := w.draft()
	w.omni.Offline(true)
	w.edit(homeLabel, "Mine again")
	w.save()
	w.bar("1 change waiting")
	w.omni.Offline(false)
	push := func(text string) { w.omni.Push(draft, theirs(page, "Welcome to your new project", text)) }
	push("Theirs")
	w.server.host.Focused()
	w.bar("1 conflict")
	w.choose("Settle conflicts…")
	mine, their := w.server.button("server-files-mine"), w.server.button("server-files-theirs")
	if mine.Enabled || their.Enabled {
		t.Error("there is a choice before the versions are there")
	}
	note := func() string { return w.server.find("server-files-note").(*inputs.Label).Text }
	sees := func(text string) {
		t.Helper()
		w.until("the version "+text, func() bool {
			return w.server.filed.loaded && strings.Contains(string(w.server.filed.versions.Theirs), `"`+text+`"`) && mine.Enabled && their.Enabled
		})
	}
	sees("Theirs")
	if strings.Contains(note(), "again") {
		t.Errorf("at first it says %q", note())
	}
	push("Theirs too")
	w.server.host.Focused()
	sees("Theirs too")
	if !strings.Contains(note(), "changed again") {
		t.Errorf("then it says %q", note())
	}

	// The choice comes before the dialog has heard of the third version.
	was := w.server.row().conflict.Theirs
	push("Theirs at last")
	w.server.host.Focused()
	testwait.Until(t, 20*time.Second, "the engine to see it", func() bool {
		c := w.server.state().Sync.Conflicts
		return len(c) == 1 && c[0].Theirs != was
	})
	mine.TriggerClick()
	sees("Theirs at last")
	if !strings.Contains(note(), "changed again") || !w.has(draft, `"Theirs at last"`)() {
		t.Errorf("after the choice it says %q", note())
	}

	// A version that cannot be shown is not called deleted, and what replaces it says so.
	f := &w.server.filed
	loaded := f.versions
	text := func() string { return w.server.find("server-files-text").(*editors.Editor).Source() }
	f.versions.Theirs, f.versions.TheirsHidden = nil, true
	w.server.showVersions()
	if !strings.Contains(text(), "exists, but it cannot be shown: it is too large") || mine.Text != "Replace theirs without seeing it" || their.Text != "Use theirs" {
		t.Errorf("theirs hidden: %q, %q or %q", text(), mine.Text, their.Text)
	}
	f.versions = loaded
	f.versions.Mine, f.versions.MineHidden = nil, true
	w.server.showVersions()
	if mine.Text != "Keep mine" || their.Text != "Replace mine without seeing it" {
		t.Errorf("mine hidden: %q or %q", mine.Text, their.Text)
	}
	f.versions = loaded
	f.versions.Theirs = nil
	w.server.showVersions()
	if !strings.Contains(text(), "was deleted") || mine.Text != "Keep mine" {
		t.Errorf("theirs deleted: %q, %q", text(), mine.Text)
	}
	w.server.filePicked()
	sees("Theirs at last")
	if mine.Text != "Keep mine" || their.Text != "Use theirs" {
		t.Errorf("both there: %q or %q", mine.Text, their.Text)
	}
	mine.TriggerClick()
	w.until("mine on the server", w.has(draft, `"Mine again"`))
	w.until("the dialog to close", func() bool { return !w.server.dialog("server-files-dialog").IsOpen() })
}

// The button's menu is as it was opened, whatever happens to the project meanwhile: no item
// comes under the pointer in the place of another.
func openMenuStays(t *testing.T, w *web) {
	withComboLayers(t)
	w.openLab()
	size := render.Rect{W: 1280, H: 800}
	w.Layout(size)
	w.omni.Offline(true)
	w.edit(homeLabel, "Mine")
	w.save()
	w.bar("1 change waiting")
	w.Layout(size)
	core.FindByID(w, topBarServerID).(*inputs.Button).TriggerClick()
	look := func() (places []string) {
		var add func(core.Widget)
		add = func(x core.Widget) {
			places = append(places, fmt.Sprint(x.Bounds()))
			if list, ok := x.(*inputs.Tree); ok {
				for _, n := range list.VisibleNodes() {
					places = append(places, n.Label)
				}
				return
			}
			for _, c := range x.Children() {
				add(c)
			}
		}
		for _, p := range popup.Widgets() {
			p.Layout(size)
			add(p)
		}
		return places
	}
	was := look()
	if !strings.Contains(strings.Join(was, "|"), "Send the changes now") {
		t.Fatalf("the menu has %q", was)
	}
	w.omni.Offline(false)
	w.server.host.Focused()
	w.bar("Saved to draft")
	w.Layout(size)
	if now := look(); !slices.Equal(now, was) {
		t.Errorf("it has %q, and had %q", now, was)
	}
	if w.menu("Send the changes now") != nil {
		t.Error("the next menu would be the same, so this shows nothing")
	}
	popup.Widgets()[0].(*inputs.Popover).Dismiss()
}

// The first save gets no answer, and the server cannot say whether it was published and taken
// back since. The bar says just that, and one click sends it again.
func nobodyCanTell(t *testing.T, w *web) {
	w.openLab()
	w.nobodyCanTell("lab/copied.json")
	w.bar("1 change waiting")
	if it := w.menu("Keep my changes in a new draft"); it != nil || len(w.omni.Drafts()) > 0 {
		t.Errorf("drafts %v, and the menu has %+v", w.omni.Drafts(), it)
	}
	if rows := w.server.fileRows(); len(rows) != 1 || !strings.Contains(rows[0].note, "nobody can tell") {
		t.Errorf("rows %+v", rows)
	}
	w.choose("Send the changes now")
	w.bar("Saved to draft")
	if got := w.omni.Files(w.draft())["lab/copied.json"]; got == "" {
		t.Error("the draft does not have it")
	}
	w.omni.Fail(nil)
}

// nobodyCanTell adds a file to the open project, whose name in the repository is file, and
// has the send of it get lost so that the engine holds it. The server tells no history then.
func (w *web) nobodyCanTell(file string) {
	w.t.Helper()
	var away atomic.Bool
	fail := func(lost bool) {
		w.omni.Fail(func(op, _ string) (int, string, string) {
			switch {
			case op == "git.log":
				return 403, "", ""
			case op == "git.commit" && lost:
				away.Store(true)
				return 502, "", ""
			}
			return 0, "", ""
		})
	}
	fail(true)
	to := filepath.Join(w.d.projectRoot, filepath.Base(file))
	if err := os.WriteFile(to, []byte(w.omni.Files("")["lab/garnish.json"]), 0o644); err != nil {
		w.t.Fatal(err)
	}
	w.server.sendNow()
	w.until("the first try", func() bool { return away.Load() && w.server.cancel == nil })
	w.omni.Push("", map[string]string{"README.md": "other"})
	fail(false)
	_ = w.server.host.Do(func(e *projectsync.Engine) error { return e.Pull(context.Background()) })
	w.until("the engine to find out", func() bool { return errors.Is(w.server.state().Sync.Err, projectsync.ErrMaybeSent) })
}

// A page that a .gitignore excludes stays in this browser. The note of the save says so, and
// so does the question when signing out would lose it. See signOut for the rest.
func ignoredPage(t *testing.T, w *web) {
	w.omni.Push("", map[string]string{"lab/.gitignore": "*_local.glimmer.go\n"})
	w.openLab()
	w.d.OpenCanvasTab("")
	page := filepath.Join(w.d.projectRoot, "pages/mine_local.glimmer.go")
	only := "Saved pages/mine_local.glimmer.go in this browser only"
	w.d.SaveAs(page, w.env.Notify)
	w.until("the note about the first save", func() bool { return strings.Contains(w.notes(), only) })
	w.showNote(notify.Note{Topic: saveTopic + page})
	w.save()
	if !strings.Contains(w.notes(), only) {
		t.Errorf("notes %q", w.notes())
	}

	w.noStore.Store(true)
	w.signOutFromBar()
	w.until("the question", w.server.dialog("server-ask-dialog").IsOpen)
	if body := w.server.find("server-ask-body").(*inputs.Label).Text; !strings.Contains(body, "lab/pages/mine_local.glimmer.go") {
		t.Errorf("it asks %q", body)
	}
	w.server.closeAsk()
	w.noStore.Store(false)
}

func TestServerProject_SignOut(t *testing.T) {
	w := newWeb(t, "ann")
	w.omni.Push("", map[string]string{"lab/.gitignore": "*_local.glimmer.go\n"})
	w.signIn("ann")
	w.openLab()
	root := w.server.seam.root
	ignored := filepath.Join(w.d.projectRoot, "pages/mine_local.glimmer.go")
	if err := os.WriteFile(ignored, []byte("package pages\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.until("the engine to see it", func() bool { return len(w.server.state().Sync.Ignored) == 1 })
	w.omni.Offline(true)
	w.edit(homeLabel, "Kept")
	w.save()
	w.bar("1 change waiting")

	w.noStore.Store(true)
	w.signOutFromBar()
	ask := w.server.dialog("server-ask-dialog")
	w.until("the question", ask.IsOpen)
	w.server.closeAsk()
	if !appsettings.Load().HasDataToken() || w.d.projectRoot == "" {
		t.Fatal("signed out without an answer")
	}

	w.noStore.Store(false)
	core.FindByID(w, "settings-sign-out").(*inputs.Button).TriggerClick()
	again := 0 // whether the key that is gone is used once more
	who := w.server.seam.who
	w.server.seam.who = func(ctx context.Context, token string) (string, error) { again++; return who(ctx, token) }
	w.until("the page to go", func() bool { return w.gone })
	if w.d.projectRoot != "" || w.d.canvas != nil || !strings.Contains(w.goodbye, "Not confirmed by the server: 1 change,") || !strings.Contains(w.goodbye, "lab/pages/mine_local.glimmer.go") {
		t.Errorf("project %q, goodbye %q", w.d.projectRoot, w.goodbye)
	}
	if again > 0 || w.server.coming || w.loads != 1 {
		t.Errorf("signed in again %d times, loaded %d times", again, w.loads)
	}
	if wd, _ := os.Getwd(); filepath.Base(wd) != filepath.Base(root) {
		t.Errorf("working in %s", wd)
	}

	// Another person sees nothing of it.
	w.signIn("bea")
	if w.d.projectRoot != "" {
		t.Error("bea has ann's project")
	}
	// Ann has it back, offline still, with the page she was on.
	w.signIn("ann")
	w.until("ann's project", func() bool { return w.d.projectRoot != "" })
	if got := w.tab().Doc().FindByID(homeLabel).Props["text"]; got != "Kept" || !exists(ignored) {
		t.Errorf("the page says %v, the ignored file is there: %v", got, exists(ignored))
	}
	w.omni.Offline(false)
	w.server.host.Focused()
	w.bar("Saved to draft")

	// What the person gives up is not said to be kept.
	w.noStore.Store(true)
	w.signOutFromBar()
	ask = w.server.dialog("server-ask-dialog")
	w.until("the question", ask.IsOpen)
	w.server.button("server-ask-ok").TriggerClick()
	w.until("the page to go", func() bool { return w.gone })
	if !strings.Contains(w.goodbye, "Lost, as you chose: ") || !strings.Contains(w.goodbye, "mine_local.glimmer.go") || strings.Contains(w.goodbye, "kept") {
		t.Errorf("goodbye %q", w.goodbye)
	}
}

// A link to a page wins over the page that was in front last.
func restoresThePlaceUnlessLinked(t *testing.T, w *web) {
	w.openLab()
	const last = 3
	w.shell.Select(last)
	w.saveSession()
	again := func(linked bool) {
		w.server.host.CloseProject(context.Background())
		w.server.follow(false)
		w.shell.Select(1)
		w.server.linked, w.server.atStart = linked, 1
		if err := session.SaveProject(w.server.host.Dir("lab"), last, w.server.host.Dir("lab")+"/pages/main_widget.glimmer.go"); err != nil {
			t.Fatal(err)
		}
		if err := w.server.host.Open(context.Background(), "lab", nil); err != nil {
			t.Fatal(err)
		}
		w.server.follow(true)
	}
	again(true)
	if w.shell.Active() != 1 || w.d.canvas == nil {
		t.Errorf("with a link page %d is in front, tab %v", w.shell.Active(), w.d.canvas)
	}
	again(false)
	if w.shell.Active() != last {
		t.Errorf("without one page %d is in front", w.shell.Active())
	}
}

// A project that is opened for the first time does not bring the page of the one before.
func firstOpenHasOnlyItsOwnPages(t *testing.T, w *web) {
	w.openLab()
	lab := w.d.projectRoot
	if err := w.server.host.CloseProject(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.server.follow(false)
	// As a second tab of the browser has it, which did not see the project of the first.
	if err := session.SaveProject(lab, 1, lab+"/pages/main_widget.glimmer.go"); err != nil {
		t.Fatal(err)
	}
	if err := w.server.host.Open(context.Background(), "old", nil); err != nil {
		t.Fatal(err)
	}
	w.server.follow(false)
	w.d.eachCanvas(func(_ int, c *widgets.Canvas) {
		if c.Path != "" && !strings.HasPrefix(c.Path, w.d.projectRoot) {
			t.Errorf("%s has a tab with %s", w.d.projectRoot, c.Path)
		}
	})
}

// Another version of the project replaces what the tabs show, and edits the person gave up.
func anotherVersion(t *testing.T, w *web) {
	w.openLab()
	w.edit(homeLabel, "In the draft")
	w.save()
	w.bar("Saved to draft")
	w.edit(homeLabel, "Given up")
	w.server.showVersionsDialog(true)
	w.until("the drafts", func() bool { return len(w.server.open.drafts) == 1 && !w.server.open.loading })
	w.server.combo("server-open-version").SetValue(mainPick)
	w.server.button("server-open-ok").TriggerClick()
	w.bar("Main version")
	w.until("the main version's page", func() bool {
		return w.tab().Doc().FindByID(homeLabel).Props["text"] == "Welcome to your new project" && !w.tab().IsDirty()
	})
	if !w.has(w.draft(), `"In the draft"`)() {
		t.Error("the draft is not as it was")
	}
}

func newOnTheServer(t *testing.T, w *web) {
	overlays(t)
	w.Layout(render.Rect{W: 1280, H: 800})
	w.server.newProject()
	for _, o := range overlay.Widgets() {
		if d, ok := o.(*dialogs.Dialog); ok && d.ID() == "new-project-dialog" {
			if create := core.FindByID(d, "project-dialog-create").Bounds(); create.H == 0 || d.Bounds().Bottom()-create.Bottom() < 8 {
				t.Errorf("the buttons %+v touch the edge of the dialog %+v", create, d.Bounds())
			}
			d.Close()
		}
	}
	made := ""
	w.server.create("lab", ProjectOptions{Shell: "Rail"}, func(why string) { made = why + "." })
	w.until("the refusal", func() bool { return made != "" })
	if !strings.Contains(made, "already") {
		t.Errorf("over lab: %q", made)
	}
	made = ""
	w.server.create("fresh", ProjectOptions{Shell: "Rail"}, func(why string) { made = why + "." })
	w.until("the project", func() bool { return made != "" })
	if made != "." || filepath.Base(w.d.projectRoot) != "fresh" {
		t.Fatalf("%q, %s", made, w.d.projectRoot)
	}
	w.bar("Saved to draft")
	if w.omni.Files(w.draft())["fresh/garnish.json"] == "" || w.omni.Files("")["fresh/garnish.json"] != "" {
		t.Error("it is not in the draft, or in the main version")
	}

	// An untitled page goes into the project.
	w.d.OpenCanvasTab("")
	w.edit2()
	w.save()
	if rel := w.d.shownPath(w.tab().Path); rel != "pages/untitled.glimmer.go" {
		t.Errorf("saved as %s", rel)
	}

	w.bar("Saved to draft")
	w.choose("Discard draft…")
	ask := w.server.dialog("server-ask-dialog")
	w.until("the question", ask.IsOpen)
	if body := core.FindByID(ask, "server-ask-body").(*inputs.Label).Text; !strings.Contains(body, "fresh/") || !strings.Contains(body, "cannot be undone") {
		t.Errorf("asks %q", body)
	}

	// What somebody else adds to the draft is not discarded before the person has seen it.
	w.omni.Push(w.draft(), map[string]string{"fresh/pages/later.go": "package pages\n"})
	w.server.button("server-ask-ok").TriggerClick()
	w.until("the question about that too", func() bool {
		return ask.IsOpen() && strings.Contains(core.FindByID(ask, "server-ask-body").(*inputs.Label).Text, "Something changed since you were asked")
	})
	if w.omni.Files(w.draft())["fresh/pages/later.go"] == "" {
		t.Error("it is gone already")
	}
	w.omni.Fail(func(op, _ string) (int, string, string) {
		if op == "git.worktrees.delete" {
			return 403, "", "not authorized"
		}
		return 0, "", ""
	})
	w.server.button("server-ask-ok").TriggerClick()
	w.until("the refusal", func() bool {
		return strings.Contains(w.server.find("server-ask-error").(*inputs.Label).Text, "Nothing was discarded. Your account may not")
	})
	w.omni.Fail(nil)
	w.server.button("server-ask-ok").TriggerClick()
	w.until("the draft is gone", func() bool { return len(w.omni.Drafts()) == 0 && !ask.IsOpen() })
}

// edit2 makes the untitled page differ from an empty one.
func (w *web) edit2() {
	w.tab().Instantiate("Label", map[string]any{"text": "x"}, w.tab().Doc().Root.ID, 0)
	w.tab().FireMutate()
}

// What the server cannot do is said in the dialog that needs it.
func openDialogSaysWhatIsWrong(t *testing.T, w *web) {
	w.actionsWithoutAProject(t)
	if pick := w.server.combo("server-open-version"); pick.SortOptions {
		t.Error("the versions are sorted by name") // the main version is first, then the draft that changed last
	}
	for _, c := range []struct {
		status  int
		message string
		want    string
	}{
		{403, "not authorized", "Your account may not"},
		{503, `no plugin registered for "git.ls"`, "git plugin is not installed"},
		{-1, "", "does not answer"},
	} {
		w.omni.Fail(func(string, string) (int, string, string) { return c.status, "", c.message })
		w.server.showOpenDialog()
		w.until(c.want, func() bool {
			return strings.Contains(w.server.find("server-open-note").(*inputs.Label).Text, c.want)
		})
		if w.server.button("server-open-ok").Enabled {
			t.Errorf("%s: Open can be pressed", c.want)
		}
		w.server.closeOpen()
	}
	w.omni.Fail(nil)
	w.omni.Push("", map[string]string{"lab/garnish.json": "", "old/garnish.json": ""})
	w.server.showOpenDialog()
	w.until("an empty repository", func() bool {
		return strings.Contains(w.server.find("server-open-note").(*inputs.Label).Text, "no projects yet")
	})
}

func TestInBrowser_NoFoldersOfThisMachine(t *testing.T) {
	old := inBrowser
	t.Cleanup(func() { inBrowser = old })
	labels := func() (out []string) {
		for _, p := range pickerPlaces() {
			out = append(out, p.Label)
		}
		return out
	}
	inBrowser = func() bool { return true }
	if got := labels(); !slices.Equal(got, []string{"Project"}) {
		t.Errorf("places %v", got)
	}
	inBrowser = func() bool { return false }
	if got := labels(); len(got) != 4 {
		t.Errorf("on the desktop %v", got)
	}
}

func TestMergePageFiles(t *testing.T) {
	f := func(text string) pageFiles {
		if text == "" {
			return pageFiles{}
		}
		return pageFiles{"p": []byte(text)}
	}
	saw := func(path, theirs string) []saveClash { return []saveClash{{path: path, theirs: []byte(theirs)}} }
	for _, c := range []struct {
		name, base, mine, theirs string
		shown                    []saveClash
		want                     string
		clash                    bool
	}{
		{"only mine", "a\n", "b\n", "a\n", nil, "b\n", false},
		{"only theirs", "a\n", "a\n", "b\n", nil, "b\n", false},
		{"both, apart", "1\n2\n3\n4\n5\n", "one\n2\n3\n4\n5\n", "1\n2\n3\n4\nfive\n", nil, "one\n2\n3\n4\nfive\n", false},
		{"both, together", "a\n", "b\n", "c\n", nil, "", true},
		{"both, mine stays", "a\n", "b\n", "c\n", saw("p", "c\n"), "b\n", false},
		{"they deleted it", "a\n", "a\n", "", nil, "", false},
		{"they deleted what I changed", "a\n", "b\n", "", nil, "", true},
		{"I deleted what they changed", "a\n", "", "b\n", nil, "", true},
		{"I deleted it and that stays", "a\n", "", "b\n", saw("p", "b\n"), "", false},
		{"mine was to stay over another one", "a\n", "b\n", "c\n", saw("p", "d\n"), "", true},
		{"mine was to stay over another file", "a\n", "b\n", "c\n", saw("q", "c\n"), "", true},
		{"mine was to stay over what they emptied", "a\n", "b\n", "\n", []saveClash{{path: "p"}}, "", true},
		{"mine stays over what they deleted", "a\n", "b\n", "", []saveClash{{path: "p"}}, "b\n", false},
		{"I made it", "", "a\n", "", nil, "a\n", false},
	} {
		out, clashes := mergePageFiles(f(c.base), f(c.mine), f(c.theirs), c.shown)
		if string(out["p"]) != c.want || len(clashes) > 0 != c.clash {
			t.Errorf("%s: %q, clashes %v", c.name, out["p"], clashes)
		}
	}
}

// actionsWithoutAProject checks that what cannot be done is said in words.
func (w *web) actionsWithoutAProject(t *testing.T) {
	t.Helper()
	for id, want := range map[string]string{
		"view.preview": "Preview needs the desktop app",
		"page.new":     "Open a project or create one first.",
		"file.open":    "Open a project or create one first.",
	} {
		if _, err := w.commands.Run(context.Background(), w, id, action.Args{}); err != nil {
			t.Errorf("%s: %v", id, err)
		}
		if !strings.Contains(w.notes(), want) {
			t.Errorf("%s says %q", id, w.notes())
		}
	}
}

// Every kind of file that is not simply on the server has its row, once.
func TestFileRows(t *testing.T) {
	var got []string
	for _, r := range fileRows("lab", projectsync.Status{
		Conflicts:  []projectsync.Conflict{{Path: "a", Why: "both changed the same lines"}, {Path: "b", Main: true, Why: "you deleted it"}},
		Missing:    []string{"c", "d"},
		Waiting:    []string{"a", "e", "f"},
		Unsendable: []projectsync.FileNote{{Path: "f", Why: "it is too large"}},
		NotLoaded:  []projectsync.FileNote{{Path: "lab/g"}, {Path: "go.mod"}},
		Ignored:    []string{"h"},
	}) {
		row := r.label
		if r.asks() {
			row += "?" // it asks
		}
		if strings.Contains(r.note, "published") {
			row += " stops publishing"
		}
		got = append(got, row)
	}
	want := []string{"Conflict: a?", "Conflict: b? stops publishing", "2 missing files?", "Not sent: f",
		"Waiting: e", "Not loaded: g", "Not loaded: go.mod", "Only here: h"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A row says why its file waits. "Not sent yet" is for a change that was never sent.
func TestFileRows_WhyItWaits(t *testing.T) {
	rows := fileRows("lab", projectsync.Status{Waiting: []string{"lab/a", "lab/b"},
		Why: map[string]string{"lab/b": "the server did not say whether it got the last change of it"}})
	if len(rows) != 2 || !strings.Contains(rows[0].note, "has not been sent yet") {
		t.Fatalf("rows %+v", rows)
	}
	if n := rows[1].note; strings.Contains(n, "has not been sent yet") || !strings.Contains(n, "did not say whether it got") {
		t.Errorf("b: %q", n)
	}
}
