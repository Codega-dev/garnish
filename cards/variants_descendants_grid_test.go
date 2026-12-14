package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestVariants_DescendantsGridRowsFollowTheRules: the Descendants grid
// materializes one expandable parent per rule with its Role, Child and
// override rows, and re-pages as rules and overrides are deleted.
func TestVariants_DescendantsGridRowsFollowTheRules(t *testing.T) {
	useLightTheme()
	rule := func(role string) catalog.DescendantRule {
		return catalog.DescendantRule{Role: role, Base: "TextInput", Overrides: []catalog.FieldOverride{
			{Field: "Placeholder", Value: "a"},
			{Field: "BorderWidth", Value: theme.DimValue{Literal: 2}},
		}}
	}
	seedDescVariant(t, "DescGrid", []catalog.DescendantRule{rule("r1"), rule("r2"), rule("r3")})
	v := NewVariants()
	v.SetVariant("Button", "DescGrid")
	v.descGrid.ExpandKey("dr:0")
	v.Layout(render.Rect{W: 560, H: 4000})
	ids := collectChildIDs(v)
	for _, id := range []string{
		"DescendantsGrid-dr:0-name", "DescendantsGrid-dr:1-name", "DescendantsGrid-dr:2-name",
		"DescendantsGrid-dr:0-act-up", "DescendantsGrid-dr:0-act-add", "DescendantsGrid-dr:0-act-delete",
		"DescendantsGrid-dr:0.role-val", "DescendantsGrid-dr:0.ov1-val", "DescendantsGrid-dr:0.ov1-act-delete",
	} {
		if !ids[id] {
			t.Errorf("missing %q", id)
		}
	}

	// Fewer: deleting a rule and an override re-pages.
	v.OnDescendantsGridAction(inputs.PropertyActionEvent{Key: "dr:2", Action: gridActionDelete})
	v.OnDescendantsGridAction(inputs.PropertyActionEvent{Key: "dr:0.ov1", Action: gridActionDelete})
	v.descGrid.ExpandKey("dr:0")
	v.Layout(render.Rect{W: 560, H: 4000})
	ids = collectChildIDs(v)
	for _, id := range []string{"DescendantsGrid-dr:2-name", "DescendantsGrid-dr:0.ov1-name", "DescendantsGrid-dr:0.ov0-act-delete"} {
		if ids[id] {
			t.Errorf("stale id %q after deletes", id)
		}
	}

	// None: deleting the rest leaves no rule row and shows the empty state.
	v.OnDescendantsGridAction(inputs.PropertyActionEvent{Key: "dr:1", Action: gridActionDelete})
	v.OnDescendantsGridAction(inputs.PropertyActionEvent{Key: "dr:0", Action: gridActionDelete})
	v.Layout(render.Rect{W: 560, H: 4000})
	for id := range collectChildIDs(v) {
		if strings.HasPrefix(id, "DescendantsGrid-dr:") {
			t.Errorf("unexpected row %q with no rules left", id)
		}
	}
	if !v.descEmpty.Base().IsVisible() {
		t.Error("the Descendants empty state should show with no rules left")
	}
}

// TestVariants_DescendantsGridEdits: override edits write through without a
// reload, a blank role is refused, a child pick reloads, and the add action
// seeds the child base's first pinnable field.
func TestVariants_DescendantsGridEdits(t *testing.T) {
	useLightTheme()
	seedDescVariant(t, "DescEdits", []catalog.DescendantRule{
		{Role: "r", Base: "TextInput", Overrides: []catalog.FieldOverride{{Field: "Placeholder", Value: "a"}}},
	})
	v := NewVariants()
	v.SetVariant("Button", "DescEdits")
	reloads := 0
	unsub := v.DescendantsSource().Changes().Subscribe(func(c data.Change[inputs.PropertyRow]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()

	v.OnDescendantsGridEdited(inputs.PropertyEdited{Key: "dr:0.ov0", Value: "b"})
	vr, _ := catalog.LookupVariant("Button", "DescEdits")
	if got := vr.Descendants[0].Overrides[0].Value; got != "b" {
		t.Errorf("override value = %v, want b", got)
	}
	if reloads != 0 {
		t.Errorf("a value edit reloaded %d times, want 0", reloads)
	}

	v.OnDescendantsGridEdited(inputs.PropertyEdited{Key: "dr:0.role", Value: "  "})
	vr, _ = catalog.LookupVariant("Button", "DescEdits")
	if vr.Descendants[0].Role != "r" {
		t.Errorf("a blank role changed it to %q, want r kept", vr.Descendants[0].Role)
	}

	v.OnDescendantsGridEdited(inputs.PropertyEdited{Key: "dr:0.child", Value: "Button"})
	vr, _ = catalog.LookupVariant("Button", "DescEdits")
	if vr.Descendants[0].Base != "Button" {
		t.Errorf("child base = %q, want Button", vr.Descendants[0].Base)
	}
	if reloads != 1 {
		t.Errorf("a child pick reloaded %d times, want 1", reloads)
	}

	v.OnDescendantsGridAction(inputs.PropertyActionEvent{Key: "dr:0", Action: gridActionAdd})
	vr, _ = catalog.LookupVariant("Button", "DescEdits")
	ovs := vr.Descendants[0].Overrides
	if len(ovs) != 2 {
		t.Fatalf("overrides after add = %d, want 2", len(ovs))
	}
	if want := descStyleFields(vr.Descendants[0].Base)[0].Name; ovs[1].Field != want {
		t.Errorf("added override field = %q, want %q", ovs[1].Field, want)
	}
}
