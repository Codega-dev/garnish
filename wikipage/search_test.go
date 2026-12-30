package wikipage

import (
	"fmt"
	"net/http"
	"testing"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

func setupAnswer(s *wikifake.Server) {
	s.Search.Answers = map[string]map[string]any{"What comes first?": {
		"confidence": "high", "text": "The setup comes first.",
		"sources": []any{
			map[string]any{"path": "guides/setup.md", "title": "Setup guide", "cited": true, "sections": []any{map[string]any{"title": "Next steps", "anchor": "next-steps", "excerpt": "Read."}}},
			map[string]any{"path": "about.md", "title": "About us", "cited": false, "sections": []any{map[string]any{"excerpt": "Who."}}},
		}}}
}

// walk visits w and everything in it, from the top down, until visit says no.
func walk(w core.Widget, visit func(core.Widget) bool) {
	if visit(w) {
		for _, c := range w.Children() {
			walk(c, visit)
		}
	}
}

func (r *rig) tapIn(w core.Widget, id string) {
	r.Helper()
	b := core.FindByID(w, id).Bounds()
	if b.W == 0 || b.H == 0 {
		r.Fatalf("%s has no place", id)
	}
	r.clickAt(b.X+min(b.W/2, 20), b.Y+b.H/2)
}

// An address starts the search again in the plugin's page, in the guides it names, and
// what is chosen there is in the address.
func TestSearch_Scope(t *testing.T) {
	h := history(t, "#/?view=search&by=title&in=crew.manifest&q=deck")
	page := pluginPage(t, "search")
	row := func(key, label string, record map[string]any) map[string]any {
		return map[string]any{"key": key, "label": label, "record": record}
	}
	r := open(t, setup{opts: solo(), srv: func(s *wikifake.Server) {
		s.Views = []map[string]string{{"kind": "search", "source": page}}
		s.Answer = func(op string, req map[string]any) (int, any, bool) {
			var rows []any
			out := map[string]any{"searched": true}
			switch {
			case op == "search.options":
				rows = []any{row("crew.manifest", "Deck", nil), row(unlistedScope, "Pages in no guide", nil)}
				out["guided"] = true
			case op == "search.query" && req["rows"] == "ways":
				rows = []any{row("title", "", map[string]any{"waiting": "By title: searching…"})}
			case op == "search.query":
				rows = []any{row("deck/ropes.md", "Ropes", map[string]any{"title": "Ropes", "href": "/deck/ropes.md", "places": []any{}})}
				out["title"] = "By title: 1 page"
			default:
				return 0, nil, false
			}
			out["rows"], out["total"] = rows, len(rows)
			return http.StatusOK, out, true
		}
	}})
	v := r.p.search
	r.until("the results", func() bool { return v.served.view != nil && core.FindByID(v.served.view, "wiki-hit-title") != nil })
	hits := func() (last map[string]any) {
		for _, q := range r.srv.Requests("search.query") {
			if q.Body["rows"] == "hits" {
				last = q.Body
			}
		}
		return last
	}
	if got := hits(); got == nil || fmt.Sprint(got["query"], got["mode"], got["in"]) != "decktitle[crew.manifest]" {
		t.Errorf("asked for %v", got)
	}
	scope := core.FindByID(v.served.view, "wiki-search-scope").(*inputs.ComboBox)
	scope.SetValues([]string{"crew.manifest", unlistedScope})
	v.searched(servedpage.Args{"query": "deck", "title": true, "in": scope.Values()})
	if want := "#/?view=search&by=title&in=crew.manifest&in=%3Aunlisted&q=deck"; h.url != want {
		t.Errorf("address %q, want %q", h.url, want)
	}
	if got := r.p.remembered().Get(searchKey); got != "title" {
		t.Errorf("remembered %q", got)
	}
	v.searched(servedpage.Args{"query": ""})
	if got := v.usualModes(); len(got) != len(searchModes) {
		t.Errorf("with none on, the next search is by %q", got)
	}
}

// A server that has not the page says so, and is asked again when somebody comes back.
func TestSearch_Missing(t *testing.T) {
	page := pluginPage(t, "search")
	r := open(t, setup{})
	r.showing("/_index.md")
	r.p.OpenSearch("rope")
	v := r.p.search
	r.until("the page that is not there", func() bool { return v.served.view != nil && v.served.view.Missing() && r.visible("wiki-search-served") })
	r.press("served-missing-close")
	if r.p.SearchShown() || !r.p.docs.IsVisible() {
		t.Error("the button does not lead back to the pages")
	}
	r.srv.With(func() { r.srv.Views = []map[string]string{{"kind": "search", "source": page}} })
	r.p.OpenSearch("")
	r.until("the caret in the page", func() bool {
		return v.served.view != nil && !v.served.view.Missing() && dispatch.Focused() == firstField(v.served.view)
	})
	if got := firstField(v.served.view).Text(); got != "rope" {
		t.Errorf("it looks for %q", got)
	}
	r.press("wiki-search-back")
	if r.p.SearchShown() {
		t.Error("the page's button does not lead back to the pages")
	}
}

// In an application with other pages the address survives its router, whatever is typed.
func TestSearch_AddressThroughARouter(t *testing.T) {
	history(t, "")
	app := &host{pages: []core.Widget{core.NewBaseWidget("files"), core.NewBaseWidget("empty")}}
	router := nav.New(app)
	r := open(t, setup{opts: Options{Routes: &Routes{Prefix: "wiki", Router: router}}})
	app.pages[1] = r.p
	app.Select(1)
	const odd = `50% of a/b & "c" #d+e?`
	at := ""
	r.p.OpenSearch(odd)
	at = r.p.searchAddress(r.p.search.ask)
	r.p.OpenHome()
	r.until("the front page", func() bool { return !r.p.SearchShown() })
	if err := router.Go(at); err != nil {
		t.Fatal(err)
	}
	r.until("the search", r.p.SearchShown)
	if r.p.search.ask.query != odd {
		t.Errorf("%s led to %q", at, r.p.search.ask.query)
	}
}
