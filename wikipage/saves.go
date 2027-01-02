package wikipage

import (
	"errors"
	"io/fs"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// recheck is how long a page waits for a co-editor's save to arrive the usual
// way before it is taken for somebody else's.
const recheck = 3 * time.Second

// clashPause is how often the notice about a merge looks at what is left.
const clashPause = 200 * time.Millisecond

// errClashes refuses a save while a merge has places nobody has settled: the
// other side's text is only a suggestion there, and would be dropped.
var errClashes = errors.New("settle the places changed on both sides first, with the buttons above the page")

// pageFS is the backend the document page sees: one draft of the wiki, whose
// saves this page watches.
//
// **invariant:** no save goes out for a page with unsettled clashes.
type pageFS struct {
	*wikifs.View
	p *Page
}

var (
	_ files.FS      = (*pageFS)(nil)
	_ files.Batcher = (*pageFS)(nil)
)

// listError is why the list of pages could not be read for view, for explorerFailed.
type listError struct {
	error
	view *wikifs.View
}

func (e listError) Unwrap() error { return e.error }

// ReadDir implements files.FS. The explorer lists the root as soon as it is wired;
// until the page starts that waits.
func (f *pageFS) ReadDir(p string, ref files.Ref, done func([]files.FileEntry, error)) {
	list := func() {
		f.View.ReadDir(p, ref, func(entries []files.FileEntry, err error) {
			var folder *fs.PathError // of a list that did come
			if err != nil && !errors.As(err, &folder) {
				err = listError{err, f.View}
			}
			done(entries, err)
		})
	}
	if !f.p.started {
		f.p.unlisted = append(f.p.unlisted, list)
		return
	}
	list()
}

// WriteFile implements files.FS.
func (f *pageFS) WriteFile(p string, data []byte, done func(error)) {
	f.WriteBatch([]files.BatchOp{{Kind: files.BatchWrite, Path: p, Data: data}}, func(r files.BatchResult) {
		if err := r.PathErrs[p]; err != nil {
			r.Err = err
		}
		done(r.Err)
	})
}

// WriteBatch implements files.Batcher.
func (f *pageFS) WriteBatch(ops []files.BatchOp, done func(files.BatchResult)) {
	f.WriteReviewed(ops, nil, func(r files.BatchResult, _ map[string]docpage.ReviewState, _ error) { done(r) })
}

// WriteReviewed implements docpage.ReviewStore: the pages and what changed in
// their comments and suggestions go out as one save.
func (f *pageFS) WriteReviewed(ops []files.BatchOp, reviews map[string]docpage.ReviewChange, done func(files.BatchResult, map[string]docpage.ReviewState, error)) {
	p := f.p
	blocked := map[string]error{}
	for _, op := range ops {
		if ed := p.docs.EditorAt(op.Path); ed != nil && op.Kind == files.BatchWrite && ed.UnresolvedClashes() > 0 {
			blocked[op.Path] = errClashes
		}
	}
	saving, heard := p.saving, p.live.heard
	for _, op := range ops {
		saving[op.Path]++
	}
	end := func(r files.BatchResult, saved wikifs.SaveResult) {
		for _, op := range ops {
			if saving[op.Path]--; saving[op.Path] <= 0 {
				delete(saving, op.Path)
			}
		}
		if p.view == f.View {
			r = p.saveEnded(ops, r, heard)
		}
		states := map[string]docpage.ReviewState{}
		for file, st := range saved.Reviews {
			p.meet(st.People)
			if got, err := reviewState(st, nil); err == nil {
				states[file] = got
			}
		}
		var reviewErr error
		if saved.ReviewError != "" {
			reviewErr = errors.New(saved.ReviewError)
		}
		done(r, states, reviewErr)
	}
	if len(blocked) > 0 {
		p.post(func() { end(files.BatchResult{Err: errClashes, PathErrs: blocked}, wikifs.SaveResult{}) })
		return
	}
	updates := map[string]wikifs.ReviewUpdate{}
	for file, c := range reviews {
		u, err := reviewUpdate(c)
		if err != nil {
			p.post(func() { end(files.BatchResult{Err: err}, wikifs.SaveResult{}) })
			return
		}
		updates[file] = u
	}
	f.View.WriteBatchReviewed(ops, updates, end)
}

// SaveAll saves every page with unsaved text in one change: all or none.
func (p *Page) SaveAll() {
	p.docs.SaveAll()
	p.sync()
}

// told is an error in words for the person, over the one that caused it.
type told struct {
	text  string
	cause error
}

func (t told) Error() string { return t.text }
func (t told) Unwrap() error { return t.cause }

// saveEnded turns a save's result into what the person is told, and into the
// notice of each page at fault. The typed text stays in its tabs either way. heard
// is as for expectNews.
func (p *Page) saveEnded(ops []files.BatchOp, r files.BatchResult, heard int) files.BatchResult {
	if r.Err == nil {
		for _, op := range ops {
			delete(p.problems, op.Path)
		}
		p.savedPages(heard)
		p.sync()
		return r
	}
	out := files.BatchResult{Err: told{plain(r.Err), r.Err}, PathErrs: map[string]error{}}
	for file, err := range r.PathErrs {
		out.PathErrs[file] = told{plain(err), err}
		p.problems[file] = p.saveProblem(file, err)
	}
	if len(r.PathErrs) == 0 {
		for _, op := range ops {
			if p.docs.EditorAt(op.Path) != nil {
				p.problems[op.Path] = p.saveProblem(op.Path, r.Err)
			}
		}
	}
	p.sync()
	return out
}

// plain is an error in words a reader of the wiki understands.
func plain(err error) string {
	var t told
	var stale *wikifs.StaleError
	var invalid *wikifs.InvalidError
	var pe *wikifs.PluginError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &t):
		return t.text
	case errors.Is(err, wikifs.ErrImagesNotMoved):
		return "images cannot move with a page yet, and the page shows some that lie beside it"
	case errors.Is(err, wikifs.ErrSigned):
		return "the page is signed, and its signatures are about the page where it is now"
	case errors.As(err, &stale):
		return "somebody else changed the page after you opened it"
	case errors.As(err, &invalid):
		return count(len(invalid.NewErrors), "problem") + " to fix first"
	case errors.Is(err, wikifs.ErrMoved):
		return "the draft was changed at the same moment"
	case errors.Is(err, wikifs.ErrReadOnlyStore):
		return "this wiki is kept where its pages can only be read"
	case errors.Is(err, wikifs.ErrSignedOut):
		return "nobody is signed in"
	case errors.Is(err, wikifs.ErrGuideRow):
		return "a guide has sections, not folders, and they are in its own file"
	case errors.Is(err, wikifs.ErrTooLarge):
		return "it is too large"
	case errors.Is(err, wikifs.ErrNoDraft):
		return "published pages are changed in a draft"
	case errors.Is(err, wikifs.ErrNotServed):
		return "the wiki is not running on the server, or is too old for this"
	case errors.As(err, &pe):
		if errors.Is(err, fs.ErrPermission) {
			return "the server does not allow it (" + pe.Message + ")"
		}
		return pe.Message
	}
	return err.Error()
}

