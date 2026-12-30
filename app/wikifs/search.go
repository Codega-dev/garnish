package wikifs

import (
	"cmp"
	"slices"
	"strings"
)

// This file is the plugin's search of the published pages for a person at a screen
// (wiki.search.*). Its paths are FS paths, as everywhere in this package.

// The ways to search.
const (
	SearchSmart = "smart" // by meaning
	SearchWord  = "word"  // whole words of the title and the text; with a "*" inside words too
	SearchTitle = "title" // a part of the title or the path
)

// SearchScope is the pages a search is about, those of the language the pages are listed
// in. The zero value is all of them.
type SearchScope struct {
	Guides   []string // the pages of these guide files
	Unlisted bool     // the pages that no guide has, with those of Guides
	Exclude  []string // pages to leave out
}

func (w *WikiFS) searchRequest(sc SearchScope, more map[string]any) map[string]any {
	_, lang := w.Languages()
	req := map[string]any{"lang": lang, "guides": serverPaths(sc.Guides), "unlisted": sc.Unlisted, "exclude": serverPaths(sc.Exclude)}
	for k, v := range more {
		req[k] = v
	}
	return req
}

func serverPaths(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = strings.TrimPrefix(cleanPath(p), "/")
	}
	return out
}

// FoundSection is a place in a page a search found. The title is empty for the text before
// the first heading, and Trail are the headings above it. Marks are where the words are in
// Excerpt, from and to in bytes.
type FoundSection struct {
	Title   string   `json:"title"`
	Trail   []string `json:"trail"`
	Anchor  string   `json:"anchor"`
	Excerpt string   `json:"excerpt"`
	Marks   [][2]int `json:"marks"`
}

// FoundPage is a page a search found. By meaning each place is one of its own, so a page
// can come more than once.
type FoundPage struct {
	Path     string         `json:"path"`
	Title    string         `json:"title"`
	Marks    [][2]int       `json:"marks"` // in Title
	Sections []FoundSection `json:"sections"`
}

// AnswerStyle says how an answer is to be written: Style, or the server's own when it is
// empty, and Instructions beside it. Split has a question that asks several things
// answered one by one.
type AnswerStyle struct {
	Style, Instructions string
	Split               bool
}

// The confidences of an answer. An answer with ConfidenceNone has no text: the pages do
// not say.
const (
	ConfidenceHigh    = "high"
	ConfidencePartial = "partial"
	ConfidenceNone    = "none"
)

// Answer is what the pages say to a question. The numbers of its parts count Sources
// from 1.
type Answer struct {
	Confidence string         `json:"confidence"`
	Text       string         `json:"text"`
	Parts      []AnswerPart   `json:"parts"`
	Sources    []AnswerSource `json:"sources"`
}

// AnswerPart is one question that was asked within the question.
type AnswerPart struct {
	Question string `json:"question"`
	Answered bool   `json:"answered"`
	Text     string `json:"text"`
	Sources  []int  `json:"sources"`
}

// AnswerSource is a place an answer could rest on, and Cited says that it does.
type AnswerSource struct {
	FoundPage
	Cited bool `json:"cited"`
}

// SearchAnswer has a model answer a question from the published pages
// (wiki.search.answer). It takes up to a minute.
func (w *WikiFS) SearchAnswer(question string, how AnswerStyle, sc SearchScope, done func(Answer, error)) {
	req := w.searchRequest(sc, map[string]any{"question": question, "style": how.Style, "instructions": how.Instructions, "split": how.Split})
	ask(w, "search.answer", nil, req, func(a Answer, err error) {
		for i := range a.Sources {
			a.Sources[i].Path = cleanPath(a.Sources[i].Path)
		}
		done(a, err)
	})
}

// SearchOptions is what the person can use of the search, with the texts and limits for
// AnswerStyle. Searching by word and title is there for everybody.
type SearchOptions struct {
	Smart                bool   `json:"smart"`
	Answers              bool   `json:"answers"`
	DefaultStyle         string `json:"default_style"`
	Rules                string `json:"rules"` // hold for every answer, whatever its style
	MaxQuestionBytes     int    `json:"max_question_bytes"`
	MaxStyleBytes        int    `json:"max_style_bytes"`
	MaxInstructionsBytes int    `json:"max_instructions_bytes"`
}

// SearchOptions asks what the person can use of the search (wiki.search.options).
func (w *WikiFS) SearchOptions(done func(SearchOptions, error)) {
	ask(w, "search.options", nil, map[string]any{}, done)
}

// Guides are the guides among the published pages as last listed, by title. None in a wiki
// without guide files, or before the first listing.
func (w *WikiFS) Guides() []Guide {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.trees[""]
	if st == nil || st.tree == nil {
		return nil
	}
	seen := map[Guide]bool{}
	for _, of := range st.tree.guides {
		for _, g := range of {
			seen[g] = true
		}
	}
	out := make([]Guide, 0, len(seen))
	for g := range seen {
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b Guide) int { return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.File, b.File)) })
	return out
}
