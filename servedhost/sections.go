package servedhost

import (
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Sections is a screen of several served pages, one below the other under a title: what
// each owner has to say about one thing, such as the server that they all are part of. Its
// shape is declared in sections.glimmer.go.
//
// **invariant:** a page that its owner does not have, or does not give to this person, is
// not there, and nothing says so, unless that is so of all of them.
type Sections struct {
	*core.BaseWidget
	pages []*Page
	none  bool // none of them is there
	leave func()
}

// NewSections makes the screen; back is the arrow beside the title, nil for none. Each page
// is as high as what is in it, whatever its Options say.
func NewSections(id, title string, back func(), pages []Options) *Sections {
	s := &Sections{BaseWidget: core.NewBaseWidget(id), leave: back}
	s.SetSelf(s)
	s.Build()
	core.FindByID(s, "sections-title").(*inputs.Label).SetText(title)
	core.FindByID(s, "sections-back").Base().SetVisible(back != nil)
	scroll := core.FindByID(s, "sections-scroll").(*inputs.Container)
	for _, o := range pages {
		o.Fit = true
		p := New(id+"-"+o.Owner+"-"+o.Kind, o)
		p.shown = s.sync
		s.pages = append(s.pages, p)
	}
	stamp(scroll, s.pages...)
	return s
}

// sync shows the pages that are there. When all have answered and none is, the first one
// says so, and once it has come after all the others are asked for again.
func (s *Sections) sync() {
	none := !slices.ContainsFunc(s.pages, func(p *Page) bool { return !p.Missing() })
	for i, p := range s.pages {
		p.SetVisible(!p.Missing() || none && i == 0)
	}
	if s.none && !none {
		s.none = false
		s.readMissing()
	}
	s.none = none
}

// readMissing asks again for the pages that were not there.
func (s *Sections) readMissing() {
	for _, p := range s.pages {
		if p.Missing() {
			p.read()
		}
	}
}

// stamp shows ws, which are made at run time, as the items of c.
func stamp[W core.Widget](c *inputs.Container, ws ...W) {
	ids := make([]string, len(ws))
	for i, w := range ws {
		ids[i] = w.ID()
	}
	next := 0
	c.SetSource(data.NewStringsRows(data.NewStrings(ids...)), func() (core.Widget, func(data.Row)) {
		w := ws[next%len(ws)]
		next++
		return w, func(data.Row) {}
	})
}

func (s *Sections) back() {
	if s.leave != nil {
		s.leave()
	}
}

// refresh asks for the lists of every page again, and for the pages that were not there.
func (s *Sections) refresh() {
	s.readMissing()
	for _, p := range s.pages {
		if p.view != nil {
			p.view.Refresh()
		}
	}
}
