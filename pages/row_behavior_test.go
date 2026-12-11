package pages

import (
	"testing"

	appcatalog "example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// rowBehaviorWizard builds a rows wizard whose host supplies a Row behaviour
// factory, the way the designer shell does.
func rowBehaviorWizard(t *testing.T, kind bindKind, factory func(*models.Document, string) *cards.SignalConnector) (*ConfigureData, *models.Document) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"}}}
	committed := 0
	cx := testBindingContext(doc, "grid", kind, &committed)
	if factory != nil {
		cx.rowBehavior = func(targetID string) *cards.SignalConnector { return factory(doc, targetID) }
	}
	ct := NewConfigureData()
	ct.Configure("grid", cx)
	return ct, doc
}

// clickStepButton fires the wizard's navigation button with the given id.
func clickStepButton(t *testing.T, ct *ConfigureData, id string) {
	t.Helper()
	btn, ok := core.FindByID(ct, id).(*inputs.Button)
	if !ok {
		t.Fatalf("no button %q in the wizard", id)
	}
	btn.TriggerClick()
}

// behaviorStepIndex returns the index of the wizard's Actions step, or -1
// when Configure pruned it.
func behaviorStepIndex(ct *ConfigureData) int {
	for i := 0; i < ct.stepper.Count(); i++ {
		if ct.stepper.StepLabel(i) == "Actions" {
			return i
		}
	}
	return -1
}

// A rows wizard with a factory embeds the connector — the actual Connect-tab
// widget, so the wizard step and the Connect tab cannot drift.
func TestRowBehavior_EmbedsTheConnector(t *testing.T) {
	var built *cards.SignalConnector
	ct, _ := rowBehaviorWizard(t, bindRows, func(doc *models.Document, targetID string) *cards.SignalConnector {
		if targetID != "grid" {
			t.Errorf("factory called for %q, want grid", targetID)
		}
		built = cards.NewSignalConnector("rb", appcatalog.New(), doc)
		built.SetSignalFilter([]string{"RowClicked", "Activated", "RowAction"})
		built.SetSource("grid", "Tree")
		return built
	})

	if got := behaviorStepIndex(ct); got != stepActions {
		t.Fatalf("Actions step at %d, want %d (between Bind and Preview)", got, stepActions)
	}
	if core.FindByID(ct, "RowBehaviorHost") == nil {
		t.Fatal("Actions step has no connector host")
	}
	if built == nil {
		t.Fatal("factory never called")
	}
	if core.FindByID(ct, "rb") == nil {
		t.Error("built connector not attached under the wizard")
	}
}

// No factory (a test host, a fence block) or a non-rows kind (an options
// combo has no rows to click) drops the whole step rather than walking the
// user into a dead one.
func TestRowBehavior_DroppedWithoutFactoryOrRows(t *testing.T) {
	ct, _ := relationWizard(t) // no rowBehavior in its context
	if got := behaviorStepIndex(ct); got >= 0 {
		t.Errorf("Actions step present at %d with no factory", got)
	}
	if core.FindByID(ct, "RowBehaviorHost") != nil {
		t.Error("connector host still attached after the step was dropped")
	}

	ct2, _ := rowBehaviorWizard(t, bindOptions, func(*models.Document, string) *cards.SignalConnector {
		t.Error("factory must not be called for a non-rows kind")
		return nil
	})
	if got := behaviorStepIndex(ct2); got >= 0 {
		t.Errorf("Actions step present at %d for an options-kind wizard", got)
	}
}

// The Actions step is its own stop on the rail, not a tail section of the
// Bind step: Continue walks Filter → Bind → Actions → Preview.
func TestRowBehavior_IsItsOwnStep(t *testing.T) {
	ct, _ := rowBehaviorWizard(t, bindRows, func(doc *models.Document, targetID string) *cards.SignalConnector {
		return cards.NewSignalConnector("rb", appcatalog.New(), doc)
	})
	want := []string{"Source", "Filter", "Bind", "Actions"}
	if got := ct.stepper.Count(); got != len(want) {
		t.Fatalf("step count = %d, want %d", got, len(want))
	}
	for i, label := range want {
		if got := ct.stepper.StepLabel(i); got != label {
			t.Errorf("step %d = %q, want %q", i, got, label)
		}
	}
	// The connector lives under the Actions step's content, not the Bind one.
	if core.FindByID(core.FindByID(ct, "ColumnsStep"), "RowBehaviorHost") != nil {
		t.Error("connector host still hangs off the Bind step")
	}
	if core.FindByID(core.FindByID(ct, "BehaviorStep"), "RowBehaviorHost") == nil {
		t.Error("connector host is not under the Actions step")
	}

	ct.stepper.SetActiveStep(stepBind)
	clickStepButton(t, ct, "ColumnsNext")
	if got := ct.stepper.ActiveStep(); got != stepActions {
		t.Errorf("Bind Continue landed on %d, want the Actions step", got)
	}
	// Actions is terminal now that Preview is gone: no Continue, only Done.
	if _, ok := core.FindByID(ct, "BehaviorNext").(*inputs.Button); ok {
		t.Error("Actions step must not offer Continue past the terminal step")
	}
	ct.stepper.SetActiveStep(stepActions)
	clickStepButton(t, ct, "BehaviorBack")
	if got := ct.stepper.ActiveStep(); got != stepBind {
		t.Errorf("Actions Back landed on %d, want the Bind step", got)
	}
}
