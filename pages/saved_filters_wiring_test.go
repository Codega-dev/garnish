package pages

import (
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestTickets_Tree1HasSavedFilterStore: after bindData the Tickets queue
// carries a saved-filter store backed by omni — the picker lists the
// viewer's filters for this table instead of hiding. One filter is the
// viewer's own private one; the other is another author's filter shared
// with the viewer's group, and it is the viewer's default: the Tree
// applies it on the first list, read-only, and the picker's button shows
// its name.
func TestTickets_Tree1HasSavedFilterStore(t *testing.T) {
	queryText := `{"v":1}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "users("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"users": []any{
				map[string]any{"id": "u-viewer", "name": "Vera"},
				map[string]any{"id": "u-owen", "name": "Owen"},
			}}})
		case strings.Contains(req.Query, "savedTreeFilterAccess"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"viewer": map[string]any{"id": "u-viewer"},
				"savedTreeFilterAccess": map[string]any{"groups": []any{
					map[string]any{"id": "g-team", "name": "Team", "canShare": true, "canCurate": false},
				}},
				"savedTreeFilters": []any{
					map[string]any{"id": "f1", "name": "my open bugs", "query": queryText, "ownerUserId": "u-viewer", "sharedGroupId": nil},
					map[string]any{"id": "f2", "name": "team triage", "query": queryText, "ownerUserId": "u-owen", "sharedGroupId": "g-team"},
				},
				"savedTreeFilterDefaults": []any{
					map[string]any{"id": "d1", "filterId": "f2"},
				},
			}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
		}
	}))
	t.Cleanup(srv.Close)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "test-token"})

	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("tickets page has no Tree1")
	}
	if !tree.HasSavedFilterStore() {
		t.Fatal("Tree1 has no saved-filter store after bindData")
	}
	// The store lists off the UI thread; pump the tree until both rows
	// land and the default applies, or the deadline passes.
	testwait.UntilDo(t, 10*time.Second, "both saved filters with the shared default active", tree.Update, func() bool {
		if len(tree.SavedFilters()) != 2 {
			return false
		}
		active, ok := tree.ActiveSavedFilter()
		return ok && active.Name == "team triage"
	})
	got := tree.SavedFilters()
	byName := map[string]inputs.SavedFilter{}
	for _, fl := range got {
		byName[fl.Name] = fl
	}
	mine, ok := byName["my open bugs"]
	if !ok || mine.Author != "" || mine.ReadOnly || mine.Audience != "" {
		t.Errorf("private filter = %+v, want the viewer's own, editable, private", mine)
	}
	shared, ok := byName["team triage"]
	if !ok {
		t.Fatalf("shared filter missing from %+v", got)
	}
	if shared.Author != "Owen" || !shared.ReadOnly || shared.Audience != "g-team" || shared.AudienceLabel != "Team" {
		t.Errorf("shared filter = %+v, want Owen's read-only filter shared with Team", shared)
	}
	active, ok := tree.ActiveSavedFilter()
	if !ok || active.ID != "f2" {
		t.Errorf("active = %+v, want the viewer's default (another author's shared filter)", active)
	}
	if !active.ReadOnly {
		t.Errorf("active filter %+v is not read-only", active)
	}
	// The picker's button shows the active filter's name. Drive it
	// through the page: the button is the labelled face of the picker's
	// "-btn" under the tree's filter bar.
	testwait.UntilDo(t, 10*time.Second, "the picker button to show the active filter's name", tree.Update, func() bool {
		return savedPickerButtonText(page) == "team triage"
	})
}

func activeName(tree *inputs.Tree) string {
	if active, ok := tree.ActiveSavedFilter(); ok {
		return active.Name
	}
	return "<none>"
}

// savedPickerButtonText finds the saved-filter picker's button under
// root — its id ends in "-saved-btn" and its label is the active
// filter's name — or "" while the picker has no active filter.
func savedPickerButtonText(root core.Widget) string {
	var out string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		if b, ok := w.(*inputs.Button); ok && strings.HasSuffix(b.ID(), "-saved-btn") {
			out = b.Label.Text
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
	return out
}
