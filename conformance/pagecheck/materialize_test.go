package pagecheck

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// TestMaterialize_ProjectWidgetSubtreeIsSingle pins the opaque-atom contract
// in cards.Materialize: a project widget's constructor runs the same
// Build() the document was parsed from, so the document's children must NOT
// be appended again. Before the gate, every code-built child appeared twice
// (two vm-panels, two review-cards) and every headless consumer — pagecheck
// escapes, staged ticket pictures, renders — worked on a doubled tree.
//
// Only constructor-owned IDs are asserted here: Container1/Label1 collide
// across .glimmer.go files by (tolerated) convention and are not duplication.
func TestMaterialize_ProjectWidgetSubtreeIsSingle(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	for _, tc := range []struct {
		file string
		once []string
	}{
		{"../../cards/variants.glimmer.go", []string{"vm-panel", "FieldsGrid", "StyleGrid"}},
		{"../../pages/tickets.glimmer.go", []string{"Splitter2", "Tree1"}},
	} {
		doc, err := goread.ParseLenient(tc.file, reg)
		if err != nil {
			t.Errorf("ParseLenient(%s): %v", tc.file, err)
			continue
		}
		var root core.Widget
		ok := func() (v bool) {
			defer func() {
				if recover() != nil {
					v = false
				}
			}()
			root = cards.Materialize(reg, doc)
			return root != nil
		}()
		if !ok {
			t.Errorf("Materialize(%s) failed", tc.file)
			continue
		}
		counts := map[string]int{}
		var walk func(w core.Widget)
		walk = func(w core.Widget) {
			counts[w.ID()]++
			for _, c := range w.Children() {
				walk(c)
			}
		}
		walk(root)
		for _, id := range tc.once {
			if n := counts[id]; n != 1 {
				t.Errorf("%s: %q appears %d times, want exactly once (constructor subtree duplicated)", tc.file, id, n)
			}
		}
	}
}
