package wikipage

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

// draftRow is the row of a draft in the list, nil when it has none.
func (r *rig) draftRow(ref files.Ref) *DraftRow {
	for _, w := range r.widget("wiki-drafts-list").Children() {
		if row, ok := w.(*DraftRow); ok && row.ref == ref {
			return row
		}
	}
	return nil
}

// inRow clicks a part of a draft's row.
func (r *rig) inRow(ref files.Ref, id string) {
	r.Helper()
	r.until("the row of "+string(ref), func() bool { return r.p.DraftsShown() && r.draftRow(ref) != nil })
	r.frame()
	b := core.FindByID(r.draftRow(ref), id).Bounds()
	if b.W == 0 || b.H == 0 || b.X+b.W > r.w {
		r.Fatalf("%s of %s is at %+v", id, ref, b)
	}
	r.clickAt(b.X+min(b.W/2, 20), b.Y+b.H/2)
}

func (r *rig) rowText(ref files.Ref, id string) string {
	switch w := core.FindByID(r.draftRow(ref), id).(type) {
	case *inputs.Label:
		return w.Text
	case *inputs.Link:
		return w.Text
	}
	return ""
}

func (r *rig) rowShows(ref files.Ref, id string) bool {
	return core.FindByID(r.draftRow(ref), id).Base().IsVisible()
}

func twoDrafts(s *wikifake.Server) {
	s.Pages["d1"]["guides/tools.md"] = doc("Tools", "Changed.")
	s.Drafts["d1"].Comments = "2026-12-21 ada: please look"
	s.Pages["d2"] = maps.Clone(s.Pages[""])
	s.Pages["d2"]["about.md"] = doc("About us", "Of the second.")
	s.Drafts["d2"] = &wikifake.Draft{Name: "Second", Creator: "bob@example.com", CreatorName: "Bob Hale", Errors: 1}
}

// The list says how every draft is doing, and a row opens for more.
func TestDraftsList(t *testing.T) {
	r := open(t, setup{srv: twoDrafts})
	r.showing("/_index.md")
	r.menu("Drafts…")
	r.until("both drafts", func() bool { return r.draftRow("d1") != nil && r.draftRow("d2") != nil })
	if r.p.docs.IsVisible() || !r.visible("wiki-drafts-scroll") || r.visible("wiki-drafts-state") {
		t.Error("the list is not in the place of the pages")
	}
	if got := r.rowText("d2", "wiki-draft-who"); got != "Made by Bob Hale, 2026-12-20 09:30" {
		t.Errorf("who made it: %q", got)
	}
	if chip := core.FindByID(r.draftRow("d2"), "wiki-draft-errors").(*inputs.Chip); !chip.IsVisible() || chip.Label.Text != "1 error" || r.rowShows("d1", "wiki-draft-errors") {
		t.Errorf("the errors: %q", chip.Label.Text)
	}
	r.inRow("d1", "wiki-draft-more")
	r.until("the details", func() bool { return r.rowText("d1", "wiki-draft-pages") != "" })
	contains(t, "pages", r.rowText("d1", "wiki-draft-pages"), "Tools")
	contains(t, "comments", r.rowText("d1", "wiki-draft-comments"), "please look")
	// The list changes: the open row stays as it is.
	was := r.draftRow("d1")
	r.inRow("d2", "wiki-draft-discard")
	r.press("wiki-ask-ok")
	r.until("the second to go", func() bool { return r.draftRow("d2") == nil })
	if !r.p.DraftsShown() || r.draftRow("d1") != was || !r.rowShows("d1", "wiki-draft-details") {
		t.Error("the list was left, or drawn anew")
	}
	r.inRow("d1", "wiki-draft-more")
	if r.rowShows("d1", "wiki-draft-details") {
		t.Error("the details stay open")
	}
}

// A draft opens where it changes something, and text that is not saved is asked about.
func TestOpenADraftOfTheList(t *testing.T) {
	r := open(t, setup{srv: twoDrafts})
	r.draft("d1")
	r.typeText("mine ")
	r.p.OpenDrafts()
	r.inRow("d2", "wiki-draft-name")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	if !r.p.DraftsShown() || r.p.ref != "d1" || !r.p.HasUnsavedChanges() {
		t.Fatalf("staying left the list, or lost text: draft %q", r.p.ref)
	}
	r.press("wiki-drafts-back")
	contains(t, "text", r.ed().Source(), "mine ")
	r.p.OpenDrafts()
	r.inRow("d2", "wiki-draft-edit")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-other")
	r.showing("/about.md")
	if r.p.ref != "d2" || r.p.DraftsShown() || !r.p.docs.IsVisible() {
		t.Errorf("draft %q, list %v", r.p.ref, r.p.DraftsShown())
	}
	// A page in front that the draft changes stays in front.
	r.page("/guides/tools.md")
	r.p.OpenDrafts()
	r.inRow("d1", "wiki-draft-name")
	r.until("the first draft", func() bool { return r.p.ref == "d1" && r.p.active == "/guides/tools.md" })
	// The draft that is open already is just shown.
	r.p.OpenDrafts()
	r.inRow("d1", "wiki-draft-name")
	if r.p.DraftsShown() || r.p.active != "/guides/tools.md" {
		t.Errorf("list %v, page %q", r.p.DraftsShown(), r.p.active)
	}
}

