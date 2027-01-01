package docpage

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"example.com/garnish/app/discussion"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// ReviewStore is what a backend implements that keeps the comments and pending
// suggestions of a document apart from its text (glimmer's saved review state).
// Without it they last as long as the tab.
//
// The store merges: a change says what somebody did, and the answer is all it
// holds then. A change it does not allow answers an error that matches
// fs.ErrPermission, and nothing of it is stored.
//
// **invariant:** calls are made on the UI goroutine; done runs once, and may run
// on any goroutine.
// **invariant:** for one document the page has at most one LoadReview or
// SaveReview out at a time. A WriteReviewed may overlap it.
type ReviewStore interface {
	files.FS
	// HasReviews reports whether the documents have reviews here at all.
	HasReviews() bool
	LoadReview(path string, done func(ReviewState, error))
	SaveReview(path string, change ReviewChange, done func(ReviewState, error))
	// WriteReviewed is files.Batcher.WriteBatch with the changes to the reviews
	// of some of the files, in one save: a suggestion that is accepted is in the
	// text and gone from the review, or neither. states are the reviews after it.
	// With reviewErr the files are saved and no review is.
	WriteReviewed(ops []files.BatchOp, reviews map[string]ReviewChange, done func(r files.BatchResult, states map[string]ReviewState, reviewErr error))
}

// ReviewState is a stored review and its version, in whatever form the store
// likes.
type ReviewState struct {
	Review  editors.Review
	Version string
}

// ReviewChange is what changed since the state of version Base: threads and
// suggestions that are new or differ, each whole, and in Removed the ids that are
// gone. What it leaves out stays.
type ReviewChange struct {
	Base   string
	Review editors.Review
}

// refusedTopic is the topic of a message about a change that is undone, which
// storing the rest does not take back.
const refusedTopic = "review-refused:"

const (
	// reviewPause is how long a change to comments or suggestions waits for the
	// next one before it is stored.
	reviewPause = 600 * time.Millisecond
	// reviewRetry is the wait before a failed call is made again; it doubles up
	// to reviewRetryMax.
	reviewRetry    = time.Second
	reviewRetryMax = 30 * time.Second
)

// reviewSync is the store's side of one open markdown tab, and of one that was
// closed with something still to store.
//
// Three copies meet here: held, what the store last answered; what the editor
// has now; and each new answer. What the editor has beyond held is what this
// person did, and it is done again on every answer (editors.RebaseReview), so
// neither side's changes are lost.
//
// Suggestions are places in the text, and settling one changes the text. So they
// are stored only together with the text they belong to: while the text has
// unsaved edits a change to them waits for the save. Comments never wait.
//
// **invariant:** held and version are one answer of the store.
// **invariant:** pending is false only when the store holds everything the editor
// has, apart from suggestions that wait for the text.
type reviewSync struct {
	path    string
	ed      *editors.Editor
	src     *discussion.EditorSource
	store   ReviewStore
	held    editors.Review
	version string
	loaded  bool
	busy    bool // a LoadReview or SaveReview is out
	reread  bool // the store has changed; read it once nothing is out
	pending bool
	due     time.Time // when to look for something to store; zero for never
	loadDue time.Time // when to read again after a failure
	tries   int
	refused int   // refusals in a row
	stuck   bool  // refused for good: wait for the person to change something
	failed  error // the last call's
	// owed is a change the store did not take with a save whose text it did. It is
	// sent as it is: the text it belongs to is saved, whatever is typed since.
	owed     *ReviewChange
	owedFull editors.Review
	closed   bool
}

// reviewStore is the backend's store of reviews, nil when it keeps none.
func (p *Page) reviewStore() ReviewStore {
	if s, ok := p.fs.(ReviewStore); ok && s.HasReviews() {
		return s
	}
	return nil
}

// openReview starts the store's side of a markdown tab whose review was read
// with its text, or could not be (err).
func (p *Page) openReview(path string, ed *editors.Editor, store ReviewStore, st ReviewState, err error) {
	src := p.commentSrcs["editor-"+path+"-comments"]
	if store == nil || src == nil {
		return
	}
	r := &reviewSync{path: path, ed: ed, src: src, store: store}
	ed.ReviewApart = true
	if p.reviews == nil {
		p.reviews = map[string]*reviewSync{}
	}
	p.reviews[path] = r
	src.OnThreadsChanged = func() { p.reviewTouched(r) }
	if err != nil {
		p.reviewLoadFailed(r, err)
		return
	}
	r.loaded, r.held, r.version = true, st.Review, st.Version
	ed.LoadReview(st.Review)
	src.SetStore(ed.Comments)
	if len(st.Review.Suggestions) > 0 {
		p.reviewsChanged()
	}
}

