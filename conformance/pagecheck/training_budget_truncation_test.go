package pagecheck

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/conformance"
)

// TestTrainingBudget_NoTextTruncation pins that the scan reports no clipped
// text on the Training page or its budget card, as built. The refilled route
// sentence is proven in cards.TestBudgetRouteFitsAtPageWidth.
func TestTrainingBudget_NoTextTruncation(t *testing.T) {
	for _, f := range []string{"../../cards/training_budget.glimmer.go", "../../pages/training.glimmer.go"} {
		if _, err := os.Stat(f); err != nil {
			t.Skipf("%s absent: %v", f, err)
		}
		res, err := CheckGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, fd := range res {
			if fd.Rule == conformance.RuleTextTruncation {
				t.Errorf("%s: %s", filepath.Base(f), fd.Message)
			}
		}
	}
}

// TestTrainingConsolePagesRetired: commit 2da1eed (Plan 23 step 4) deleted the
// training console pages. A resurrected page has to pass the scan again
// rather than inherit the closed bug b2d3f55d.
func TestTrainingConsolePagesRetired(t *testing.T) {
	m, _ := filepath.Glob("../../pages/training_console*.glimmer.go")
	if len(m) != 0 {
		t.Errorf("training console pages were retired in commit 2da1eed but %v exist", m)
	}
}
