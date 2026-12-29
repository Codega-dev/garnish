package wikipage

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/docpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Without a token the page asks for nothing. An address that comes meanwhile
// opens once somebody has signed in.
func TestSignedOut(t *testing.T) {
	app := &host{pages: []core.Widget{core.NewBaseWidget("other"), nil}}
	app.pages[1] = core.NewBaseWidget("wiki")
	router := nav.New(app)
	var bound Binding
	r := open(t, setup{bind: func(b *Binding) { bound = *b; b.Token = "" }, opts: Options{Routes: &Routes{Prefix: "wiki", Router: router}}})
	if err := router.Go("#/wiki/guides/setup?draft=d1"); err != nil {
		t.Fatal(err)
	}
	r.quiet(50 * time.Millisecond)
	for _, op := range []string{"access", "tree", "drafts.list", "page", "query"} {
		if n := len(r.srv.Requests(op)); n != 0 {
			t.Errorf("%d calls of %s", n, op)
		}
	}
	r.p.Retarget(bound)
	r.showing("/guides/setup.md")
	if r.p.Draft() != "d1" {
		t.Errorf("draft = %q", r.p.Draft())
	}
	// Signing out keeps the text, and asks for nothing more.
	r.until("the page to be editable", func() bool {
		ed := r.p.docs.EditorAt(r.p.active) // none while it opens again, with the rights that came after it
		return ed != nil && ed.Editable()
	})
	r.typeText("mine ")
	out := bound
	out.Token = ""
	r.p.Retarget(out)
	n := len(r.srv.Requests("save_many"))
	r.p.SaveAll()
	r.quiet(50 * time.Millisecond)
	if len(r.srv.Requests("save_many")) != n || !strings.Contains(r.ed().Source(), "mine ") {
		t.Error("signed out, it saved or dropped the text")
	}
	r.p.Retarget(bound)
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
}

// A wiki whose pages the plugin only reads: browsing works, images included, and
// the page is read only without a word about errors.
func TestAWikiThatIsOnlyRead(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.ReadOnly = true
		s.Pages[""]["guides/setup.md"] = doc("Setup guide", "Look:\n\n![Plan](setup.assets/plan.png)\n\n[About](/about/)")
		s.Images["guides/setup.assets/plan.png"] = pngOf(t, 1)
	}})
	r.showing("/_index.md")
	r.page("/guides/setup.md")
	r.until("the image", func() bool {
		return r.ed().Flavor.(editors.MarkdownFlavor).OnLoadImage("setup.assets/plan.png") != nil
	})
	r.p.OpenHref("/about/")
	r.showing("/about.md")
	r.until("the rights", func() bool { return r.p.accessIn && r.p.draftsIn })
	if got := editingChrome(r); len(got) != 0 || r.notice() != "" {
		t.Errorf("it offers %q and says %q", got, r.notice())
	}
	contains(t, "status", r.text("wiki-status"), "Read only")
	r.menu("Page history…")
	r.until("the reason", func() bool { return strings.Contains(r.text("wiki-history-note"), "can only be read") })
	for _, n := range r.notes {
		if n.Text != "" {
			t.Errorf("it says %+v", n)
		}
	}
}

// A host asks the wiki before it closes or goes to another server.
func TestLeave(t *testing.T) {
	r := open(t, setup{})
	left, stayed := 0, 0
	leave := func() { r.p.Leave(func() { left++ }, func() { stayed++ }) }
	leave()
	if left != 1 {
		t.Fatal("nothing was unsaved, and it asked")
	}
	r.draft("d1")
	r.typeText("mine ")
	leave()
	r.press("wiki-ask-cancel")
	r.quiet(0)
	if left != 1 || stayed != 1 {
		t.Fatalf("left %d, stayed %d", left, stayed)
	}
	stop := r.refuse("save_many", http.StatusBadGateway, "HANDLER_ERROR", "git: disk full")
	leave()
	r.press("wiki-ask-ok")
	r.until("the failure", func() bool { return strings.Contains(r.notice(), "disk full") })
	if left != 1 {
		t.Fatal("it left without the text")
	}
	stop()
	leave()
	r.press("wiki-ask-ok")
	r.until("the save", func() bool { return left == 2 })
}

// While another page of the application is in front its address stays, and going
// back to the wiki finds the page that was open.
func TestTheAddressIsOfThePageInFront(t *testing.T) {
	h := history(t, "")
	app := &host{pages: []core.Widget{core.NewBaseWidget("files"), core.NewBaseWidget("empty")}}
	router := nav.New(app)
	r := open(t, setup{opts: Options{Routes: &Routes{Prefix: "wiki", Router: router}}})
	app.pages[1] = r.p
	app.Select(1)
	r.showing("/_index.md")
	r.page("/about.md")
	app.Select(0)
	at := h.Current()
	r.p.OpenHref("/guides/setup/")
	r.showing("/guides/setup.md")
	if h.Current() != at {
		t.Errorf("a page that is not in front changed the address to %q", h.Current())
	}
	app.Select(1)
	if h.Current() != "#/wiki/guides/setup" {
		t.Errorf("back in the wiki the address is %q", h.Current())
	}
}

