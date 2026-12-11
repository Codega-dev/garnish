package pages

import (
	"fmt"
	"strings"
	"testing"
)

// TestConfigureBindingExtraStepsAreDeclared: the five rail-only step pages
// (Sections, Content, Steps, Fields, Pages) are declared in Build, resolved
// by id, and pruned from the fresh stepper; applyRail re-inserts only the
// ones the target's rail has.
func TestConfigureBindingExtraStepsAreDeclared(t *testing.T) {
	ct := NewConfigureBinding()
	if got := ct.stepper.Count(); got != 4 {
		t.Fatalf("fresh stepper has %d steps, want 4 (the designed steps)", got)
	}
	if err := logRail(t, "fresh", ct); err != nil {
		t.Fatal(err)
	}

	names := []string{StepSections, StepContent, StepSteps, StepFields, StepPages}
	for _, name := range names {
		ep, ok := ct.extraPages[name]
		if !ok || ep == nil {
			t.Fatalf("extraPages[%s] missing after NewConfigureBinding", name)
		}
		if got := ep.page.ID(); got != name+"Step" {
			t.Fatalf("extraPages[%s].page.ID() = %q, want %q", name, got, name+"Step")
		}
	}

	ct.SetTarget(TargetToolbar)
	if !ct.stepPresent(StepSections) {
		t.Fatalf("Toolbar rail is missing %s", StepSections)
	}
	if !ct.stepPresent(StepContent) {
		t.Fatalf("Toolbar rail is missing %s", StepContent)
	}
	if err := logRail(t, "toolbar", ct); err != nil {
		t.Fatal(err)
	}

	ct.SetTarget(TargetStepper)
	if !ct.stepPresent(StepSteps) {
		t.Fatalf("Stepper rail is missing %s", StepSteps)
	}
	if ct.stepPresent(StepSections) {
		t.Fatalf("Stepper rail still shows %s", StepSections)
	}
	if err := logRail(t, "stepper", ct); err != nil {
		t.Fatal(err)
	}

	ct.SetTarget(TargetRows)
	for _, name := range names {
		if ct.stepPresent(name) {
			t.Fatalf("Rows rail still shows %s", name)
		}
	}
	if err := logRail(t, "rows", ct); err != nil {
		t.Fatal(err)
	}
}

// logRail lists the labels currently on the stepper and returns an error
// string when none are present (a pruned rail).
func logRail(t *testing.T, stage string, ct *ConfigureBinding) error {
	t.Helper()
	labels := []string{}
	for i := 0; i < ct.stepper.Count(); i++ {
		labels = append(labels, ct.stepper.StepLabel(i))
	}
	t.Logf("%s rail: [%s]", stage, strings.Join(labels, " "))
	if len(labels) == 0 {
		return fmt.Errorf("%s rail has no steps", stage)
	}
	return nil
}
