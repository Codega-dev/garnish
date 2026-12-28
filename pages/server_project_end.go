package pages

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/heldedits"
	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/serverproject"
	"example.com/garnish/docpage"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/popup"
)

// This file is how a page of the browser build ends its sign-in: what is not saved is held
// for its owner, and the browser loads the page anew. It also brings back what was held.

// heldEdits are edits of a tab that had to go, or that are back from there.
type heldEdits struct {
	tabEdits
	// stored is where they are for their owner until their tab is saved or closed, nil for
	// edits that could not be stored: then only this browser tab has them.
	stored *heldedits.Held
	open   func() bool // whether a tab has them, not saved; nil before there is one
	busy   bool        // they are on their way into a tab
}

// leftBehind is what whoever signs out is told on the page to sign in.
type leftBehind struct {
	serverproject.Kept
	lost bool // the person gave that up
	held int  // tabs with edits that are held
}

// hold stores edits for the person, if it can, and has them back when their project opens.
func (p *ServerProject) hold(e tabEdits) {
	if e.why == nil && heldedits.Put(p.seam.held, p.user, []serverproject.Edits{e.Edits}) == nil {
		return
	}
	p.held = append(p.held, &heldEdits{tabEdits: e})
}

// onlyInTab counts the edits that go when this browser tab does.
func (p *ServerProject) onlyInTab() (n int) {
	for _, h := range p.held {
		if h.stored == nil {
			n++
		}
	}
	return n
}

// dropSettled erases held edits whose tab was saved or closed: they are in a file, held
// anew, or given up.
func (p *ServerProject) dropSettled() {
	p.held = slices.DeleteFunc(p.held, func(h *heldEdits) bool {
		if h.open == nil || h.open() {
			return false
		}
		if h.stored != nil {
			heldedits.Drop(p.seam.held, *h.stored)
		}
		return true
	})
}

// hide takes the project and the Designer's tabs from the screen, and holds the edits that
// are in no file.
func (p *ServerProject) hide() {
	d := p.shell.designer
	for _, e := range d.takeEdits(p.folder) {
		if p.folder != nil {
			e.Draft = p.draft
		}
		p.hold(e)
	}
	d.closeAllCanvases()
	if d.projectRoot != "" {
		_ = os.Chdir(p.seam.root)
		d.closeProject()
	}
	p.folder = nil
}

// holdTexts holds what is not saved in the Files page and in the Wiki. Comments are not
// part of it: they are stored as they are made, and what is left is sent now.
func (p *ServerProject) holdTexts() {
	p.eachDocs(func(in, draft string, docs *docpage.Page) {
		for _, u := range docs.UnsavedTexts() {
			p.hold(tabEdits{Edits: serverproject.Edits{In: in, Draft: draft, Page: u.Path,
				Base: map[string][]byte{u.Path: []byte(u.Base)}, Mine: map[string][]byte{u.Path: []byte(u.Mine)}}})
		}
		docs.FlushReviews()
		docs.CloseAllEditors()
	})
}

// eachDocs calls fn for the documents of the Files page and of the Wiki, whose draft it
// names.
func (p *ServerProject) eachDocs(fn func(in, draft string, docs *docpage.Page)) {
	if f := p.shell.filesPage; f != nil {
		fn(serverproject.InFiles, "", f.docs)
	}
	if w := p.shell.wikiPage; w != nil {
		fn(serverproject.InWiki, string(w.page.Draft()), w.page.Docs())
	}
}

// restore opens the tabs again whose edits are held for the person, if they belong to the
// open project or to none. Only a browser tab with the person's copy does that, so that two
// of them do not both have the edits.
func (p *ServerProject) restore() {
	st := p.state()
	if st.User == "" {
		return
	}
	waiting := slices.DeleteFunc(slices.Clone(p.held), func(h *heldEdits) bool { return h.open != nil || h.busy })
	for _, s := range heldedits.Of(p.seam.held, st.User) {
		if !slices.ContainsFunc(p.held, func(h *heldEdits) bool { return h.stored != nil && h.stored.Name == s.Name }) {
			waiting = append(waiting, &heldEdits{tabEdits: tabEdits{Edits: s.Edits}, stored: &s})
		}
	}
	var back []string
	for _, h := range waiting {
		switch {
		case h.Project != nil && (st.Project == nil || *h.Project != st.Project.Folder):
		case h.In != serverproject.InDesigner:
			p.restoreText(h)
		default:
			name := path.Base(h.Page)
			if h.New {
				name = "an untitled page"
			}
			c, err := p.shell.designer.restoreEdits(h.tabEdits)
			if err != nil {
				p.sayNotBack(name, err)
				continue
			}
			p.isOpen(h, func() bool { return p.shell.designer.canvasIndex(c) >= 0 && p.shell.designer.tabUnsaved(c) })
			back = append(back, name)
		}
	}
	if len(back) > 0 {
		p.sayBack(back)
	}
}

