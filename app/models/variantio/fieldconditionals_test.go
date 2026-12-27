package variantio

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// Emit then Parse must reproduce FieldConditionals, and re-emitting the
// parse must be byte-stable.
func TestVariantioConditionalsRoundTrip(t *testing.T) {
	in := []catalog.Variant{
		{
			Base: "Tree",
			Name: "Strata",
			FieldConditionals: map[string][]catalog.Conditional{
				"fill": {
					{When: predicate.Node{Op: predicate.OpEq, Val: "overdue"}.Canonical(), Value: "Error"},
					{When: predicate.Node{Op: predicate.OpGt, Val: "3"}.Canonical(), Value: "Warning"},
				},
				"textcolor": {
					{When: predicate.Node{Op: predicate.OpNotEmpty}.Canonical(), Value: "OnSurface"},
				},
			},
		},
	}
	src := Emit(Package{Name: "testpkg"}, in)
	got, err := Parse("variants_gen.go", src)
	if err != nil {
		t.Fatalf("Parse: %v\n--- emitted ---\n%s", err, src)
	}
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("round-trip mismatch:\n got: %#v\nwant: %#v", got, in)
	}
	again := Emit(Package{Name: "testpkg"}, got)
	if string(again) != string(src) {
		t.Errorf("emit→parse→emit unstable:\n%s\n---\n%s", src, again)
	}
}

// A saved variant file with the old ChildRules shape upgrades to the
// equivalent predicate trees. The fixture is decoded from disk, never
// constructed in code; paint identity of the upgrade is pinned in
// glimmer by TestLegacyStatesUpgradeToPredicate.
func TestLegacyChildRulesUpgrade(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "legacy_childrules_gen.go"))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	parsed, err := Parse("legacy_childrules_gen.go", raw)
	if err != nil {
		t.Fatalf("Parse fixture: %v", err)
	}
	if len(parsed) != 1 || len(parsed[0].ChildRules) != 2 {
		t.Fatalf("fixture holds %v", parsed)
	}
	upgraded, dropped := inputs.ChildRulesFromCatalog(parsed[0].ChildRules, theme.Tokens{})
	if len(dropped) != 0 {
		t.Fatalf("dropped = %v, want none", dropped)
	}
	want := []inputs.CondRule{
		{Column: 1, When: predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
			{Op: predicate.OpEq, Val: "1"},
			{Op: predicate.OpEq, Ref: "state.selected", Val: "true"},
		}}},
		{Column: 1, When: predicate.Node{Op: predicate.OpEq, Ref: "state.hovered", Val: "true"}},
	}
	if !reflect.DeepEqual(upgraded, want) {
		t.Errorf("upgraded = %#v\nwant    = %#v", upgraded, want)
	}
}
