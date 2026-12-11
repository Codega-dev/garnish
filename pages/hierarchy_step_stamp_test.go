package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// TestHierarchyStepStampsLevelRows: the level host stamps one row card per
// level and returns to the flat state with none.
func TestHierarchyStepStampsLevelRows(t *testing.T) {
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", hierarchyTestContext(hierarchyDoc(), &committed))

	// No levels: the host is empty and the flat state shows.
	if n := len(ct.hierarchyHost.Children()); n != 0 {
		t.Fatalf("flat host children = %d, want 0", n)
	}
	flat := hierarchyVisible(t, ct, "HierarchyFlat")
	nest := hierarchyVisible(t, ct, "HierarchyNest")
	if !flat {
		t.Fatal("flat caption must be visible with no levels")
	}
	if !nest {
		t.Fatal("nest button must be visible with no levels")
	}

	// Seed + add two levels: three rows, root parent hidden.
	ct.seedHierarchyLevels()
	ct.addHierarchyLevel()
	ct.addHierarchyLevel()
	want := []string{"HierarchyLevel0", "HierarchyLevel1", "HierarchyLevel2"}
	rows := ct.hierarchyHost.Children()
	if len(rows) != len(want) {
		t.Fatalf("host children = %d, want %d", len(rows), len(want))
	}
	for i, w := range rows {
		if w.ID() != want[i] {
			t.Fatalf("host child %d = %q, want %q", i, w.ID(), want[i])
		}
	}
	if hierarchyVisible(t, ct, "HierarchyLevel0-parent") {
		t.Fatal("root level parent picker must be hidden")
	}
	for _, id := range []string{"HierarchyLevel1-parent", "HierarchyLevel2-parent"} {
		if !hierarchyVisible(t, ct, id) {
			t.Fatalf("%s must be visible", id)
		}
	}
	if hierarchyVisible(t, ct, "HierarchyFlat") || hierarchyVisible(t, ct, "HierarchyNest") {
		t.Fatal("flat caption and nest button must be hidden with levels")
	}

	// Remove one level: two rows.
	ct.removeHierarchyLevel(1)
	if n := len(ct.hierarchyHost.Children()); n != 2 {
		t.Fatalf("host children after remove = %d, want 2", n)
	}

	// Flatten: zero rows, flat state back.
	ct.flattenHierarchy()
	if n := len(ct.hierarchyHost.Children()); n != 0 {
		t.Fatalf("host children after flatten = %d, want 0", n)
	}
	if !hierarchyVisible(t, ct, "HierarchyFlat") || !hierarchyVisible(t, ct, "HierarchyNest") {
		t.Fatal("flat caption and nest button must be visible again")
	}
}

// hierarchyVisible resolves a hierarchy control by id and reports its
// visibility, failing the test when it is missing.
func hierarchyVisible(t *testing.T, ct *ConfigureData, id string) bool {
	w := core.FindByID(ct, id)
	if w == nil {
		t.Fatalf("missing hierarchy control %q", id)
	}
	return w.Base().IsVisible()
}
