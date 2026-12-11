package views

import (
	"os"
	"testing"

	"example.com/garnish/app/catalog"
)

// The worked example in omni's saved-views guide is this file, quoted byte for
// byte. It must parse with no reasons against the registry a saved view mounts
// under (no staging slots), carrying its list and its refresh wire.
func TestSavedViewExample_Parses(t *testing.T) {
	src, err := os.ReadFile("testdata/saved_view_example.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	doc, reasons := DocFromGoSource("saved_view.glimmer.go", src, catalog.New())
	if len(reasons) != 0 {
		t.Fatalf("reasons = %v", reasons)
	}
	if len(doc.Datasets) != 1 || doc.Datasets[0].Table != "acme_Notes" {
		t.Errorf("datasets = %+v", doc.Datasets)
	}
	if len(doc.Wires) != 1 || doc.Wires[0].Command != "refresh" {
		t.Errorf("wires = %+v", doc.Wires)
	}
}
