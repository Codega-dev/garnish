package pages

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/cards"
	"example.com/garnish/internal/testwait"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// wikiSite is the wiki the tests read.
func wikiSite() map[string]string {
	page := func(title, body string) string { return "---\ntitle: " + title + "\n---\n\n" + body + "\n" }
	return map[string]string{
		"_index.md":        page("Welcome", "Hello."),
		"about.md":         page("About us", "Who we are."),
		"setup/_index.md":  page("Setup", strings.Repeat("Text.\n\n", 80)+"## Steps\n\nEnd.\n\n"+strings.Repeat("More.\n\n", 80)),
		"setup/install.md": page("Install", "Do it."),
	}
}

func fakeWiki(t *testing.T) *wikifake.Server {
	t.Helper()
	srv := wikifake.New(wikiSite())
	t.Cleanup(srv.Close)
	return srv
}

var wikiViewport = render.Rect{W: 1400, H: 900}

// wikiRig is a Wiki page alone in a window, against the fake plugin.
type wikiRig struct {
	*testing.T
	*Wiki
	srv   *wikifake.Server
	mw    *mainwindow.MainWindow
	notes []notify.Note
}

func newWikiRig(t *testing.T, router *nav.Router) *wikiRig {
	t.Helper()
	theme.SetTheme(themes.Light())
	r := &wikiRig{T: t, srv: fakeWiki(t), Wiki: unmountAtEnd(t, NewWiki())}
	t.Cleanup(r.page.Docs().CloseAllEditors)
	r.mw = newTestWindow(t, r.Wiki)
	r.Wire(gql.New(r.srv.Endpoint(), wikifake.Token), router, nil, func(n notify.Note) { r.notes = append(r.notes, n) })
	r.until("the front page", func() bool { return r.ed("/_index.md") != nil })
	return r
}

func (r *wikiRig) until(what string, cond func() bool) {
	r.Helper()
	testwait.UntilDo(r.T, 10*time.Second, what, func() { pump(r.mw, wikiViewport, 1) }, cond)
}

func (r *wikiRig) ed(path string) *editors.Editor { return r.page.Docs().EditorAt(path) }

func (r *wikiRig) click(id string) {
	r.Helper()
	b, ok := core.FindByID(r.Wiki, id).(*inputs.Button)
	if !ok || !b.Base().IsVisible() {
		r.Fatalf("no button %s", id)
	}
	b.TriggerClick()
}

// draft opens a draft and types text into the front page of it.
func (r *wikiRig) draftWithText(text string) *editors.Editor {
	r.Helper()
	r.page.OpenDraft("d1")
	r.until("the draft", func() bool { ed := r.ed("/_index.md"); return r.page.Draft() == "d1" && ed != nil && ed.Editable() })
	ed := r.ed("/_index.md")
	ed.InsertText(editors.Position{NodeID: editors.LeavesInOrder(ed.Doc)[0].NodeID()}, text)
	return ed
}

// The person is who the server says the token is. Another token of theirs keeps
// the tabs with their text; signing out asks the server for nothing more.
func TestWikiFollowsThePerson(t *testing.T) {
	r := newWikiRig(t, nil)
	r.until("the person", func() bool { return r.host.Bound().Viewer.ID == "u1" })
	ed := r.draftWithText("mine ")

	r.srv.With(func() { r.srv.Users["tok-2"], r.srv.Users["tok-3"] = "u1", "u1" })
	r.Retarget(gql.New(r.srv.Endpoint(), "tok-2"))
	r.until("the new token", func() bool { return r.host.Bound().Token == "tok-2" })
	if r.ed("/_index.md") != ed || !r.page.HasUnsavedChanges() {
		t.Fatal("a new token of the same person closed their tab")
	}

	r.Retarget(gql.New(r.srv.Endpoint(), ""))
	time.Sleep(50 * time.Millisecond) // what was asked before is answered
	pump(r.mw, wikiViewport, 5)
	n := len(r.srv.Requests("tree")) + len(r.srv.Requests("access")) + len(r.srv.Requests("query"))
	pump(r.mw, wikiViewport, 20)
	if got := len(r.srv.Requests("tree")) + len(r.srv.Requests("access")) + len(r.srv.Requests("query")); got != n {
		t.Errorf("%d requests while nobody is signed in", got-n)
	}
	r.Retarget(gql.New(r.srv.Endpoint(), "tok-3"))
	r.until("the sign-in", func() bool { return r.host.Bound().Token == "tok-3" })
	if r.ed("/_index.md") != ed || !strings.Contains(ed.Source(), "mine ") {
		t.Error("the text was lost by signing in again")
	}

	other := fakeWiki(t)
	r.Retarget(gql.New(other.Endpoint(), wikifake.Token))
	r.until("the other server", func() bool {
		return r.page.Draft() == "" && r.ed("/_index.md") != nil && len(other.Requests("page")) > 0
	})
	if r.page.HasUnsavedChanges() {
		t.Error("text of the old server is still there")
	}
}