// saveProblem is the notice for a page whose save was refused.
func (p *Page) saveProblem(file string, err error) *notice {
	var stale *wikifs.StaleError
	var invalid *wikifs.InvalidError
	again := noticeAction{"Save again", func() { p.docs.SavePath(file) }}
	n := &notice{severity: inputs.NoticeError}
	switch {
	case errors.Is(err, errClashes):
		return p.clashNotice(file)
	case errors.As(err, &stale):
		for _, f := range stale.Files {
			if f.Path == file {
				return p.changedNotice(file, "Not saved. ", f.BaseVersion == "", f.CurrentVersion == "")
			}
		}
		n.text = "Not saved: " + plain(err) + ". Your text is still here."
		n.actions = []noticeAction{again}
	case errors.As(err, &invalid):
		n.text = "Not saved. " + count(len(invalid.NewErrors), "problem") + " to fix first; your text is still here."
		for _, f := range invalid.NewErrors {
			text := f.Message
			if f.Path != file {
				text = p.PageTitle(f.Path) + ": " + text
			}
			n.rows = append(n.rows, noticeRow{text, func() { p.goTo(f) }})
		}
		n.actions = []noticeAction{again}
	default:
		n.text = "Not saved: " + plain(err) + ". Your text is still here."
		n.actions = []noticeAction{again}
	}
	return n
}

