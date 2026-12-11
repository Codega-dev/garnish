package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestWorkflowStatesSourceBindsStepper checks the two-level binding live:
// a Stepper bound to workflow states converges membership (labels + keys),
// and a states edit reshapes the rail.
func TestWorkflowStatesSourceBindsStepper(t *testing.T) {
	src := NewWorkflowStatesSource(stepperTestStates)
	s := inputs.NewStepper("s")
	s.SetSource(src)
	if got := s.Count(); got != 3 {
		t.Fatalf("Count() = %d, want one step per state", got)
	}
	for i, want := range []string{"st-detected", "st-confirmed", "st-fixed"} {
		if got := s.StepKey(i); got != want {
			t.Errorf("step %d key = %q, want state id %q", i, got, want)
		}
	}
	if got := s.ActiveKey(); got != "st-detected" {
		t.Errorf("ActiveKey() = %q, want the first state", got)
	}
	s.SetActiveKey("st-fixed")
	src.SetStates(stepperTestStates[:2])
	if got := s.Count(); got != 2 {
		t.Fatalf("Count() after states edit = %d, want 2", got)
	}
	if got := s.ActiveKey(); got != "st-confirmed" {
		t.Errorf("ActiveKey() after removing the active state = %q, want st-confirmed (clamped)", got)
	}
}

// TestWorkflowStatesSourceBindsTabView checks the same seam on the tab
// rail: one destination tab per state, keyed by state id.
func TestWorkflowStatesSourceBindsTabView(t *testing.T) {
	src := NewWorkflowStatesSource(stepperTestStates)
	tv := inputs.NewTabView("tv")
	tv.SetSource(src)
	if got := tv.TabKey(0); got != "st-detected" {
		t.Errorf("tab 0 key = %q, want st-detected", got)
	}
	src.SetStates(stepperTestStates[1:])
	if got := tv.TabKey(0); got != "st-confirmed" {
		t.Errorf("tab 0 key after states edit = %q, want st-confirmed", got)
	}
}

// TestWorkflowStatesSourceSkipsKeylessStates checks the identity rule:
// states with no id never become steps.
func TestWorkflowStatesSourceSkipsKeylessStates(t *testing.T) {
	src := NewWorkflowStatesSource([]WorkflowState{{ID: "", Name: "Ghost"}, {ID: "st-x", Name: "X"}})
	s := inputs.NewStepper("s")
	s.SetSource(src)
	if got := s.Count(); got != 1 {
		t.Fatalf("Count() = %d, want 1 (keyless states skipped)", got)
	}
	if got := s.StepKey(0); got != "st-x" {
		t.Errorf("step 0 key = %q, want st-x", got)
	}
}