// StoredSuggestions counts the pending suggestions the store holds for the open
// documents: items as the store counts them, and shown as the margins show them,
// where a replacement's two halves are one. ok is false while a text has settled
// one that is not saved yet: it cannot be told then what it was part of.
func (p *Page) StoredSuggestions() (items, shown int, ok bool) {
	for _, r := range p.reviews {
		stored := map[string]bool{}
		for _, s := range r.held.Suggestions {
			stored[s.ID] = true
		}
		if len(stored) == 0 {
			continue
		}
		items += len(stored)
		for _, s := range r.ed.Suggestions() {
			n := len(stored)
			for _, id := range s.IDs {
				delete(stored, id)
			}
			if len(stored) < n {
				shown++
			}
		}
		if len(stored) > 0 {
			return 0, 0, false
		}
	}
	return items, shown, true
}

// isMarkdownPath reports whether the page's own markdown editor opens file.
func (p *Page) isMarkdownPath(file string) bool {
	return strings.EqualFold(path.Ext(file), ".md") && p.Options.Openers[".md"] == nil
}

// post queues fn for the page's next frame. Safe from any goroutine.
func (p *Page) post(fn func()) {
	p.postedMu.Lock()
	p.posted = append(p.posted, fn)
	p.postedMu.Unlock()
}

// reviewTouched notes that this person changed something in the comments or
// suggestions of r.
func (p *Page) reviewTouched(r *reviewSync) {
	r.pending, r.stuck, r.refused = true, false, 0
	if r.failed == nil || r.due.IsZero() { // else the next try is set already
		r.due = p.now().Add(reviewPause)
	}
	p.reviewsChanged()
}

// suggestionsTouched is reviewTouched for an edit made here to the text of a
// tab, which may have made or settled a suggestion.
func (p *Page) suggestionsTouched(path string) {
	r := p.reviews[path]
	if r == nil || len(r.held.Suggestions) == 0 && len(r.ed.Suggestions()) == 0 {
		return
	}
	if !r.ed.IsDirty() {
		p.reviewTouched(r)
	}
}

// reviewsChanged tells the host, when what is stored or waiting has changed.
func (p *Page) reviewsChanged() {
	if p.Options.OnReviewStatus != nil {
		p.Options.OnReviewStatus()
	}
}

// pollReviews makes the calls that are due. It runs every frame.
func (p *Page) pollReviews() {
	p.postedMu.Lock()
	q := p.posted
	p.posted = nil
	p.postedMu.Unlock()
	for _, fn := range q {
		fn()
	}
	now := p.now()
	for _, r := range p.reviews {
		p.pollReview(r, now)
	}
	p.finishing = slices.DeleteFunc(p.finishing, func(r *reviewSync) bool {
		p.pollReview(r, now)
		return !r.busy && !r.pending
	})
}

func (p *Page) pollReview(r *reviewSync, now time.Time) {
	switch {
	case r.busy:
	case (r.reread || !r.loaded) && !now.Before(r.loadDue):
		p.readReview(r)
	case r.loaded && !r.due.IsZero() && !now.Before(r.due):
		p.sendReview(r)
	}
}

// mine is the review state the editor has now.
func (r *reviewSync) mine() editors.Review { return r.ed.SavePoint().Review }

// change is what there is to store now, with or without the text, and told, which
// is the editor's state as the store knows it once it has that: what is held back
// is in it as the store last had it.
//
// A suggestion somebody else has just made here by co-editing is left for them
// to store, unless the text goes too.
func (p *Page) change(r *reviewSync, mine editors.Review, withText bool) (diff, told editors.Review, any bool) {
	if !withText {
		if r.ed.IsDirty() {
			mine.Suggestions = r.held.Suggestions
		} else if p.CoEditors(r.path) > 0 {
			mine.Suggestions = slices.DeleteFunc(slices.Clone(mine.Suggestions), func(s editors.ReviewSuggestion) bool {
				return s.By != r.ed.Author && !slices.ContainsFunc(r.held.Suggestions, func(h editors.ReviewSuggestion) bool { return h.ID == s.ID })
			})
		}
	}
	if p.role() != discussion.RoleEdit {
		mine.Suggestions = r.held.Suggestions
	}
	diff, any = editors.DiffReview(r.held, mine, withText)
	return diff, mine, any
}

