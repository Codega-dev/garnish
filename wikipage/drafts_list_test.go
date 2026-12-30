package wikipage

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

// onDraft does to a draft of the list what the plugin's page has a button for.
func (r *rig) onDraft(ref files.Ref, command string) {
	r.Helper()
	r.until("the draft "+string(ref), func() bool { return r.p.DraftsShown() && r.p.draftRow(ref) != nil && r.p.accessIn })
	r.does(command, servedpage.Args{"draft": string(ref)})
}

func twoDrafts(s *wikifake.Server) {
	s.Pages["d1"]["guides/tools.md"] = doc("Tools", "Changed.")
	s.Pages["d2"] = maps.Clone(s.Pages[""])
	s.Pages["d2"]["about.md"] = doc("About us", "Of the second.")
	s.Drafts["d2"] = &wikifake.Draft{Name: "Second", Creator: "bob@example.com", CreatorName: "Bob Hale", Errors: 1}
}

// A draft opens where it changes something, and text that is not saved is asked about.
func TestOpenADraftOfTheList(t *testing.T) {
	r := open(t, setup{srv: twoDrafts})
	r.draft("d1")
	r.typeText("mine ")
	r.p.OpenDrafts()
	r.onDraft("d2", "open_draft")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	if !r.p.DraftsShown() || r.p.ref != "d1" || !r.p.HasUnsavedChanges() {
		t.Fatalf("staying left the list, or lost text: draft %q", r.p.ref)
	}
	r.press("wiki-drafts-back")
	contains(t, "text", r.ed().Source(), "mine ")
	r.p.OpenDrafts()
	r.onDraft("d2", "open_draft")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-other")
	r.showing("/about.md")
	if r.p.ref != "d2" || r.p.DraftsShown() || !r.p.docs.IsVisible() {
		t.Errorf("draft %q, list %v", r.p.ref, r.p.DraftsShown())
	}
	// A page in front that the draft changes stays in front.
	r.page("/guides/tools.md")
	r.p.OpenDrafts()
	r.onDraft("d1", "open_draft")
	r.until("the first draft", func() bool { return r.p.ref == "d1" && r.p.active == "/guides/tools.md" })
	// The draft that is open already is just shown.
	r.p.OpenDrafts()
	r.onDraft("d1", "open_draft")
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
	r.onDraft("d1", "publish")
	r.press("wiki-ask-ok")
	r.until("it to be published", func() bool { return r.p.draftRow("d1") == nil && r.p.ref == "" })
	r.until("the page behind", func() bool { return r.p.active != "" })
	if !r.p.DraftsShown() || h.url != "#/?view=drafts" {
		t.Errorf("list %v at %q", r.p.DraftsShown(), h.url)
	}
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			return http.StatusOK, map[string]any{"status": "invalid", "new_errors": []map[string]any{{"path": "about.md", "message": "no title"}}}, op == "draft.publish"
		}
	})
	r.onDraft("d2", "publish")
	r.press("wiki-ask-ok")
	r.until("why not", func() bool { return strings.Contains(r.notice(), "1 problem to fix") })
	if r.p.DraftsShown() || h.url == "#/?view=drafts" {
		t.Errorf("list %v at %q", r.p.DraftsShown(), h.url)
	}
}

// The page is asked for once the drafts are known, and again when it was missing.
func TestTheListWithoutDrafts(t *testing.T) {
	r := open(t, setup{})
	r.until("the rights and drafts", func() bool { return r.p.accessIn && r.p.draftsIn })
	state := r.widget("wiki-drafts-state").(*inputs.EmptyState)
	stop := r.refuse("drafts.list", http.StatusBadGateway, "DOWN", "the store is down")
	r.p.OpenDrafts()
	r.until("what is wrong", func() bool { return state.Title == "The drafts could not be listed" })
	contains(t, "hint", state.Hint, "the store is down")
	stop()
	r.press("wiki-drafts-state-action")
	r.until("the page's place", func() bool { return r.visible("wiki-drafts-served") && !state.IsVisible() })
	if v := r.p.servedList.view; v == nil || !v.Missing() {
		t.Error("a page that the server has not is not told of")
	}
	r.does("new_draft", nil)
	if !r.isOpen("wiki-edit-dialog") {
		t.Error("New draft asks nothing")
	}
	r.p.closeDialog("wiki-edit-dialog")

	r.press("served-missing-close")
	r.until("the pages", func() bool { return !r.p.DraftsShown() })
	r.srv.With(func() { r.srv.Views = []map[string]string{{"kind": "draft_list", "source": draftsPage}} })
	r.p.OpenDrafts()
	r.until("the page", func() bool { v := r.p.servedList.view; return v != nil && !v.Missing() })
}

