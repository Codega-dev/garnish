package cards

import (
	"sync"
	"testing"

	"example.com/garnish/app/projectmethods"
)

// rowSourceScan is the one scan of this package's own source the test below
// reads: parsing every file is the slow part, and the result is only read. It
// starts at process start on its own goroutine, so the parse overlaps the
// tests that run before this one instead of adding to them.
type rowSourceScan struct {
	byRecv map[string][]string
	props  map[string][]string
}

var inspectorRowSourceScan = sync.OnceValue(func() rowSourceScan {
	return rowSourceScan{
		byRecv: projectmethods.ScanRowSources("."),
		props:  projectmethods.ScanPropertySources("."),
	}
})

func init() { go inspectorRowSourceScan() }

// TestInspector_RowSourcesDiscoverable is the designer-side contract: the
// configure-data dialog offers a PropertyGrid the "Function Call" sources it
// finds by scanning the open widget's package for func() inputs.PropertySource
// methods. This guards that the Inspector's five grid sources stay
// discoverable — binding ip-fields … ip-descendants through the gear keeps
// working, the same wiring variants.glimmer.go relies on — and that none of
// them is still offered as a Tree row source.
func TestInspector_RowSourcesDiscoverable(t *testing.T) {
	scan := inspectorRowSourceScan()
	found := map[string]bool{}
	for _, n := range scan.props["Inspector"] {
		found[n] = true
	}
	for _, want := range []string{"FieldsSource", "FeaturesSource", "StyleSource", "DescendantsSource", "LayoutSource"} {
		if !found[want] {
			t.Errorf("Inspector.%s not discovered as a property source; got %v", want, scan.props["Inspector"])
		}
	}
	if got := scan.byRecv["Inspector"]; len(got) != 0 {
		t.Errorf("Inspector still offers row sources %v; its grids page property sources", got)
	}
}

// TestInspector_PlaceholderPopulatesSources: a freshly constructed Inspector
// carries a design-time placeholder selection (Button/Filled), so both sources
// page non-empty rows — this is what makes the canvas preview of the file show
// content instead of empty tables.
func TestInspector_PlaceholderPopulatesSources(t *testing.T) {
	in := NewInspector()
	if got := pageProps(in.FieldsSource(), ""); len(got.Items) == 0 {
		t.Errorf("FieldsSource has no rows for the placeholder selection")
	}
	// StyleSource is opt-in now (a widget's style fields show only when its variant
	// lists them), so the placeholder Button/Filled — which opts none in — pages an
	// empty Style tree. Only FieldsSource is guaranteed non-empty for the preview.

	// After clearing the selection the sources go empty (the live no-selection state).
	in.SetSelection(nil)
	if got := pageProps(in.FieldsSource(), ""); len(got.Items) != 0 {
		t.Errorf("FieldsSource should be empty with no selection, got %d rows", len(got.Items))
	}
}