// Ask the wiki opens a sheet with the Wiki chat profile under the scope "wiki". The
// panel is made the first time, so opening the page starts no chat, and kept.
func TestWikiAskOpensAndStartsOnce(t *testing.T) {
	r := newWikiRig(t, nil)
	sheet := core.FindByID(r.Wiki, "wiki-chat-sheet").(*inputs.Drawer)
	if sheet.Open || core.FindByID(r.Wiki, "wiki-chat") != nil {
		t.Fatal("there is a chat before anybody asked")
	}
	if sheet.Variant() != inputs.DrawerPersistent || sheet.Anchor != inputs.DrawerRight || sheet.Size != 420 {
		t.Errorf("sheet: variant %v, anchor %v, size %d", sheet.Variant(), sheet.Anchor, sheet.Size)
	}
	r.click("wiki-ask")
	chat, ok := core.FindByID(r.Wiki, "wiki-chat").(*cards.ChatTabsPanel)
	if !ok || !sheet.Open {
		t.Fatal("no chat")
	}
	if chat.Profile() != chatprofiles.Wiki || chat.Scope() != "wiki" {
		t.Errorf("profile %q, scope %q", chat.Profile(), chat.Scope())
	}
	r.until("a chat tab", func() bool { return len(chat.Panels()) == 1 })
	r.click("wiki-ask")
	if sheet.Open {
		t.Error("the button does not close the sheet")
	}
	r.click("wiki-ask")
	if core.FindByID(r.Wiki, "wiki-chat") != core.Widget(chat) {
		t.Error("reopening made another chat")
	}
}

// wikiDraftsScreen is a drafts screen as the wiki plugin serves it.
const wikiDraftsScreen = `package views

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (d *Drafts) Build() {
	root := inputs.NewContainer("d-root")
	name := inputs.NewLabel("d-name", "")
	root.AddChild(name)
	publish := inputs.NewButton("d-publish", "Publish")
	root.AddChild(publish)
	d.AddChild(root)

	// Wires
	publish.SubscribeClicked(func() { d.draftPublish() })
}

func (d *Drafts) draftPublish() {}

const DraftsBindings = ` + "`" + `{
	"Records":[{"Target":"d-root","Table":"","Fields":[{"Target":"d-name","Column":"name"}]}],
	"Wires":[{"SenderID":"d-publish","Signal":"Clicked","Command":"draft.publish","Args":[]}]}` + "`" + `
`

