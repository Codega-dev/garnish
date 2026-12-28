package wikipage

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/nav"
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
	r.until("the drafts", func() bool { return r.isOpen("wiki-drafts-dialog") && len(r.rows("wiki-drafts-list")) > 0 })
}
