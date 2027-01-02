package wikipage

import (
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// syncDraft brings what was published since into a draft, after saving what is not
// saved.
func (p *Page) syncDraft(ref files.Ref) {
	send := func() { p.leave(func() { p.sendSync(ref, nil) }, nil) }
	if ref == p.ref && p.unsavedText() {
		p.askFirst(question{title: "Save first?", body: "These pages have unsaved text:\n" + p.unsavedList() + "\nThe published changes are brought into the draft as it is saved.",
			draft: ref, ok: "Save", onOK: func() { p.saveThen(send) }})
		return
	}
	send()
}

func (p *Page) sendSync(ref files.Ref, settled *wikifs.SyncResult) {
	w, name := p.wiki, p.draftName(ref)
	p.opts.Notify.Progress(draftTopic+string(ref), "Bringing published changes into “"+name+"”…")
	w.SyncDraft(ref, settled, func(r wikifs.SyncResult, err error) {
		p.opts.Notify.Clear(draftTopic + string(ref))
		if p.wiki != w {
			return
		}
		p.general = nil
		if err == nil && r.Status == wikifs.StatusSynced {
			p.serverChanged(wikifs.Change{Draft: ref, Head: r.Head})
		}
		switch {
		case err == nil && r.Status == wikifs.StatusUpToDate:
			p.opts.Notify.Success(draftTopic+string(ref), "“"+name+"” already has everything that is published")
		case err == nil && r.Status == wikifs.StatusSynced && len(r.Suggestions) == 0:
			p.opts.Notify.Success(draftTopic+string(ref), "“"+name+"” has everything that is published")
		case err == nil && r.Status == wikifs.StatusConflict && len(r.Choices) > 0:
			if settled != nil {
				p.opts.Notify.Warning(draftTopic+string(ref), "Something changed meanwhile. Choose again.")
			}
			p.openServedWith("sync_questions", map[string]any{"draft": string(ref), "head": r.Head, "trunk": r.Trunk, "choices": r.Choices})
		default:
			p.uncoverBar()
			p.general = p.syncNotice(ref, r, err)
		}
		p.sync()
	})
}

// syncNotice says how a sync ended that leaves something to do.
func (p *Page) syncNotice(ref files.Ref, r wikifs.SyncResult, err error) *notice {
	n := &notice{severity: inputs.NoticeError}
	switch {
	case err != nil:
		n.text = "The published changes were not brought in: " + plain(err)
	case r.Status == wikifs.StatusSynced:
		n.severity = inputs.NoticeWarning
		n.text = "The published changes are in the draft. In some places both sides changed the same text: the draft keeps its own there, and the published text is suggested beside it. Accept or reject each before you publish."
	case r.Status == wikifs.StatusUnresolved:
		n.text = "The published changes were not brought in. Accept or reject what is still suggested from the last time first."
	case r.Status == wikifs.StatusMoved:
		n.text = "The published changes were not brought in: somebody saved to the draft meanwhile."
	default:
		n.text = "The published changes were not brought in. " + r.Message
	}
	for i, s := range r.Suggestions {
		open := func() { p.firstSuggestion(ref, s.Path) }
		n.rows = append(n.rows, noticeRow{p.PageTitle(s.Path) + ": suggested edits", open})
		if i == 0 {
			n.actions = append(n.actions, noticeAction{"Show the first", open})
		}
	}
	if err != nil || r.Status == wikifs.StatusMoved {
		n.actions = append(n.actions, noticeAction{"Try again", func() { p.syncDraft(ref) }})
	}
	n.actions = append(n.actions, noticeAction{"Close", func() { p.general = nil; p.sync() }})
	return n
}

// openDraftChanges lists what a draft changes, with the page in front selected.
func (p *Page) openDraftChanges(ref files.Ref) {
	p.openServedWith("draft_changes", map[string]any{"draft": string(ref), "path": strings.TrimPrefix(p.active, "/")})
}

// undoChange takes what a draft changes in file back, after asking where that loses
// something. The file is called name.
func (p *Page) undoChange(ref files.Ref, file wikifs.DraftChange, name string) {
	if file.Status == "D" {
		p.sendRevert(ref, file, name+" is back", nil)
		return
	}
	body := "It will be as it is published. What this draft changed in it is lost."
	if file.Status == "A" {
		body = "It is new in this draft, and will be deleted."
	}
	if ed := p.docs.EditorAt(file.Path); ref == p.ref && ed != nil && ed.IsDirty() {
		body += " So is its text that is not saved."
	}
	p.askFirst(question{title: "Undo the change to " + name + "?", body: body, draft: ref, ok: "Undo the change", onOK: func() {
		p.leave(func() { p.sendRevert(ref, file, "The change to "+name+" is undone", nil) }, nil)
	}})
}

// sendRevert takes the change back and says so, or why not. then, unless it is nil, hears
// after that which it was.
func (p *Page) sendRevert(ref files.Ref, file wikifs.DraftChange, said string, then func(done bool)) {
	w := p.wiki
	topic := draftTopic + string(ref)
	w.RevertFiles(ref, []string{file.Path}, func(err error) {
		if p.wiki != w {
			return
		}
		if err != nil {
			p.opts.Notify.Error(topic, "The change was not undone: "+plain(err))
			if then != nil {
				then(false)
			}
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
		if then != nil {
			then(true)
		}
	})
}
