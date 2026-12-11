package pages

import (
	"testing"

	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestWorkflowDeclaresStatePanel pins the declared side column: the state
// panel lives in workflow-state-host (hidden until a selection picks a
// state) beside the workflow-side-hint pick hint.
func TestWorkflowDeclaresStatePanel(t *testing.T) {
	w := NewWorkflow()

	side, ok := core.FindByID(w, "workflow-side").(*inputs.Container)
	if !ok || side == nil {
		t.Fatal("workflow-side missing from the page")
	}
	childIDs := func() []string {
		kids := side.Children()
		ids := make([]string, len(kids))
		for i, k := range kids {
			ids[i] = k.ID()
		}
		return ids
	}
	want := []string{"workflow-state-host", "workflow-side-hint"}
	got := childIDs()
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("workflow-side children = %v, want %v", got, want)
	}

	host, ok := core.FindByID(w, "workflow-state-host").(*inputs.Container)
	if !ok || host == nil {
		t.Fatal("workflow-state-host missing from the page")
	}
	if host.Base().IsVisible() {
		t.Error("workflow-state-host is visible before any selection")
	}
	hint, ok := core.FindByID(w, "workflow-side-hint").(*inputs.Label)
	if !ok || hint == nil {
		t.Fatal("workflow-side-hint missing from the page")
	}
	if !hint.IsVisible() {
		t.Error("workflow-side-hint is hidden before any selection")
	}
	kids := host.Children()
	if len(kids) != 1 {
		t.Fatalf("workflow-state-host children = %d, want exactly the state panel", len(kids))
	}
	panel, ok := kids[0].(*garnishcards.WorkflowStatePanel)
	if !ok {
		t.Fatalf("workflow-state-host child is %T, want *garnishcards.WorkflowStatePanel", kids[0])
	}
	if panel != w.panel {
		t.Error("workflow-state-host child is not the panel NewWorkflow wires")
	}

	w.onGraphSelection([]string{"s1"})
	if !host.Base().IsVisible() {
		t.Error("selecting a state did not show workflow-state-host")
	}
	if hint.IsVisible() {
		t.Error("selecting a state left workflow-side-hint showing")
	}
	if got := childIDs(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("workflow-side children after select = %v, want %v", got, want)
	}

	w.onGraphSelection(nil)
	if host.Base().IsVisible() {
		t.Error("clearing the selection left workflow-state-host showing")
	}
	if !hint.IsVisible() {
		t.Error("clearing the selection did not bring the hint back")
	}
	if got := childIDs(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("workflow-side children after clear = %v, want %v", got, want)
	}
}
