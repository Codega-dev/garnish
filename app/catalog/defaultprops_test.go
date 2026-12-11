package catalog

import "testing"

// TestDefaultProps_LabelSelectable locks the "standalone labels are selectable
// by default" behaviour at its source: a freshly-dropped Label (or its
// TextStyle alias) is seeded Selectable=true, which sourcetrip emits as
// SetSelectable(true). There is no inspector control — Selectable is not a
// schema field — so this default is the only thing that turns it on.
func TestDefaultProps_LabelSelectable(t *testing.T) {
	reg := New()
	dp := reg.DefaultProps("Label")
	if dp["Selectable"] != true {
		t.Errorf("DefaultProps(Label)[Selectable] = %v, want true", dp["Selectable"])
	}
}

// TestDefaultProps_CheckboxPinsStandardVariant locks the strike-model
// default: the completed-task treatment is variant-owned, so a
// freshly-dropped Checkbox pins the standard Checkbox variant — otherwise
// it would render standard but read as variant-less in the inspector,
// and the todo face (CheckboxTask) would be the only named entry.
func TestDefaultProps_CheckboxPinsStandardVariant(t *testing.T) {
	reg := New()
	dp := reg.DefaultProps("Checkbox")
	if dp["VariantName"] != "Checkbox" {
		t.Errorf("DefaultProps(Checkbox)[VariantName] = %v, want Checkbox", dp["VariantName"])
	}
	if opts, _ := dp["Options"].([]interface{}); len(opts) == 0 {
		t.Error("DefaultProps(Checkbox) must still seed Options so the drop is visible")
	}
}

// TestGet_LegacyColorChooserResolvesToColorField pins the migration for the
// removed HSV ColorChooser: a project saved with Display/CellType "ColorChooser"
// still resolves — to ColorField, the color.RGBA editor — instead of falling to
// a plain Label cell.
func TestGet_LegacyColorChooserResolvesToColorField(t *testing.T) {
	reg := New()
	if reg.Get("ColorChooser") == nil {
		t.Fatal("legacy ColorChooser should resolve, not return nil")
	}
	if got := reg.Get("ColorChooser"); got.Type != reg.Get("ColorField").Type {
		t.Errorf("ColorChooser resolved to %q, want ColorField", got.Type)
	}
}

// TestGet_RemovedCatalogAliasesResolve pins the migration for the aliases
// dropped from glimmer's catalog (which no longer carries consumer migration
// state): every former alias still resolves through the garnish-side legacy
// map to its canonical widget, so older saved projects keep working.
func TestGet_RemovedCatalogAliasesResolve(t *testing.T) {
	reg := New()
	for legacy, canonical := range map[string]string{
		"TreeView": "Tree", "DataGrid": "Tree", "DataTable": "Tree",
		"Table": "Tree", "List": "Tree",
		"Select": "ComboBox", "Autocomplete": "ComboBox",
		"TextField": "TextInput", "RadioGroup": "RadioButton",
		"FloatingActionButton": "FAB",
		"CircularProgress":     "ProgressBar", "Spinner": "ProgressBar",
		"Divider": "Separator", "Tooltip": "ToolTip",
		"Tabs": "TabView", "Stacked": "StackedWidget",
		"ContextMenu": "Menu", "Modal": "Dialog",
		"UMLDiagram": "Diagram", "CodeEditor": "Editor",
		"Switch":    "ButtonGroup",
		"LineChart": "Chart", "Sparkline": "Chart", "AreaChart": "Chart",
		"BarChart": "Chart", "ScatterChart": "Chart", "Histogram": "Chart",
		"TimeSeries": "Chart",
	} {
		got := reg.Get(legacy)
		if got == nil {
			t.Errorf("legacy %q should resolve, not return nil", legacy)
			continue
		}
		if want := reg.Get(canonical); want == nil || got.Type != want.Type {
			t.Errorf("legacy %q resolved to %v, want %q", legacy, got, canonical)
		}
	}
}

// TestDefaultChildren_BadgeOverlaySeedsBell pins the host a dropped
// BadgeOverlay starts with: the generated constructor passes a nil host, and
// an overlay with no host is inert, so the palette drop seeds glimmer's bell
// (an Icon-variant Button with the notifications glyph).
func TestDefaultChildren_BadgeOverlaySeedsBell(t *testing.T) {
	seeds := New().DefaultChildren("BadgeOverlay")
	if len(seeds) != 1 || seeds[0].Type != "Button" {
		t.Fatalf("BadgeOverlay seeds = %+v, want one Button", seeds)
	}
	if got := seeds[0].Props["IconName"]; got != "notifications" {
		t.Errorf("bell IconName = %v, want notifications", got)
	}
	if got := seeds[0].Props["VariantName"]; got != "Icon" {
		t.Errorf("bell VariantName = %v, want Icon", got)
	}
}