// The plugin's own screens are drawn from their source, filled with the row and
// tied to the wiki's commands. A configured folder wins over what is served, and
// a source that cannot be read leaves the wiki's own screen.
func TestWikiDrawsThePluginsScreens(t *testing.T) {
	r := newWikiRig(t, nil)
	published := 0
	commands := map[string]func(){"draft.publish": func() { published++ }}
	v, err := r.servedView("drafts", wikiDraftsScreen, commands)
	if err != nil {
		t.Fatal(err)
	}
	w := unmountAtEnd(t, core.Widget(v))
	v.SetRow(map[string]any{"id": "d1", "name": "My draft"})
	if l, ok := core.FindByID(w, "d-name").(*inputs.Label); !ok || l.Text != "My draft" {
		t.Errorf("the row did not arrive: %v", l)
	}
	core.FindByID(w, "d-publish").(*inputs.Button).TriggerClick()
	if published != 1 {
		t.Errorf("Publish ran %d times", published)
	}
	if _, err := r.servedView("drafts", "no go code", commands); err == nil {
		t.Error("a source that is no screen was drawn")
	}
	// It stands in a dialog that gives it the height it asks for: all of the screen's.
	lines := "\td.SetLayout(layout.NewVerticalLayout(0))\n\troot.SetLayout(layout.NewVerticalLayout(0))\n"
	for i := range 12 {
		lines += fmt.Sprintf("\tline%[1]d := inputs.NewLabel(\"d-line-%[1]d\", \"Text\")\n\troot.AddChild(line%[1]d)\n", i)
	}
	source := strings.Replace(wikiDraftsScreen, "glimmer/inputs\"\n", "glimmer/inputs\"\n\t\"github.com/ricochet2200/glimmer/layout\"\n", 1)
	tall, err := r.servedView("drafts", strings.Replace(source, "\tpublish := ", lines+"\tpublish := ", 1), commands)
	if err != nil {
		t.Fatal(err)
	}
	tw := unmountAtEnd(t, core.Widget(tall))
	free := render.Constraints{MaxW: 400}
	if got, screen := tw.Measure(free).H, core.FindByID(tw, "d-root").Measure(free).H; got < screen {
		t.Errorf("the view asks for %d of the %d its screen is high", got, screen)
	}

	dir := filepath.Join(t.TempDir(), "wiki")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drafts.glimmer.go"), []byte(strings.Replace(wikiDraftsScreen, "d-name\", \"\"", "d-name\", \"local\"", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	was := viewDirs
	viewDirs = func() map[string]string { return map[string]string{"wiki": dir} }
	t.Cleanup(func() { viewDirs = was })
	if _, err := r.servedView("drafts", "no go code", commands); err != nil {
		t.Errorf("the folder's screen: %v", err)
	}
}

// Table fences show live in a wiki page, as they did.
func TestWikiShowsTableFences(t *testing.T) {
	r := newWikiRig(t, nil)
	r.srv.With(func() {
		r.srv.Pages[""]["about.md"] = "---\ntitle: About us\n---\n\n```omni-table\n{\"table\":\"tickets\"}\n```\n"
	})
	r.page.OpenHref("/about/")
	r.until("the page", func() bool { return r.ed("/about.md") != nil })
	var kinds []string
	for _, n := range editors.LeavesInOrder(r.ed("/about.md").Doc) {
		kinds = append(kinds, fmt.Sprintf("%T", n))
	}
	if !slices.Contains(kinds, "*editors.EmbedNode") {
		t.Errorf("the page is %q, want a live table in it: %q", kinds, r.ed("/about.md").Source())
	}
}

// Closing the window with unsaved text only in the Wiki raises the Wiki, which
// asks; so does signing out from the bar.
func TestLeavingAsksInTheWiki(t *testing.T) {
	r := newWikiRig(t, nil)
	s := bareShell(t)
	s.wikiPage = r.Wiki
	r.draftWithText("mine ")
	if !s.HasUnsavedChanges() {
		t.Fatal("the Wiki's text does not count")
	}
	exits := 0
	s.ConfirmUnsavedClose(func() { exits++ })
	if dlg, ok := core.FindByID(s, "unsaved-close-confirm").(*dialogs.Dialog); !ok || dlg.IsOpen() {
		t.Error("the general question shows for text only the Wiki has")
	}
	if exits != 0 {
		t.Fatal("it closed without a question")
	}
	seedTestSettings(t, appsettings.Settings{ServerURL: r.srv.Endpoint(), APIKey: wikifake.Token})
	s.signOutFromBar()
	if !appsettings.Load().HasDataToken() {
		t.Error("signed out without a question")
	}
	r.page.SaveAll()
	r.until("the save", func() bool { return !s.HasUnsavedChanges() })
	s.signOutFromBar()
	s.ConfirmUnsavedClose(func() { exits++ })
	if appsettings.Load().HasDataToken() || exits != 1 {
		t.Errorf("still signed in, or not closed (%d)", exits)
	}
}
