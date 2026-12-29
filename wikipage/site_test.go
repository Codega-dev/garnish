package wikipage

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// asSite opens a wiki with Options.AsSite at a page that somebody answers for.
func asSite(t *testing.T, s setup) (*rig, *fakeHistory) {
	t.Helper()
	h := history(t, cmp.Or(s.hash, "#/guides/setup/"))
	if s.pages == nil {
		s.pages = site()
		s.pages["guides/setup.md"] = "---\ntitle: Setup guide\nowner: Ada Moss\n---\n\n" + strings.Repeat("Coil the ropes.\n\n", 120)
	}
	s.opts.AsSite, s.opts.Routes = true, &Routes{}
	r := open(t, s)
	r.until("the page", func() bool { return r.p.accessIn && r.p.active != "" })
	r.frame()
	return r, h
}

func (r *rig) shown(ids ...string) (out []string) {
	r.Helper()
	for _, id := range ids {
		if r.visible(id) {
			out = append(out, id)
		}
	}
	return out
}

func (r *rig) menuLabels() string {
	var out []string
	for _, it := range r.p.menuItems() {
		out = append(out, it.Label)
	}
	return strings.Join(out, "|")
}

// what a bar can hold: first a page's, then a draft's.
var (
	pageParts  = []string{"wiki-read-pdf", "wiki-read-history", "wiki-read-edit"}
	draftParts = []string{"wiki-draft-pick", "wiki-edit", "wiki-publish", "wiki-problems"}
)

func TestASitesPageHasItsOwnerAndButtons(t *testing.T) {
	r, _ := asSite(t, setup{})
	if got := r.text("wiki-status"); got != "Page owner: Ada Moss" {
		t.Errorf("above the page: %q", got)
	}
	if got := r.shown(slices.Concat(pageParts, draftParts)...); !slices.Equal(got, pageParts) {
		t.Errorf("above the page are %q", got)
	}
	if got := r.menuLabels(); strings.Contains(got, "PDF") || strings.Contains(got, "history") {
		t.Errorf("the menu has what has a button: %s", got)
	}
	r.press("wiki-read-history")
	r.until("the history", func() bool { return r.isOpen("wiki-history-dialog") })
	r.press("wiki-history-close")
	r.press("wiki-read-edit")
	r.until("the choice of a draft", func() bool { return r.isOpen("wiki-edit-dialog") })
	r.p.dialog("wiki-edit-dialog").Close()

	r.page("/about.md")
	r.until("no owner", func() bool { return r.text("wiki-status") == "" })
}

func TestASitesPageForWhoMayOnlyRead(t *testing.T) {
	r, _ := asSite(t, setup{srv: func(s *wikifake.Server) {
		s.Access = map[string]any{"read": true, "edit": false, "publish": false}
	}})
	if got := r.shown(slices.Concat(pageParts, draftParts)...); !slices.Equal(got, pageParts[:2]) || r.text("wiki-status") != "" {
		t.Errorf("above the page are %q and %q", got, r.text("wiki-status"))
	}
}

// The PDF button of a page in a guide asks which of the two is meant.
func TestASitesPDFOfAGuide(t *testing.T) {
	pages, srv := guided()
	r, _ := asSite(t, setup{pages: pages, srv: srv, hash: "#/deck/ropes/"})
	r.press("wiki-read-pdf")
	var got []string
	for _, it := range r.p.bar.menu.Items {
		got = append(got, it.Label)
	}
	if want := []string{"This page", "All of “Crew book”"}; !slices.Equal(got, want) {
		t.Errorf("the choice is %q, want %q", got, want)
	}
}

// Published pages take each other's place, and Back leads to where one was.
func TestASiteShowsOnePage(t *testing.T) {
	r, h := asSite(t, setup{})
	tabs := r.widget("files-editors-tabs").(*inputs.TabView)
	one := func(path string) {
		t.Helper()
		r.showing(path)
		r.frame()
		if got := r.p.docs.OpenPaths(); !slices.Equal(got, []string{path}) || tabs.StripHeight != 0 {
			t.Errorf("open are %q under a strip %d high, want only %s and none", got, tabs.StripHeight, path)
		}
	}
	one("/guides/setup.md")
	r.ed().SetScrollOffset(700)
	r.p.OpenHref("/about/")
	one("/about.md")
	h.arrive("#/guides/setup/")
	one("/guides/setup.md")
	r.until("the place it was left at", func() bool { return r.ed().ScrollOffset() == 700 })
}

// A draft has its bar and tabs, and its unsaved text is asked about before the
// published pages show again.
func TestADraftOfASite(t *testing.T) {
	r, h := asSite(t, setup{})
	fray := func() {
		ed := r.ed()
		ed.Validators = append(ed.Validators, func(context.Context, editors.Node) []editors.Diagnostic {
			return []editors.Diagnostic{{Message: "frayed", Severity: editors.SeverityWarning, WholeFile: true}}
		})
		ed.ValidateNow()
		r.frame()
	}
	fray()
	if r.visible("wiki-problems") {
		t.Error("the problems of a published page show")
	}
	r.draft("d1")
	r.page("/guides/setup.md")
	fray()
	if got, want := r.shown(slices.Concat(pageParts, draftParts)...), []string{"wiki-draft-pick", "wiki-publish", "wiki-problems"}; !slices.Equal(got, want) {
		t.Errorf("above a draft are %q, want %q", got, want)
	}
	r.page("/about.md")
	tabs := r.widget("files-editors-tabs").(*inputs.TabView)
	if n := len(r.p.docs.OpenPaths()); n < 2 || tabs.StripHeight == 0 {
		t.Errorf("%d pages are open under a strip %d high", n, tabs.StripHeight)
	}
	r.until("the page to be on", func() bool { return r.ed().Editable() })
	r.typeText("mine ")
	h.arrive("#/about/")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-cancel")
	contains(t, "text", r.ed().Source(), "mine ")
	if n := len(r.p.docs.OpenPaths()); n < 2 {
		t.Errorf("%d pages are left open", n)
	}
	h.arrive("#/about/")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	r.press("wiki-ask-other")
	r.until("the published page", func() bool { return r.p.ref == "" && r.p.active == "/about.md" })
	r.until("no tabs", func() bool { return len(r.p.docs.OpenPaths()) == 1 && tabs.StripHeight == 0 })
}

// A phone has room for Edit beside the menu, which has the rest.
func TestASiteOnAPhone(t *testing.T) {
	r, _ := asSite(t, setup{})
	r.w, r.h = 390, 844
	r.until("the narrow bar", func() bool { return r.visible("wiki-show-pages") })
	r.frame()
	last := 0
	for _, id := range []string{"wiki-show-pages", "wiki-read-edit", "wiki-more"} {
		b := r.widget(id).Bounds()
		if !r.visible(id) || b.X < last || b.Right() > r.w {
			t.Errorf("%s is at %v, after %d", id, b, last)
		}
		last = b.Right()
	}
	contains(t, "the menu", r.menuLabels(), "Page history…", "Save as PDF…")
	if got := r.text("wiki-status-below"); got != "Page owner: Ada Moss" || !r.visible("wiki-status-below") {
		t.Errorf("below the bar: %q", got)
	}
	if r.visible("wiki-read-pdf") || r.visible("wiki-read-history") {
		t.Error("the bar has buttons that it has no room for")
	}
}
