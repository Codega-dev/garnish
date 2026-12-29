package wikipage

import (
	"encoding/base64"
	"errors"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

func (p *Page) closeDialog(id string) { p.dialog(id).Close() }

func (p *Page) focus(w core.Widget) { dispatch.SetFocus(w) }

// dataURL is the content of a base64 data: address, "" for any other.
func dataURL(u string) string {
	head, body, ok := strings.Cut(u, ",")
	if !ok || !strings.HasSuffix(head, ";base64") {
		return ""
	}
	if d, err := url.PathUnescape(body); err == nil {
		body = d
	}
	b, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return ""
	}
	return string(b)
}

// maxFound is how many pages the Find dialog lists.
const maxFound = 50

// openFind asks for a page by its title or address.
func (p *Page) openFind(query string) {
	in := p.input("wiki-find-query")
	in.SetText(query)
	p.findPages(query)
	p.dialog("wiki-find-dialog").OpenIn(p)
	p.focus(in)
}

func (p *Page) findList() *inputs.Tree {
	return p.lookup("wiki-find-list").(*inputs.Tree)
}

func (p *Page) findPages(query string) {
	pages := p.pages()
	if p.ref == "" {
		// As in the explorer: hidden pages of the published wiki open by link.
		pages = slices.DeleteFunc(slices.Clone(pages), func(pg wikifs.Page) bool { return pg.Hidden })
	}
	p.review.found = matching(pages, query)
	rows := make([]string, len(p.review.found))
	for i, pg := range p.review.found {
		rows[i] = pg.Title + "  ·  " + pg.URL
	}
	setRows(p.findList(), rows)
	note := ""
	switch {
	case p.pages() == nil:
		note = "The list of pages is still loading."
	case len(rows) == 0:
		note = "No page matches."
	case len(rows) == maxFound:
		note = "The first " + itoa(maxFound) + " are shown."
	}
	p.label("wiki-find-note", note)
}

