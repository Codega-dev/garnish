package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// seedDescVariant registers a scratch Button variant carrying descendant
// rules, cleaned up by the caller.
func seedDescVariant(t *testing.T, name string, rules []catalog.DescendantRule) {
	t.Helper()
	if err := catalog.TryRegisterVariant(catalog.Variant{Base: "Button", Name: name, Descendants: rules}); err != nil {
		t.Fatalf("TryRegisterVariant: %v", err)
	}
	t.Cleanup(func() { catalog.UnregisterVariant("Button", name) })
}

func TestVariants_DescendantsEmptyByDefault(t *testing.T) {
	v := NewVariants() // Button / Filled, no Descendants
	if got := pageAll(v.DescendantsSource()); got.Total != 0 {
		t.Fatalf("DescendantsSource = %d rows for a rule-less variant, want 0", got.Total)
	}
	if v.descEmpty == nil || !v.descEmpty.Base().IsVisible() {
		t.Error("Descendants empty state should show for a rule-less variant")
	}
	// Button/Filled is a built-in: the add button hides (no dead control),
	// exactly like the Rules chrome.
	if v.descAddBtn == nil || v.descAddBtn.Base().IsVisible() {
		t.Error("Descendants add button should hide for a locked built-in")
	}
}

// TestVariants_DescendantsAddDeleteMove pins the structural mutations:
// add seeds a valid rule, move reorders (later wins at apply time),
// delete removes.
func TestVariants_DescendantsAddDeleteMove(t *testing.T) {
	seedDescVariant(t, "DescMut", []catalog.DescendantRule{
		{Role: "r1", Base: "TextInput", Overrides: []catalog.FieldOverride{{Field: "Placeholder", Value: "a"}}},
	})
	v := NewVariants()
	v.SetVariant("Button", "DescMut")

	v.addDescendantRule()
	vr, _ := catalog.LookupVariant("Button", "DescMut")
	if len(vr.Descendants) != 2 {
		t.Fatalf("after add: %d rules, want 2", len(vr.Descendants))
	}
	if len(vr.Descendants[1].Overrides) == 0 || vr.Descendants[1].Role == "" {
		t.Fatalf("added rule is not registration-valid: %+v", vr.Descendants[1])
	}
	v.moveDescendant(1, -1)
	vr, _ = catalog.LookupVariant("Button", "DescMut")
	if vr.Descendants[0].Role == "r1" {
		t.Fatalf("after move: order %+v, want seeded rule first", vr.Descendants)
	}
	v.deleteDescendantAt(0)
	vr, _ = catalog.LookupVariant("Button", "DescMut")
	if len(vr.Descendants) != 1 || vr.Descendants[0].Role != "r1" {
		t.Fatalf("after delete: %+v, want the original rule back", vr.Descendants)
	}
	if got := pageAll(v.DescendantsSource()); len(got.Items) != 1 {
		t.Errorf("DescendantsSource = %d rows after mutations, want 1", len(got.Items))
	}
}

// TestVariants_DescendantKids pins the expansion: Role, Child, then one
// row per override with a typed value editor for editable variants.
func TestVariants_DescendantKids(t *testing.T) {
	seedDescVariant(t, "DescKids", []catalog.DescendantRule{
		{Role: "rule-message", Base: "TextInput", Overrides: []catalog.FieldOverride{
			{Field: "BorderWidth", Value: theme.DimValue{Literal: 2}},
			{Field: "Variant", Value: theme.TextInputOutlined},
		}},
	})
	v := NewVariants()
	v.SetVariant("Button", "DescKids")

	parents := pageAll(v.DescendantsSource())
	if len(parents.Items) != 1 {
		t.Fatalf("DescendantsSource = %d parents, want 1", len(parents.Items))
	}
	kids := pageKids(v.DescendantsSource(), parents.Items[0].Key)
	if len(kids.Items) != 4 {
		t.Fatalf("rule expands to %d children, want Role+Child+2 overrides", len(kids.Items))
	}
	byLabel := map[string]int{}
	for _, k := range kids.Items {
		byLabel[k.Label]++
		if len(k.Cells) != 3 {
			t.Errorf("child %q has %d cells, want 3", k.Label, len(k.Cells))
		}
	}
	for _, want := range []string{"Role", "Child", "BorderWidth", "Variant"} {
		if byLabel[want] != 1 {
			t.Errorf("children labels = %v, want one %q row", byLabel, want)
		}
	}
	// The BorderWidth override's value cell is a live numeric editor.
	for _, k := range kids.Items {
		if k.Label != "BorderWidth" {
			continue
		}
		if _, ok := k.Cells[1].(*inputs.TextInput); !ok {
			t.Errorf("BorderWidth value cell = %T, want *inputs.TextInput", k.Cells[1])
		}
	}
}

// TestVariants_DescendantDeleteKeepsLastOverride pins the registration
// invariant at the UI: deleting the final override is refused, so the
// table never authors an invalid (empty) rule.
func TestVariants_DescendantDeleteKeepsLastOverride(t *testing.T) {
	seedDescVariant(t, "DescLast", []catalog.DescendantRule{
		{Role: "r", Base: "TextInput", Overrides: []catalog.FieldOverride{{Field: "Placeholder", Value: "a"}}},
	})
	v := NewVariants()
	v.SetVariant("Button", "DescLast")

	v.deleteDescendantOverride(0, 0)
	vr, _ := catalog.LookupVariant("Button", "DescLast")
	if len(vr.Descendants[0].Overrides) != 1 {
		t.Errorf("final override deleted: %+v, want it kept", vr.Descendants[0].Overrides)
	}
}