// goTo opens the page of a finding and puts the caret at it, when the editor
// shows the same finding.
func (p *Page) goTo(f wikifs.Finding) {
	p.openPath(f.Path, "")
	if ed := p.docs.EditorAt(f.Path); ed != nil {
		for _, d := range ed.Diagnostics {
			if d.Message == f.Message && ed.ActivateDiagnostic(d) {
				ed.AcceptFocus() // to type there
				return
			}
		}
	}
}

// changedNotice is about a page that the draft holds in another version than
// the one this text was written from.
func (p *Page) changedNotice(file, start string, wasNew, gone bool) *notice {
	n := &notice{severity: inputs.NoticeWarning}
	reload := noticeAction{"Drop my text and show theirs", func() {
		p.askFirst(question{title: "Drop your text?", body: "What you typed on “" + p.PageTitle(file) + "” and did not save is lost.",
			draft: p.ref, ok: "Drop my text", onOK: func() { p.reopen(file) }})
	}}
	switch {
	case gone:
		n.text = start + "This page was deleted in the draft while you had it open. Your text is still here."
		n.actions = []noticeAction{{"Save it as a new page", func() {
			p.view.Forget(file)
			p.docs.SavePath(file)
		}}, {"Close it without saving", func() {
			p.askFirst(question{title: "Close without saving?", body: "Your text on this page is lost.", ok: "Close",
				onOK: func() { delete(p.problems, file); p.docs.ClosePath(file) }})
		}}}
	case wasNew:
		n.text = start + "Somebody made a page at this address in the meantime. Your text is still here."
		n.actions = []noticeAction{reload}
	default:
		n.text = start + "Somebody else changed this page after you opened it. Your text is still here."
		n.actions = []noticeAction{{"Merge their changes", func() { p.merge(file) }}, reload}
		if wikifs.IsDataFile(file) { // a merge would show both sides as suggestions, which its text cannot
			n.actions[0] = noticeAction{"Save my text over theirs", func() { p.saveOver(file) }}
		}
	}
	return n
}

// reopen shows the page as the draft holds it, dropping this tab's text.
func (p *Page) reopen(file string) {
	delete(p.problems, file)
	p.docs.ClosePath(file)
	p.openPath(file, "")
}

// merge folds the draft's version of a page into the text being written: the
// base is the version that text started from. Where both sides changed the same
// place, the other side becomes a suggestion, and the page cannot be saved
// until each is settled.
func (p *Page) merge(file string) {
	view, ed := p.view, p.docs.EditorAt(file)
	base, known := view.BaseVersion(file)
	if ed == nil || !known {
		return
	}
	failed := func(err error) {
		n := p.changedNotice(file, "The changes were not merged: "+plain(err)+". ", false, errors.Is(err, fs.ErrNotExist))
		p.problems[file] = n
		p.sync()
	}
	view.PageVersion(file, base, func(baseText string, err error) {
		if p.view != view || p.docs.EditorAt(file) != ed {
			return
		}
		if err != nil {
			failed(err)
			return
		}
		view.Peek(file, func(pk wikifs.Peeked, err error) {
			if p.view != view || p.docs.EditorAt(file) != ed {
				return
			}
			if err != nil {
				failed(err)
				return
			}
			res, err := ed.ApplyIncoming(baseText, string(pk.Data), "the saved page")
			if errors.Is(err, editors.ErrClashNotShown) {
				err = errors.New("you both changed the same table or code, which cannot be shown side by side")
			}
			if err != nil {
				failed(err)
				return
			}
			pk.Adopt()
			p.docs.MarkSavedAs(file, pk.Data)
			delete(p.problems, file)
			if len(res.MetaClashes) > 0 || ed.UnresolvedClashes() > 0 {
				p.problems[file] = p.clashNotice(file)
				p.watchClashes(file, ed)
				showClash(ed)
			} else {
				p.opts.Notify.Success("merge:"+file, "Merged. Save the page to keep it.")
			}
			p.sync()
		})
	})
}

