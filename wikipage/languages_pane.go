package wikipage

import (
	"cmp"
	"slices"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// LanguagesPane shows how the wiki's translations stand, in the place of the pages: a
// heading with the draft looked at, and below it the plugin's page about it. Its shape is
// declared in languages_pane.glimmer.go.
//
// It looks at a draft of its own (ref), so that looking at another one's translations
// neither closes the open pages nor asks about their unsaved text.
type LanguagesPane struct {
	*core.BaseWidget
	page   *Page
	ref    files.Ref
	soon   bool // it is about to be read again
	served servedTongues
}

// languagesID is the pane's id, as Page.pane has it.
const languagesID = "wiki-languages"

// newLanguagesPane is the pane as page.glimmer.go declares it; listLanguages gives it its
// page.
func newLanguagesPane() *LanguagesPane {
	l := &LanguagesPane{BaseWidget: core.NewBaseWidget(languagesID)}
	l.SetSelf(l)
	l.Build()
	l.SetVisible(false)
	return l
}

// listLanguages finds the pane in the page.
func (p *Page) listLanguages() {
	p.tongues = core.FindByID(p, languagesID).(*LanguagesPane)
	p.tongues.page = p
}

func (l *LanguagesPane) find(id string) core.Widget { return core.FindByID(l, id) }

// OpenLanguages shows how the translations stand, of the draft shown, in the place of the
// pages. The pages stay open behind it.
func (p *Page) OpenLanguages() { p.openLanguages(p.ref) }

func (p *Page) openLanguages(ref files.Ref) {
	p.start()
	if p.pane != languagesID {
		p.uncover()
		p.leavePage()
		p.showPane(languagesID)
	}
	p.tongues.look(ref)
	p.give(p.languagesAddress(ref))
}

// LanguagesShown reports whether the translations are in the place of the pages.
func (p *Page) LanguagesShown() bool { return p.pane == languagesID }

// HasLanguages reports whether the wiki has more than one language, for a host that shows
// a button for OpenLanguages. It is known with the first list of pages.
func (p *Page) HasLanguages() bool {
	langs, _ := p.languages()
	return len(langs) > 1
}

// forget drops what is known, of another server or for another person.
func (l *LanguagesPane) forget() { l.ref = "" }

// look shows the translations of ref.
func (l *LanguagesPane) look(ref files.Ref) {
	l.ref = ref
	if v := l.served.view; v != nil && v.Missing() {
		l.served.wiki = nil // the server may have it by now
	}
	l.load()
	l.page.askJobs()
}

// load has the page read again. What is shown stays until the server says.
func (l *LanguagesPane) load() {
	if l.syncServed(); l.served.view != nil {
		l.served.view.Refresh()
	}
	l.sync()
}

// changed reads them again after somebody saved to ref. While a job runs there its
// progress does that (Page.askJobs), and not each of its many saves.
func (l *LanguagesPane) changed(ref files.Ref) {
	p := l.page
	if ref != l.ref && ref != "" || !p.LanguagesShown() || l.soon {
		return
	}
	if slices.ContainsFunc(p.jobs.jobs, func(j wikifs.TranslateJob) bool { return j.Draft == l.ref && !j.Over() }) {
		return
	}
	l.soon = true
	p.after(400*time.Millisecond, func() {
		l.soon = false
		if p.LanguagesShown() {
			l.load()
		}
	})
}

func (l *LanguagesPane) back() { l.page.closePane() }

// picked shows another draft's.
func (l *LanguagesPane) picked(inputs.ComboChangeEvent) {
	ref := files.Ref(l.find("wiki-languages-draft").(*inputs.ComboBox).Value())
	if ref == publishedPick {
		ref = ""
	}
	if ref != l.ref {
		l.page.openLanguages(ref)
	}
}

// sync draws the pane.
func (l *LanguagesPane) sync() {
	p := l.page
	if p == nil || p.pane != languagesID {
		return
	}
	pick := l.find("wiki-languages-draft").(*inputs.ComboBox)
	options := []inputs.ComboOption{{Value: publishedPick, Label: "Published pages"}}
	for _, d := range p.drafts {
		options = append(options, inputs.ComboOption{Value: string(d.ID), Label: d.Name})
	}
	pick.SetOptionPairs(options)
	pick.SetValue(cmp.Or(string(l.ref), publishedPick))

	shown := l.syncServed() == listServed
	l.find("wiki-languages-served").Base().SetVisible(shown)
	l.find("wiki-languages-state").Base().SetVisible(!shown)
}

// openIn shows a page of a draft, after the question about unsaved text when that is
// another one than the draft shown.
func (l *LanguagesPane) openIn(ref files.Ref, pagePath string) {
	p := l.page
	if ref == p.ref {
		p.uncover()
		p.openPath(pagePath, "")
		return
	}
	p.guard(func() {
		p.uncover()
		p.useRef(ref)
		p.checkDraft()
		p.openPath(pagePath, "")
	}, nil)
}
