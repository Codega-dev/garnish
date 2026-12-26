package wikifake

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/editors"
)

// ApplyReview is what a page's stored review becomes when caller sends sent,
// having last read base (nil when they did not say): the plugin's rules
// (omni plugins/wiki/internal/review, Change.Apply) for ids that are all users'
// and pages that were never deleted. refused names everything the caller may not
// do; nothing changes then.
func ApplyReview(stored, sent editors.Review, base *editors.Review, caller string, editor bool, now int64) (out editors.Review, changed bool, refused []string) {
	diff := editors.Review{Removed: map[string]int64{}}
	refuse := func(format string, args ...any) { refused = append(refused, fmt.Sprintf(format, args...)) }
	kind, owner, under := map[string]string{}, map[string]string{}, map[string]string{}
	for _, t := range stored.Comments {
		kind[t.ID], owner[t.ID] = "comment", t.Author
		for _, r := range t.Replies {
			kind[r.ID], owner[r.ID], under[r.ID] = "reply", r.Author, t.ID
		}
	}
	for _, s := range stored.Suggestions {
		kind[s.ID] = "suggestion"
	}
	gone := func(id string) bool { _, ok := stored.Removed[id]; return ok }
	drops := func(id string) bool { _, ok := sent.Removed[id]; return ok }
	free := func(id, what string) bool {
		if kind[id] != "" {
			refuse("the %s %q has the id of a stored %s", what, id, kind[id])
		}
		return kind[id] == ""
	}
	later := func(was int64) int64 { return max(now, was+1) }
	news := func(list []editors.ReviewReply, last int64) (fresh []editors.ReviewReply) {
		for _, r := range list {
			if gone(r.ID) || drops(r.ID) || !free(r.ID, "reply") {
				continue
			}
			last = later(last)
			fresh = append(fresh, editors.ReviewReply{ID: r.ID, Author: caller, At: last, Text: r.Text})
		}
		return fresh
	}

	for _, t := range sent.Comments {
		i := slices.IndexFunc(stored.Comments, func(o editors.ReviewThread) bool { return o.ID == t.ID })
		switch {
		case drops(t.ID):
		case gone(t.ID):
			for _, r := range t.Replies {
				if !gone(r.ID) && !drops(r.ID) {
					refuse("the reply %q is to the comment %q, which has been removed", r.ID, t.ID)
				}
			}
		case i < 0:
			if !free(t.ID, "comment") {
				continue
			}
			t.Author, t.At, t.Updated = caller, now, now
			t.Replies = news(t.Replies, now)
			for _, r := range t.Replies {
				t.Updated = max(t.Updated, r.At)
			}
			diff.Comments = append(diff.Comments, t)
		default:
			st := stored.Comments[i]
			read := st
			if base != nil {
				if j := slices.IndexFunc(base.Comments, func(o editors.ReviewThread) bool { return o.ID == t.ID }); j >= 0 {
					read = base.Comments[j]
				}
			}
			next := st
			next.Text, next.Open, next.Anchor = pick(read.Text, t.Text, st.Text), pick(read.Open, t.Open, st.Open), pick(read.Anchor, t.Anchor, st.Anchor)
			if next.Text != st.Text && st.Author != caller {
				refuse("only its author may change the text of the comment %q", st.ID)
			}
			if next.Open != st.Open && st.Author != caller && !editor {
				refuse("only its author or an editor may close or reopen the comment %q", st.ID)
			}
			if next.Anchor != st.Anchor && st.Author != caller && !editor {
				refuse("only its author or an editor may move the comment %q", st.ID)
			}
			next.Replies = nil
			last := st.At
			for _, r := range st.Replies {
				last = max(last, r.At)
			}
			var fresh []editors.ReviewReply
			for _, r := range t.Replies {
				k := slices.IndexFunc(st.Replies, func(o editors.ReviewReply) bool { return o.ID == r.ID })
				if k < 0 {
					fresh = append(fresh, r)
					continue
				}
				if drops(r.ID) {
					continue
				}
				have, was := st.Replies[k], st.Replies[k].Text
				if j := slices.IndexFunc(read.Replies, func(o editors.ReviewReply) bool { return o.ID == r.ID }); j >= 0 {
					was = read.Replies[j].Text
				}
				text := pick(was, r.Text, have.Text)
				if text == have.Text {
					continue
				}
				if have.Author != caller {
					refuse("only its author may change the text of the reply %q", r.ID)
					continue
				}
				have.Text, have.At = text, later(have.At)
				last = max(last, have.At)
				next.Replies = append(next.Replies, have)
			}
			next.Replies = append(next.Replies, news(fresh, last)...)
			if next.Text != st.Text || next.Open != st.Open || next.Anchor != st.Anchor || len(next.Replies) > 0 {
				next.Updated = later(st.Updated)
				for _, r := range next.Replies {
					next.Updated = max(next.Updated, r.At)
				}
				diff.Comments = append(diff.Comments, next)
			}
		}
	}

	for _, s := range sent.Suggestions {
		if drops(s.ID) || gone(s.ID) {
			continue
		}
		i := slices.IndexFunc(stored.Suggestions, func(o editors.ReviewSuggestion) bool { return o.ID == s.ID })
		if i < 0 {
			if !free(s.ID, "suggestion") {
				continue
			}
			if !editor {
				refuse("only an editor may add the suggestion %q", s.ID)
				continue
			}
			if s.By == "" {
				s.By = caller
			}
			s.At, s.Updated = now, now
			diff.Suggestions = append(diff.Suggestions, s)
			continue
		}
		st := stored.Suggestions[i]
		read := st
		if base != nil {
			if j := slices.IndexFunc(base.Suggestions, func(o editors.ReviewSuggestion) bool { return o.ID == s.ID }); j >= 0 {
				read = base.Suggestions[j]
			}
		}
		next := st
		if does(s) != does(read) {
			next.Kind, next.Text, next.Runs, next.Order, next.New = s.Kind, s.Text, s.Runs, s.Order, s.New
		}
		next.Anchor = pick(read.Anchor, s.Anchor, st.Anchor)
		if does(next) == does(st) && next.Anchor == st.Anchor {
			continue
		}
		if !editor {
			refuse("only an editor may change the suggestion %q", s.ID)
			continue
		}
		next.Updated = later(st.Updated)
		diff.Suggestions = append(diff.Suggestions, next)
	}

	lost := map[string]bool{} // threads that lose a reply
	for _, id := range slices.Sorted(maps.Keys(sent.Removed)) {
		switch {
		case gone(id):
		case kind[id] == "":
			if editor {
				diff.Removed[id] = now
			}
		case kind[id] == "suggestion" && !editor:
			refuse("only an editor may remove the suggestion %q", id)
		case kind[id] != "suggestion" && !editor && owner[id] != caller:
			refuse("only its author or an editor may remove the %s %q", kind[id], id)
		default:
			diff.Removed[id] = now
			for r, t := range under {
				if t == id && !gone(r) {
					diff.Removed[r] = now
				}
			}
			if kind[id] == "reply" {
				lost[under[id]] = true
			}
		}
	}
	for _, t := range stored.Comments {
		_, dead := diff.Removed[t.ID]
		if lost[t.ID] && !dead && !slices.ContainsFunc(diff.Comments, func(d editors.ReviewThread) bool { return d.ID == t.ID }) {
			t.Updated, t.Replies = later(t.Updated), nil
			diff.Comments = append(diff.Comments, t)
		}
	}
	if len(refused) > 0 || len(diff.Comments)+len(diff.Suggestions)+len(diff.Removed) == 0 {
		return stored, false, refused
	}
	return editors.MergeReview(stored, diff), true, nil
}

