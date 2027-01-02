package wikipage

import (
	"cmp"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// newDraftPick stands for "a new draft" in the Edit dialog.
const newDraftPick = "\x00new"

// draftTopic is the topic of messages about a draft.
const draftTopic = "wiki-draft:"

// unsentTopic is that of a comment on a draft that was not sent: no other message may take
// its text away.
const unsentTopic = "wiki-unsent:"

func (p *Page) dialog(id string) *dialogs.Dialog {
	d, _ := p.lookup(id).(*dialogs.Dialog)
	return d
}

func (p *Page) label(id, text string) {
	if l, ok := p.lookup(id).(*inputs.Label); ok {
		l.SetText(text)
		l.SetVisible(text != "")
	}
}

func (p *Page) input(id string) *inputs.TextInput {
	t, _ := p.lookup(id).(*inputs.TextInput)
	return t
}

func (p *Page) button(id string) *inputs.Button {
	b, _ := p.lookup(id).(*inputs.Button)
	return b
}

// loadDrafts reads the list of drafts. One answer serves several calls made
// close together (soonDrafts). The server can answer a later question first, when
// a change has it check a draft for the earlier one: an answer that something newer
// has overtaken is dropped.
func (p *Page) loadDrafts() {
	w := p.wiki
	p.draftsAsked++
	n := p.draftsAsked
	w.Drafts(func(list []wikifs.Draft, err error) {
		if p.wiki != w || n < p.draftsGot {
			return
		}
		p.draftsGot = n
		about := slices.DeleteFunc(p.openAbout(), p.gone) // by the list before
		p.draftsErr, p.draftsIn = err, true
		if err == nil {
			p.drafts = list
			for _, d := range list {
				delete(p.created, d.ID)
			}
			for _, ref := range about {
				if p.gone(ref) {
					p.closeAbout(ref)
				}
			}
		}
		waiting := p.onDrafts
		p.onDrafts = nil
		for _, do := range waiting {
			do()
		}
		p.servedList.refresh(n)
		p.syncDrafts()
		p.sync()
	})
}

// soonDrafts reads the list again shortly: a save, an event and its echo ask
// for it at once, and each answer has the server check every draft.
func (p *Page) soonDrafts() {
	if p.draftsSoon {
		return
	}
	p.draftsSoon = true
	p.after(400*time.Millisecond, func() {
		p.draftsSoon = false
		p.loadDrafts()
	})
}

func (p *Page) draftRow(ref files.Ref) *wikifs.Draft {
	for i := range p.drafts {
		if p.drafts[i].ID == ref {
			return &p.drafts[i]
		}
	}
	return nil
}

func (p *Page) draftName(ref files.Ref) string {
	if d := p.draftRow(ref); d != nil && d.Name != "" {
		return d.Name
	}
	if n := p.wiki.RefName(ref); n != "" {
		return n
	}
	return string(ref)
}

// gone reports that a draft is no more, as the last list of drafts says. One that was asked
// for before the draft was made or named here says nothing about it.
func (p *Page) gone(ref files.Ref) bool {
	after, newer := p.created[ref]
	return ref != "" && p.draftsIn && p.draftsErr == nil && p.draftRow(ref) == nil && (!newer || p.draftsGot > after)
}

// draftGone reports that the draft shown is no more.
func (p *Page) draftGone() bool { return p.gone(p.ref) }

// openAbout are the drafts that the page, and what is open over it, can do something to. One
// can be there more than once.
func (p *Page) openAbout() []files.Ref {
	return []files.Ref{p.ref, p.servedPage.draft, p.review.signRef, p.ask.q.draft}
}

// closeAbout closes what is open over the page and does something to ref, a draft that has
// just gone. The bar says why, or a message where the bar does not show or is about another
// draft. What asks about leaving stays: one can still leave.
func (p *Page) closeAbout(ref files.Ref) {
	closed := false
	shut := func(id string) {
		closed = closed || p.dialog(id).IsOpen()
		p.closeDialog(id)
	}
	if p.ask.q.draft == ref {
		shut("wiki-ask-dialog")
	}
	if p.servedPage.draft == ref {
		shut("wiki-served-dialog")
		p.closeServed()
	}
	if p.review.signRef == ref {
		shut("wiki-sign-dialog")
		p.stopSigning()
	}
	if p.ref == ref {
		for _, id := range []string{"wiki-version-dialog", "wiki-compare-dialog", "wiki-new-dialog", "wiki-guide-add-dialog"} {
			shut(id)
		}
		p.bar.menu.Hide()
	}
	if closed {
		p.sayGone(ref)
	}
}

// sayGone says that ref is gone where the bar does not.
func (p *Page) sayGone(ref files.Ref) {
	if p.ref != ref || p.pane != "" || p.phone.covered {
		p.opts.Notify.Warning(draftTopic+string(ref), "“"+p.draftName(ref)+"” is gone: somebody published or discarded it.")
	}
}

// goneNotice says that the draft shown is gone. Its tabs stay: they may hold text that is
// saved nowhere.
func (p *Page) goneNotice() *notice {
	return &notice{severity: inputs.NoticeWarning, text: "This draft is gone: somebody published or discarded it." + p.keepsText(),
		actions: []noticeAction{{"Go to the published pages", func() { p.OpenDraft("") }}}}
}

// keepsText says, behind why the tabs can be saved no more, that they hold unsaved text.
func (p *Page) keepsText() string {
	if !p.unsavedText() {
		return ""
	}
	return " Your unsaved text is still in its tabs, so copy what you need before you leave."
}

// OpenDraft shows a draft, or with "" the published pages, after asking about
// unsaved text. The page in front stays in front where that draft has it.
func (p *Page) OpenDraft(ref files.Ref) {
	if ref == p.ref {
		if p.pane != "" {
			p.closePane()
		}
		p.sync()
		return
	}
	p.guard(func() {
		p.uncover()
		p.showRef(ref)
	}, p.sync)
}

// showRef shows a draft, or with "" the published pages, at one of the pages wanted: the
// one in front when it is wanted or none is, else the first. Without any it shows the
// front page.
func (p *Page) showRef(ref files.Ref, wanted ...string) {
	want := append(slices.Clone(wanted), p.active)
	if slices.Contains(wanted, p.active) {
		want = []string{p.active}
	}
	p.useRef(ref)
	p.wiki.LoadPages(ref, func(pages []wikifs.Page, err error) {
		if p.ref != ref || p.active != "" || p.opening.path != "" {
			return
		}
		for _, w := range want {
			if slices.ContainsFunc(pages, func(pg wikifs.Page) bool { return pg.Path == w }) {
				p.openPath(w, "")
				return
			}
		}
		p.openHome()
	})
}

// openEdit asks which draft to edit in.
func (p *Page) openEdit() {
	options := []inputs.ComboOption{{Value: newDraftPick, Label: "New draft"}}
	for _, d := range p.drafts {
		if d.ID != p.ref {
			options = append(options, inputs.ComboOption{Value: string(d.ID), Label: d.Name, Detail: strings.Join(p.draftStatus(d), " · ")})
		}
	}
	pick := p.lookup("wiki-edit-pick").(*inputs.ComboBox)
	pick.SetOptionPairs(options)
	pick.SetValue(newDraftPick)
	p.input("wiki-edit-name").SetText("")
	p.label("wiki-edit-error", "")
	p.editPickChanged()
	p.dialog("wiki-edit-dialog").OpenIn(p)
}

func (p *Page) editPickChanged() {
	making := p.lookup("wiki-edit-pick").(*inputs.ComboBox).Value() == newDraftPick
	p.input("wiki-edit-name").SetVisible(making)
	text := "Open draft"
	if making {
		text = "Create draft"
	}
	p.button("wiki-edit-ok").SetText(text)
}

func (p *Page) closeEdit() { p.dialog("wiki-edit-dialog").Close() }

// startEditing opens the chosen draft, or makes the new one and opens it.
func (p *Page) startEditing() {
	pick := p.lookup("wiki-edit-pick").(*inputs.ComboBox).Value()
	if pick != newDraftPick {
		p.closeEdit()
		p.OpenDraft(files.Ref(pick))
		return
	}
	name := strings.TrimSpace(p.input("wiki-edit-name").Text())
	if name == "" {
		p.label("wiki-edit-error", "Give the draft a name, so that others can find it.")
		return
	}
	ok := p.button("wiki-edit-ok")
	ok.SetEnabled(false)
	w := p.wiki
	w.CreateDraft(name, func(d wikifs.Draft, err error) {
		ok.SetEnabled(true)
		if p.wiki != w {
			return
		}
		if err != nil {
			p.label("wiki-edit-error", "The draft was not created: "+plain(err))
			return
		}
		p.closeEdit()
		p.created[d.ID] = p.draftsAsked
		p.OpenDraft(d.ID)
		p.loadDrafts()
	})
}

// finished leaves a draft that is no more: its tabs close and the published
// pages show, at the same page.
func (p *Page) finished(ref files.Ref) {
	delete(p.created, ref)
	if p.ref == ref {
		p.docs.DropReviews() // its comments went with it
		p.showRef("")
	}
	p.wiki.ServerChanged(wikifs.Change{})
	p.loadDrafts()
}

// whenNamed runs do once it is known what the draft is called: at once, or with the list of
// drafts that is on its way.
func (p *Page) whenNamed(ref files.Ref, do func()) {
	if p.draftsIn || p.draftRow(ref) != nil || p.wiki.RefName(ref) != "" {
		do()
		return
	}
	w := p.wiki
	p.onDrafts = append(p.onDrafts, func() {
		if p.wiki == w {
			do()
		}
	})
}

// publish publishes the draft shown, after saving what is not saved.
func (p *Page) publish() { p.publishDraft(p.ref) }

func (p *Page) publishDraft(ref files.Ref) {
	if ref == "" {
		return
	}
	show := func() {
		p.leave(func() {
			p.whenNamed(ref, func() {
				if p.gone(ref) { // while the comments were stored
					p.sayGone(ref)
					return
				}
				p.openServedWith("draft_publish", map[string]any{"draft": string(ref), "name": p.draftName(ref)})
			})
		}, nil)
	}
	if ref == p.ref && p.unsavedText() {
		p.askFirst(question{title: "Save before publishing?", body: "These pages have unsaved text:\n" + p.unsavedList() + "\nOnly what is saved is published.",
			draft: ref, ok: "Save", onOK: func() { p.saveThen(show) }})
		return
	}
	show()
}

func (p *Page) sendPublish(ref files.Ref, o wikifs.PublishOptions) {
	name := p.draftName(ref)
	w := p.wiki
	p.opts.Notify.Progress(draftTopic+string(ref), "Publishing “"+name+"”…")
	btn := p.bar.button("wiki-publish")
	btn.SetEnabled(false)
	w.PublishDraftWith(ref, o, func(r wikifs.PublishResult, err error) {
		btn.SetEnabled(true)
		p.opts.Notify.Clear(draftTopic + string(ref))
		if p.wiki != w {
			return
		}
		if err == nil && r.Status == wikifs.StatusPublished {
			p.closeReviews()
			p.finished(ref)
			p.opts.Notify.Success(draftTopic+string(ref), "Published “"+name+"”")
			if r.Unrecorded {
				p.uncoverBar()
				p.general = &notice{severity: inputs.NoticeWarning, text: "“" + name + "” is published, but the record of its signatures is not finished. Publish it again to finish the record. " + r.Message}
				p.sync()
			}
			return
		}
		p.closeReviews()
		p.uncoverBar()
		if err == nil && r.Status == wikifs.StatusUnresolved && len(r.Suggestions) > 0 && !p.unsavedText() {
			p.firstSuggestion(ref, r.Suggestions[0].Path)
		}
		p.general = p.refusedPublish(ref, r, err)
		p.sync()
	})
}

// refusedPublish says why a draft was not published, with the pages at fault.
func (p *Page) refusedPublish(ref files.Ref, r wikifs.PublishResult, err error) *notice {
	n := &notice{severity: inputs.NoticeError}
	add := func(pagePath, text string) {
		n.rows = append(n.rows, noticeRow{p.PageTitle(pagePath) + ": " + text, p.opener(ref, pagePath)})
	}
	again := noticeAction{"Publish again", func() { p.general = nil; p.sync(); p.publishDraft(ref) }}
	switch {
	case err != nil:
		n.text = "The draft was not published: " + plain(err)
		n.actions = append(n.actions, again)
	case r.Status == wikifs.StatusInvalid:
		n.text = "The draft was not published. " + count(len(r.NewErrors), "problem") + " to fix first."
		for _, f := range r.NewErrors {
			add(f.Path, f.Message)
		}
	case r.Status == wikifs.StatusUnsigned:
		n.text = "The draft was not published. " + count(len(r.Unsigned), "page") + " still to be signed."
		for _, u := range r.Unsigned {
			add(u.Path, unsignedText(u))
		}
		n.actions = append(n.actions, noticeAction{"Signatures…", func() { p.signaturesOf(ref) }})
	case r.Status == wikifs.StatusUnresolved:
		n.text = "The draft was not published. Accept or reject the suggested edits first: publishing would lose them."
		if pages := suggestionsOn(r.Suggestions); len(pages) > 0 {
			n.actions = append(n.actions, noticeAction{"Show the first", func() { p.firstSuggestion(ref, pages[0]) }})
		}
		for _, s := range r.Suggestions {
			if s.Unreadable {
				add(s.Path, "its comments and suggestions could not be read, so there may be some")
				continue
			}
			n.rows = append(n.rows, noticeRow{p.PageTitle(s.Path) + ": suggested edits", func() { p.firstSuggestion(ref, s.Path) }})
		}
	case r.Status == wikifs.StatusChangeLog:
		n.severity = inputs.NoticeWarning
		n.text = "The draft is not published yet. It changes pages of guides, and their own pages do not say what changed. Write it there and publish again, or publish without."
		for _, o := range r.ChangeLogs {
			n.rows = append(n.rows, noticeRow{owedText(p, o), p.opener(ref, o.Page)})
		}
		n.actions = append(n.actions, noticeAction{"Publish without", func() {
			p.general = nil
			p.sync()
			p.sendPublish(ref, wikifs.PublishOptions{SkipChangeLogs: true})
		}})
	case r.Status == wikifs.StatusConflict:
		n.text = "The draft was not published. These pages were also changed since on the published side, in the same places."
		for _, f := range r.Conflicts {
			add(f.Path, "changed on both sides")
		}
		if p.access.Edit {
			n.actions = append(n.actions, noticeAction{"Bring in published changes", func() { p.syncDraft(ref) }})
		}
	case r.Status == wikifs.StatusMoved:
		n.text = "The draft was not published: somebody saved to it meanwhile. Look at what changed and publish again."
		n.actions = append(n.actions, again)
	case r.Status == wikifs.StatusTrunkMoved:
		n.text = "The draft was not published: other drafts were being published at the same time. Try again."
		n.actions = append(n.actions, again)
	default:
		n.text = "The draft was not published. " + r.Message
	}
	n.actions = append(n.actions, noticeAction{"Close", func() { p.general = nil; p.sync() }})
	return n
}

// opener opens a page of a draft.
func (p *Page) opener(ref files.Ref, pagePath string) func() {
	return func() {
		if p.ref == ref {
			p.uncover()
			p.openPath(pagePath, "")
			return
		}
		p.guard(func() {
			p.uncover()
			p.useRef(ref)
			p.openPath(pagePath, "")
		}, nil)
	}
}

// discard deletes a draft after asking. The server lets a person discard their
// own; a publisher is asked again before discarding somebody else's.
func (p *Page) discard(ref files.Ref) {
	name := p.draftName(ref)
	body := "Its changes are deleted. This cannot be undone."
	if ref == p.ref && p.unsavedText() {
		body = "Its changes are deleted, with the text you have not saved. This cannot be undone."
	}
	p.askFirst(question{title: "Discard “" + name + "”?", body: body, draft: ref, ok: "Discard draft", onOK: func() { p.sendDiscard(ref, false) }})
}

func (p *Page) sendDiscard(ref files.Ref, anyones bool) {
	name := p.draftName(ref)
	w := p.wiki
	w.DiscardDraft(ref, anyones, func(err error) {
		if p.wiki != w {
			return
		}
		if errors.Is(err, fs.ErrPermission) && !anyones && p.access.Publish {
			owner := "somebody else"
			if d := p.draftRow(ref); d != nil {
				owner = cmp.Or(d.CreatorName, d.Creator, owner)
			}
			p.askFirst(question{title: "Discard a draft that is not yours?", body: "“" + name + "” was made by " + owner + ". Its changes are deleted for everybody. This cannot be undone.",
				draft: ref, ok: "Discard their draft", onOK: func() { p.sendDiscard(ref, true) }})
			return
		}
		if err != nil {
			p.opts.Notify.Error(draftTopic+string(ref), "“"+name+"” was not discarded: "+plain(err))
			return
		}
		p.closeReviews()
		p.finished(ref)
		p.opts.Notify.Success(draftTopic+string(ref), "Discarded “"+name+"”")
	})
}

// question is one asked in the page's dialog. An empty other leaves that button
// out; cancel runs when the dialog closes without an answer. draft is the one that an
// answer does something to: the question closes when that is gone.
type question struct {
	title, body, ok, other string
	draft                  files.Ref
	onOK, onOther, cancel  func()
}

type askState struct {
	q        question
	answered bool
}

func (p *Page) askFirst(q question) {
	d := p.dialog("wiki-ask-dialog")
	p.ask.answered = true // a question still open is dropped, not cancelled
	d.Close()
	p.ask = askState{q: q}
	d.Title = q.title
	p.label("wiki-ask-body", q.body)
	p.button("wiki-ask-ok").SetText(q.ok)
	other := p.button("wiki-ask-other")
	other.SetVisible(q.other != "")
	other.SetText(q.other)
	d.OpenIn(p)
}

func (p *Page) closeAsk() { p.dialog("wiki-ask-dialog").Close() }

func (p *Page) askAnswer(ok bool) {
	p.ask.answered = true
	run := p.ask.q.onOther
	if ok {
		run = p.ask.q.onOK
	}
	p.closeAsk()
	if run != nil {
		run()
	}
}

func (p *Page) askDismissed() {
	if p.ask.answered {
		return
	}
	p.ask.answered = true
	if p.ask.q.cancel != nil {
		p.ask.q.cancel()
	}
}

// guard runs next, which closes the tabs, once nothing unsaved would be lost by it: at
// once, after a save that succeeded, or after the person chose to discard the text or the
// comments.
func (p *Page) guard(next, cancel func()) {
	p.afterSaving(func() { p.leaveUnsent(next, cancel) }, cancel)
}

// afterSaving is guard for a next that leaves the tabs open, and with them a comment that is
// being written.
func (p *Page) afterSaving(next, cancel func()) {
	after := func() { p.leave(next, cancel) }
	if !p.unsavedText() {
		after()
		return
	}
	p.askFirst(question{title: "Save your changes?", body: "These pages have unsaved text:\n" + p.unsavedList(),
		ok: "Save", other: "Discard changes", onOK: func() { p.saveThen(after) }, onOther: after, cancel: cancel})
}

func (p *Page) unsavedList() string {
	var out []string
	for _, f := range p.docs.DirtyEditorPaths() {
		out = append(out, "• "+p.PageTitle(f))
	}
	return strings.Join(out, "\n")
}

// saveThen saves everything and runs next when it all succeeded. When it did
// not, the reason shows and nothing else happens.
func (p *Page) saveThen(next func()) {
	p.SaveAll()
	p.settled = func() {
		if p.unsavedText() {
			p.sync()
			return
		}
		next()
	}
}

// folderInFront is the folder of the page in front.
func (p *Page) folderInFront() string {
	if p.active == "" {
		return "/"
	}
	return path.Dir(p.active)
}

// toggleChat opens and closes the "Ask the wiki" drawer. The panel is built the
// first time, so that a page nobody asks makes no chat traffic.
func (p *Page) toggleChat() {
	sheet, _ := p.lookup("wiki-chat-sheet").(*inputs.Drawer)
	if sheet == nil || p.opts.ChatPanel == nil {
		return
	}
	sheet.Toggle()
	if !sheet.Open {
		return
	}
	if p.chat == nil {
		if p.chat = p.opts.ChatPanel(); p.chat != nil {
			p.chat.Base().SetStretch(1, 1)
			stamp(p.lookup("wiki-chat-slot").(*inputs.Container), p.chat)
		}
	}
	if chat, ok := p.chat.(interface{ Focus() }); ok {
		chat.Focus()
	}
}

// ToggleChat opens and closes the "Ask the wiki" drawer, for a host with a button of its
// own for it. Without a panel (OfferChat) nothing happens.
func (p *Page) ToggleChat() { p.toggleChat() }

// ChatShown reports whether the drawer is open.
func (p *Page) ChatShown() bool {
	sheet, _ := p.lookup("wiki-chat-sheet").(*inputs.Drawer)
	return sheet != nil && sheet.Open
}

// offersChat reports whether the page shows a way to the drawer.
func (p *Page) offersChat() bool { return p.opts.ChatPanel != nil && !p.opts.OwnChatButton }

// dropChat closes the drawer and lets the panel in it go. The next one asked for is
// built anew.
func (p *Page) dropChat() {
	if p.chat == nil {
		return
	}
	old := p.chat
	p.chat = nil
	p.lookup("wiki-chat-sheet").(*inputs.Drawer).Open = false
	p.lookup("wiki-chat-slot").(*inputs.Container).SetSource(nil, nil)
	core.FireUnmount(old)
}
