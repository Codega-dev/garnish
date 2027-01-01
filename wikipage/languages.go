package wikipage

import (
	"cmp"
	"path"

	"example.com/garnish/app/userstore"
	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// languageKey is where the person's language is kept (app/userstore).
const languageKey = "wiki_language"

// systemLanguages are the languages the browser or the system prefers, best first with
// commas between them. A variable for tests.
var systemLanguages = preferredLanguages

func (p *Page) remembered() userstore.Store {
	return userstore.Store{App: cmp.Or(p.opts.App, "garnish")}
}

// wantedLanguage is the language the person chose, or else what their system prefers.
func (p *Page) wantedLanguage() string {
	return cmp.Or(p.remembered().Get(languageKey), systemLanguages())
}

// pageLanguages is what the server said about the languages of a page.
type pageLanguages struct {
	wikifs.PageLanguages
	in bool // the answer is in
}

// askLanguages asks which languages the page in front is in, once until it changes.
func (p *Page) askLanguages() {
	file := p.active
	if langs, _ := p.languages(); len(langs) < 2 || file == "" || wikifs.IsDataFile(file) || p.langs[file] != nil {
		return
	}
	got, view := &pageLanguages{}, p.view
	p.langs[file] = got
	p.wiki.PageLanguages(p.ref, file, func(l wikifs.PageLanguages, err error) {
		if err != nil || p.view != view {
			return // it is only said less
		}
		got.PageLanguages, got.in = l, true
		p.sync()
	})
}

// languages are the wiki's, the default first, and the one shown (WikiFS.Languages).
func (p *Page) languages() ([]wikifs.Language, string) {
	if p.wiki == nil {
		return nil, ""
	}
	return p.wiki.Languages()
}

// Languages are the wiki's languages, the default first, and the code of the one shown,
// for what an application has beside the wiki that goes by language too. None in a wiki
// with one language, or before its pages are listed.
func (p *Page) Languages() ([]wikifs.Language, string) { return p.languages() }

// servedLanguage is the language that the plugin's pages are asked for: the one shown, or
// until the pages are listed the one wanted, of which the plugin knows what to make.
func (p *Page) servedLanguage() string {
	_, lang := p.languages()
	return cmp.Or(lang, p.wantedLanguage())
}

// frontPage is where the front page of the language shown is, or would be: a link in it
// is one from the root.
func (p *Page) frontPage() string { return path.Join(p.wiki.HomeFolder(), "_index.md") }

// languageName is a language's name in itself.
func (p *Page) languageName(code string) string {
	langs, _ := p.languages()
	for _, l := range langs {
		if l.Code == code {
			return l.Name
		}
	}
	return code
}

// languageItems are the languages to choose from, with what the page in front is in
// each.
func (p *Page) languageItems() []menus.MenuItem {
	langs, now := p.languages()
	var items []menus.MenuItem
	of := p.langs[p.active]
	for _, l := range langs {
		it := menus.MenuItem{Label: l.Name, OnClick: func() { p.switchLanguage(l.Code) }}
		if l.Code == now {
			it.IconName = "check"
		}
		if of != nil && of.in && of.Lang != "" {
			if pg, ok := of.In(l.Code); !ok {
				it.Detail = "This page is not translated"
			} else if pg.Older {
				it.Detail = "Older than the " + p.languageName(langs[0].Code) + " page"
			}
		}
		items = append(items, it)
	}
	return items
}

// switchLanguage shows the wiki in another language and remembers it. The page in
// front follows: to that language when it is translated, else to the default one's.
// When the server does not say where to, the language's front page is shown.
// Open tabs stay.
func (p *Page) switchLanguage(code string) {
	if err := p.remembered().Set(languageKey, code); err != nil {
		p.opts.Notify.Warning("wiki-language", "Your language is not remembered for the next time: "+err.Error()+".")
	}
	p.wiki.SetLanguage(code)
	p.loadPages()
	p.langChanges++
	view, file, wanted, change := p.view, p.active, p.wanted, p.langChanges
	if file == "" {
		p.openHome()
		return
	}
	if wikifs.IsDataFile(file) {
		return // it is in no language
	}
	langs, _ := p.languages()
	p.wiki.PageLanguages(p.ref, file, func(l wikifs.PageLanguages, err error) {
		if p.view != view || p.active != file || p.wanted != wanted || p.langChanges != change { // they went on, to another page or language
			return
		}
		if err != nil {
			p.OpenHome()
			return
		}
		to, ok := l.In(code)
		if !ok && len(langs) > 0 {
			to, ok = l.In(langs[0].Code)
		}
		if ok && to.Path != file {
			p.openPath(to.Path, "")
		}
	})
}

// languageNotice says that the page in front is not in the language chosen.
func (p *Page) languageNotice() *notice {
	_, now := p.languages()
	l := p.langs[p.active]
	if l == nil || !l.in || l.Lang == "" || now == "" || l.Lang == now {
		return nil
	}
	n := &notice{severity: inputs.NoticeInfo, text: "This page is not translated into " + p.languageName(now) + ". You are reading it in " + p.languageName(l.Lang) + "."}
	if pg, ok := l.In(now); ok {
		n.text = "You are reading this page in " + p.languageName(l.Lang) + "."
		n.actions = []noticeAction{{"Open it in " + p.languageName(now), func() { p.openPath(pg.Path, "") }}}
	}
	return n
}

// olderText says that the page in front is a translation its source has outrun.
func (p *Page) olderText() string {
	l := p.langs[p.active]
	if l == nil {
		return ""
	}
	if pg, ok := l.In(l.Lang); !ok || !pg.Older {
		return ""
	}
	langs, _ := p.languages()
	return "This translation is older than the " + p.languageName(langs[0].Code) + " page"
}