// isOpen notes that a tab has h.
func (p *ServerProject) isOpen(h *heldEdits, open func() bool) {
	h.open = open
	p.held = slices.DeleteFunc(p.held, func(o *heldEdits) bool { return o == h })
	if h.stored != nil {
		p.held = append(p.held, h)
	}
}

func (p *ServerProject) sayBack(names []string) {
	p.note(notify.Info, "Your edits of "+summarizeUnsaved(names)+" are back. They are not saved yet.")
}

func (p *ServerProject) sayNotBack(name string, err error) {
	p.note(notify.Error, "Could not bring back your edits of "+name+": "+err.Error()+". They are kept.")
}

// restoreText is restore for a document of the Files page or the Wiki, which come from the
// server.
func (p *ServerProject) restoreText(h *heldEdits) {
	name, docs := path.Base(h.Page), (*docpage.Page)(nil)
	h.busy = true
	if !slices.Contains(p.held, h) {
		p.held = append(p.held, h)
	}
	done := func(err error) {
		h.busy = false
		if err != nil {
			if h.stored != nil { // else it is nowhere but here
				p.held = slices.DeleteFunc(p.held, func(o *heldEdits) bool { return o == h })
			}
			p.sayNotBack(name, err)
			return
		}
		p.isOpen(h, func() bool { return slices.Contains(docs.DirtyEditorPaths(), h.Page) })
		p.sayBack([]string{name})
	}
	text := docpage.UnsavedText{Path: h.Page, Base: string(h.Base[h.Page]), Mine: string(h.Mine[h.Page])}
	switch {
	case h.In == serverproject.InFiles && p.shell.filesPage != nil:
		docs = p.shell.filesPage.docs
		docs.BringBack(text, done)
	case h.In == serverproject.InWiki && p.shell.wikiPage != nil:
		docs = p.shell.wikiPage.page.Docs()
		p.shell.wikiPage.page.BringBack(files.Ref(h.Draft), text, done)
	default:
		done(errors.New("this version of the app has no such page"))
	}
}

// --- the end of the page ---

// end ends the page once the sign-in that is stored is not the page's: nobody may go on
// here, neither the next person nor what still runs for the one before. It covers the
// shell, stores what is not saved for its owner, puts their projects away, and has the
// browser load the page anew. It reports whether the page ends.
//
// When something cannot be stored the page stays covered, and going on is up to whoever is
// there.
func (p *ServerProject) end() bool {
	if p.ending {
		p.closeDialogs() // what still runs may open some
		return true
	}
	if !appsettings.KeyReplaced() {
		return false
	}
	p.ending = true
	p.dropSettled()
	p.stopWork()
	if p.endSignIn != nil {
		p.endSignIn() // else the Host is busy with it until the server answers
	}
	p.closeDialogs()
	p.cover("This page is loaded again: its sign-in has ended.", "")
	p.hide()
	p.holdTexts()
	if p.onlyInTab() == 0 {
		p.dropSettled() // what was held before is held anew, and older
	}
	p.refresh()
	user, waiting := p.user, p.held
	go func() {
		ctx := context.Background()
		if user == "" && len(waiting) > 0 {
			if user = p.seam.known(p.token); user == "" {
				user, _ = p.seam.who(ctx, p.token)
			}
		}
		p.nameDraft(ctx, user)
		kept, err := p.host.SignOut(ctx, false)
		p.post(func() {
			p.user, p.held = user, nil
			for _, h := range waiting {
				if h.stored == nil {
					p.hold(h.tabEdits) // now that it is known for whom
				}
			}
			if kept.Any() { // else the person has signed out before
				p.left = leftBehind{Kept: kept}
			}
			if len(p.held) > 0 || err != nil && kept.Any() {
				p.seam.setUnsaved(true)
				p.cover("The sign-in of this page has ended. Work of the person before is not saved, and this browser could not store it. It is lost when the page is loaded again.",
					"Load the page and lose it")
				return
			}
			for _, h := range waiting {
				if h.stored != nil && h.open != nil { // it is held anew
					heldedits.Drop(p.seam.held, *h.stored)
				}
			}
			p.left.held = len(heldedits.Of(p.seam.held, user))
			p.reload()
		})
	}()
	return true
}

