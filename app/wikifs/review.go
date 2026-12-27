package wikifs

import (
	"encoding/json"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// A page's review is the comments on its text and its pending suggested edits,
// in glimmer's saved form (editors.Review), which this package passes on unread.
// Only drafts have reviews.

// ReviewState is a page's stored review. Version is "" when it has none. People are
// the names of those who wrote what is in it, by user id, "" for an account without
// a name; who is not there has no account, or could not be looked up.
type ReviewState struct {
	Version string            `json:"version"`
	Review  json.RawMessage   `json:"review"`
	People  map[string]string `json:"people"`
}

// ReviewUpdate is a change to a page's review. The plugin merges it into what is
// stored: an item it leaves out is kept, and what is gone is an id in the
// review's removed. Base is the version it was read at. MovedFrom, for an editor,
// is the page this one was until a save whose reviews were not written.
type ReviewUpdate struct {
	Base      string
	Review    json.RawMessage
	MovedFrom string
}

// ReadReview reads a page's review (wiki.review.read).
//
// **On the published pages:** ErrNoDraft.
func (v *View) ReadReview(p string, done func(ReviewState, error)) {
	if v.ref == "" {
		v.w.enqueue(func() { done(ReviewState{}, ErrNoDraft) })
		return
	}
	ask(v.w, "review.read", nil, map[string]any{"draft": string(v.ref), "path": strings.TrimPrefix(cleanPath(p), "/")}, done)
}

// SendReview changes a page's review and answers what is stored then. As an
// editor the change may be to suggestions and to other people's comments
// (wiki.review.write), and otherwise only to one's own comments
// (wiki.review.comment).
//
// **On something the person may not do:** an error matching fs.ErrPermission, and
// nothing is changed.
func (v *View) SendReview(p string, u ReviewUpdate, editor bool, done func(ReviewState, error)) {
	if v.ref == "" {
		v.w.enqueue(func() { done(ReviewState{}, ErrNoDraft) })
		return
	}
	req := map[string]any{"draft": string(v.ref), "path": strings.TrimPrefix(cleanPath(p), "/"), "review": u.Review, "review_version": u.Base}
	op := "review.comment"
	if editor {
		op = "review.write"
		if u.MovedFrom != "" {
			req["moved_from"] = strings.TrimPrefix(cleanPath(u.MovedFrom), "/")
		}
	}
	ask(v.w, op, nil, req, done)
}

// WriteBatchReviewed is WriteBatch with changes to the reviews of some of the
// pages it writes, by path, in the same save. The SaveResult is the accepted
// save's: its Reviews are what is stored then, or its ReviewError says why none
// was, and each has to be sent with SendReview.
func (v *View) WriteBatchReviewed(ops []files.BatchOp, reviews map[string]ReviewUpdate, done func(files.BatchResult, SaveResult)) {
	v.w.writeBatch(v.ref, ops, reviews, done)
}