// matching lists the pages whose title or address holds every word of query,
// titles that start with it first.
func matching(pages []wikifs.Page, query string) []wikifs.Page {
	q := strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(q)
	var out []wikifs.Page
	for _, pg := range pages {
		text := strings.ToLower(pg.Title + " " + pg.URL)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			out = append(out, pg)
		}
	}
	slices.SortStableFunc(out, func(a, b wikifs.Page) int {
		sa, sb := strings.HasPrefix(strings.ToLower(a.Title), q), strings.HasPrefix(strings.ToLower(b.Title), q)
		if sa != sb {
			if sa {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out[:min(len(out), maxFound)]
}

func (p *Page) openFound(ev inputs.RowActivated) {
	if i := indexOfKey(ev.Key); i >= 0 && i < len(p.review.found) {
		p.dialog("wiki-find-dialog").Close()
		p.openPath(p.review.found[i].Path, "")
	}
}

// reviewDialogs is what the drafts, history and signatures dialogs show.
//
// **invariant:** the commands of a mounted screen act on what the dialog shows
// (draft, signs), never on what the screen says.
//
// **invariant:** no command of the signatures runs while they are being read again: a
// press would be about what has just changed.
//
// **invariant:** a signing proof is in no field: it goes from the host to the one call.
type reviewDialogs struct {
	found []wikifs.Page

	served  map[string]string // the plugin's screens by kind, nil until asked
	waiting []func()          // runs when served is in

	draft     files.Ref // the draft picked in the drafts dialog
	listed    []wikifs.Draft
	draftView ServedView

	revisions   []wikifs.Revision
	historyView ServedView

	signs    wikifs.SignatureState
	signRef  files.Ref
	signView ServedView
	signOld  bool   // signs is being read again, or could not be
	signing  bool   // from the question's answer to the server's
	stopWait func() // the host's, while the person is signing in again
	signTry  int    // counts the signatures begun; an earlier one's proof is dropped
}

func (p *Page) closeReviews() {
	for _, id := range []string{"wiki-drafts-dialog", "wiki-history-dialog", "wiki-sign-dialog"} {
		p.dialog(id).Close()
	}
}

// withViews runs next once the plugin's screens are known, or known not to come.
func (p *Page) withViews(next func()) {
	if p.opts.ServedView == nil || p.review.served != nil {
		next()
		return
	}
	p.review.waiting = append(p.review.waiting, next)
	if len(p.review.waiting) > 1 {
		return
	}
	p.wiki.ServedViews(func(list []wikifs.ServedView, _ error) {
		p.review.served = map[string]string{}
		for _, v := range list {
			p.review.served[v.Kind] = v.Source
		}
		run := p.review.waiting
		p.review.waiting = nil
		for _, fn := range run {
			fn()
		}
	})
}

// mount puts the screen of a kind into a slot: the plugin's, drawn by the host,
// or wikipage's own.
func (p *Page) mount(kind, slot string, own func(map[string]func()) ServedView, commands map[string]func()) ServedView {
	var v ServedView
	if src := p.review.served[kind]; src != "" && p.opts.ServedView != nil {
		if got, err := p.opts.ServedView(kind, src, commands); err == nil && got != nil {
			v = got
		}
	}
	if v == nil {
		v = own(commands)
	}
	stamp(p.lookup(slot).(*inputs.Container), v)
	return v
}

// OpenDrafts shows the wiki's drafts, as "Drafts…" in the page's menu does.
func (p *Page) OpenDrafts() {
	p.start()
	p.openDrafts()
}

// openDrafts lists the drafts beside the details of the one picked.
func (p *Page) openDrafts() {
	p.review.draft = p.ref
	p.label("wiki-drafts-note", "Loading…")
	p.reviewDrafts()
	p.dialog("wiki-drafts-dialog").OpenIn(p)
	p.loadDrafts()
}

func (p *Page) draftList() *inputs.Tree {
	return p.lookup("wiki-drafts-list").(*inputs.Tree)
}

// reviewDrafts fills the list and keeps the picked draft picked.
func (p *Page) reviewDrafts() {
	if !p.draftsIn {
		return
	}
	p.review.listed = slices.Clone(p.drafts)
	rows, at := make([]string, len(p.review.listed)), -1
	for i, d := range p.review.listed {
		rows[i] = d.Name
		if d.ID == p.review.draft {
			at = i
		}
	}
	list := p.draftList()
	setRows(list, rows)
	switch {
	case p.draftsErr != nil:
		p.label("wiki-drafts-note", "The drafts could not be listed: "+plain(p.draftsErr))
	case len(rows) == 0:
		p.label("wiki-drafts-note", "There are no drafts.")
	default:
		p.label("wiki-drafts-note", "")
		selectRow(list, max(at, 0))
		return
	}
	p.find("wiki-drafts-view").SetVisible(false)
}

func (p *Page) draftPicked(n *inputs.TreeNode) {
	i := rowOf(p.draftList(), n)
	if i < 0 || i >= len(p.review.listed) || !p.dialog("wiki-drafts-dialog").IsOpen() {
		return
	}
	d := p.review.listed[i]
	p.review.draft = d.ID
	p.withViews(func() {
		if p.review.draft != d.ID {
			return
		}
		if p.review.draftView == nil {
			p.review.draftView = p.mount("drafts", "wiki-drafts-view", newDraftDetail, map[string]func(){
				"draft.publish": func() { p.publishDraft(p.review.draft) },
				"draft.discard": func() { p.discard(p.review.draft) },
			})
		}
		p.showButton(p.review.draftView, "wiki-drafts-publish", p.access.Publish)
		p.showButton(p.review.draftView, "wiki-drafts-discard", p.access.Edit)
		p.wiki.DraftDetails(d.ID, func(row map[string]any, err error) {
			if p.review.draft != d.ID {
				return
			}
			if err != nil {
				p.label("wiki-drafts-note", "This draft could not be read: "+plain(err))
				return
			}
			p.label("wiki-drafts-note", strings.Join(p.draftStatus(d), " · "))
			p.find("wiki-drafts-view").SetVisible(true)
			p.review.draftView.SetRow(p.draftText(row))
		})
	})
}

// draftText makes a draft's row readable: a screen's labels hold text.
func (p *Page) draftText(row map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range row {
		out[k] = v
	}
	if list, ok := row["pages"].([]any); ok {
		names := []string{}
		for _, v := range list {
			if s, ok := v.(string); ok {
				names = append(names, p.PageTitle("/"+strings.TrimPrefix(s, "/")))
			}
		}
		out["pages"] = strings.Join(names, ", ")
	}
	if n, ok := row["errors"].(float64); ok {
		out["errors"] = itoa(int(n))
	}
	for _, k := range []string{"created", "updated"} {
		if s, ok := row[k].(string); ok {
			out[k] = shortTime(s)
		}
	}
	return out
}

// zone is the time zone times show in: the person's. The server answers some in
// UTC and some in its own zone.
var zone = time.Local

// shortTime turns "2026-12-20T09:30:00Z" into "2026-12-20 09:30", in zone. What is
// no time stays as it is.
func shortTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.In(zone).Format("2006-01-02 15:04")
}

// showButton shows or hides a button of a screen, by the id the plugin's
// screens and wikipage's own share.
func (p *Page) showButton(v core.Widget, id string, on bool) {
	if b, ok := core.FindByID(v, id).(*inputs.Button); ok {
		b.SetVisible(on)
	}
}

// openHistory lists the saved versions of the page in front.
func (p *Page) openHistory() {
	file, ref := p.active, p.ref
	if file == "" {
		return
	}
	p.review.revisions = nil
	setRows(p.historyList(), nil)
	p.find("wiki-history-view").SetVisible(false)
	p.dialog("wiki-history-dialog").Title = "History of “" + p.PageTitle(file) + "”"
	p.label("wiki-history-note", "Loading…")
	p.dialog("wiki-history-dialog").OpenIn(p)
	w := p.wiki
	p.withViews(func() {
		w.History(ref, file, func(list []wikifs.Revision, err error) {
			if p.wiki != w || p.ref != ref || p.active != file {
				return
			}
			if err != nil {
				p.label("wiki-history-note", "The history could not be read: "+plain(err))
				return
			}
			if len(list) == 0 {
				p.label("wiki-history-note", "This page has no history yet.")
				return
			}
			p.label("wiki-history-note", "")
			if p.review.historyView == nil {
				p.review.historyView = p.mount("history", "wiki-history-view", newHistoryDetail, nil)
			}
			p.review.revisions = list
			rows := make([]string, len(list))
			for i, r := range list {
				first, _, _ := strings.Cut(r.Message, "\n")
				if r.Author != "" {
					first = r.Author + " · " + first
				}
				rows[i] = strings.TrimSpace(shortTime(r.Date) + "  " + first)
			}
			setRows(p.historyList(), rows)
			selectRow(p.historyList(), 0)
		})
	})
}

func (p *Page) historyList() *inputs.Tree {
	return p.lookup("wiki-history-list").(*inputs.Tree)
}

func (p *Page) revisionPicked(n *inputs.TreeNode) {
	i := rowOf(p.historyList(), n)
	if i < 0 || i >= len(p.review.revisions) || p.review.historyView == nil {
		return
	}
	r := p.review.revisions[i]
	p.find("wiki-history-view").SetVisible(true)
	when := shortTime(r.Date)
	if r.Author != "" {
		when += " by " + r.Author
	}
	p.review.historyView.SetRow(map[string]any{"message": strings.TrimSpace(r.Message) + "\n" + when, "diff": r.Diff})
}

// noSigning is why Sign is off where the host cannot have the person sign in
// again.
const noSigning = "Signing needs you to sign in again at that moment, which this application cannot ask for yet."

// openSignatures shows who signed the draft and who still has to.
func (p *Page) openSignatures() {
	if p.ref == "" {
		return
	}
	p.review.signRef = p.ref
	p.find("wiki-sign-view").SetVisible(false)
	p.label("wiki-sign-note", "Loading…")
	p.dialog("wiki-sign-dialog").OpenIn(p)
	p.loadSignatures("")
}

// loadSignatures reads the state again and shows it, under a word about what
// just happened.
func (p *Page) loadSignatures(said string) {
	w, ref := p.wiki, p.review.signRef
	p.review.signOld = true
	p.showSigning()
	if said != "" {
		p.label("wiki-sign-note", said) // reading can take a while
	}
	p.withViews(func() {
		w.Signatures(ref, func(s wikifs.SignatureState, err error) {
			if p.wiki != w || p.review.signRef != ref {
				return
			}
			if err != nil {
				p.label("wiki-sign-note", strings.TrimSpace(said+"\nThe signatures could not be read: "+plain(err)))
				return
			}
			p.showSignatures(s, said)
		})
	})
}

func (p *Page) showSignatures(s wikifs.SignatureState, said string) {
	p.review.signs, p.review.signOld = s, false
	if p.review.signView == nil {
		p.review.signView = p.mount("signatures", "wiki-sign-view", newSignaturesDetail, map[string]func(){
			"signatures.sign":     p.sign,
			"signatures.withdraw": p.withdraw,
			"signatures.request":  p.requestSignatures,
		})
	}
	v := p.review.signView
	p.find("wiki-sign-view").SetVisible(true)
	v.SetRow(s.Row)
	notes := []string{}
	if p.review.signing {
		notes = append(notes, p.signingNote())
	}
	if said != "" {
		notes = append(notes, said)
	}
	if !s.Available {
		notes = append(notes, "Signing is not set up on this server. "+s.Message)
	}
	cannot := p.cannotSign(s)
	if cannot != "" {
		notes = append(notes, cannot)
	}
	if s.CanSign && p.opts.SigningProof == nil {
		notes = append(notes, noSigning)
	}
	p.label("wiki-sign-note", strings.Join(notes, "\n"))
	p.showSigning()
	p.showButton(v, "wiki-signatures-withdraw", len(p.mySignatures()) > 0)
	p.showButton(v, "wiki-signatures-request", s.Available && p.access.Edit && len(s.Pages) > 0 && !s.Satisfied)
	for _, id := range []string{"wiki-signatures-title", "wiki-signatures-title-caption"} {
		if t := core.FindByID(v, id); t != nil {
			t.Base().SetVisible(s.CanSign)
		}
	}
}

// showSigning turns the commands of the signatures on and off.
func (p *Page) showSigning() {
	p.button("wiki-sign-stop").SetVisible(p.review.stopWait != nil)
	s, v := p.review.signs, p.review.signView
	if v == nil {
		return
	}
	free := !p.review.signOld && !p.review.signing
	for _, id := range []string{"wiki-signatures-withdraw", "wiki-signatures-request"} {
		if b, ok := core.FindByID(v, id).(*inputs.Button); ok {
			b.SetEnabled(free)
		}
	}
	b, ok := core.FindByID(v, "wiki-signatures-sign").(*inputs.Button)
	if !ok {
		return
	}
	b.SetEnabled(free && s.Available && s.CanSign && p.opts.SigningProof != nil)
	tip, cannot := "", p.cannotSign(s)
	switch {
	case cannot != "":
		tip = cannot
	case !s.CanSign:
		tip = "Nothing here waits for your signature"
	case p.opts.SigningProof == nil:
		tip = "This application cannot ask you to sign in again yet"
	}
	b.SetTooltip(tip)
}

// signingNote says what a signature that is under way waits for.
func (p *Page) signingNote() string {
	if p.review.stopWait == nil {
		return "Signing…"
	}
	return "Sign in again in the window that has opened, and your signature is made. If you closed the window, press Stop waiting and sign once more."
}

// cannotSign says why the person cannot sign pages that wait for them, "" when
// nothing about them stands in the way or no page does wait.
func (p *Page) cannotSign(s wikifs.SignatureState) string {
	c := s.CannotSign
	if c == nil || len(c.Pages) == 0 {
		return ""
	}
	if c.Reason != wikifs.ReasonNoName {
		return "You cannot sign: " + c.Message + "."
	}
	names := make([]string, len(c.Pages))
	for i, pg := range c.Pages {
		names[i] = p.PageTitle(pg)
	}
	return "You cannot sign " + andList(names) + " yet: your account has no name, and a signature needs one. Ask an administrator to add your name."
}

// mySignatures are the pages of the draft the signed-in person has signed. The
// server's answer names people by address and name, not by id, so this can only
// offer to withdraw; the server takes back nobody else's.
func (p *Page) mySignatures() []string {
	name := strings.TrimSpace(p.myName())
	var out []string
	for _, pg := range p.review.signs.Pages {
		for _, s := range pg.Signed {
			if name != "" && (strings.EqualFold(s.Name, name) || strings.EqualFold(s.Email, name)) {
				out = append(out, pg.Path)
				break
			}
		}
	}
	return out
}

// sign has the person confirm the pages they are about to sign, sign in again,
// and then sends their signature: one press, one proof, one call.
func (p *Page) sign() {
	s := p.review.signs
	if !s.CanSign || p.opts.SigningProof == nil || p.review.signing || p.review.signOld {
		return
	}
	title := ""
	if in, ok := core.FindByID(p.review.signView, "wiki-signatures-title").(*inputs.TextInput); ok {
		title = strings.TrimSpace(in.Text())
	}
	if title == "" {
		p.label("wiki-sign-note", "Give your title: it is part of the signature.")
		return
	}
	var pages []wikifs.SignaturePage
	var b strings.Builder
	for _, pg := range s.Pages {
		if !pg.CanSign {
			continue
		}
		pages = append(pages, pg)
		b.WriteString("• " + p.PageTitle(pg.Path) + " (" + path.Clean(pg.Path) + ")")
		if pg.Change == "D" {
			b.WriteString(", which this draft deletes")
		}
		b.WriteString("\n")
	}
	ref := p.review.signRef
	p.askFirst(question{title: "Sign " + count(len(pages), "page") + "?",
		body: "As " + title + " you approve these pages as they are in this draft:\n" + b.String() + "\nYou are asked to sign in again to confirm that it is you.",
		ok:   "Sign", onOK: func() { p.sendSignature(ref, title, pages) }})
}

// sendSignature has the person sign in again and sends their signature with the
// proof of it. They may close the dialog meanwhile; a message then says how it ended.
func (p *Page) sendSignature(ref files.Ref, title string, pages []wikifs.SignaturePage) {
	w := p.wiki
	p.review.signTry++
	try := p.review.signTry
	p.review.signing = true
	p.review.stopWait = p.opts.SigningProof(func(proof string, err error) {
		p.post(func() {
			if p.review.signTry != try {
				return
			}
			p.review.stopWait = nil
			if err != nil || proof == "" {
				reason := "you did not sign in again"
				if err != nil {
					reason = err.Error()
				}
				p.signed(ref, false, "Nothing was signed: "+reason+".")
				return
			}
			p.label("wiki-sign-note", p.signingNote())
			p.showSigning()
			w.Sign(ref, title, pages, proof, func(r wikifs.SignResult, err error) {
				if p.review.signTry != try {
					return
				}
				switch {
				case err != nil:
					p.signed(ref, false, "Nothing was signed: "+signingRefused(err)+".")
				case r.Status != "signed":
					why := r.Status
					if len(r.Pages) > 0 && r.Pages[0].Message != "" {
						why = p.PageTitle(r.Pages[0].Path) + ": " + r.Pages[0].Message
					}
					p.signed(ref, false, "Nothing was signed. "+why)
				default:
					p.signed(ref, true, "You signed "+count(len(r.Pages), "page")+".")
				}
			})
		})
	})
	p.label("wiki-sign-note", p.signingNote())
	p.showSigning()
}

// signed says how a signature on ref ended, where the person looks.
func (p *Page) signed(ref files.Ref, ok bool, said string) {
	p.review.signing = false
	p.soonDrafts()
	open := p.dialog("wiki-sign-dialog").IsOpen()
	if !open || p.review.signRef != ref {
		say := p.opts.Notify.Error
		if ok {
			say = p.opts.Notify.Success
		}
		say("wiki-sign", said)
		said = ""
	}
	if open {
		p.loadSignatures(said)
	}
}

// stopSigning gives up waiting for the person to sign in again.
func (p *Page) stopSigning() {
	if p.review.stopWait != nil {
		p.dropSigning()
		p.signed(p.review.signRef, false, "Nothing was signed.")
	}
}

// dropSigning forgets the signature that is under way.
func (p *Page) dropSigning() {
	if p.review.stopWait != nil {
		p.review.stopWait()
	}
	p.review.signTry++
	p.review.stopWait, p.review.signing = nil, false
}

// signingRefused is why the server did not take a signature. Its words about a proof
// are not the person's.
func signingRefused(err error) string {
	var pe *wikifs.PluginError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "SIGNING_PROOF_EXPIRED":
			return "too much time went by after you signed in; sign once more"
		case "SIGNING_PROOF_INVALID", "SIGNING_PROOF_USED", "SIGNING_PROOF_FOREIGN":
			return "the server did not accept that you signed in again; sign once more"
		case "SIGNING_PROOF_UNAVAILABLE":
			return "the server could not check that you signed in again; try later"
		}
	}
	return plain(err)
}