// sendReview stores what is new.
func (p *Page) sendReview(r *reviewSync) {
	r.due = time.Time{}
	send := ReviewChange{Base: r.version}
	var full editors.Review
	if r.owed != nil {
		send, full = *r.owed, r.owedFull
	} else {
		diff, told, any := p.change(r, r.mine(), false)
		if !any {
			r.pending, r.failed, r.tries = false, nil, 0
			p.notify.Clear(reviewTopic + r.path)
			p.reviewsChanged()
			return
		}
		send.Review, full = diff, told
	}
	r.busy = true
	r.store.SaveReview(r.path, send, func(st ReviewState, err error) {
		p.post(func() {
			r.busy = false
			if err != nil {
				p.reviewNotSaved(r, send, err)
				return
			}
			r.owed = nil
			p.adoptReview(r, full, st)
		})
	})
}

// adoptReview takes the store's answer. full is what the store was told of the
// editor's state by the call it answers (change), or for a read what was held.
func (p *Page) adoptReview(r *reviewSync, full editors.Review, st ReviewState) {
	r.failed, r.tries, r.refused, r.loaded = nil, 0, 0, true
	p.notify.Clear(reviewTopic + r.path)
	want, lost := editors.RebaseReview(full, r.mine(), st.Review)
	r.held, r.version = st.Review, st.Version
	if !r.closed {
		p.showReview(r, want)
		p.giveBack(r, lost)
	}
	_, _, r.pending = p.change(r, want, false)
	if r.pending {
		r.due = p.now().Add(reviewPause)
	}
	p.reviewsChanged()
}

// showReview brings the editor, its margin and the suggestion bar in line with
// want.
func (p *Page) showReview(r *reviewSync, want editors.Review) {
	r.ed.SyncReview(want)
	r.src.SetStore(r.ed.Comments)
	if v := p.paneOf(r.path); v != nil {
		v.suggestionsChanged()
	}
}

// paneOf is the prose tab open on file, or nil.
func (p *Page) paneOf(file string) *ProseTabPane {
	i, ok := p.openEditors[file]
	if !ok || p.editorsTabs == nil {
		return nil
	}
	v, _ := p.editorsTabs.Stack().PageAt(i).(*ProseTabPane)
	return v
}

// giveBack returns replies whose thread somebody has removed to the person who
// typed them.
func (p *Page) giveBack(r *reviewSync, lost []editors.ReviewReply) {
	for _, rp := range lost {
		if rp.Author == p.commentAuthor() {
			r.src.GiveBack(rp.Text)
			p.notify.Warning(refusedTopic+r.path, "The comment you answered was removed meanwhile. Your reply is in the comment box.")
		}
	}
}

// readReview reads the store's state and takes it in.
func (p *Page) readReview(r *reviewSync) {
	r.busy, r.reread, r.loadDue = true, false, time.Time{}
	r.store.LoadReview(r.path, func(st ReviewState, err error) {
		p.post(func() {
			r.busy = false
			switch {
			case err != nil:
				p.reviewLoadFailed(r, err)
			case r.loaded && st.Version == r.version && r.refused == 0:
				// Nothing new: this was the echo of a save made here.
			default:
				refused := r.refused
				p.adoptReview(r, r.held, st)
				r.refused = refused
			}
		})
	})
}

func (p *Page) reviewLoadFailed(r *reviewSync, err error) {
	if errors.Is(err, fs.ErrNotExist) && r.loaded {
		return // the document is gone, which the host says
	}
	r.reread, r.failed = true, err
	r.loadDue = p.now().Add(r.backoff())
	if !r.loaded {
		p.notify.Warning(reviewTopic+r.path, "The comments on "+p.tabTitle(r.path)+" could not be read: "+err.Error()+". Trying again.")
	}
	p.reviewsChanged()
}

// backoff is the wait before the next try.
func (r *reviewSync) backoff() time.Duration {
	d := reviewRetry << min(r.tries, 10)
	r.tries++
	return min(d, reviewRetryMax)
}

