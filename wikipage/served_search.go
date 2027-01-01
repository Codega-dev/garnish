package wikipage

import (
	"cmp"
	"slices"
	"strings"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// servedSearch is the plugin's page for the search.
//
// **invariant:** view is about wiki. What it shows is what SearchView.ask says: the page
// tells of the searches made in it, and shows those that an address asks for.
type servedSearch struct {
	view  *servedpage.View
	wiki  *wikifs.WikiFS // that view is for, or is being read for
	state int            // as servedList's
	asked int            // counts the readings; only the last one shows
	shown searchAsk      // what view was last given, or told of
	caret bool           // the caret goes into the page once it is here
	repos bool           // view was told that there are several repositories to choose from
}

// runServed shows ask in the plugin's page.
func (v *SearchView) runServed(ask searchAsk) {
	p, s := v.page, &v.served
	if v.ask = ask; len(ask.modes) == 0 {
		v.ask.modes = v.usualModes()
	}
	if s.view != nil && s.view.Missing() {
		s.wiki = nil // the server may have it by now
	}
	if s.wiki == p.wiki {
		if s.state == listServed && !v.ask.equal(s.shown) {
			v.fillServed()
		}
		v.sync()
		return
	}
	if s.view != nil {
		s.view.Close()
	}
	w, asked := p.wiki, s.asked+1
	*s = servedSearch{wiki: w, state: listLoading, asked: asked}
	v.sync()
	p.loadServed("search", servedpage.Options{Params: map[string]any{"lang": p.servedLanguage()}, Slots: p.servedSlots(), Commands: servedpage.Commands{
		"searched": v.searched,
		"answers":  func(servedpage.Args) { v.showSheet(true) },
		"close":    func(servedpage.Args) { v.back() },
	}}, func(view *servedpage.View) {
		if v.served.asked != asked || p.wiki != w {
			view.Close()
			return
		}
		if s.view != nil {
			s.view.Close()
		}
		s.view, s.state = view, listServed
		stamp(v.find("wiki-search-served").(*inputs.Container), view)
		v.fillServed()
		v.sync()
		if s.caret && p.SearchShown() && !v.ask.sheet {
			v.focusQuery()
		}
	})
}

// usualModes are the ways to search that the person last chose, or all.
func (v *SearchView) usualModes() []string {
	return knownModes(strings.Fields(cmp.Or(v.page.remembered().Get(searchKey), strings.Join(searchModes, " "))))
}

// fillServed has the page show v.ask.
func (v *SearchView) fillServed() {
	row := map[string]any{"query": v.ask.query}
	for _, m := range searchModes {
		row[m] = slices.Contains(v.ask.modes, m)
	}
	in := make([]any, 0, len(v.ask.guides)+1)
	for _, g := range v.ask.guides {
		in = append(in, strings.TrimPrefix(g, "/"))
	}
	if v.ask.unlisted {
		in = append(in, unlistedScope)
	}
	row["in"] = in
	v.served.repos = len(v.page.shownRepos()) > 1
	row["repositories"] = v.served.repos // the page has the slot for the choice then
	v.served.shown = v.ask
	v.served.view.SetRow(row)
	v.served.view.Refresh()
}

// syncRepos has the page show the repositories that there are now.
func (v *SearchView) syncRepos() {
	if v.served.state != listServed {
		return
	}
	if v.served.repos != (len(v.page.shownRepos()) > 1) {
		in, typed := firstField(v.served.view), ""
		if in != nil {
			typed = in.Text()
		}
		v.fillServed()
		if in != nil && in.Text() != typed {
			in.SetText(typed) // it is not looked for yet
		}
	}
	if pick, ok := core.FindByID(v.served.view, "wiki-search-repo").(*inputs.ComboBox); ok && v.served.repos {
		v.page.offerRepos(pick)
	}
}

// searched is told of a search that the person made in the page: it gets an address, and
// its ways to search are those for next time.
func (v *SearchView) searched(a servedpage.Args) {
	ask := searchAsk{query: strings.TrimSpace(a.Text("query"))}
	for _, m := range searchModes {
		if on, _ := a[m].(bool); on {
			ask.modes = append(ask.modes, m)
		}
	}
	in, _ := a["in"].([]string)
	ask = ask.within(in)
	for i, g := range ask.guides {
		ask.guides[i] = rooted(g)
	}
	_ = v.page.remembered().Set(searchKey, strings.Join(ask.modes, " ")) // else it is as before the next time
	v.ask, v.served.shown = ask, ask
	v.page.give(v.page.searchAddress(ask))
}

// focusQuery puts the caret in the field for what to look for, with its text selected.
func (v *SearchView) focusQuery() {
	if v.served.caret = v.served.state == listLoading; v.served.caret {
		return
	}
	if in := firstField(v.served.view); in != nil {
		in.SelectAll()
		v.page.focus(in)
	}
}

// firstField is the first text field in w, nil for none.
func firstField(w core.Widget) *inputs.TextInput {
	if t, ok := w.(*inputs.TextInput); ok {
		return t
	}
	for _, c := range w.Base().Children() {
		if t := firstField(c); t != nil {
			return t
		}
	}
	return nil
}