// Publishing stays in the list; what keeps a draft from it is said on the page.
func TestPublishFromTheList(t *testing.T) {
	h := history(t, "")
	r := open(t, setup{opts: solo(), srv: twoDrafts})
	r.draft("d1")
	r.p.OpenDrafts()
	r.inRow("d1", "wiki-draft-publish")
	r.press("wiki-ask-ok")
	r.until("it to be published", func() bool { return r.draftRow("d1") == nil && r.p.ref == "" })
	r.until("the page behind", func() bool { return r.p.active != "" })
	if !r.p.DraftsShown() || h.url != "#/?view=drafts" {
		t.Errorf("list %v at %q", r.p.DraftsShown(), h.url)
	}
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusOK, map[string]any{"status": "invalid", "new_errors": []map[string]any{{"path": "about.md", "message": "no title"}}}, op == "draft.publish"
		}
	})
	r.inRow("d2", "wiki-draft-publish")
	r.press("wiki-ask-ok")
	r.until("why not", func() bool { return strings.Contains(r.notice(), "1 problem to fix") })
	if r.p.DraftsShown() || h.url == "#/?view=drafts" {
		t.Errorf("list %v at %q", r.p.DraftsShown(), h.url)
	}
}

// What a person may not do has no button.
func TestTheListForReaders(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { s.Access = map[string]any{"read": true} }})
	r.p.OpenDrafts()
	r.until("the draft and the rights", func() bool { return r.draftRow("d1") != nil && r.p.accessIn })
	for _, id := range []string{"wiki-draft-edit", "wiki-draft-publish", "wiki-draft-discard"} {
		if r.rowShows("d1", id) {
			t.Errorf("%s shows", id)
		}
	}
	r.inRow("d1", "wiki-draft-name")
	r.until("the draft", func() bool { return r.p.ref == "d1" && !r.p.DraftsShown() })
}

func TestTheListWithoutDrafts(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { delete(s.Drafts, "d1"); delete(s.Pages, "d1") }})
	r.until("the rights and drafts", func() bool { return r.p.accessIn && r.p.draftsIn })
	state := r.widget("wiki-drafts-state").(*inputs.EmptyState)
	stop := r.refuse("drafts.list", http.StatusBadGateway, "DOWN", "the store is down")
	r.p.OpenDrafts()
	r.until("what is wrong", func() bool { return state.Title == "The drafts could not be listed" })
	contains(t, "hint", state.Hint, "the store is down")
	stop()
	r.p.draftsAction()
	r.until("no drafts", func() bool { return state.Title == "No drafts" && state.ActionText == "New draft" })
	r.p.draftsAction()
	if !r.isOpen("wiki-edit-dialog") {
		t.Error("New draft asks nothing")
	}
}

// The list has an address, which no page can have, and Back and Forward go by it.
func TestTheAddressOfTheDrafts(t *testing.T) {
	h := history(t, "#/?view=drafts")
	r := open(t, setup{opts: solo(), srv: twoDrafts})
	r.until("the drafts", func() bool { return r.draftRow("d1") != nil })
	if len(h.pushed) != 0 {
		t.Errorf("starting pushed %q", h.pushed)
	}
	r.press("wiki-drafts-back")
	r.showing("/_index.md")
	r.p.OpenHref("/guides/setup/")
	r.showing("/guides/setup.md")
	r.p.OpenDrafts()
	r.p.OpenDrafts()
	if want := []string{"#/", "#/guides/setup/", "#/?view=drafts"}; !slices.Equal(h.pushed, want) {
		t.Errorf("pushed %q, want %q", h.pushed, want)
	}
	h.arrive("#/guides/setup/")
	r.until("the page", func() bool { return !r.p.DraftsShown() && r.p.docs.IsVisible() })
	h.arrive("#/?view=drafts")
	r.until("the drafts again", func() bool { return r.p.DraftsShown() })
	if len(h.pushed) != 3 {
		t.Errorf("travelling pushed %q", h.pushed[3:])
	}
	r.p.OpenHref("/guides/setup/")
	r.until("the page once more", func() bool { return !r.p.DraftsShown() && h.url == "#/guides/setup/" })
	for page, want := range map[string]string{"/?view=drafts.md": "#/%3Fview=drafts/", "/view/drafts.md": "#/view/drafts/"} {
		if got := address("", "", page, ""); got != want || parsePlace(got[1:], false).drafts {
			t.Errorf("%s is at %q", page, got)
		}
	}
}