// TestRenderDescendants_FullVariant pins the dev-persist path on real
// data: the Full variant's rules render to source expressions. The
// rule-combinator is a Small Segmented ButtonGroup descendant, so its Size
// renders as theme.ButtonSizeSmall, like the rule-adder's.
func TestRenderDescendants_FullVariant(t *testing.T) {
	vr, ok := catalog.LookupVariant("RuleEditor", "Full")
	if !ok {
		t.Skip("RuleEditor/Full not registered in this build")
	}
	v := NewVariants()
	out, ok := v.renderDescendants(vr)
	if !ok {
		t.Fatal("renderDescendants refused the Full rules")
	}
	if len(out) != len(vr.Descendants) {
		t.Fatalf("rendered %d rules, want %d", len(out), len(vr.Descendants))
	}
	joined := ""
	for _, d := range out {
		for _, o := range d.Overrides {
			joined += o.ValueExpr + " "
		}
	}
	for _, want := range []string{"theme.TextInputOutlined", "theme.TextInputSizeSmall", "theme.ButtonSizeSmall"} {
		if !strings.Contains(joined, want) {
			t.Errorf("rendered exprs %q miss %q", joined, want)
		}
	}
}

// TestRenderDescendants_TreeCell pins the dev-persist path for virtual
// child kinds: the CellBorder enum renders through the owning parent's
// (Tree's) schema, since kinds declare no schema of their own.
func TestRenderDescendants_TreeCell(t *testing.T) {
	v := NewVariants()
	out, ok := v.renderDescendants(catalog.Variant{
		Base: "Tree", Name: "Strata",
		Descendants: []catalog.DescendantRule{
			{Role: "cell", Base: "TreeCell", Overrides: []catalog.FieldOverride{
				{Field: "CellBorder", Value: inputs.CellBorderDashed},
				{Field: "CellGap", Value: 1},
			}},
		},
	})
	if !ok {
		t.Fatal("renderDescendants refused the TreeCell rules")
	}
	if len(out) != 1 || len(out[0].Overrides) != 2 {
		t.Fatalf("rendered = %+v, want one rule with two overrides", out)
	}
	if out[0].Overrides[0].ValueExpr != "inputs.CellBorderDashed" {
		t.Errorf("CellBorder expr = %q, want the qualified const", out[0].Overrides[0].ValueExpr)
	}
}

// TestAllRegisteredDescendantsResolve is the global CI gate for the
// Descendants section: every registered variant's rules must resolve
// against the settled registry (real child bases and virtual child
// kinds alike). Registration cannot check this (init order), so this
// test — running after every init — is the loud gate.
func TestAllRegisteredDescendantsResolve(t *testing.T) {
	checked := 0
	for _, bw := range catalog.All() {
		for _, name := range catalog.Variants(bw.Name) {
			v, ok := catalog.LookupVariant(bw.Name, name)
			if !ok {
				continue
			}
			for _, d := range v.Descendants {
				checked++
				if err := catalog.ResolveDescendantRule(bw.Name, name, d); err != nil {
					t.Errorf("unresolvable descendant rule: %v", err)
				}
			}
		}
	}
	if checked == 0 {
		t.Error("no Descendants rules registered anywhere to resolve")
	}
}

// TestVariants_DescendantLockedBuiltin pins read-only rendering: a
// built-in's rules expand to labels, never editors.
func TestVariants_DescendantLockedBuiltin(t *testing.T) {
	if err := catalog.TryRegisterVariant(catalog.Variant{Base: "Button", Name: "DescBuilt", BuiltIn: true, Descendants: []catalog.DescendantRule{
		{Role: "r", Base: "TextInput", Overrides: []catalog.FieldOverride{{Field: "Placeholder", Value: "a"}}},
	}}); err != nil {
		t.Fatalf("TryRegisterVariant: %v", err)
	}
	t.Cleanup(func() { catalog.UnregisterVariant("Button", "DescBuilt") })
	v := NewVariants()
	v.SetVariant("Button", "DescBuilt")

	parents := pageAll(v.DescendantsSource())
	if len(parents.Items) != 1 {
		t.Fatalf("DescendantsSource = %d parents, want 1", len(parents.Items))
	}
	kids := pageKids(v.DescendantsSource(), parents.Items[0].Key)
	if len(kids.Items) != 3 {
		t.Fatalf("locked rule expands to %d children, want Role+Child+1 override", len(kids.Items))
	}
	for _, k := range kids.Items {
		for c, cell := range k.Cells {
			if _, ok := cell.(*inputs.TextInput); ok {
				t.Errorf("locked child %q cell %d is an editor, want labels", k.Label, c)
			}
			if _, ok := cell.(*inputs.ComboBox); ok {
				t.Errorf("locked child %q cell %d is an editor, want labels", k.Label, c)
			}
		}
	}
}
