package wikipage

import (
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// What the plugin's page with the history of a page has the wiki do: show an earlier
// version, save its PDF in the archive, and put it back into a draft.

const restoreTopic = "wiki-restore"

// pastState is the page that a history is of.
type pastState struct {
	file string
	ref  files.Ref
}

// openHistory lists the versions of the page in front.
func (p *Page) openHistory() {
	if p.active != "" {
		p.openServed("page_history")
	}
}

// showVersion shows the page as it was, over the history. It looks as the page does in
// its tab, and nothing in it can be changed.
func (p *Page) showVersion(s pastState, r wikifs.Revision) {
	if r.Version == "" {
		return
	}
	p.review.versionAsked++
	asked := p.review.versionAsked
	d := p.dialog("wiki-version-dialog")
	d.Title = p.PageTitle(s.file)
	first, _, _ := strings.Cut(strings.TrimSpace(r.Message), "\n")
	note := p.lookup("wiki-version-note").(*inputs.Notice)
	about := "This is the page as it was on " + shortTime(r.Date)
	if first != "" {
		about += " — " + first
	}
	note.SetBody(about)
	text := p.lookup("wiki-version-text").(*inputs.Container)
	stamp(text, inputs.NewLabel("wiki-version-loading", "Loading…"))
	d.OpenIn(p)
	w := p.wiki
	p.view.PageVersion(s.file, r.Version, func(source string, err error) {
		if p.wiki != w || p.review.versionAsked != asked || !d.IsOpen() {
			return
		}
		if err != nil {
			said := inputs.NewLabel("wiki-version-failed", "This version could not be read: "+plain(err))
			said.Wrap = true
			stamp(text, said)
			return
		}
		stamp(text, p.pastEditor(s.file, r.Version, source))
	})
}

// pastEditor draws an earlier text of the page at file.
func (p *Page) pastEditor(file, version, source string) *editors.Editor {
	// Its pictures lie where the page's do, and are its own: the open tab goes on with those it has.
	load, prefetch := p.docs.ImageLoader(file + "@" + version)
	fl := editors.MarkdownFlavor{FrontMatter: true, Links: linker{p, file}}
	ed := editors.NewEditor("wiki-version-page", nil)
	if tab := p.docs.EditorAt(file); tab != nil {
		if its, ok := tab.Flavor.(editors.MarkdownFlavor); ok {
			fl = its
		}
		ed.SetVariant(tab.Variant())
	}
	fl.OnLoadImage = load
	ed.SetFlavor(fl)
	ed.Reload(source)
	ed.SetEditable(false)
	ed.SetStretch(1, 1)
	prefetch(ed, source)
	return ed
}

func (p *Page) savePDFOf(s pastState, r wikifs.Revision) {
	if r.PDF == "" {
		return
	}
	p.opts.Notify.Progress(pdfTopic, "Fetching the PDF…")
	p.view.ArchivedPDF(s.file, r.PDF, func(name string, data []byte, err error) {
		if err != nil {
			p.opts.Notify.Error(pdfTopic, "The PDF could not be read: "+plain(err))
			return
		}
		p.keepPDF(name, data)
	})
}

func (p *Page) restore(s pastState, r wikifs.Revision) {
	w := p.wiki
	title := p.PageTitle(s.file)
	p.opts.Notify.Progress(restoreTopic, "Restoring “"+title+"”…")
	w.Restore(s.ref, s.file, r.Version, func(got wikifs.Restored, err error) {
		if p.wiki != w {
			return
		}
		switch {
		case err != nil:
			p.opts.Notify.Error(restoreTopic, "The version was not restored: "+plain(err))
			return
		case got.Unchanged:
			p.opts.Notify.Info(restoreTopic, "“"+title+"” is like that already.")
			return
		}
		said := "“" + title + "” is as it was on " + shortTime(r.Date) + ", in this draft."
		if got.Errors > 0 {
			p.opts.Notify.Warning(restoreTopic, said+" It has "+count(got.Errors, "problem")+" to fix before it can be published.")
		} else {
			p.opts.Notify.Success(restoreTopic, said)
		}
		if p.ref != s.ref {
			return // the person has gone elsewhere since
		}
		p.closeReviews()
		if got.Draft == s.ref {
			p.serverChanged(wikifs.Change{Draft: s.ref, Paths: []string{s.file}})
			return
		}
		p.created[got.Draft] = true
		p.OpenDraft(got.Draft)
		p.loadDrafts()
	})
}