// clashAttr is the attribute glimmer's ApplyIncoming puts on both halves of a
// merge clash; its value names the clash.
const clashAttr = "suggestClash"

// clashLeaves are the runs of the first clash that is not settled, none when
// all are.
func clashLeaves(ed *editors.Editor) []string {
	first, out := "", []string(nil)
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		id, _ := l.Attr(clashAttr).(string)
		if pending, _ := l.Attr("suggest").(string); id == "" || pending == "" || l.RuneCount() == 0 || first != "" && id != first {
			continue
		}
		first = id
		out = append(out, l.NodeID())
	}
	return out
}

// clashTexts are the two sides of the first open clash, shortened.
func clashTexts(ed *editors.Editor) (mine, theirs string) {
	for _, id := range clashLeaves(ed) {
		l := editors.FindNode(ed.Doc, id)
		if kind, _ := l.Attr("suggest").(string); kind == "ins" {
			theirs += l.Text()
		} else {
			mine += l.Text()
		}
	}
	short := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return "(nothing)"
		}
		if r := []rune(s); len(r) > 160 {
			return string(r[:160]) + "…"
		}
		return s
	}
	return short(mine), short(theirs)
}

// settle decides the first open clash: theirs takes the other side's text, and
// otherwise this side's stays.
func (p *Page) settle(file string, ed *editors.Editor, theirs bool) {
	for _, id := range clashLeaves(ed) {
		l := editors.FindNode(ed.Doc, id)
		if l == nil {
			continue
		}
		r := editors.Range{Anchor: editors.Position{NodeID: id}, Focus: editors.Position{NodeID: id, Offset: l.RuneCount()}}
		if theirs {
			ed.AcceptSuggestions(r)
		} else {
			ed.RejectSuggestions(r)
		}
	}
	p.clashesChanged(file, ed)
	showClash(ed)
}

// showClash moves the caret to the first open clash.
func showClash(ed *editors.Editor) {
	if ids := clashLeaves(ed); len(ids) > 0 {
		at := editors.Position{NodeID: ids[0]}
		ed.ActivateDiagnostic(editors.Diagnostic{Source: "wiki", Range: editors.Range{Anchor: at, Focus: at}})
	}
}

// clashNotice says what is left to settle after a merge, and settles it one
// place at a time.
func (p *Page) clashNotice(file string) *notice {
	n := &notice{severity: inputs.NoticeWarning, clash: true}
	ed := p.docs.EditorAt(file)
	if ed == nil {
		return n
	}
	n.text = "You both changed " + count(ed.UnresolvedClashes(), "place") + ". The page can be saved once each is settled."
	settings := map[string]bool{}
	for _, d := range ed.Diagnostics {
		if d.Source == editors.MergeClashSource && d.MetaKey != "" {
			settings[d.MetaKey] = true
			n.rows = append(n.rows, noticeRow{p.fieldLabel(d.MetaKey) + ": " + d.Message, func() { ed.ActivateDiagnostic(d) }})
		}
	}
	if len(clashLeaves(ed)) > 0 {
		mine, theirs := clashTexts(ed)
		n.text += " Until then both texts stand there, one after the other."
		n.rows = append([]noticeRow{{"Yours: " + mine, func() { showClash(ed) }}, {"Theirs: " + theirs, func() { showClash(ed) }}}, n.rows...)
		n.actions = []noticeAction{
			{"Keep mine here", func() { p.settle(file, ed, false) }},
			{"Take theirs here", func() { p.settle(file, ed, true) }},
			{"Show the place", func() { showClash(ed) }},
		}
	} else if len(settings) > 0 {
		n.actions = []noticeAction{{"Keep my page settings", func() {
			for k := range settings {
				ed.ResolveMetaClash(k)
			}
			p.clashesChanged(file, ed)
		}}}
	}
	return n
}

