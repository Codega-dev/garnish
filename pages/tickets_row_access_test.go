package pages

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// rowAccessServer answers the tickets list (three rows, all carrying
// `_access`) and the introspection the first page consults, and the
// workflowStates / workflowTransitions lookups bindData's caches make.
// A plain HTTP server is enough: bindData's watch dials the derived
// ws:// endpoint, fails and retries in the background, which does not
// affect the page's rows.
func rowAccessServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"__type": map[string]any{"fields": []map[string]any{
					{"name": "id"}, {"name": "title"}, {"name": "_access"},
				}},
			}})
		case strings.Contains(req.Query, "__schema"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"__schema": map[string]any{"queryType": map[string]any{"fields": []any{}}},
			}})
		case strings.Contains(req.Query, "workflowTransitions"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"workflowTransitions": []map[string]any{{
					"fromStateId": "s-verify", "toStateId": "s-done", "name": "Verify",
					"roles": []string{"kind:human"}, "guard": "",
					"toState":   map[string]any{"name": "verified", "description": "checked by a person"},
					"fromState": map[string]any{"name": "needs_verification", "description": "A person checks the result"},
				}},
			}})
		case strings.Contains(req.Query, "workflowStates"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"workflowStates": []map[string]any{{
					"id": "s-verify", "category": "open", "stateType": "human", "turn": "human",
					"name": "needs_verification", "ticketKind": "tasks",
				}},
			}})
		case strings.Contains(req.Query, "users"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"users": []map[string]any{{"id": "u-1", "name": "Rick", "email": "rick@example.com"}},
			}})
		case strings.Contains(req.Query, "query Page"):
			rows := []map[string]any{
				{
					"id": "t1", "kind": "tasks", "title": "One", "stateId": "s-verify",
					"state":      map[string]any{"name": "needs_verification"},
					"assigneeId": "u-1", "assignee": map[string]any{"name": "Rick"},
					"ownerUserId": "u-1", "ownerUser": map[string]any{"name": "Rick"},
					"createdAt": "2026-01-01T00:00:00Z",
					"_access": map[string]any{
						"writable": []any{"title"}, "delete": true, "moves": []any{},
					},
				},
				{
					"id": "t2", "kind": "tasks", "title": "Two", "stateId": "s-verify",
					"state":      map[string]any{"name": "needs_verification"},
					"assigneeId": "u-1", "assignee": map[string]any{"name": "Rick"},
					"ownerUserId": "u-1", "ownerUser": map[string]any{"name": "Rick"},
					"createdAt": "2026-01-01T00:00:00Z",
					"_access": map[string]any{
						"writable": []any{"assigneeId", "stateId"}, "delete": true, "moves": []any{"s-done"},
					},
				},
				{
					// stateId is writable but no move is allowed now: only
					// the empty `moves` makes State read.
					"id": "t3", "kind": "tasks", "title": "Three", "stateId": "s-verify",
					"state":      map[string]any{"name": "needs_verification"},
					"assigneeId": "u-1", "assignee": map[string]any{"name": "Rick"},
					"ownerUserId": "u-1", "ownerUser": map[string]any{"name": "Rick"},
					"createdAt": "2026-01-01T00:00:00Z",
					"_access": map[string]any{
						"writable": []any{"assigneeId", "stateId"}, "delete": true, "moves": []any{},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"tickets": rows}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestTickets_ListFollowsRowAccess: the page is built through its
// emitted bindData against a server whose rows carry `_access`, so the
// FieldAccess on each TreeNode comes from the source (step 3) and the
// dropdowns come from bindData's own CellDropdownFor. A row whose
// `writable` lacks `assigneeId` shows the Assignee cell as text; a row
// with empty `moves` shows State as text; a row with one id in `moves`
// offers exactly that move.
func TestTickets_ListFollowsRowAccess(t *testing.T) {
	srv := rowAccessServer(t)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL, APIKey: "test-token"})
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("tickets page has no Tree1")
	}
	src, ok := tree.Source().(*gqlsource.Source)
	if !ok || src == nil {
		t.Fatal("the emitted bindData installed no gqlsource.Source")
	}
	// Wake the source the way the page's own OnAppear does, and page
	// from the top: Refresh issues the first page; Update then pumps
	// the source's Poll until the rows land.
	src.Activate()
	tree.Refresh()

	// The page may be fetched more than once (Activate and Refresh both
	// ask), and each answer replaces the TreeNodes: resolve the rows by id
	// from the tree each time instead of holding nodes across a re-page.
	resolve := func() (n1, n2, n3 *inputs.TreeNode, count int) {
		byKey := map[string]*inputs.TreeNode{}
		// The tree also lists a record-less sentinel row (loading /
		// load-more); count only the ticket rows.
		for _, n := range tree.VisibleNodes() {
			if len(n.Record) > 0 {
				byKey[gqlsource.FormatRecordValue(n.Record, "id")] = n
				count++
			}
		}
		return byKey["t1"], byKey["t2"], byKey["t3"], count
	}
	pump := func() {
		tree.Update()
		page.Layout(render.Rect{W: 1400, H: 700})
	}
	// Settled: three rows, the transitions landed (t2's State is a
	// ComboBox) and the Assignee cells built.
	testwait.UntilDo(t, 5*time.Second, "three rows and their cells to settle", pump, func() bool {
		n1, n2, n3, count := resolve()
		if count != 3 || n1 == nil || n2 == nil || n3 == nil {
			return false
		}
		_, a := cellOf(tree, n2, 4).(*inputs.ComboBox)
		_, b := cellOf(tree, n2, 2).(*inputs.ComboBox)
		_, c := cellOf(tree, n1, 2).(*inputs.Label)
		return a && b && c
	})
	n1, n2, n3, _ := resolve()
	// The source filled the field access from `_access` itself: t1's
	// assignee column is read (assigneeId not in writable), t2's is write.
	if got := n1.FieldAccess["assignee.name"]; got != core.AccessRead {
		t.Errorf("t1 assignee.name access = %v, want read (assigneeId not in writable)", got)
	}
	if got := n2.FieldAccess["assignee.name"]; got != core.AccessWrite {
		t.Errorf("t2 assignee.name access = %v, want write (assigneeId in writable)", got)
	}
	if n1.Access != core.AccessWrite || n2.Access != core.AccessWrite {
		t.Errorf("row accesses = %v / %v, want write (both writable non-empty)", n1.Access, n2.Access)
	}
	if n1.NoDelete || n2.NoDelete {
		t.Errorf("NoDelete = %v / %v, want false (delete true)", n1.NoDelete, n2.NoDelete)
	}

	// The real cell: a read Assignee cell renders as a *Label showing the
	// name, not a ComboBox; the writable one renders a ComboBox.
	if lbl, ok := cellOf(tree, n1, 2).(*inputs.Label); !ok || lbl.Text != "Rick" {
		t.Errorf("t1 Assignee cell = %T (text %q), want a *Label showing \"Rick\"", cellOf(tree, n1, 2), cellText(cellOf(tree, n1, 2)))
	}
	if _, ok := cellOf(tree, n2, 2).(*inputs.ComboBox); !ok {
		t.Errorf("t2 Assignee cell = %T, want a *ComboBox", cellOf(tree, n2, 2))
	}

	// Empty `moves`: the State cell renders as text, and bindData's
	// descriptor offers nothing. The one-move row offers exactly s-done.
	if lbl, ok := cellOf(tree, n1, 4).(*inputs.Label); !ok || lbl.Text != "Needs Verification" {
		t.Errorf("t1 State cell = %T (text %q), want a *Label showing \"Needs Verification\"", cellOf(tree, n1, 4), cellText(cellOf(tree, n1, 4)))
	}
	if dd := tree.Designer.CellDropdownFor(n1, 4); dd == nil || len(dd.Options) != 0 {
		t.Errorf("t1 State dropdown = %+v, want zero options (empty moves)", dd)
	}
	// t3 has stateId writable: its empty moves alone take the options away.
	if got := n3.FieldAccess["state.name"]; got != core.AccessWrite {
		t.Errorf("t3 state.name access = %v, want write (stateId in writable)", got)
	}
	if dd := tree.Designer.CellDropdownFor(n3, 4); dd == nil || len(dd.Options) != 0 {
		t.Errorf("t3 State dropdown = %+v, want zero options (empty moves)", dd)
	}
	// ...and the rendered cell is text, not a ComboBox: the empty `moves`
	// alone (stateId is writable) make the State cell read-only.
	if lbl, ok := cellOf(tree, n3, 4).(*inputs.Label); !ok {
		t.Errorf("t3 State cell = %T (text %q), want a *Label (empty moves)", cellOf(tree, n3, 4), cellText(cellOf(tree, n3, 4)))
	} else if lbl.Text == "" {
		t.Errorf("t3 State label is empty, want the state name")
	}
	if dd := tree.Designer.CellDropdownFor(n2, 4); len(dd.Options) != 1 || dd.Options[0].Value != "s-done" {
		t.Errorf("t2 State dropdown = %+v, want exactly s-done", dd)
	}
	if _, ok := cellOf(tree, n2, 4).(*inputs.ComboBox); !ok {
		t.Errorf("t2 State cell = %T, want a *ComboBox", cellOf(tree, n2, 4))
	}
}

// cellOf returns the Tree's cached cell for (node, col), by the cell id
// the Tree gives it ("<TreeID>-cell-<node ptr>-<col>").
func cellOf(tree *inputs.Tree, node *inputs.TreeNode, col int) core.Widget {
	id := fmt.Sprintf("%s-cell-%p-%d", tree.ID(), node, col)
	for _, w := range tree.Children() {
		if w.ID() == id {
			return w
		}
	}
	return nil
}

func cellText(w core.Widget) string {
	if lbl, ok := w.(*inputs.Label); ok {
		return lbl.Text
	}
	return ""
}
