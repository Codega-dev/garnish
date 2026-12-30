package wikifs

import (
	"net/http"
	"reflect"
	"testing"

	"example.com/garnish/internal/testwait"
)

// What a draft holds beside its pages goes over the wire in the plugin's own shapes.
func TestDraftsOwnDetails(t *testing.T) {
	f, w := open(t)
	answers := map[string]any{
		"draft.details": map[string]any{"id": "d1", "name": "One", "assignee": "ann@example.com", "assignee_name": "Ann Lee", "updated": "2026-12-21T14:05:00Z",
			"comments":     []any{map[string]any{"at": "2026-12-21T10:00:00Z", "author": "u2", "author_name": "Ann Lee", "text": "Hello"}},
			"changes":      []any{map[string]any{"path": "a.md", "status": "M", "version": "v2", "old_version": "v1"}},
			"review_pages": []any{map[string]any{"path": "a.md", "comments_open": 2, "suggestions": 1}},
			"diagnostics":  []any{map[string]any{"path": "a.md", "findings": []any{map[string]any{"severity": "error", "message": "no title", "new": true}}}}},
		"people":        map[string]any{"people": []any{map[string]any{"id": "u2", "name": "Ann Lee", "email": "ann@example.com"}}},
		"draft.rename":  map[string]any{"ok": true, "name": "Two"},
		"draft.assign":  map[string]any{"ok": true},
		"draft.comment": map[string]any{"ok": true},
	}
	asked := map[string]map[string]any{}
	f.mu.Lock()
	f.answer = func(op string, req map[string]any) (int, any, bool) {
		asked[op] = req
		return http.StatusOK, answers[op], answers[op] != nil
	}
	f.mu.Unlock()
	ok := func(done *bool) func(error) {
		return func(err error) {
			if err != nil {
				t.Error(err)
			}
			*done = true
		}
	}

	var d DraftDetail
	var people []Person
	var read, found, said bool
	w.DraftDetail("d1", func(got DraftDetail, err error) { d = got; ok(&read)(err) })
	w.People("an", func(got []Person, err error) { people = got; ok(&found)(err) })
	w.CommentDraft("d1", "Done", ok(&said))
	testwait.UntilDo(t, wait, "the answers", w.Poll, func() bool { return read && found && said })

	if d.Name != "One" || d.AssigneeName != "Ann Lee" || d.Updated == "" || d.Row["name"] != "One" {
		t.Errorf("the draft: %+v", d.Draft)
	}
	if want := []DraftChange{{Path: "/a.md", Status: ChangeModified, Version: "v2", OldVersion: "v1"}}; !reflect.DeepEqual(d.Changes, want) {
		t.Errorf("changes %+v", d.Changes)
	}
	if len(d.Comments) != 1 || d.Comments[0].Text != "Hello" || d.Comments[0].AuthorName != "Ann Lee" {
		t.Errorf("comments %+v", d.Comments)
	}
	if len(d.ReviewPages) != 1 || d.ReviewPages[0].Path != "/a.md" || d.ReviewPages[0].CommentsOpen != 2 || d.ReviewPages[0].Suggestions != 1 {
		t.Errorf("reviews %+v", d.ReviewPages)
	}
	if len(d.Diagnostics) != 1 || d.Diagnostics[0].Path != "/a.md" || !d.Diagnostics[0].Findings[0].New {
		t.Errorf("diagnostics %+v", d.Diagnostics)
	}
	if len(people) != 1 || people[0].ID != "u2" {
		t.Errorf("people %+v", people)
	}
	for op, want := range map[string]map[string]any{
		"draft.comment": {"draft": "d1", "comment": "Done"},
		"people":        {"query": "an"},
	} {
		if !reflect.DeepEqual(asked[op], want) {
			t.Errorf("%s was asked %v", op, asked[op])
		}
	}
}