// nameDraft sends the open project's changes, and when that makes a draft of them, it notes
// that the edits held for user are of that one: where to open the project again. Changes that
// wait for the person to say what becomes of them stay here, and the edits are of the main
// version then. It blocks.
func (p *ServerProject) nameDraft(ctx context.Context, user string) {
	open := p.host.State().Project
	of := slices.DeleteFunc(heldedits.Of(p.seam.held, user), func(h heldedits.Held) bool {
		return open == nil || h.Project == nil || *h.Project != open.Folder || h.Draft != ""
	})
	if len(of) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second) // as Host.SignOut
	defer cancel()
	_ = p.host.Do(func(e *projectsync.Engine) error { return e.FlushUnlessHeld(ctx) }) // else SignOut keeps the copy
	for _, h := range of {
		if h.Draft = p.host.State().Sync.Draft; h.Draft != "" {
			_ = heldedits.Replace(p.seam.held, h) // else it is of the main version
		}
	}
}

func (p *ServerProject) reload() {
	p.seam.setUnsaved(false)
	p.cover("The sign-in of this page has ended.", "Load the page again") // should it stay
	p.seam.reload(p.left.text())
}

// loadPageAgain is the button of the cover.
func (s *MainPage) loadPageAgain() { s.server.reload() }

// cover puts text over everything that the shell shows, with a button that loads the page
// anew, or without one for "". It is for whoever sits there next: it names nobody.
func (p *ServerProject) cover(text, button string) {
	for _, id := range []string{"auth-gate", "main-shell", "main-toasts", "Alert1"} {
		if w, ok := core.FindByID(p.shell, id).(interface{ SetVisible(bool) }); ok {
			w.SetVisible(false)
		}
	}
	cover, _ := core.FindByID(p.shell, "page-end").(*inputs.Container)
	cover.SetVisible(true)
	core.FindByID(cover, "page-end-text").(*inputs.Label).SetText(text)
	btn := core.FindByID(cover, "page-end-reload").(*inputs.Button)
	btn.SetVisible(button != "")
	btn.SetText(button)
}

// closeDialogs closes what lies over the shell. It is about what the person before had
// open.
func (p *ServerProject) closeDialogs() {
	for _, id := range []string{"server-open-dialog", "server-files-dialog", "server-ask-dialog"} {
		p.dialog(id).Close()
	}
	for _, w := range popup.Widgets() {
		if o, ok := w.(popup.Popup); ok {
			popup.DismissPopup(o)
		}
	}
	for _, w := range overlay.Widgets() {
		switch o := w.(type) {
		case *dialogs.Dialog:
			o.Close()
		case overlay.DismissibleOverlay:
			o.DismissOverlay()
		case overlay.Overlay:
			overlay.PopOverlay(o)
		}
	}
	p.filed, p.ask = filesState{}, question{}
}

// text says it, "" when there is nothing.
func (l leftBehind) text() string {
	files := ""
	if len(l.Ignored) > 0 {
		files = " A .gitignore of the repository leaves these out, so they " + map[bool]string{true: "were", false: "are"}[l.lost] + " only here: " + summarizeUnsaved(l.Ignored) + "."
	}
	gone, kept := "", l.Changes+l.held
	if l.lost && l.Any() {
		gone, kept, files = "Lost, as you chose: "+serverproject.Count(l.Changes, "change")+" that the server has not confirmed."+files+" ", l.held, ""
	}
	switch {
	case kept > 0:
		return gone + "Not confirmed by the server: " + serverproject.Count(kept, "change") + ", kept in this browser until you sign in again." + files
	case files != "":
		return "Your projects are kept in this browser until you sign in again." + files
	}
	return strings.TrimSpace(gone)
}

// --- sign out ---