// watchClashes keeps the notice up to date until every clash is settled, also
// when that happens in the text or in the page settings.
func (p *Page) watchClashes(file string, ed *editors.Editor) {
	p.after(clashPause, func() {
		if p.docs.EditorAt(file) == ed && p.clashesChanged(file, ed) {
			p.watchClashes(file, ed)
		}
	})
}

// clashesChanged shows what is left and reports whether anything is.
func (p *Page) clashesChanged(file string, ed *editors.Editor) bool {
	n := p.problems[file]
	if n == nil || !n.clash {
		return ed.UnresolvedClashes() > 0
	}
	if ed.UnresolvedClashes() == 0 {
		delete(p.problems, file)
		if ed.IsDirty() {
			p.opts.Notify.Success("merge:"+file, "Everything is settled. Save the page to keep it.")
		} else {
			p.opts.Notify.Success("merge:"+file, "Everything is settled, and the page is as it is saved.")
		}
		p.sync()
		return false
	}
	if now := p.clashNotice(file); now.text != n.text || len(now.rows) != len(n.rows) || len(now.actions) != len(n.actions) {
		p.problems[file] = now
		p.sync()
	}
	return true
}

func (p *Page) fieldLabel(key string) string {
	if p.schema != nil {
		for _, f := range p.schema.Fields {
			if f.Key == key && f.Label != "" {
				return f.Label
			}
		}
	}
	return key
}

// savedPages follows the save that was just accepted, before the tabs hear of
// it. heard is as for expectNews.
func (p *Page) savedPages(heard int) {
	r := p.wiki.LastSave()
	for file := range r.Versions {
		delete(p.heads, file)
	}
	clear(p.langs)
	if !r.Pushed {
		p.opts.Notify.Info("wiki-push", "Saved on the wiki. It has not reached the repository yet.")
	}
	p.expectNews(heard)
	p.soonDrafts()
	p.loadPages()
	if !p.live.on() {
		for _, file := range p.docs.OpenPaths() {
			if _, ours := r.Versions[file]; !ours {
				p.checkPage(file, true)
			}
		}
	}
}

// checkOpen compares open tabs with the draft: a clean one shows the new text,
// and one with unsaved text says that the page changed.
func (p *Page) checkOpen(paths []string) {
	for _, file := range paths {
		if p.docs.EditorAt(file) != nil {
			p.checkPage(file, true)
		}
	}
}

func (p *Page) checkPage(file string, wait bool) {
	view, ed := p.view, p.docs.EditorAt(file)
	if ed == nil {
		return
	}
	later := func() {
		p.after(recheck, func() {
			if p.view == view {
				p.checkPage(file, false)
			}
		})
	}
	if p.saving[file] > 0 {
		later() // our own save, whose answer is on its way
		return
	}
	view.Peek(file, func(pk wikifs.Peeked, err error) {
		if p.view != view || p.docs.EditorAt(file) != ed {
			return
		}
		base, known := view.BaseVersion(file)
		if err == nil && (pk.Version == base || ed.IsDirty() || p.docs.HoldsFile(file, pk.Data) || p.docs.CoEditors(file) > 0) {
			// The text stays, so its comments are read by themselves. Otherwise
			// they come with the new text, or an accepted suggestion would show as
			// taken back in between.
			p.docs.RefreshReview(file)
		}
		switch {
		case errors.Is(err, fs.ErrNotExist) && known:
			p.problems[file] = p.changedNotice(file, "", false, true)
		case err != nil || pk.Version == base:
			return
		case p.saving[file] > 0:
			later()
			return
		case p.docs.HoldsFile(file, pk.Data):
			// The same text by another way: a co-editor saved it, or our own save.
			pk.Adopt()
			p.docs.MarkSavedAs(file, pk.Data)
			delete(p.problems, file)
		case wait && p.docs.CoEditors(file) > 0:
			later() // their edits reach this tab by co-editing
			return
		case !ed.IsDirty():
			p.docs.Reload(file)
		default:
			p.problems[file] = p.changedNotice(file, "", false, false)
		}
		p.sync()
	})
}
