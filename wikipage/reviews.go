package wikipage

import (
	"encoding/json"
	"slices"
	"time"

	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// Comments on a page's text and suggested edits. The document page keeps them in
// step with the store (docpage.ReviewStore); here that store is a draft of the
// wiki. The published pages have none.

var _ docpage.ReviewStore = (*pageFS)(nil)

// HasReviews implements docpage.ReviewStore.
func (f *pageFS) HasReviews() bool { return f.Ref() != "" }

// LoadReview implements docpage.ReviewStore.
func (f *pageFS) LoadReview(p string, done func(docpage.ReviewState, error)) {
	f.ReadReview(p, func(st wikifs.ReviewState, err error) {
		f.p.meet(st.People)
		done(reviewState(st, err))
	})
}

// SaveReview implements docpage.ReviewStore. An editor's change goes through the
// handler that takes suggestions, and anybody else's through the one for
// comments.
func (f *pageFS) SaveReview(p string, c docpage.ReviewChange, done func(docpage.ReviewState, error)) {
	u, err := reviewUpdate(c)
	if err != nil {
		f.p.post(func() { done(docpage.ReviewState{}, err) })
		return
	}
	heard := f.p.live.heard
	f.SendReview(p, u, f.p.access.Edit, func(st wikifs.ReviewState, err error) {
		if err == nil {
			f.p.expectNews(heard)
			f.p.soonDrafts()
		}
		f.p.meet(st.People)
		done(reviewState(st, err))
	})
}

func reviewUpdate(c docpage.ReviewChange) (wikifs.ReviewUpdate, error) {
	raw, err := json.Marshal(c.Review)
	return wikifs.ReviewUpdate{Base: c.Base, Review: raw}, err
}

func reviewState(st wikifs.ReviewState, err error) (docpage.ReviewState, error) {
	if err != nil {
		return docpage.ReviewState{}, told{plain(err), err}
	}
	out := docpage.ReviewState{Version: st.Version}
	if len(st.Review) > 0 {
		if err := json.Unmarshal(st.Review, &out.Review); err != nil {
			return docpage.ReviewState{}, told{"they were written by a newer version of this application", err}
		}
	}
	return out, nil
}

// movedReview is a page whose comments have not followed it yet: the save that
// moved it stored the pages and none of the reviews.
type movedReview struct {
	view  *wikifs.View
	from  string
	to    string
	tries int
}

// followMoves sends the comments of moved pages after them, until each has
// arrived.
func (p *Page) followMoves(view *wikifs.View, pages map[string]string) {
	for from, to := range pages {
		if to != "" {
			m := &movedReview{view: view, from: from, to: to}
			p.moves = append(p.moves, m)
			p.followMove(m)
		}
	}
}

// moveWait is the wait before the first further try; it doubles up to
// moveWaitMax.
const (
	moveWait    = time.Second
	moveWaitMax = 30 * time.Second
)

func (p *Page) followMove(m *movedReview) {
	const topic = "wiki-review:"
	empty, _ := json.Marshal(editors.Review{}) // always encodes
	m.view.SendReview(m.to, wikifs.ReviewUpdate{Review: empty, MovedFrom: m.from}, true, func(_ wikifs.ReviewState, err error) {
		if !slices.Contains(p.moves, m) {
			return
		}
		if err != nil {
			p.opts.Notify.Warning(topic+m.to, "“"+p.PageTitle(m.to)+"” is moved, but its comments have not followed yet: "+plain(err)+". It is being tried again.")
			p.after(min(moveWait<<min(m.tries, 10), moveWaitMax), func() { p.followMove(m) })
			m.tries++
			p.sync()
			return
		}
		p.moves = slices.DeleteFunc(p.moves, func(o *movedReview) bool { return o == m })
		p.opts.Notify.Clear(topic + m.to)
		p.docs.RefreshReview(m.to)
		p.sync()
	})
}

// reviewsWaiting says in the bar that comments are not stored, "" when all are.
func (p *Page) reviewsWaiting() string {
	switch st := p.docs.ReviewStatus(); {
	case st.Failed != nil:
		return "Comments not stored yet, trying again"
	case len(st.Paths) > 0 || len(p.moves) > 0:
		return "Storing comments…"
	}
	return ""
}

// leave runs next once no comment or suggestion waits to be stored, and asks when
// they cannot be.
func (p *Page) leave(next, cancel func()) {
	if len(p.docs.ReviewStatus().Paths) == 0 {
		next()
		return
	}
	p.docs.FlushReviews()
	p.settled = func() {
		st := p.docs.ReviewStatus()
		if len(st.Paths) == 0 {
			next()
			return
		}
		names := []string{}
		for _, f := range st.Paths {
			names = append(names, p.PageTitle(f))
		}
		why := ""
		if st.Failed != nil {
			why = " (" + plain(st.Failed) + ")"
		}
		p.askFirst(question{title: "Leave without your comments?", body: "What you wrote in the comments or suggested on " + andList(names) + " could not be stored" + why + ". If you leave now, it is lost.",
			ok: "Try again", other: "Leave without them", onOK: func() { p.leave(next, cancel) },
			onOther: func() { p.docs.DropReviews(); next() }, cancel: cancel})
	}
}

// leaveUnsent runs next, after asking when a comment is being written that it would lose.
func (p *Page) leaveUnsent(next, cancel func()) {
	files := p.docs.UnsentComments()
	if len(files) == 0 {
		next()
		return
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = p.PageTitle(f)
	}
	p.askFirst(question{title: "Leave without your comment?", body: "What you are writing in the comments on " + andList(names) + " is not sent. If you leave now, it is lost.",
		ok: "Leave without it", onOK: next, cancel: cancel})
}

func andList(names []string) string {
	out := ""
	for i, n := range names {
		switch {
		case i == 0:
		case i == len(names)-1:
			out += " and "
		default:
			out += ", "
		}
		out += "“" + n + "”"
	}
	return out
}

// suggestionsOn lists the draft's pages with suggestions, for a refused publish.
func suggestionsOn(list []wikifs.SuggestionsOn) (pages []string) {
	for _, s := range list {
		pages = append(pages, s.Path)
	}
	return pages
}

// firstSuggestion opens a page of a draft at its first suggestion.
func (p *Page) firstSuggestion(ref files.Ref, page string) {
	p.opener(ref, page)()
	p.atSuggestion = page
	p.goToSuggestion()
}

// goToSuggestion finishes firstSuggestion once the page is open.
func (p *Page) goToSuggestion() {
	ed := p.docs.EditorAt(p.atSuggestion)
	if p.atSuggestion == "" || ed == nil || p.active != p.atSuggestion {
		return
	}
	p.atSuggestion = ""
	first := editors.FirstPosition(ed.Doc)
	ed.Selection = editors.Range{Anchor: first, Focus: first}
	ed.NextSuggestion(1)
}