// reviewNotSaved follows up a change the store did not take. The editor keeps
// it.
//
// A refusal is read as news first: somebody closed or removed what this change
// was about, and done again on the new state it may be allowed. When it is
// refused again, what the person wrote is kept and everything else of it given
// up. When even that is refused, it stays here until they change it.
func (p *Page) reviewNotSaved(r *reviewSync, sent ReviewChange, err error) {
	r.failed = err
	switch {
	case !errors.Is(err, fs.ErrPermission):
		r.due = p.now().Add(r.backoff())
		p.notify.Error(reviewTopic+r.path, "Your comments on "+p.tabTitle(r.path)+" are not stored yet: "+err.Error()+". They are still here, and it is being tried again.")
	case r.refused == 0:
		r.refused++
		r.owed = nil
		r.reread = true
	case r.refused == 1:
		r.refused++
		only := onlyWritten(r.held, r.mine())
		if !r.closed {
			p.showReview(r, only)
		}
		p.notify.Error(refusedTopic+r.path, "A change to the comments on "+p.tabTitle(r.path)+" was refused and is undone: "+err.Error()+". What you wrote is still here.")
		r.due = p.now()
	default:
		r.stuck = true
		p.notify.Error(reviewTopic+r.path, "Your comments on "+p.tabTitle(r.path)+" are not stored: "+err.Error()+". They stay here until you change or delete them.")
	}
	p.reviewsChanged()
}

// onlyWritten is held with the threads, replies and suggestions of mine that it
// does not have.
func onlyWritten(held, mine editors.Review) editors.Review {
	out := editors.Review{Removed: held.Removed, Suggestions: slices.Clone(held.Suggestions)}
	for _, h := range held.Comments {
		if i := slices.IndexFunc(mine.Comments, func(t editors.ReviewThread) bool { return t.ID == h.ID }); i >= 0 {
			h.Replies = slices.Clone(h.Replies)
			for _, rp := range mine.Comments[i].Replies {
				if !slices.ContainsFunc(h.Replies, func(o editors.ReviewReply) bool { return o.ID == rp.ID }) {
					h.Replies = append(h.Replies, rp)
				}
			}
		}
		out.Comments = append(out.Comments, h)
	}
	for _, t := range mine.Comments {
		if !slices.ContainsFunc(held.Comments, func(h editors.ReviewThread) bool { return h.ID == t.ID }) {
			out.Comments = append(out.Comments, t)
		}
	}
	for _, s := range mine.Suggestions {
		if !slices.ContainsFunc(held.Suggestions, func(h editors.ReviewSuggestion) bool { return h.ID == s.ID }) {
			out.Suggestions = append(out.Suggestions, s)
		}
	}
	return out
}

// RefreshReview reads the comments and suggestions of the document open on path
// again, for a host that hears they changed. What was done here and is not stored
// yet stays, and so do the caret, unsaved text, undo and a reply being typed.
func (p *Page) RefreshReview(path string) {
	if r := p.reviews[path]; r != nil {
		r.reread = true
	}
}

// FlushReviews stores what is waiting now, for a host that is about to leave.
func (p *Page) FlushReviews() {
	for _, r := range p.unstored() {
		if !r.stuck {
			r.due, r.failed = p.now(), nil // it is being tried, and has not failed
		}
	}
	p.pollReviews()
}

// unstored are the reviews with something the store does not have.
func (p *Page) unstored() []*reviewSync {
	var out []*reviewSync
	for _, r := range p.reviews {
		if r.pending || r.owed != nil {
			out = append(out, r)
		}
	}
	for _, r := range p.finishing {
		if r.pending || r.owed != nil {
			out = append(out, r)
		}
	}
	return out
}

// ReviewStatus is how storing comments and suggestions is doing: the documents
// that have something not stored, and why the last try for one failed.
type ReviewStatus struct {
	Paths  []string
	Failed error
	Busy   bool // a call that stores something is out, or about to be made
}

// ReviewStatus reports on every document, closed ones included.
func (p *Page) ReviewStatus() ReviewStatus {
	var out ReviewStatus
	for _, r := range p.unstored() {
		out.Paths = append(out.Paths, r.path)
		if r.failed != nil {
			out.Failed = r.failed
		} else {
			out.Busy = true
		}
	}
	slices.Sort(out.Paths)
	out.Paths = slices.Compact(out.Paths)
	return out
}

