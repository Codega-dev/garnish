package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestToolbarSectionsPanel_RowsStampPerSection: the rows host stamps one
// row per bar section in bar order, group rows carry pin and fold policy
// while dividers do not, and reseeds restamp around fewer then none.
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
	first := host.Children()[0]
	if core.FindByID(first, "tb-section-select-bar-rail-1") == nil {
		t.Error("first stamped row is not bar-rail-1")
	}
	if core.FindByID(first, "tb-section-pin-bar-rail-1") == nil {
		t.Error("group row must carry its pin toggle")
	}
	if core.FindByID(first, "tb-section-collapse-bar-rail-1") == nil {
		t.Error("group row must carry its fold policy")
	}
	second := host.Children()[1]
	if core.FindByID(second, "tb-section-select-bar-sep-1") == nil {
		t.Error("second stamped row is not bar-sep-1")
	}
	if core.FindByID(second, "tb-section-pin-bar-sep-1") != nil {
		t.Error("divider row must not carry a pin toggle")
	}
	if core.FindByID(second, "tb-section-collapse-bar-sep-1") != nil {
		t.Error("divider row must not carry a fold policy")
	}

	// A reseed restamps the host around the surviving sections.
	bar.Children = bar.Children[:1]
	p.SetDataset(nil)
	if n := len(host.Children()); n != 1 {
		t.Fatalf("stamped rows after reseed = %d, want 1", n)
	}
	if core.FindByID(host, "tb-section-select-bar-rail-1") == nil {
		t.Error("reseeded host lost bar-rail-1")
	}
	if core.FindByID(host, "tb-section-select-bar-sep-1") != nil {
		t.Error("reseeded host kept a dropped section")
	}

	// The empty bar shows no rows.
	bar.Children = nil
	p.SetDataset(nil)
	if n := len(host.Children()); n != 0 {
		t.Errorf("stamped rows for empty bar = %d, want none", n)
	}
}
