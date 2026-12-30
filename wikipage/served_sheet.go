package wikipage

import (
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/inputs"
)

// servedSheet is the plugin's page that answers a list of questions. The list is on the
// server, for the person.
//
// **invariant:** view is about wiki.
type servedSheet struct {
	view  *servedpage.View
	wiki  *wikifs.WikiFS // that view is for, or is being read for
	asked int            // counts the readings; only the last one shows
}

// runSheet shows the list of questions as it is now.
func (v *SearchView) runSheet() {
	p, s := v.page, &v.sheet
	if s.view != nil && s.view.Missing() {
		s.wiki = nil // the server may have it by now
	}
	if s.wiki == p.wiki {
		if s.view != nil {
			s.view.Refresh()
		}
		v.sync()
		return
	}
	if s.view != nil {
		s.view.Close()
	}
	w, asked := p.wiki, s.asked+1
	*s = servedSheet{wiki: w, asked: asked}
	v.sync()
	_, lang := w.Languages()
	p.loadServed("answer_sheet", servedpage.Options{Params: map[string]any{"lang": lang}, Commands: servedpage.Commands{
		"close": func(servedpage.Args) { v.showSheet(false) },
	}}, func(view *servedpage.View) {
		if v.sheet.asked != asked || p.wiki != w {
			view.Close()
			return
		}
		if s.view != nil {
			s.view.Close()
		}
		s.view = view
		stamp(v.find("wiki-sheet-served").(*inputs.Container), view)
		v.sync()
	})
}
