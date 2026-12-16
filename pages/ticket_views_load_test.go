package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A row showing on base while the survey is in flight upgrades to its
// plugin view when the descriptor lands: registration followed by a
// re-drive of the current selection.
func TestApplyTicketViews_UpgradesCurrentSelection(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "u", Record: map[string]any{"id": "u-1", "kind": "upgradekind", "title": "U1"}},
	}})

	page.selectTicket("u-1")
	if _, ok := core.FindByID(page, "ticket-details").(*cards.TicketDetails); ok {
		if cur := page.currentView(); cur == nil {
			t.Fatal("no current view after base selection")
		}
	}

	page.applyTicketViews([]tickets.KindDoc{{
		Kind: "upgradekind",
		View: "",
		Doc: &views.Doc{
			Root: models.NodeJSON{Type: "Container", ID: "root", Children: []models.NodeJSON{
				{Type: "Label", ID: "utitle"},
			}},
			Records: []views.DocRecord{{
				Target: "root",
				Fields: []views.DocField{{Target: "utitle", Column: "title"}},
			}},
		},
	}})

	gv, _ := core.FindByID(page, "desc-upgradekind").(*cards.GlimmerView)
	if gv == nil {
		t.Fatal("landed descriptor did not upgrade the showing view")
	}
	if cur := page.currentView(); cur != tickets.View(gv) {
		t.Errorf("current view is %T, want the descriptor", cur)
	}
	lbl, _ := core.FindByID(gv, "desc-upgradekind/utitle").(*inputs.Label)
	if lbl == nil {
		t.Fatal("upgraded view lost its title label")
	}
}

// Invalid served views never register — the host keeps base.
func TestApplyTicketViews_RejectsInvalid(t *testing.T) {
	page := newTicketsForLayout(t)
	page.applyTicketViews([]tickets.KindDoc{
		{Kind: "rejectedkind", View: "", Doc: &views.Doc{}},
	})
	if _, ok := tickets.Lookup("rejectedkind"); ok {
		t.Fatal("invalid doc registered — it must fall back to base")
	}
}