// UnsentComments are the open documents beside which a comment or a reply is being written
// and not sent, for a host that is about to close them.
func (p *Page) UnsentComments() (paths []string) {
	for _, path := range p.OpenPaths() {
		if src := p.CommentSource(path); src != nil && src.Unsent() {
			paths = append(paths, path)
		}
	}
	return paths
}

// DropReviews gives up what is not stored, for a person who chose to leave it.
func (p *Page) DropReviews() {
	for _, r := range p.unstored() {
		r.pending, r.owed, r.due, r.failed = false, nil, time.Time{}, nil
		p.notify.Clear(reviewTopic + r.path)
	}
	p.reviewsChanged()
}

// closeReview ends the store's side of a closing tab. What is not stored yet
// goes out from here on.
func (p *Page) closeReview(path string) {
	r := p.reviews[path]
	if r == nil {
		return
	}
	delete(p.reviews, path)
	r.src.OnThreadsChanged = nil
	r.closed, r.reread = true, false
	if (r.pending || r.owed != nil) && r.loaded {
		if !r.stuck {
			r.due = p.now()
		}
		p.finishing = append(p.finishing, r)
		p.pollReviews()
	}
}

// reviewsToSave are the changes that go with a save of the text at each point.
func (p *Page) reviewsToSave(points map[string]editors.SavePoint) map[string]ReviewChange {
	out := map[string]ReviewChange{}
	for path, at := range points {
		r := p.reviews[path]
		if r == nil || !r.loaded || r.owed != nil {
			continue
		}
		if diff, _, any := p.change(r, at.Review, true); any {
			out[path] = ReviewChange{Base: r.version, Review: diff}
		}
	}
	return out
}

// reviewsSaved follows up a save that stored the text of points and, unless err
// says otherwise, the changes in sent.
func (p *Page) reviewsSaved(points map[string]editors.SavePoint, sent map[string]ReviewChange, states map[string]ReviewState, err error) {
	for path, change := range sent {
		r := p.reviews[path]
		if r == nil {
			continue
		}
		if err != nil {
			r.owed, r.owedFull, r.pending = &change, points[path].Review, true
			p.reviewNotSaved(r, change, err)
			continue
		}
		if st, ok := states[path]; ok {
			p.adoptReview(r, points[path].Review, st)
		} else {
			r.reread = true
		}
	}
}

// readBoth reads a document and, where the backend keeps one, its review. done
// runs once both are in, or as soon as the text cannot be read.
func (p *Page) readBoth(file string, done func(data []byte, err error, store ReviewStore, st ReviewState, reviewErr error)) {
	store := p.reviewStore()
	if store == nil || !p.isMarkdownPath(file) {
		p.fs.ReadFile(file, "", func(data []byte, err error) { done(data, err, nil, ReviewState{}, nil) })
		return
	}
	var data []byte
	var st ReviewState
	var reviewErr error
	left := 2
	one := func() {
		if left--; left == 0 {
			done(data, nil, store, st, reviewErr)
		}
	}
	p.fs.ReadFile(file, "", func(b []byte, err error) {
		if err != nil {
			left = -1
			done(nil, err, nil, ReviewState{}, nil)
			return
		}
		data = b
		one()
	})
	store.LoadReview(file, func(got ReviewState, err error) {
		p.post(func() {
			st, reviewErr = got, err
			one()
		})
	})
}

// reloadWith puts text in ed, and beside it st, the review that belongs to it,
// with what was done here and is not stored yet.
func (p *Page) reloadWith(path string, ed *editors.Editor, text string, st *ReviewState) {
	if v := p.paneOf(path); v != nil {
		v.documentChanged() // Editor.Reload tells nobody
	}
	r := p.reviews[path]
	if r == nil || r.ed != ed {
		ed.Reload(text)
		return
	}
	mine, lost := r.mine(), []editors.ReviewReply(nil)
	if st != nil {
		mine, lost = editors.RebaseReview(r.held, mine, st.Review)
		r.held, r.version, r.loaded = st.Review, st.Version, true
	}
	ed.Reload(text)
	ed.LoadReview(mine)
	r.src.SetStore(ed.Comments)
	if v := p.paneOf(path); v != nil {
		v.suggestionsChanged()
	}
	p.giveBack(r, lost)
}
