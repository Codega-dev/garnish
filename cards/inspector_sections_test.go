package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestInspectorSectionsDeclaredWithEmptyStates pins the declared shape of the
// per-selection sections: every section is a plain Container carrying exactly
// one EmptyState placeholder (title + hint), ip-synthetic is a PropertyGrid,
// and custom-fields starts collapsed so a bare NewInspector shows nothing.
func TestInspectorSectionsDeclaredWithEmptyStates(t *testing.T) {
	in := NewInspector()
	cf, _ := core.FindByID(in, "custom-fields").(*inputs.Container)
	if cf == nil {
		t.Fatal("custom-fields not declared")
	}
	ids := append(append([]string{}, inspectorSectionIDs...), inspectorSpecialSectionID)
	if len(ids) != 9 {
		t.Fatalf("%d section ids, want 9", len(ids))
	}
	for _, id := range ids {
		c, ok := core.FindByID(cf, id).(*inputs.Container)
		if !ok {
			t.Fatalf("section %q not a Container under custom-fields", id)
		}
		kids := c.Children()
		if len(kids) != 1 {
			t.Fatalf("section %q has %d children, want exactly 1 (the EmptyState)", id, len(kids))
		}
		es, ok := kids[0].(*inputs.EmptyState)
		if !ok || es.Base().ID() != id+"-empty" {
			t.Fatalf("section %q child = %T, want *inputs.EmptyState %q", id, kids[0], id+"-empty")
		}
		if es.Title == "" || es.Hint == "" {
			t.Errorf("section %q placeholder needs a title and a hint, got %q / %q", id, es.Title, es.Hint)
		}
		if c.Base().IsVisible() {
			t.Errorf("section %q should start hidden", id)
		}
	}
	if _, ok := core.FindByID(cf, "ip-synthetic").(*inputs.PropertyGrid); !ok {
		t.Error("ip-synthetic PropertyGrid not declared under custom-fields")
	}
	if cf.Base().IsVisible() {
		t.Error("custom-fields should start hidden with no section filled")
	}

	w := inputs.NewLabel("print-body", "print")
	in.SetSections(InspectorSections{Print: w})
	pr := core.FindByID(in, "ip-sec-print").(*inputs.Container)
	if kids := pr.Children(); len(kids) != 1 || kids[0] != core.Widget(w) {
		t.Fatalf("ip-sec-print children = %v, want exactly w", kids)
	}
	if !pr.Base().IsVisible() || !cf.Base().IsVisible() {
		t.Error("ip-sec-print and custom-fields should be visible after SetSections(Print: w)")
	}
	in.ClearSections()
	if pr.Base().IsVisible() || cf.Base().IsVisible() {
		t.Error("ClearSections should hide ip-sec-print and custom-fields")
	}
}