func pick[T comparable](read, sent, stored T) T {
	if sent == read {
		return stored
	}
	return sent
}

// does is what a suggestion does, without where, by whom and when.
func does(s editors.ReviewSuggestion) string {
	raw, _ := json.Marshal(editors.ReviewSuggestion{Kind: s.Kind, Text: s.Text, Runs: s.Runs, Order: s.Order, New: s.New})
	return string(raw)
}

// reviewWrite is one page's part of a request that changes reviews.
type reviewWrite struct {
	page, from string
	sent, base *editors.Review
}

// reviewOf reads the review fields of a request or of a file of save_many.
func (s *Server) reviewOf(page string, m map[string]any) (reviewWrite, any) {
	w := reviewWrite{page: page, from: str(m, "moved_from")}
	if m["review"] != nil {
		raw, _ := json.Marshal(m["review"])
		var r editors.Review
		if err := json.Unmarshal(raw, &r); err != nil {
			return w, refusal{"UNSUPPORTED", "wiki: review of " + page + ": " + err.Error()}
		}
		for _, t := range r.Comments {
			if t.ID == "" || strings.TrimSpace(t.Text) == "" {
				return w, refusal{"", "wiki: review of " + page + ": a comment has no text"}
			}
		}
		w.sent = &r
	}
	if v := str(m, "review_version"); v != "" {
		raw, ok := s.blobs[v]
		var r editors.Review
		if !ok || json.Unmarshal([]byte(raw), &r) != nil {
			return w, refusal{"", "wiki: review of " + page + ": read review_version " + v}
		}
		w.base = &r
	}
	return w, nil
}

// reviewAnswer is a page's stored review as the handlers answer it.
func (s *Server) reviewAnswer(draft, page string) map[string]any {
	raw := s.Reviews[draft][page]
	if raw == "" {
		return map[string]any{"version": "", "review": json.RawMessage(`{"v":1,"comments":[],"suggestions":[],"removed":{}}`)}
	}
	s.blobs[Version(raw)] = raw
	out := map[string]any{"version": Version(raw), "review": json.RawMessage(raw)}
	if people := s.peopleIn(raw); len(people) > 0 && !s.NoNames {
		out["people"] = people
	}
	return out
}