// Staying with unsaved text puts the address of the list back.
func TestTheListKeepsItsAddress(t *testing.T) {
	h := history(t, "")
	r := open(t, setup{opts: solo(), srv: twoDrafts})
	r.draft("d1")
	r.typeText("mine ")
	r.p.OpenDrafts()
	h.arrive("#/about/")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	if !r.p.DraftsShown() || h.url != "#/?view=drafts" || r.p.ref != "d1" {
		t.Errorf("list %v at %q, draft %q", r.p.DraftsShown(), h.url, r.p.ref)
	}
}

func TestTheAddressOfTheDraftsUnderAPrefix(t *testing.T) {
	h := history(t, "")
	app := &host{pages: []core.Widget{core.NewBaseWidget("files"), core.NewBaseWidget("wiki-page")}}
	router := nav.New(app)
	r := open(t, setup{srv: twoDrafts, opts: Options{Routes: &Routes{Prefix: "wiki", Router: router, Raise: func() { app.Select(1) }}}})
	app.pages[1] = r.p
	app.Select(1)
	r.showing("/_index.md")
	r.p.OpenDrafts()
	at := h.url
	if !strings.HasPrefix(at, "#/wiki/") || !strings.HasSuffix(at, "view=drafts") {
		t.Fatalf("address %q", at)
	}
	r.press("wiki-drafts-back")
	app.Select(0)
	if err := router.Go(at); err != nil {
		t.Fatal(err)
	}
	r.until("the drafts", func() bool { return r.p.DraftsShown() && app.active == 1 })
}

// On a phone everything of a row is on the screen, also with a long name, and the bar
// and the host learn that it is narrow though the pages do not show.
func TestTheListOnAPhone(t *testing.T) {
	history(t, "#/?view=drafts")
	r := open(t, setup{opts: solo(), srv: func(s *wikifake.Server) {
		twoDrafts(s)
		s.Drafts["d2"].Name = strings.Repeat("A long name ", 20)
	}})
	r.w, r.h = 390, 844
	r.until("the drafts", func() bool { return r.draftRow("d2") != nil && r.p.accessIn && r.p.docs.Narrow() })
	r.quiet(50 * time.Millisecond)
	contains(t, "errors", r.rowText("d2", "wiki-draft-who"), "1 error")
	for _, id := range []string{"wiki-draft-name", "wiki-draft-who", "wiki-draft-publish", "wiki-draft-discard", "wiki-draft-more"} {
		if b := core.FindByID(r.draftRow("d2"), id).Bounds(); b.W <= 0 || b.X < 0 || b.X+b.W > r.w {
			t.Errorf("%s is at %+v", id, b)
		}
	}
	if r.rowShows("d2", "wiki-draft-edit") {
		t.Error("the name opens it, and the button takes its room")
	}
	r.w = 1280
	r.until("the button", func() bool { return r.rowShows("d2", "wiki-draft-edit") })
}

// Many drafts scroll, and the keyboard goes through the rows.
func TestManyDrafts(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		for i := range 200 {
			id := fmt.Sprintf("m%03d", i)
			s.Pages[id] = map[string]string{"about.md": doc("About us", "Number "+id)}
			s.Drafts[id] = &wikifake.Draft{Name: "Draft " + id, Creator: "ada@example.com"}
		}
	}})
	r.showing("/_index.md")
	r.p.focus(r.ed())
	r.p.OpenDrafts()
	if dispatch.Focused() != nil {
		t.Error("keys go to the page behind the list")
	}
	r.until("the drafts", func() bool { return r.draftRow("m199") != nil })
	r.frame()
	last := core.FindByID(r.draftRow("m199"), "wiki-draft-name")
	if last.Bounds().Y < r.h {
		t.Fatalf("the last is at %+v", last.Bounds())
	}
	r.p.focus(r.widget("wiki-drafts-back"))
	d := r.mw.Dispatcher()
	d.SimulateKeyDown(r.p, core.KeyTab, 0)
	if got := dispatch.Focused(); got != core.FindByID(r.draftRow("d1"), "wiki-draft-name") {
		t.Fatalf("Tab leads to %v", got)
	}
	for range 100 {
		d.SimulateKeyDown(r.p, core.KeyTab, 0)
		r.frame()
	}
	if b := dispatch.Focused().Bounds(); b.Y < 0 || b.Y+b.H > r.h {
		t.Errorf("the keyboard is at %+v, off the screen", b)
	}
	d.SimulateKeyDown(r.p, core.KeyEnter, 0)
}