func (p *Page) withdraw() {
	mine, ref, w := p.mySignatures(), p.review.signRef, p.wiki
	if len(mine) == 0 || p.review.signOld || p.review.signing {
		return
	}
	p.askFirst(question{title: "Withdraw your signature?", body: "It is taken back from " + count(len(mine), "page") + ". You can sign again later.", ok: "Withdraw", onOK: func() {
		left, failed := len(mine), ""
		for _, file := range mine {
			w.WithdrawSignature(ref, file, func(err error) {
				if err != nil {
					failed = "Your signature on " + p.PageTitle(file) + " was not withdrawn: " + plain(err)
				}
				if left--; left == 0 && p.wiki == w {
					p.loadSignatures(failed)
					p.soonDrafts()
				}
			})
		}
	}})
}

func (p *Page) requestSignatures() {
	ref, w := p.review.signRef, p.wiki
	if p.review.signOld || p.review.signing {
		return
	}
	p.askFirst(question{title: "Ask for signatures?", body: "Everybody who still has to sign gets an email. Changing a page afterwards ends the signatures on it.", ok: "Ask", onOK: func() {
		w.RequestSignatures(ref, func(failed []string, err error) {
			if p.wiki != w || p.review.signRef != ref {
				return
			}
			switch {
			case err != nil:
				p.loadSignatures("Signatures were not asked for: " + plain(err))
			case len(failed) > 0:
				p.loadSignatures("Asked. These people could not be emailed: " + strings.Join(failed, ", "))
			default:
				p.loadSignatures("Asked for signatures.")
			}
			p.soonDrafts()
		})
	}})
}