var userID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// peopleIn names who wrote what is in a review, as the plugin does: "" for an
// account without a name, and nothing for an id that is nobody's.
func (s *Server) peopleIn(raw string) map[string]string {
	var r editors.Review
	_ = json.Unmarshal([]byte(raw), &r) // written here
	ids := []string{}
	for _, t := range r.Comments {
		ids = append(ids, t.Author)
		for _, a := range t.Replies {
			ids = append(ids, a.Author)
		}
	}
	for _, g := range r.Suggestions {
		ids = append(ids, g.By)
	}
	out := map[string]string{}
	for _, id := range ids {
		if name, known := s.Names[id]; known && userID.MatchString(id) {
			out[id] = name
		}
	}
	return out
}

// applyReviews carries out the review writes of one request, all or none, and
// reports whether any review changed.
func (s *Server) applyReviews(draft string, list []reviewWrite, caller string, editor bool) (changed bool, no any) {
	next := maps.Clone(s.Reviews[draft])
	if next == nil {
		next = map[string]string{}
	}
	for _, w := range list {
		var stored editors.Review
		if raw := next[w.page]; raw != "" {
			_ = json.Unmarshal([]byte(raw), &stored) // written here
		}
		moved := false
		if raw := next[w.from]; w.from != "" && raw != "" {
			var from editors.Review
			_ = json.Unmarshal([]byte(raw), &from)
			stored, moved = editors.MergeReview(stored, from), true
			delete(next, w.from)
		}
		did := false
		if w.sent != nil {
			s.Now++
			var refused []string
			if stored, did, refused = ApplyReview(stored, *w.sent, w.base, caller, editor, s.Now); len(refused) > 0 {
				return false, refusal{"NOT_ALLOWED", "wiki: review of " + w.page + " refused: " + strings.Join(refused, "; ") + "; nothing was saved"}
			}
		}
		if did || moved {
			raw, _ := json.Marshal(stored)
			next[w.page] = string(raw)
			changed = true
		}
	}
	s.Reviews[draft] = next
	return changed, nil
}

// review answers wiki.review.read, .comment and .write.
func (s *Server) review(op, draft, page string, req map[string]any, caller string) (any, func()) {
	if draft == "" {
		return refusal{"", "wiki: draft is required: the published pages have no reviews"}, nil
	}
	if _, ok := s.Pages[draft][page]; !ok && s.Reviews[draft][page] == "" {
		return refusal{"NOT_FOUND", "wiki: page not found in draft " + draft + ": " + page}, nil
	}
	if op == "read" {
		return s.reviewAnswer(draft, page), nil
	}
	edit, _ := s.Access["edit"].(bool)
	if op == "write" && !edit {
		return refusal{"NOT_ALLOWED", "you may not invoke wiki.review.write"}, nil
	}
	w, no := s.reviewOf(page, req)
	if no != nil {
		return no, nil
	}
	if w.sent == nil {
		return refusal{"", "wiki: review is required"}, nil
	}
	if _, there := s.Pages[draft][w.from]; w.from != "" && (there || op != "write") {
		return refusal{"NOT_ALLOWED", "wiki: " + w.from + " was not moved"}, nil
	}
	changed, no := s.applyReviews(draft, []reviewWrite{w}, caller, op == "write")
	if no != nil {
		return no, nil
	}
	out := s.reviewAnswer(draft, page)
	if !changed {
		return out, nil
	}
	return out, func() { s.announce(draft, page) }
}

// Review is a page's stored review.
func (s *Server) Review(draft, page string) editors.Review {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r editors.Review
	if raw := s.Reviews[draft][page]; raw != "" {
		_ = json.Unmarshal([]byte(raw), &r) // written here
	}
	return r
}

// PutReview changes a page's review as the editor by would, and announces it.
func (s *Server) PutReview(draft, page, by string, sent editors.Review) {
	s.mu.Lock()
	changed, no := s.applyReviews(draft, []reviewWrite{{page: page, sent: &sent}}, by, true)
	s.mu.Unlock()
	if no != nil {
		panic(fmt.Sprint(no))
	}
	if changed {
		s.announce(draft, page)
	}
}

// pending lists the pages of a draft with suggestions, as an unresolved publish
// does, with the totals of its row.
func (s *Server) pending(draft string) (list []any, comments, suggestions int) {
	for _, page := range slices.Sorted(maps.Keys(s.Reviews[draft])) {
		var r editors.Review
		_ = json.Unmarshal([]byte(s.Reviews[draft][page]), &r) // written here
		for _, t := range r.Comments {
			if t.Open {
				comments++
			}
		}
		if n := len(r.Suggestions); n > 0 {
			suggestions += n
			list = append(list, map[string]any{"path": page, "count": n})
		}
	}
	return list, comments, suggestions
}
