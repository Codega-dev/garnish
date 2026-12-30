package wikifs

import (
	"encoding/json"

	"github.com/ricochet2200/glimmer/files"
)

// This file is what a draft holds beside its pages: its name, who looks after it, the
// comments on it, and what it changes.

// DraftDetail is one draft with all the server says about it (wiki.draft.details).
// Paths are FS paths.
type DraftDetail struct {
	Draft
	Comments []DraftComment `json:"comments"` // oldest first
	Changes  []DraftChange  `json:"changes"`
	// ReviewPages are the pages with open comments or suggestions, nil from a
	// plugin too old to say.
	ReviewPages []PageReview   `json:"review_pages"`
	Diagnostics []FileFindings `json:"diagnostics"`
	Row         map[string]any `json:"-"` // the whole answer, for the plugin's served view
}

// DraftComment is one comment on a draft as a whole. Its text is Markdown, in which
// "[@Name](user:<id>)" mentions a person.
type DraftComment struct {
	At         string `json:"at"`
	Author     string `json:"author"`
	AuthorName string `json:"author_name"`
	Text       string `json:"text"`
}

// The kinds of DraftChange.
const (
	ChangeAdded    = "A"
	ChangeModified = "M"
	ChangeDeleted  = "D"
)

// DraftChange is one file a draft changes. View.PageVersion reads both versions: the
// draft's, "" when it deletes the file, and the one the draft started from, "" when it
// adds it. A plugin too old to say leaves both empty.
type DraftChange struct {
	Path       string `json:"path"`
	Status     string `json:"status"`
	Version    string `json:"version"`
	OldVersion string `json:"old_version"`
}

// PageReview is what is open in the review of one page of a draft.
type PageReview struct {
	Path string `json:"path"`
	ReviewCounts
}

// DraftDetail reads one draft with its comments and changes. The server checks the
// draft for it.
func (w *WikiFS) DraftDetail(ref files.Ref, done func(DraftDetail, error)) {
	ask(w, "draft.details", nil, map[string]any{"draft": string(ref)}, func(raw json.RawMessage, err error) {
		var d DraftDetail
		if err == nil {
			err = json.Unmarshal(raw, &d)
		}
		if err == nil {
			err = json.Unmarshal(raw, &d.Row)
		}
		if err != nil {
			done(DraftDetail{}, err)
			return
		}
		for i := range d.Changes {
			d.Changes[i].Path = cleanPath(d.Changes[i].Path)
		}
		for i := range d.ReviewPages {
			d.ReviewPages[i].Path = cleanPath(d.ReviewPages[i].Path)
		}
		for i := range d.Diagnostics {
			d.Diagnostics[i].Path = cleanPath(d.Diagnostics[i].Path)
		}
		done(d, nil)
	})
}

// CommentDraft adds a comment on a draft as a whole (wiki.draft.comment). See
// DraftComment for its text.
func (w *WikiFS) CommentDraft(ref files.Ref, text string, done func(error)) {
	ask(w, "draft.comment", nil, map[string]any{"draft": string(ref), "comment": text}, func(_ struct{}, err error) { done(err) })
}

// DraftComments reads the comments on a draft as a whole, oldest first
// (wiki.draft.comments).
func (w *WikiFS) DraftComments(ref files.Ref, done func([]DraftComment, error)) {
	ask(w, "draft.comments", nil, map[string]any{"draft": string(ref)}, func(got struct {
		Comments []DraftComment `json:"comments"`
	}, err error) {
		done(got.Comments, err)
	})
}

// Person is somebody with an account on the server.
type Person struct {
	ID    string `json:"id"`
	Name  string `json:"name"` // "" for an account without one
	Email string `json:"email"`
}

// People finds people by a part of their name or address, the first ones by name for
// "" (wiki.people). Only editors may ask.
func (w *WikiFS) People(query string, done func([]Person, error)) {
	ask(w, "people", nil, map[string]any{"query": query}, func(a struct {
		People []Person `json:"people"`
	}, err error) {
		done(a.People, err)
	})
}
