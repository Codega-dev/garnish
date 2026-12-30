package wikifs

import "github.com/ricochet2200/glimmer/files"

// Draft is one open draft. CreatorName is what to call who made it, "" from a
// plugin too old to say; Creator is their email address or user id. Errors, Signatures and Review are nil when the
// server could not work them out, or is too old to say.
type Draft struct {
	ID          files.Ref `json:"id"`
	Name        string    `json:"name"`
	Creator     string    `json:"creator"`
	CreatorName string    `json:"creator_name"`
	// Assignee is the email address of who is to look after it, "" for nobody.
	Assignee     string           `json:"assignee"`
	AssigneeName string           `json:"assignee_name"`
	Created      string           `json:"created"`
	Updated      string           `json:"updated"`
	Pages        []string         `json:"pages"`  // changed ones, without a leading slash
	Errors       *int             `json:"errors"` // new errors that keep it from being published
	Error        string           `json:"error"`  // why it could not be read or checked
	Signatures   *SignatureCounts `json:"signatures"`
	Review       *ReviewCounts    `json:"review"`
	Schedule     *Schedule        `json:"schedule"` // nil without one
}

// SignatureCounts say how far a draft's signatures are. AnyOf is how many pages
// wait for one signature from a published page's signers.
type SignatureCounts struct {
	Needed  bool `json:"needed"`
	Waiting bool `json:"waiting"`
	People  int  `json:"people"`
	AnyOf   int  `json:"any_of"`
}

// ReviewCounts say what is open in the review of a draft's pages. Unreadable is
// how many pages' reviews could not be read.
type ReviewCounts struct {
	CommentsOpen int `json:"comments_open"`
	Suggestions  int `json:"suggestions"`
	Unreadable   int `json:"unreadable"`
}

// Drafts lists the open drafts (wiki.drafts.list).
func (w *WikiFS) Drafts(done func([]Draft, error)) {
	c := w.current()
	go func() {
		var out struct {
			Drafts []Draft `json:"drafts"`
		}
		err := w.call(c, "drafts.list", map[string]any{}, &out)
		w.enqueue(func() {
			w.mu.Lock()
			if c.epoch != w.conn.epoch {
				w.mu.Unlock()
				w.Drafts(done)
				return
			}
			if err == nil {
				w.names = map[files.Ref]string{}
				for _, d := range out.Drafts {
					w.names[d.ID] = d.Name
				}
			}
			w.mu.Unlock()
			if err != nil {
				w.errs.Publish(err)
				done(nil, err)
				return
			}
			done(out.Drafts, nil)
		})
	}()
}

// Refs implements files.Refser: trunk ("") first, then each draft's id.
func (w *WikiFS) Refs(_ string, done func([]files.Ref, error)) {
	w.Drafts(func(drafts []Draft, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		refs := []files.Ref{""}
		for _, d := range drafts {
			refs = append(refs, d.ID)
		}
		done(refs, nil)
	})
}

// RefName returns a draft's name from the last listing, "" when unknown.
func (w *WikiFS) RefName(ref files.Ref) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.names[ref]
}