// The list has an address, which no page can have, and Back and Forward go by it.
func TestTheAddressOfTheDrafts(t *testing.T) {
	h := history(t, "#/?view=drafts")
	r := open(t, setup{opts: solo(), srv: twoDrafts})
	r.until("the drafts", func() bool { return r.p.draftRow("d1") != nil })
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

// listed answers the plugin's page for the drafts with n of them, in windows.
func listedDrafts(s *wikifake.Server, source string, n int, name func(i int) string) {
	s.Views = []map[string]string{{"kind": "draft_list", "source": source}}
	s.Answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "drafts.list" || req["rows"] != true {
			return 0, nil, false
		}
		at, _ := req["offset"].(float64)
		most, _ := req["limit"].(float64)
		if most == 0 {
			most = 50
		}
		rows := []any{}
		for i := int(at); i < min(n, int(at+most)); i++ {
			rows = append(rows, map[string]any{"key": fmt.Sprintf("m%03d", i), "label": name(i), "record": map[string]any{
				"who": "Made by Ada Moss, 2026-12-20 09:30 · Not checked", "errors": "1 error", "after": i > 0, "open": i == 0, "closed": i > 0, "can_edit": true, "can_publish": true, "can_discard": true}})
		}
		return http.StatusOK, map[string]any{"rows": rows, "total": n, "listed": true}, true
	}
}

// partOf is a part of the i-th draft in the plugin's page, nil when it is not there.
func (r *rig) partOf(i int, id string) (found core.Widget) {
	var walk func(core.Widget)
	walk = func(w core.Widget) {
		if w.ID() == id || strings.HasSuffix(w.ID(), "-"+id) {
			if i--; i == -1 {
				found = w
			}
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(r.p.servedList.view)
	return found
}

// On a phone everything of a draft is on the screen, also with a long name, and the bar
// and the host learn that it is narrow though the pages do not show.
func TestTheListOnAPhone(t *testing.T) {
	source := pluginPage(t, "draft_list")
	history(t, "#/?view=drafts")
	r := open(t, setup{opts: solo(), srv: func(s *wikifake.Server) {
		listedDrafts(s, source, 2, func(int) string { return strings.Repeat("A long name ", 20) })
	}})
	r.w, r.h = 390, 844
	r.until("the drafts", func() bool {
		return r.p.servedList.view != nil && r.partOf(1, "wiki-listed-name") != nil && r.p.accessIn && r.p.docs.Narrow()
	})
	r.quiet(100 * time.Millisecond)
	for i, ids := range [][]string{{"wiki-listed-name", "wiki-listed-who", "wiki-listed-publish", "wiki-listed-discard", "wiki-listed-less", "wiki-listed-talk"},
		{"wiki-listed-name", "wiki-listed-who", "wiki-listed-publish", "wiki-listed-discard", "wiki-listed-more"}} {
		for _, id := range ids {
			if b := r.partOf(i, id).Bounds(); b.W <= 0 || b.X < 0 || b.X+b.W > r.w {
				t.Errorf("%s of draft %d is at %+v", id, i, b)
			}
		}
	}
}

// Many drafts scroll, and the keyboard goes through them.
func TestManyDrafts(t *testing.T) {
	source := pluginPage(t, "draft_list")
	r := open(t, setup{srv: func(s *wikifake.Server) {
		listedDrafts(s, source, 200, func(i int) string { return fmt.Sprintf("Draft %d", i) })
	}})
	r.showing("/_index.md")
	r.p.focus(r.ed())
	r.p.OpenDrafts()
	if dispatch.Focused() != nil {
		t.Error("keys go to the page behind the list")
	}
	r.until("the drafts", func() bool { return r.p.servedList.view != nil && r.partOf(20, "wiki-listed-name") != nil })
	r.frame()
	r.p.focus(r.widget("wiki-drafts-back"))
	d := r.mw.Dispatcher()
	d.SimulateKeyDown(r.p, core.KeyTab, 0)
	if got := dispatch.Focused(); got != r.partOf(0, "wiki-listed-name") {
		t.Fatalf("Tab leads to %v", got)
	}
	for range 60 {
		d.SimulateKeyDown(r.p, core.KeyTab, 0)
		r.frame()
	}
	if b := dispatch.Focused().Bounds(); b.Y < 0 || b.Y+b.H > r.h {
		t.Errorf("the keyboard is at %+v, off the screen", b)
	}
}
