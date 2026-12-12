package pages

import (
	"example.com/garnish/cards"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// slotTestHost builds a container holding one combo plus its declared row,
// the shape the panels declare: the combo stays and the row starts hidden.
func slotTestHost() (*inputs.Container, *inputs.ComboBox) {
	host := inputs.NewContainer("slot-host")
	host.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	combo := inputs.NewComboBox("SlotCombo", []string{"a", "b"})
	catalog.ApplyVariant(combo, "ComboBox", "Outlined")
	host.AddChild(combo)
	row := cards.NewBindRow("SlotComboRow")
	row.SetVisible(false)
	host.AddChild(row)
	return host, combo
}

// The binder shows the panel's declared row, hides the combo, and drives it.
func TestSlotBinder_SwapsComboForRow(t *testing.T) {
	host, _ := slotTestHost()
	s := newSlotBinder(host, "SlotCombo", "Card title", true)
	if s == nil || s.row == nil {
		t.Fatal("binder did not build a row")
	}
	combo, ok := core.FindByID(host, "SlotCombo").(*inputs.ComboBox)
	if !ok {
		t.Fatal("combo should stay in the tree")
	}
	if combo.IsVisible() {
		t.Error("combo should be hidden once its row shows")
	}
	declared, _ := core.FindByID(host, "SlotComboRow").(*cards.BindRow)
	if s.row != declared {
		t.Error("binder should show the declared row, not build its own")
	}
	if !s.row.IsVisible() {
		t.Error("the declared row should be visible")
	}
	if s.row.Selected() != "" {
		t.Errorf("fresh row selected = %q, want empty", s.row.Selected())
	}
	if s.row.Required() != true {
		t.Error("required slot should mark its row required")
	}
}

// A panel that declares no row keeps its plain combo: the binder reports
// nil and leaves the combo visible.
func TestSlotBinder_UndeclaredRowLeavesComboAlone(t *testing.T) {
	host := inputs.NewContainer("slot-undeclared")
	combo := inputs.NewComboBox("SlotCombo", []string{"a", "b"})
	catalog.ApplyVariant(combo, "ComboBox", "Outlined")
	host.AddChild(combo)
	if s := newSlotBinder(host, "SlotCombo", "Card title", false); s != nil {
		t.Error("an undeclared row should yield a nil binder")
	}
	if !combo.IsVisible() {
		t.Error("the combo should stay visible when no row is declared")
	}
}

// Rebuild fills options with type chips, keeps the pick, and reports the
// honest provenance: explicit for pre-existing picks, seeded for fresh
// guesses, none for empty.
func TestSlotBinder_RebuildProvenance(t *testing.T) {
	host, _ := slotTestHost()
	s := newSlotBinder(host, "SlotCombo", "Card title", true)
	s.types = func() map[string]string { return map[string]string{"title": "text"} }
	s.onPick = func(string) {}
	ds := &models.Dataset{}

	s.Snap("")
	s.Rebuild(ds, func(*models.Dataset) string { return "" }, []string{"title"})
	if s.row.Provenance() != cards.BindProvNone {
		t.Errorf("empty provenance = %v, want none", s.row.Provenance())
	}
	s.Snap("title")
	s.Rebuild(ds, func(*models.Dataset) string { return "title" }, []string{"title"})
	if s.row.Provenance() != cards.BindProvExplicit {
		t.Errorf("pre-existing provenance = %v, want explicit", s.row.Provenance())
	}
	s.Snap("")
	s.Rebuild(ds, func(*models.Dataset) string { return "title" }, []string{"title"})
	if s.row.Provenance() != cards.BindProvSeeded {
		t.Errorf("seeded provenance = %v, want seeded", s.row.Provenance())
	}
}

// A missing combo reads as nil rather than panicking the wizard.
func TestSlotBinder_MissingComboIsNil(t *testing.T) {
	host := inputs.NewContainer("slot-empty")
	if s := newSlotBinder(host, "Nope", "X", false); s != nil {
		t.Error("absent combo should yield a nil binder")
	}
	var nilBinder *slotBinder
	nilBinder.Snap("x")
	nilBinder.Rebuild(nil, nil, nil)
}
