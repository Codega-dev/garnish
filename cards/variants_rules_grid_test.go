package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestVariants_RulesGridRowsFollowTheRules: the Rules grid materializes one
// expandable parent per untagged rule with its editable children, and
// re-pages (then hides) as rules are deleted.
func TestVariants_RulesGridRowsFollowTheRules(t *testing.T) {
	useLightTheme()
	seedRulesVariant(t, "RulesGridCase", []catalog.CondRule{
		{Column: 1, Op: "equals", Value: "a"},
		{Column: 1, Op: "equals", Value: "b"},
		{Column: 1, Op: "equals", Value: "c"},
	})
	v := NewVariants()
	v.SetVariant("Button", "RulesGridCase")
	grid, _ := core.FindByID(v, "RulesGrid").(*inputs.PropertyGrid)
	if grid == nil || !grid.Base().IsVisible() {
		t.Fatalf("RulesGrid should show for a variant carrying legacy rules")
	}
	v.Layout(render.Rect{W: 560, H: 4000})
	ids := collectChildIDs(v)
	for _, id := range []string{
		"RulesGrid-cr:0-name", "RulesGrid-cr:1-name", "RulesGrid-cr:2-name",
		"RulesGrid-cr:1-act-up", "RulesGrid-cr:1-act-down", "RulesGrid-cr:1-act-delete",
	} {
		if !ids[id] {
			t.Errorf("missing %q", id)
		}
	}
	for id := range ids {
		if strings.HasPrefix(id, "RulesGrid-cr:") && strings.Contains(id, "-act-add") {
			t.Errorf("unexpected add action %q", id)
		}
	}
	grid.ExpandKey("cr:0")
	v.Layout(render.Rect{W: 560, H: 4000})
	ids = collectChildIDs(v)
	for _, id := range []string{"RulesGrid-cr:0.op-val", "RulesGrid-cr:0.opacity-val"} {
		if !ids[id] {
			t.Errorf("missing %q after expanding cr:0", id)
		}
	}

	// Fewer: deleting a rule re-pages.
	v.OnRulesGridAction(inputs.PropertyActionEvent{Key: "cr:2", Action: gridActionDelete})
	v.Layout(render.Rect{W: 560, H: 4000})
	for id := range collectChildIDs(v) {
		if strings.HasPrefix(id, "RulesGrid-cr:2") {
			t.Errorf("stale id %q after deleting cr:2", id)
		}
	}

	// None: deleting the rest hides the grid and its rows.
	v.OnRulesGridAction(inputs.PropertyActionEvent{Key: "cr:1", Action: gridActionDelete})
	v.OnRulesGridAction(inputs.PropertyActionEvent{Key: "cr:0", Action: gridActionDelete})
	v.Layout(render.Rect{W: 560, H: 4000})
	if grid.Base().IsVisible() {
		t.Error("RulesGrid should hide when no legacy rules remain")
	}
	for id := range collectChildIDs(v) {
		if strings.HasPrefix(id, "RulesGrid-cr:") {
			t.Errorf("unexpected id %q with no rules left", id)
		}
	}
}

