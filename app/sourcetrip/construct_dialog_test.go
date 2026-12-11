package sourcetrip

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestConstruct_OpenFileDialogPopulatesListedChrome captures the designer
// document-view regression: an OpenFileDialog materialized with props built
// its listed chrome (places rows, filter options) only on Show/Populate, so
// the canvas rendered an empty shell. Construct now reseeds from config, so
// Places declared in a .glimmer.go Build show their rows without opening.
func TestConstruct_OpenFileDialogPopulatesListedChrome(t *testing.T) {
	props := map[string]interface{}{
		"Title": "Open",
		"Places": []interface{}{
			map[string]interface{}{"Label": "Project", "Path": "/demo"},
			map[string]interface{}{"Label": "Home", "Path": "/demo/home"},
		},
		"Filters": []interface{}{
			map[string]interface{}{"Label": "All files (*)"},
		},
	}
	w := Construct("*files.OpenFileDialog", "file-dialog-picker", props)
	d, ok := w.(*files.OpenFileDialog)
	if !ok {
		t.Fatalf("Construct returned %T, want *files.OpenFileDialog", w)
	}
	// Render inline like the canvas does, then look for the places rows in
	// the materialized tree: they must exist without any Show.
	d.SetDesignMode(true)
	var found []string
	var walk func(cw core.Widget)
	walk = func(cw core.Widget) {
		if tr, ok := cw.(*inputs.Tree); ok {
			for _, n := range tr.VisibleNodes() {
				found = append(found, n.Label)
			}
		}
		for _, c := range cw.Children() {
			walk(c)
		}
	}
	walk(d)
	for _, want := range []string{"Project", "Home"} {
		if !containsLabel(found, want) {
			t.Errorf("places row %q not in materialized tree (got %v)", want, found)
		}
	}
}

func containsLabel(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}
