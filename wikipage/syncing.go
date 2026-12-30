package wikipage

import (
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/files"
)

// openDraftChanges lists what a draft changes, with the page in front selected.
func (p *Page) openDraftChanges(ref files.Ref) {
	p.openServedWith("draft_changes", map[string]any{"draft": string(ref), "path": strings.TrimPrefix(p.active, "/")})
}

// undoChange takes what a draft changes in file back, after asking where that loses
// something. The file is called name.
func (p *Page) undoChange(ref files.Ref, file wikifs.DraftChange, name string) {
	if file.Status == "D" {
		p.sendRevert(ref, file, name+" is back")
		return
	}
	body := "It will be as it is published. What this draft changed in it is lost."
	if file.Status == "A" {
		body = "It is new in this draft, and will be deleted."
	}
	if ed := p.docs.EditorAt(file.Path); ref == p.ref && ed != nil && ed.IsDirty() {
		body += " So is its text that is not saved."
	}
	p.askFirst(question{title: "Undo the change to " + name + "?", body: body, ok: "Undo the change", onOK: func() {
		p.leave(func() { p.sendRevert(ref, file, "The change to "+name+" is undone") }, nil)
	}})
}

func (p *Page) sendRevert(ref files.Ref, file wikifs.DraftChange, said string) {
	w := p.wiki
	topic := draftTopic + string(ref)
	w.RevertFiles(ref, []string{file.Path}, func(err error) {
		if p.wiki != w {
			return
		}
		if err != nil {
			p.opts.Notify.Error(topic, "The change was not undone: "+plain(err))
			return
		}
		p.opts.Notify.Success(topic, said)
		p.serverChanged(wikifs.Change{Draft: ref, Paths: []string{file.Path}})
		if p.ref == ref && p.docs.EditorAt(file.Path) != nil {
			front := p.active == file.Path
			p.docs.ClosePath(file.Path) // with what is not saved in it, which was given up
			if front && file.Status != "A" {
				p.openPath(file.Path, "")
			}
		}
	})
}
