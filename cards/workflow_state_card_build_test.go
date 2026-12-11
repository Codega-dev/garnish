package cards

import (
	"testing"

	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
)

// TestWorkflowStateCard_DeclaresChildIDs pins the converted Build(): the
// whole tree lives in workflow_state_card.glimmer.go, so every id the
// wiring resolves must be present with the card as the single outer child
// and the five rows under the card body — for both human and computer
// states (the kind only toggles visibility, never adds or removes).
func TestWorkflowStateCard_DeclaresChildIDs(t *testing.T) {
	states := []workflowgraph.State{
		{ID: "s1", Name: "confirmed", Category: "in_progress", Kind: "human"},
		{ID: "s2", Name: "queued", Category: "todo", Kind: "plugin", Handler: "mci.bugs.fix", Executor: "opencode", Model: "m1"},
	}
	wantBody := []string{"state-header", "state-handler-row", "state-executor-row", "state-model-row", "state-level-row"}
	wantRowChildren := map[string][]string{
		"state-header":       {"state-title"},
		"state-handler-row":  {"state-handler-label", "state-handler-combo"},
		"state-executor-row": {"state-executor-label", "state-executor-combo"},
		"state-model-row":    {"state-model-label", "state-model-combo"},
		"state-level-row":    {"state-level-label", "state-level-combo"},
	}
	for _, st := range states {
		card := NewWorkflowStateCard()
		card.SetWorkflowState(st)

		if got := len(card.Children()); got != 1 {
			t.Fatalf("%s: outer children = %d, want exactly the state card", st.Kind, got)
		}
		inner := card.Card()
		if inner == nil {
			t.Fatalf("%s: state-card unresolved", st.Kind)
		}
		if card.Children()[0] != core.Widget(inner) {
			t.Errorf("%s: outer child is not the state card", st.Kind)
		}

		body := inner.Body()
		if body == nil {
			t.Fatalf("%s: state-card body is nil", st.Kind)
		}
		kids := body.Children()
		if len(kids) != len(wantBody) {
			t.Fatalf("%s: card body children = %d, want %d %v", st.Kind, len(kids), len(wantBody), wantBody)
		}
		for i, id := range wantBody {
			if kids[i].ID() != id {
				t.Errorf("%s: body child %d = %q, want %q", st.Kind, i, kids[i].ID(), id)
			}
		}
		for parentID, wantIDs := range wantRowChildren {
			parent, ok := core.FindByID(card, parentID).(core.Widget)
			if !ok || parent == nil {
				t.Errorf("%s: %q unresolved", st.Kind, parentID)
				continue
			}
			kids := parent.Children()
			if len(kids) != len(wantIDs) {
				t.Errorf("%s: %q children = %d, want %v", st.Kind, parentID, len(kids), wantIDs)
				continue
			}
			for i, id := range wantIDs {
				if kids[i].ID() != id {
					t.Errorf("%s: %q child %d = %q, want %q", st.Kind, parentID, i, kids[i].ID(), id)
				}
			}
		}
		if got := card.TitleText(); got != prettyStateName(st.Name) {
			t.Errorf("%s: title = %q, want %q", st.Kind, got, prettyStateName(st.Name))
		}
	}
}
