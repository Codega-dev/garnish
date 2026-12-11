package pagecheck

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

// TestBug_edbea205_TrainingConsoleBudgetRetired pins that the page bug
// edbea205 was filed against stays gone: commit 2da1eed (Plan 23 step 4)
// deleted the training console and mounted the Training page in its place.
func TestBug_edbea205_TrainingConsoleBudgetRetired(t *testing.T) {
	for _, p := range []string{
		"../../pages/training_console_budget.glimmer.go",
		"../../pages/training_console_budget.go",
	} {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s should not exist (retired in 2da1eed); Stat err = %v", p, err)
		}
	}
}

// TestBug_edbea205_TrainingBudgetSuccessorNoClipping pins that the budget
// stage's successor files produce no clipping finding at the checked size.
func TestBug_edbea205_TrainingBudgetSuccessorNoClipping(t *testing.T) {
	for _, p := range []string{
		"../../cards/training_budget.glimmer.go",
		"../../pages/training.glimmer.go",
	} {
		findings, err := CheckGlimmerFile(p, DefaultPageW, DefaultPageH)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, f := range findings {
			if f.Rule == "clipping" {
				t.Errorf("%s: clipping at %dx%d: %s", p, DefaultPageW, DefaultPageH, f.Message)
			}
		}
	}
}
