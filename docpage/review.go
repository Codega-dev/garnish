package docpage

import (
	"bytes"
	"errors"

	"example.com/garnish/app/discussion"
	"github.com/ricochet2200/glimmer/editors"
)

// ReviewStore keeps the comments and suggestions on a document outside its
// text. state is opaque JSON that only the editor reads; version names one
// stored state, in whatever form the store likes.
//
// Load answers with the stored state and its version, or with no state when
// nothing is stored. Save offers state, which was edited from baseVersion, and
// answers with what is stored now and its version: the store merges in what
// others saved since baseVersion. An empty baseVersion means the editor never
// held the stored state, so the store must add to it and drop nothing.
//
// The page calls Load after a markdown file opens, and Save after a thread
// changes and after the file is saved.
//
// **invariant:** both calls are made on the UI goroutine; done runs once and
// may run on any goroutine.
// **invariant:** the page has at most one call out for a document that is open.
// Closing a tab with an unsent change adds one last Save, which may overlap it.
type ReviewStore interface {
	Load(path string, done func(state []byte, version string, err error))
	Save(path, baseVersion string, state []byte, done func(merged []byte, version string, err error))
}

// reviewCodec turns the review state of an editor (its comment threads and
// suggestion marks) into the JSON a ReviewStore keeps, and back. The two calls
// into glimmer's review API go here.
//
// apply replaces the editor's threads and marks with state. It runs on the UI
// goroutine after the collab session is attached, so it must leave the
// document as the merge log knows it.
type reviewCodec interface {
	extract(ed *editors.Editor) ([]byte, error)
	apply(ed *editors.Editor, state []byte) error
}

// errNoReviewCodec is what a page with a ReviewStore reports until glimmer can
// read and write review state. Nothing is saved then, so stored state is safe.
var errNoReviewCodec = errors.New("this version cannot read or write stored comments yet")

// noReviewCodec stands in until glimmer has a review API.
type noReviewCodec struct{}

func (noReviewCodec) extract(*editors.Editor) ([]byte, error) { return nil, errNoReviewCodec }
func (noReviewCodec) apply(*editors.Editor, []byte) error     { return errNoReviewCodec }

// reviewSync is the store's side of one open markdown tab.
//
// **invariant:** version is the version of the stored state that the editor's
// own state was edited from; it moves only when the editor holds what the
// store answered with.
type reviewSync struct {
	ed      *editors.Editor
	src     *discussion.EditorSource
	version string
	busy    bool // a Load or Save is out
	again   bool // the state changed while busy
}

// openReview starts the store's side of a markdown tab and loads its state.
func (p *Page) openReview(path string, ed *editors.Editor) {
	src := p.commentSrcs["editor-"+path+"-comments"]
	if _, markdown := ed.Flavor.(editors.MarkdownFlavor); p.Options.Reviews == nil || src == nil || !markdown {
		return
	}
	r := &reviewSync{ed: ed, src: src, busy: true}
	if p.reviews == nil {
		p.reviews = map[string]*reviewSync{}
	}
	p.reviews[path] = r
	src.OnThreadsChanged = func() { p.saveReview(path) }
	p.Options.Reviews.Load(path, func(state []byte, version string, err error) {
		ed.PostRemote(func() { p.reviewLoaded(path, r, state, version, err) })
	})
}

// reviewLoaded puts a loaded state into the editor. A thread the user opened
// while the load was out wins the race: the load is dropped and the thread is
// saved with no base version, so the store merges the two and answers with
// both.
func (p *Page) reviewLoaded(path string, r *reviewSync, state []byte, version string, err error) {
	if p.reviews[path] != r {
		return
	}
	r.busy = false
	switch {
	case err != nil:
		p.reviewError(path, "Comments were not loaded: ", err)
	case r.again:
	case len(state) == 0:
		r.version = version
	default:
		p.applyReview(path, r, state, version)
	}
	if r.again {
		r.again = false
		p.saveReview(path)
	}
}

// saveReview sends the editor's review state to the store, after the call that
// is out, if one is.
func (p *Page) saveReview(path string) {
	r := p.reviews[path]
	if r == nil {
		return
	}
	if r.busy {
		r.again = true
		return
	}
	state, err := p.codec.extract(r.ed)
	if err != nil {
		p.reviewError(path, "Comments were not saved: ", err)
		return
	}
	r.busy = true
	p.Options.Reviews.Save(path, r.version, state, func(merged []byte, version string, err error) {
		r.ed.PostRemote(func() { p.reviewSaved(path, r, state, merged, version, err) })
	})
}

// reviewSaved takes the store's answer to a save. When the state changed again
// meanwhile, the answer is not put into the editor, which would drop that
// change; the next save then keeps the old base version, so the store does not
// read the others' threads that the editor never showed as deleted.
func (p *Page) reviewSaved(path string, r *reviewSync, sent, merged []byte, version string, err error) {
	if p.reviews[path] != r {
		return
	}
	r.busy = false
	switch {
	case err != nil:
		p.reviewError(path, "Comments were not saved: ", err)
	case bytes.Equal(merged, sent):
		r.version = version
		p.notify.Clear(reviewTopic + path)
	case !r.again:
		p.applyReview(path, r, merged, version)
	}
	if r.again {
		r.again = false
		p.saveReview(path)
	}
}

// applyReview puts state into the editor and shows it in the comment margin.
func (p *Page) applyReview(path string, r *reviewSync, state []byte, version string) {
	if err := p.codec.apply(r.ed, state); err != nil {
		p.reviewError(path, "Comments are not shown: ", err)
		return
	}
	r.version = version
	r.src.SetStore(r.ed.Comments)
	p.notify.Clear(reviewTopic + path)
}

// closeReview ends the store's side of a closing tab. A change that was still
// waiting for the call before it is sent now.
func (p *Page) closeReview(path string) {
	r := p.reviews[path]
	if r == nil {
		return
	}
	delete(p.reviews, path)
	r.src.OnThreadsChanged = nil
	if !r.again {
		return
	}
	state, err := p.codec.extract(r.ed)
	if err != nil {
		p.reviewError(path, "Comments were not saved: ", err)
		return
	}
	p.Options.Reviews.Save(path, r.version, state, func(_ []byte, _ string, err error) {
		if err != nil {
			p.reviewError(path, "Comments were not saved: ", err)
		}
	})
}

// reloadKeepingReview reloads ed from src, which drops suggestion marks along
// with the old tree, and puts the review state back.
func (p *Page) reloadKeepingReview(path string, ed *editors.Editor, src string) {
	r := p.reviews[path]
	if r == nil || r.ed != ed {
		ed.Reload(src)
		return
	}
	state, err := p.codec.extract(ed)
	ed.Reload(src)
	if err == nil {
		p.applyReview(path, r, state, r.version)
	}
}

func (p *Page) reviewError(path, what string, err error) {
	p.notify.Error(reviewTopic+path, what+err.Error())
}