// leave runs next, which signs the person out, when their work is where it can be: on the
// server, or stored in this browser. Else it asks. Whatever was not there when it asked, it
// asks about again: the answers may have waited for a save.
func (p *ServerProject) leave(next func()) {
	asked := p.unsavedNow()
	p.shell.ConfirmUnsavedClose(func() {
		if p.unsavedNow().beyond(asked) {
			p.leave(next)
			return
		}
		p.sayLeaving("Sending your last changes…")
		p.signOut(false, next, func(string) {})
	})
}

func (p *ServerProject) sayLeaving(text string) {
	p.shell.showNote(notify.Note{Topic: signOutTopic, Kind: notify.Progress, Text: text})
}

// signOut closes the project at once, as nothing edited from here on would be sent. When
// the sign-in stays, the project is back.
func (p *ServerProject) signOut(lose bool, next func(), done func(why string)) {
	p.stopWork()
	p.shell.designer.dropEdits() // the person was asked about all of these
	p.shell.designer.closeAllCanvases()
	p.eachDocs(func(_, _ string, docs *docpage.Page) { docs.CloseAllEditors() })
	p.dropSettled()
	p.hide()
	p.leaving, p.coming, p.left = true, true, leftBehind{}
	p.refresh()
	go func() {
		kept, err := p.host.SignOut(context.Background(), lose)
		p.post(func() {
			p.leaving, p.coming, p.retry = false, false, time.Time{}
			p.sayLeaving("")
			if err == nil {
				p.left.Kept, p.left.lost = kept, lose
			}
			switch {
			case p.ending: // the sign-in went meanwhile
				done("")
			case err == nil:
				done("")
				next()
			case lose:
				p.follow(true)
				done(serverproject.Explain(err))
			default:
				p.follow(true)
				p.askToLose(kept, err, next)
			}
		})
	}()
}

// askToLose asks whether to sign out although err keeps the browser from storing what is
// left.
func (p *ServerProject) askToLose(kept serverproject.Kept, err error, next func()) {
	body := "This browser could not put your projects away: " + err.Error() + ". Signing out may lose changes that the server does not have."
	if errors.Is(err, serverproject.ErrNotKept) {
		body = "This browser cannot store what is only here. Signing out loses it: "
		if kept.Changes > 0 {
			body += serverproject.Count(kept.Changes, "change") + " that the server has not confirmed. "
		}
		if len(kept.Ignored) > 0 {
			body += "A .gitignore of the repository leaves these out, so they are only here: " + summarizeUnsaved(kept.Ignored) + "."
		}
	}
	p.askFor(question{title: "Sign out and lose changes?", body: body, ok: "Sign out",
		do: func(_ string, done func(string)) {
			if p.shell.HasUnsavedChanges() { // since the question
				done("")
				p.leave(next)
				return
			}
			p.signOut(true, next, done)
		}})
}

// unsavedWork is what is not saved at some time.
type unsavedWork struct {
	pages    map[*widgets.Canvas]*models.Document
	variants map[string][]catalog.Variant // by folder
	texts    map[string]string            // by page of the app and path
	comments map[string]bool              // the same, of what is not stored
}

func (p *ServerProject) unsavedNow() unsavedWork {
	u := unsavedWork{pages: map[*widgets.Canvas]*models.Document{}, variants: map[string][]catalog.Variant{},
		texts: map[string]string{}, comments: map[string]bool{}}
	p.shell.designer.eachCanvas(func(_ int, c *widgets.Canvas) {
		if c.IsDirty() {
			u.pages[c] = c.Doc().Clone()
		}
	})
	for _, dir := range unsavedVariants {
		u.variants[dir] = variantsNow(dir)
	}
	p.eachDocs(func(in, draft string, docs *docpage.Page) {
		for _, t := range docs.UnsavedTexts() {
			u.texts[in+draft+t.Path] = t.Mine
		}
		for _, f := range docs.ReviewStatus().Paths {
			u.comments[in+draft+f] = true
		}
	})
	return u
}

// beyond reports whether u has something that asked did not have, or not like that.
func (u unsavedWork) beyond(asked unsavedWork) bool {
	for c, doc := range u.pages {
		if !doc.Equal(asked.pages[c]) {
			return true
		}
	}
	for dir, v := range u.variants {
		if was, ok := asked.variants[dir]; !ok || !sameVariants(was, v) {
			return true
		}
	}
	for f, text := range u.texts {
		if was, ok := asked.texts[f]; !ok || was != text {
			return true
		}
	}
	for f := range u.comments {
		if !asked.comments[f] {
			return true
		}
	}
	return false
}
