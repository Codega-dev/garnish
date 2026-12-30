package wikipage

import (
	"net/url"
	"slices"
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// SearchView is the search of the published pages, in the place of the pages: the plugin's
// page for it or, over that, the sheet that answers a list of questions. Its shape is
// declared in search.glimmer.go.
//
// Each search has an address (searchAsk), so that it can be sent to somebody and the
// browser's Back leads from a page to what was found.
//
// **invariant:** the pages stay open behind it, with their unsaved text.
type SearchView struct {
	*inputs.Container
	page    *Page
	sheet   *AnswerSheet
	ask     searchAsk             // what shows, or is to
	options *wikifs.SearchOptions // for the sheet, nil until the server said
	served  servedSearch
}

// searchAsk is a search as its address has it.
type searchAsk struct {
	query    string
	modes    []string // in the order of searchModes
	guides   []string
	unlisted bool
	sheet    bool // the answer sheet shows, over the search that the rest is
}

// searchModes are the ways to search, as their results are ordered.
var searchModes = []string{wikifs.SearchSmart, wikifs.SearchWord, wikifs.SearchTitle}

const (
	// searchQuery is what the address of a search asks for.
	searchQuery = "search"
	// answersQuery is what the address of the answer sheet asks for.
	answersQuery = "answers"
	// searchKey keeps the ways to search the person last chose.
	searchKey = "wiki-search"
	// unlistedScope is the choice of the pages that no guide has. No guide file has such a path.
	unlistedScope = ":unlisted"
)

// equal reports whether a and b find the same. The sheet finds nothing.
func (a searchAsk) equal(b searchAsk) bool {
	return a.query == b.query && slices.Equal(a.modes, b.modes) && slices.Equal(a.guides, b.guides) && a.unlisted == b.unlisted
}

// encode is a as the query of an address.
func (a searchAsk) encode() string {
	q := url.Values{}
	if a.query != "" {
		q.Set("q", a.query)
		q.Set("by", strings.Join(a.modes, " "))
	}
	for _, g := range a.guides {
		q.Add("in", strings.TrimPrefix(g, "/"))
	}
	if a.unlisted {
		q.Add("in", unlistedScope)
	}
	return q.Encode()
}

func parseAsk(encoded string) searchAsk {
	q, _ := url.ParseQuery(encoded)
	if q.Get("view") == answersQuery {
		return searchAsk{sheet: true}
	}
	a := searchAsk{query: q.Get("q"), modes: knownModes(strings.Fields(q.Get("by")))}
	for _, g := range q["in"] {
		if g == unlistedScope {
			a.unlisted = true
		} else {
			a.guides = append(a.guides, "/"+g)
		}
	}
	return a
}

func knownModes(of []string) []string {
	return slices.DeleteFunc(slices.Clone(searchModes), func(m string) bool { return !slices.Contains(of, m) })
}

func newSearchView() *SearchView {
	v := &SearchView{Container: inputs.NewContainer(searchID)}
	v.SetSelf(v)
	catalog.ApplyVariant(v.Container, "Container", "Plain")
	v.Build()
	v.sheet = v.find("wiki-sheet").(*AnswerSheet)
	v.sheet.view = v
	return v
}

// find finds a widget of the view. The plugin's page may use the same ids, and is the last
// in the tree for that.
func (v *SearchView) find(id string) core.Widget { return core.FindByID(v, id) }

// OpenSearch shows the search in the place of the pages, with the results for query unless
// it is empty: then with what was last looked for. The pages stay open behind it.
func (p *Page) OpenSearch(query string) {
	p.start()
	v := p.search
	ask := v.ask
	ask.sheet = false
	if query = strings.TrimSpace(query); query != "" {
		ask.query = query
	}
	p.showSearchFor(ask)
	p.give(p.searchAddress(v.ask))
	v.focusQuery()
}

// searchID is the id of the search, as Page.pane has it.
const searchID = "wiki-search"

// SearchShown reports whether the search is in the place of the pages.
func (p *Page) SearchShown() bool { return p.pane == searchID }

func (p *Page) showSearchFor(ask searchAsk) {
	if !p.SearchShown() {
		p.uncover() // of the chat, or a list
		p.leavePage()
		p.showPane(searchID)
	}
	if ask.sheet {
		ask = p.search.ask // to go back to
		ask.sheet = true
	}
	p.search.run(ask)
}

// searchAddress is the address of a search, "" without addresses.
func (p *Page) searchAddress(a searchAsk) string {
	if p.opts.Routes == nil {
		return ""
	}
	root := p.inRepo(address(p.opts.Routes.Prefix, "", "/_index.md", "")) + "?view="
	if a.sheet {
		return root + answersQuery
	}
	q := a.encode()
	if p.opts.Routes.Prefix != "" {
		// The router decodes an address once before the page reads it.
		q = url.PathEscape(q)
	}
	at := root + searchQuery
	if q != "" {
		at += "&" + q
	}
	return at
}

// connected drops what was found: another person, or another server.
func (v *SearchView) connected() {
	v.options, v.ask = nil, searchAsk{}
	if v.served.view != nil {
		v.served.view.Close()
	}
	v.served = servedSearch{asked: v.served.asked + 1}
	v.sheet.connected()
	v.sync()
}

// openSheet shows the answer sheet.
func (v *SearchView) openSheet() {
	ask := v.ask
	ask.sheet = true
	v.changed(ask)
}

// back shows the page behind the search again.
func (v *SearchView) back() { v.page.closePane() }

// changed runs a search the person asked for, which gets an address of its own.
func (v *SearchView) changed(ask searchAsk) {
	v.run(ask)
	v.page.give(v.page.searchAddress(v.ask))
}

// within is a in the picked guides.
func (a searchAsk) within(picked []string) searchAsk {
	a.guides, a.unlisted = nil, slices.Contains(picked, unlistedScope)
	for _, g := range picked {
		if g != unlistedScope {
			a.guides = append(a.guides, g)
		}
	}
	return a
}

// run shows ask: in the plugin's page, or in the sheet.
func (v *SearchView) run(ask searchAsk) {
	if v.ask.sheet = ask.sheet; !ask.sheet {
		v.runServed(ask)
		return
	}
	v.sync()
	if v.options != nil {
		return
	}
	w := v.page.wiki
	w.SearchOptions(func(o wikifs.SearchOptions, _ error) {
		if v.page.wiki == w { // a server that cannot say writes no answers
			v.options = &o
			v.sync()
		}
	})
}

// sync shows the sheet or the plugin's page, and until there is one, that it is on its way.
func (v *SearchView) sync() {
	sheet, page := v.ask.sheet && v.options != nil, !v.ask.sheet && v.served.state == listServed
	v.find("wiki-search-served").Base().SetVisible(page)
	v.find("wiki-search-state").Base().SetVisible(!sheet && !page)
	if sheet != v.sheet.IsVisible() {
		if v.sheet.SetVisible(sheet); sheet {
			v.sheet.open()
		}
	}
}

// offerScope puts the guides in a choice of where to look, where there are some, and in it
// what ask has. offered are the ones it was given last.
func (v *SearchView) offerScope(box *inputs.ComboBox, offered *[]wikifs.Guide, ask searchAsk) {
	guides := v.page.wiki.Guides()
	box.SetVisible(len(guides) > 0)
	if len(guides) == 0 {
		return
	}
	var pairs []inputs.ComboOption
	for _, g := range guides {
		pairs = append(pairs, inputs.ComboOption{Label: g.Title, Value: g.File})
	}
	pairs = append(pairs, inputs.ComboOption{Label: "Pages in no guide", Value: unlistedScope})
	if !slices.Equal(guides, *offered) {
		*offered = guides
		box.SetOptionPairs(pairs)
	}
	want := slices.Clone(ask.guides)
	if ask.unlisted {
		want = append(want, unlistedScope)
	}
	if !slices.Equal(want, box.Values()) {
		box.SetValues(want)
	}
}

// open shows a place that was found. Back leads to the results again.
func (v *SearchView) open(path, anchor string) {
	v.page.uncover()
	v.page.openPath(path, anchor)
}
