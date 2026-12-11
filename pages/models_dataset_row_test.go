package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestModelsDatasetRowShowsOnlyWithDatasets: the Runs dataset row is
// declared hidden in Build() and refreshDatasetPicker shows it only while
// there is at least one dataset to pick.
func TestModelsDatasetRowShowsOnlyWithDatasets(t *testing.T) {
	r := NewModels()
	row, ok := core.FindByID(r, "models-pick-row").(*inputs.Container)
	if !ok {
		t.Fatal("models-pick-row not found")
	}
	if row.IsVisible() {
		t.Fatal("models-pick-row is visible before any dataset is known")
	}

	r.reviewSets = []string{"default"}
	r.refreshDatasetPicker()
	if !row.IsVisible() {
		t.Fatal("models-pick-row is hidden with one dataset to pick")
	}
	picker, ok := core.FindByID(r, "models-dataset-picker").(*inputs.ComboBox)
	if !ok {
		t.Fatal("models-dataset-picker not found")
	}
	if got := len(picker.Options()); got != 1 {
		t.Fatalf("models-dataset-picker has %d options, want 1", got)
	}

	r.reviewSets = nil
	r.claimSets = nil
	r.refreshDatasetPicker()
	if row.IsVisible() {
		t.Fatal("models-pick-row is visible with no dataset to pick")
	}
}
