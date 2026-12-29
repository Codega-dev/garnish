package wikifs

import (
	"errors"
	"slices"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/files"
)

// A section is no folder and a page may be in two guides, so their rows are not the
// pages: each has a path of its own that stays, and says which page it opens.
func TestTheRowsOfGuides(t *testing.T) {
	f := newFake(t, nil)
	leaf := func(slug, title string) map[string]any { return map[string]any{"slug": slug, "title": title} }
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		if op != "tree" {
			return 0, nil, false
		}
		if req["files"] == true {
			return 200, map[string]any{"nodes": []any{map[string]any{"title": "deck", "folder": "deck", "children": []any{leaf("deck/ropes", "Ropes"), leaf("deck/tides", "Tides")}}}}, true
		}
		night := map[string]any{"title": "Night/day", "children": []any{leaf("deck/ropes", "Ropes")}}
		crew := map[string]any{"title": "Crew book", "guide": "books/crew.manifest", "slug": "crew", "page": "crew.md",
			"children": []any{leaf("deck/_index", "Deck"), leaf("deck/ropes", "Ropes"), leaf("deck/ropes", "Ropes"), night, night}}
		rest := map[string]any{"title": "Not in a guide", "unlisted": true, "hidden": true, "children": []any{
			map[string]any{"title": "deck", "folder": "deck", "children": []any{leaf("deck/tides", "Tides")}}}}
		return 200, map[string]any{"nodes": []any{crew, rest}}, true
	}
	w := New(f.url, "tok")
	in := false
	var pages []Page
	w.LoadPages("d1", func(ps []Page, err error) { pages, in = ps, err == nil })
	testwait.UntilDo(t, 5*time.Second, "the pages", w.Poll, func() bool { return in })
	if len(pages) != 4 {
		t.Errorf("the pages, each once: %+v", pages)
	}
	if n := len(f.requests("page")); n != 0 {
		t.Errorf("%d pages were read to find the front page", n)
	}

	rows := func(dir string) (out []files.FileEntry) {
		w.At("d1").ReadDir(dir, "", func(es []files.FileEntry, _ error) { out = es })
		w.Poll()
		return out
	}
	seen := map[string]bool{}
	var walk func(dir string) string
	walk = func(dir string) (out string) {
		es := rows(dir)
		for _, e := range es {
			if seen[e.Path] {
				t.Errorf("two rows are %s", e.Path)
			}
			seen[e.Path] = true
			page, _ := w.RowPage(e, "d1")
			out += " " + e.Label + "=" + page
			if e.IsDir {
				out += "(" + walk(e.Path) + " )"
			}
		}
		return out
	}
	const want = " Crew book=/crew.md( Deck=/deck/_index.md Ropes=/deck/ropes.md Ropes=/deck/ropes.md Night/day=( Ropes=/deck/ropes.md ) Night/day=( Ropes=/deck/ropes.md ) )" +
		" Not in a guide=( deck=( Tides=/deck/tides.md ) )"
	if got := walk("/"); got != want {
		t.Errorf("the rows\n%s\nnot\n%s", got, want)
	}
	if !w.HasGuides("d1") || len(w.GuidesOf("/deck/ropes.md", "d1")) != 1 || w.GuidesOf("/deck/tides.md", "d1") != nil {
		t.Error("the guides of a page")
	}
	es := rows("/")
	night := rows(es[0].Path)
	for row, folder := range map[string]string{"/": "/", "/deck": "/deck", es[0].Path: "/", night[3].Path: "/deck", es[1].Path: "/"} {
		if got := w.RowFolder(row, "d1"); got != folder {
			t.Errorf("a page made in %s goes to %s, not %s", row, got, folder)
		}
	}

	// The rows to open for a page's own to show: the first of several.
	for page, want := range map[string][]string{
		"/crew.md": {"/"}, "/deck/ropes.md": {"/", es[0].Path},
		"/deck/tides.md": {"/", es[1].Path, rows(es[1].Path)[0].Path}, "/none.md": nil,
	} {
		if got := w.RowsTo(page, "d1"); !slices.Equal(got, want) {
			t.Errorf("the rows down to %s are %q, want %q", page, got, want)
		}
	}
	if got := w.RowsTo("/crew.md", "d2"); got != nil {
		t.Errorf("the rows of a draft that is not loaded: %q", got)
	}

	// What a move of a folder takes along is asked of the folders.
	var under []string
	w.PagesUnder("d1", "/deck", func(list []string, err error) { under = list })
	testwait.UntilDo(t, 5*time.Second, "the pages", w.Poll, func() bool { return under != nil })
	if len(under) != 2 {
		t.Errorf("under the folder are %q", under)
	}

	// A folder can be made among the pages that no guide has, not in a guide.
	w.mkdir("d1", es[0].Path+"/new", func(err error) {
		if !errors.Is(err, ErrGuideRow) {
			t.Errorf("a folder in a guide: %v", err)
		}
	})
	w.mkdir("d1", es[1].Path+"/new", func(err error) { in = err != nil })
	w.Poll()
	if es := rows("/"); in || len(es) != 3 || es[2].Path != "/new" {
		t.Errorf("the new folder: %+v", es)
	}
}