// A page opened at a heading stays there: an image above that arrives later is
// taller than its placeholder and moves the heading, and a second link to the open
// page reads nothing again. A heading that is not there leaves the page at its top.
func TestAHeadingStaysWhenImagesArrive(t *testing.T) {
	var tall bytes.Buffer
	if err := png.Encode(&tall, image.NewRGBA(image.Rect(0, 0, 20, 600))); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Images["images/tall.png"] = tall.Bytes()
		s.Pages[""]["about.md"] = doc("About us", "![tall](images/tall.png)\n\n"+strings.Repeat("Text.\n\n", 40)+"## Target heading\n\n"+strings.Repeat("More.\n\n", 80))
		s.Hold = func(op string, _ map[string]any) {
			if op == "image.read" {
				<-release
			}
		}
	}})
	r.showing("/_index.md")
	r.p.OpenHref("/about/#target-heading")
	r.showing("/about.md")
	r.until("the heading", func() bool { return r.ed().ScrollOffset() > 200 })
	before := r.ed().ScrollOffset()
	close(release)
	r.until("the heading after the image", func() bool { return r.ed().ScrollOffset() > before+400 })

	n := len(r.srv.Requests("page"))
	r.ed().SetScrollOffset(0)
	r.p.OpenHref("/about/#target-heading")
	r.until("the heading again", func() bool { return r.ed().ScrollOffset() > 200 })
	if len(r.srv.Requests("page")) != n {
		t.Error("the open page was read again")
	}
	r.p.OpenHref("/guides/setup/#no-such-heading")
	r.showing("/guides/setup.md")
	r.quiet(0)
	if r.ed().ScrollOffset() != 0 || r.notice() != "" {
		t.Errorf("offset %d, notice %q", r.ed().ScrollOffset(), r.notice())
	}
}

// Links into the application ("#/tickets/…") are the editor's to open: the wiki
// neither follows them nor sends them to the browser.
func TestAppLinksAreNotTheWikis(t *testing.T) {
	var opened []string
	browser.SetOpener(func(u string) error { opened = append(opened, u); return nil })
	defer browser.SetOpener(nil)
	r := open(t, setup{})
	r.showing("/_index.md")
	r.p.followLink("/_index.md", core.ClassifyLink("#/tickets/t-1"))
	r.quiet(20 * time.Millisecond)
	if r.p.active != "/_index.md" || r.notice() != "" || len(opened) != 0 {
		t.Errorf("active %q, notice %q, opened %q", r.p.active, r.notice(), opened)
	}
}

// A host has a way to the front page and to the drafts, for its own header.
func TestAHostOpensHomeAndDrafts(t *testing.T) {
	r := open(t, setup{})
	r.page("/guides/setup.md")
	r.p.OpenHome()
	r.showing("/_index.md")
	r.p.OpenDrafts()
	r.until("the drafts", func() bool { return r.p.DraftsShown() && r.draftRow("d1") != nil })
	r.p.OpenHome()
	r.until("the front page", func() bool { return !r.p.DraftsShown() && r.p.docs.IsVisible() })
}

// A host gives the list of pages and the editor its own look with variants, and its own
// words. The page's own settings of both stay.
func TestAHostChoosesTheLook(t *testing.T) {
	const menu, sheet = "test: menu", "test: sheet"
	catalog.RegisterVariant(catalog.Variant{Base: "FileExplorer", Name: menu, FieldOverrides: []catalog.FieldOverride{
		{Field: "HideIcons", Value: true}, {Field: "CaretFolds", Value: true}, {Field: "IndentGuides", Value: false},
	}})
	catalog.RegisterVariant(catalog.Variant{Base: "Editor", Name: sheet, FieldOverrides: []catalog.FieldOverride{
		{Field: "Variant", Value: theme.EditorPage}, {Field: "MaxContentWidth", Value: 600},
	}})
	t.Cleanup(func() {
		catalog.UnregisterVariant("FileExplorer", menu)
		catalog.UnregisterVariant("Editor", sheet)
	})
	r := open(t, setup{opts: Options{
		Labels: docpage.Labels{Root: "Harbour"},
		ConfigureExplorer: func(fe *files.FileExplorer) {
			if err := catalog.ApplyVariant(fe, "FileExplorer", menu); err != nil {
				t.Error(err)
			}
		},
		ConfigureMarkdown: func(m docpage.MarkdownSetup) {
			if err := catalog.ApplyVariant(m.Editor, "Editor", sheet); err != nil {
				t.Error(err)
			}
		},
	}})
	r.showing("/_index.md")
	if got := r.text("files-explorer-title"); got != "Pages" {
		t.Errorf("the list is headed %q", got)
	}
	r.draft("d1") // which binds the list again
	r.page("/guides/setup.md")
	r.seen("Setup guide")
	fe := r.p.docs.Explorer()
	if fe.VisibleNodes()[0].Label != "Harbour" || !fe.HideIcons || fe.IndentGuides {
		t.Errorf("the list starts with %q, icons hidden %v, guides %v", fe.VisibleNodes()[0].Label, fe.HideIcons, fe.IndentGuides)
	}
	if ed := r.ed(); ed.Variant() != theme.EditorPage || ed.MaxContentWidth != 600 || !ed.Editable() {
		t.Errorf("the page is in variant %v, %d wide, editable %v", ed.Variant(), ed.MaxContentWidth, ed.Editable())
	}

	// Its caret folds a folder and opens nothing; the name opens the folder's page, and
	// the folder.
	row := fe.CellRect(slices.Index(fe.VisibleNodes(), r.node("Guides")), 0)
	at := render.Point{X: row.X, Y: row.Y + row.H/2}
	for at.X < row.Right() && fe.CaretAt(at) == nil {
		at.X++
	}
	r.clickAt(at.X+1, at.Y)
	r.quiet(50 * time.Millisecond)
	if r.node("Guides").Expanded || r.p.active != "/guides/setup.md" {
		t.Errorf("after a click on its caret the folder is open: %v, and %s shows", r.node("Guides").Expanded, r.p.active)
	}
	for range 2 {
		r.row(fe.Tree, "Guides")
		r.showing("/guides/_index.md")
		if !r.node("Guides").Expanded {
			t.Error("a click on the name closes the folder")
		}
	}
}
