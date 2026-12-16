package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestToolbarSectionsPanel_RowsStampPerSection: the rows host stamps one
// row per bar section in bar order from its declared template (the same
// ids in every row), group rows show pin and fold policy while dividers
// hide them, the selected badge swaps in, and reseeds restamp around fewer
// then none.
func TestToolbarSectionsPanel_RowsStampPerSection(t *testing.T) {
	bar := toolbarBar()
	var nilDS *models.Dataset
	p := NewToolbarSectionsPanel(toolbarPanelEnv(&nilDS, bar))
	p.SetDataset(nil)

	host, _ := core.FindByID(p, "ToolbarSectionsHost").(*inputs.Container)
	if host == nil {
		t.Fatal("stamped rows host missing")
	}
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows = %d, want one per section (2)", n)
	}
	visible := func(row core.Widget, id string) bool {
		t.Helper()
		w := core.FindByID(row, id)
		if w == nil {
			t.Fatalf("stamped row has no %s", id)
		}
		return w.Base().IsVisible()
	}

	first := host.Children()[0]
	if !visible(first, "tb-section-pin") {
		t.Error("group row must show its pin toggle")
	}
	if !visible(first, "tb-section-collapse") {
		t.Error("group row must show its fold policy")
	}
	if !visible(first, "tb-section-select") || visible(first, "tb-section-select-on") {
		t.Error("with nothing selected the plain badge shows, the highlighted one hides")
	}
	if b, _ := core.FindByID(first, "tb-section-select").(*inputs.Button); b == nil || !strings.Contains(b.Label.Text, "bar-rail-1") {
		t.Error("first stamped row is not bar-rail-1")
	}
	second := host.Children()[1]
	if visible(second, "tb-section-pin") {
		t.Error("divider row must not show a pin toggle")
	}
	if visible(second, "tb-section-collapse") {
		t.Error("divider row must not show a fold policy")
	}
	if b, _ := core.FindByID(second, "tb-section-select").(*inputs.Button); b == nil || !strings.Contains(b.Label.Text, "bar-sep-1") {
		t.Error("second stamped row is not bar-sep-1")
	}

	// Selecting a section swaps its badge for the highlighted one.
	p.SetSelected("bar-rail-1")
	first = host.Children()[0]
	if visible(first, "tb-section-select") || !visible(first, "tb-section-select-on") {
		t.Error("the selected row must show the highlighted badge only")
	}
	if b, _ := core.FindByID(first, "tb-section-select-on").(*inputs.Button); b == nil || !strings.HasPrefix(b.Label.Text, "● ") {
		t.Error("the highlighted badge must lead with the selection mark")
	}
	if visible(host.Children()[1], "tb-section-select-on") {
		t.Error("an unselected row must not highlight")
	}

	// A reseed restamps the host around the surviving sections.
	bar.Children = bar.Children[:1]
	p.SetDataset(nil)
	if n := len(host.Children()); n != 1 {
		t.Fatalf("stamped rows after reseed = %d, want 1", n)
	}

	// The empty bar shows no rows.
	bar.Children = nil
	p.SetDataset(nil)
	if n := len(host.Children()); n != 0 {
		t.Errorf("stamped rows for empty bar = %d, want none", n)
	}
}

// TestToolbarSectionsPanel_RowWiresActOnTheirSection: the declared row's
// item wires act on the row's own section — up, down and delete on the
// divider row reorder and remove bar-sep-1, and the group row's fold picker
// writes the group's policy — each publishing a structural change.
func TestToolbarSectionsPanel_RowWiresActOnTheirSection(t *testing.T) {
	bar := toolbarBar()
	var nilDS *models.Dataset
	p := NewToolbarSectionsPanel(toolbarPanelEnv(&nilDS, bar))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetDataset(nil)
	host := p.host
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows = %d, want 2", n)
	}
	click := func(row int, id string) {
		t.Helper()
		b, _ := core.FindByID(host.Children()[row], id).(*inputs.Button)
		if b == nil {
			t.Fatalf("row %d has no %s button", row, id)
		}
		b.TriggerClick()
	}
	order := func() string {
		ids := make([]string, len(bar.Children))
		for i := range bar.Children {
			ids[i] = bar.Children[i].ID
		}
		return strings.Join(ids, ",")
	}

	click(1, "tb-section-up")
	if o := order(); o != "bar-sep-1,bar-rail-1" {
		t.Fatalf("after up on bar-sep-1 order = %s", o)
	}
	if got.structural != 1 {
		t.Errorf("move up published %d structural changes, want 1", got.structural)
	}
	p.SetDataset(nil) // the shell commits and the panel restamps
	click(0, "tb-section-down")
	if o := order(); o != "bar-rail-1,bar-sep-1" {
		t.Fatalf("after down on bar-sep-1 order = %s", o)
	}

	p.SetDataset(nil)
	cb, _ := core.FindByID(host.Children()[0], "tb-section-collapse").(*inputs.ComboBox)
	if cb == nil {
		t.Fatal("group row has no fold picker")
	}
	cb.OnTextInput('c') // typeahead on the closed picker commits Compact
	if w := toolbarCollapseWord(&bar.Children[0]); w != "Compact" {
		t.Errorf("fold policy = %s, want Compact", w)
	}

	before := got.structural
	click(1, "tb-section-del")
	if o := order(); o != "bar-rail-1" {
		t.Fatalf("after delete on bar-sep-1 order = %s", o)
	}
	if got.structural != before+1 {
		t.Error("delete must publish a structural change")
	}
}