// TestInspectorSectionsSetSectionsFillsAndCollapses pins the fill / collapse
// contract: a filled section shows its body (replacing the placeholder), an
// empty one collapses, custom-fields follows the union, and ShowSpecialSection
// / ClearSections stand the special section alone.
func TestInspectorSectionsSetSectionsFillsAndCollapses(t *testing.T) {
	in := NewInspector()
	first := inputs.NewEmptyState("first")
	second := inputs.NewEmptyState("second")

	in.SetSections(InspectorSections{TabHeader: first, Print: second})
	tab, _ := core.FindByID(in, "ip-sec-tabhdr").(*inputs.Container)
	if tab == nil || !tab.Base().IsVisible() || len(tab.Children()) != 1 || tab.Children()[0] != first {
		t.Error("filled ip-sec-tabhdr should show its body")
	}
	print, _ := core.FindByID(in, "ip-sec-print").(*inputs.Container)
	if print == nil || !print.Base().IsVisible() || len(print.Children()) != 1 || print.Children()[0] != second {
		t.Error("filled ip-sec-print should show its body")
	}
	step, _ := core.FindByID(in, "ip-sec-stephdr").(*inputs.Container)
	if step == nil || step.Base().IsVisible() || len(step.Children()) != 0 {
		t.Error("empty ip-sec-stephdr should collapse and hold nothing")
	}
	if cf, _ := core.FindByID(in, "custom-fields").(*inputs.Container); cf == nil || !cf.Base().IsVisible() {
		t.Error("custom-fields should show while a section is filled")
	}

	// A refill replaces the previous body (placeholder or former body alike).
	in.SetSections(InspectorSections{TabHeader: second})
	tab, _ = core.FindByID(in, "ip-sec-tabhdr").(*inputs.Container)
	if len(tab.Children()) != 1 || tab.Children()[0] != second {
		t.Error("refill should replace the section body")
	}
	print, _ = core.FindByID(in, "ip-sec-print").(*inputs.Container)
	if print.Base().IsVisible() || len(print.Children()) != 0 {
		t.Error("a section dropped from the fill should collapse")
	}

	in.ShowSpecialSection(first)
	for _, id := range inspectorSectionIDs {
		w := core.FindByID(in, id)
		if w == nil {
			t.Fatalf("section %q vanished", id)
		}
		if id == "ip-sec-special" {
			continue
		}
		if w.Base().IsVisible() {
			t.Fatalf("ShowSpecialSection should collapse %q", id)
		}
	}
	sp, _ := core.FindByID(in, "ip-sec-special").(*inputs.Container)
	if !sp.Base().IsVisible() || len(sp.Children()) != 1 || sp.Children()[0] != first {
		t.Error("ShowSpecialSection should fill ip-sec-special")
	}

	in.ClearSections()
	for _, id := range inspectorSectionIDs {
		w := core.FindByID(in, id)
		if w == nil {
			t.Fatalf("section %q vanished", id)
		}
		if w.Base().IsVisible() {
			t.Errorf("ClearSections should collapse %q", id)
		}
		if c, ok := w.(*inputs.Container); ok && len(c.Children()) != 0 {
			t.Errorf("ClearSections should empty %q", id)
		}
	}
	if cf, _ := core.FindByID(in, "custom-fields").(*inputs.Container); cf == nil || cf.Base().IsVisible() {
		t.Error("custom-fields should collapse with no section filled")
	}
}

// TestInspectorSyntheticGridServesRows pins the synthetic wiring: the host's
// rows page through SyntheticSource, the grid shows only while rows exist, and
// OnSyntheticEdited routes to the host handler (dropped without one).
func TestInspectorSyntheticGridServesRows(t *testing.T) {
	in := NewInspector()
	rows := []inputs.PropertyRow{
		{Key: "syn:active", Kind: inputs.PropertyValue, Label: "Active page", Value: 0},
		{Key: "syn:root", Kind: inputs.PropertyValue, Label: "Root", Value: "src"},
	}
	var got inputs.PropertyEdited
	in.SetSyntheticProps(rows, func(v inputs.PropertyEdited) { got = v })

	if g, ok := core.FindByID(in, "ip-synthetic").(*inputs.PropertyGrid); !ok || g == nil {
		t.Fatal("ip-synthetic grid not found")
	} else if !g.Base().IsVisible() {
		t.Error("grid should show while rows exist")
	}
	var page data.Page[inputs.PropertyRow]
	in.SyntheticSource().Page("", 0, 10, func(p data.Page[inputs.PropertyRow], err error) {
		if err != nil {
			t.Errorf("Page: %v", err)
		}
		page = p
	})
	if page.Total != len(rows) || len(page.Items) != len(rows) || page.Items[0].Key != rows[0].Key {
		t.Errorf("source served %d/%d rows, want the host's rows", len(page.Items), page.Total)
	}

	in.OnSyntheticEdited(inputs.PropertyEdited{Key: "syn:active", Value: 3})
	if got.Key != "syn:active" || got.Value != 3 {
		t.Errorf("edit routed = %+v, want the host handler's edit", got)
	}

	// No rows hides the grid; no handler drops the edit without panicking.
	in.SetSyntheticProps(nil, nil)
	if g, ok := core.FindByID(in, "ip-synthetic").(*inputs.PropertyGrid); !ok || g.Base().IsVisible() {
		t.Error("grid should hide with no rows")
	}
	in.OnSyntheticEdited(inputs.PropertyEdited{Key: "syn:root", Value: "x"})
}
