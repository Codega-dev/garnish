package wikipage

import (
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// servedTongues is the plugin's page in the place of the languages, below their heading.
//
// **invariant:** view is about ref in wiki.
type servedTongues struct {
	view  *servedpage.View
	wiki  *wikifs.WikiFS
	ref   files.Ref
	state int // as of a servedList
	asked int // counts the readings; only the last one shows
}

// syncServed reads the plugin's page when it was not yet for the draft looked at, and
// answers its state.
func (l *LanguagesPane) syncServed() int {
	p, s := l.page, &l.served
	if s.wiki == p.wiki && s.ref == l.ref {
		return s.state
	}
	if s.view != nil {
		s.view.Close()
	}
	w, ref, asked := p.wiki, l.ref, s.asked+1
	*s = servedTongues{wiki: w, ref: ref, state: listLoading, asked: asked}
	p.loadServed("languages", servedpage.Options{Params: map[string]any{"draft": string(ref)},
		Commands: servedpage.Commands{"close": func(servedpage.Args) { p.closePane() }},
		// LanguagesPane.changed has the whole page read again.
		Subscribe: func(string, func()) func() { return func() {} }}, func(view *servedpage.View) {
		if s.asked != asked {
			view.Close()
			return
		}
		if s.view != nil {
			s.view.Close()
		}
		s.view, s.state = view, listServed
		stamp(l.find("wiki-languages-served").(*inputs.Container), view)
		l.sync()
	})
	return s.state
}