// TestVariants_RulesGridEdits: a rule's value edits write through without a
// reload (an out-of-range number is refused), an operator pick reloads, and
// the down action swaps two rules.
func TestVariants_RulesGridEdits(t *testing.T) {
	useLightTheme()
	seedRulesVariant(t, "RulesGridEdits", []catalog.CondRule{
		{Column: 1, Op: "greater_than", Value: "0"},
	})
	v := NewVariants()
	v.SetVariant("Button", "RulesGridEdits")
	reloads := 0
	unsub := v.RulesSource().Changes().Subscribe(func(c data.Change[inputs.PropertyRow]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	rule := func() catalog.CondRule {
		vr, _ := catalog.LookupVariant("Button", "RulesGridEdits")
		return vr.ChildRules[0]
	}

	v.OnRulesGridEdited(inputs.PropertyEdited{Key: "cr:0.col", Value: -1})
	if got := rule().Column; got != 1 {
		t.Errorf("a negative column changed it to %d, want 1 kept", got)
	}
	v.OnRulesGridEdited(inputs.PropertyEdited{Key: "cr:0.col", Value: 3})
	if got := rule().Column; got != 3 {
		t.Errorf("column = %d, want 3", got)
	}
	v.OnRulesGridEdited(inputs.PropertyEdited{Key: "cr:0.opacity", Value: 0.5})
	if got := rule().Opacity; got != 0.5 {
		t.Errorf("opacity = %v, want 0.5", got)
	}
	v.OnRulesGridEdited(inputs.PropertyEdited{Key: "cr:0.sel", Value: true})
	if !hasRuleState(rule(), "selected") {
		t.Errorf("selected state not added: %+v", rule().States)
	}
	v.OnRulesGridEdited(inputs.PropertyEdited{Key: "cr:0.val", Value: "9"})
	if got := rule().Value; got != "9" {
		t.Errorf("value = %q, want 9", got)
	}
	if reloads != 0 {
		t.Errorf("value edits reloaded %d times, want 0", reloads)
	}
	v.OnRulesGridEdited(inputs.PropertyEdited{Key: "cr:0.op", Value: "equals"})
	if got := rule().Op; got != "equals" {
		t.Errorf("op = %q, want equals", got)
	}
	if reloads != 1 {
		t.Errorf("an operator pick reloaded %d times, want 1", reloads)
	}

	v.addCondRule()
	clickGridAction(t, v, "RulesGrid-cr:0-act-"+gridActionDown)
	vr, _ := catalog.LookupVariant("Button", "RulesGridEdits")
	if vr.ChildRules[0].Value != "0" || vr.ChildRules[1].Value != "9" {
		t.Errorf("after down: %+v, want the added rule first", vr.ChildRules)
	}
}

// TestVariants_ChildStylesGridIsLocked: the Child styles grid is a locked
// palette browser — no parent actions, no action cells, every child a note.
func TestVariants_ChildStylesGridIsLocked(t *testing.T) {
	useLightTheme()
	seedRulesVariant(t, "ChildStylesGridCase", []catalog.CondRule{
		{Tag: "under", Fill: rulesTestFill},
	})
	v := NewVariants()
	v.SetVariant("Button", "ChildStylesGridCase")
	parents := pageProps(v.ChildStylesSource(), "")
	if len(parents.Items) != 1 {
		t.Fatalf("ChildStylesSource = %d parents, want 1", len(parents.Items))
	}
	if len(parents.Items[0].Actions) != 0 {
		t.Errorf("locked parent carries actions %v, want none", parents.Items[0].Actions)
	}
	kids := pageProps(v.ChildStylesSource(), parents.Items[0].Key)
	if len(kids.Items) != 9 {
		t.Fatalf("locked rule expands to %d children, want 9", len(kids.Items))
	}
	for _, k := range kids.Items {
		if k.Kind != inputs.PropertyNote {
			t.Errorf("child %q has kind %v, want PropertyNote", k.Label, k.Kind)
		}
	}
	v.Layout(render.Rect{W: 560, H: 4000})
	for id := range collectChildIDs(v) {
		if strings.HasPrefix(id, "ChildStylesGrid-") && strings.Contains(id, "-act-") {
			t.Errorf("locked Child styles grid built an action %q", id)
		}
	}
}

// clickGridAction lays the Variants tab out and clicks one declared grid
// action cell (<grid>-<key>-act-<action>), the way an author does.
func clickGridAction(t *testing.T, v *Variants, id string) {
	t.Helper()
	v.Layout(render.Rect{W: 560, H: 4000})
	b, ok := core.FindByID(v, id).(*inputs.Button)
	if !ok {
		t.Fatalf("no action cell %q", id)
	}
	b.TriggerClick()
}
