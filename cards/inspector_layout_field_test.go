package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestContainerLayoutField_SurfacedAsDropdown verifies the layout-engine kind
// reaches the composite inspector as an enum FieldSpec ("LayoutKind"), that its
// options resolve from the widget schema, and that it persists under the shared
// lowercase "layout" prop the layout-host round-trip reads.
func TestContainerLayoutField_SurfacedAsDropdown(t *testing.T) {
	// 1. VariantFields (the inspector's field list) surfaces LayoutKind.
	fields := VariantFields("Container", "", nil)
	var found *InspectorField
	for i := range fields {
		if fields[i].Name == "LayoutKind" {
			found = &fields[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("Container inspector fields lack LayoutKind; got %v", fieldNames(fields))
	}
	if found.Label != "Layout" {
		t.Errorf("LayoutKind label = %q, want %q", found.Label, "Layout")
	}

	// 2. The schema supplies the enum vocabulary the dropdown renders.
	schema := widgetschemaFieldsFor("Container")
	sf, ok := schema["LayoutKind"]
	if !ok || len(sf.EnumOptions) == 0 {
		t.Fatalf("no LayoutKind enum options in Container schema")
	}
	want := map[string]bool{"None": true, "Vertical": true, "Horizontal": true, "Grid": true, "Wrap": true}
	for _, o := range sf.EnumOptions {
		delete(want, o.Name)
	}
	if len(want) != 0 {
		t.Errorf("LayoutKind options missing %v; got %v", want, optionNames(sf.EnumOptions))
	}

	// 3. Persistence maps to the shared "layout" key, not a parallel "LayoutKind".
	if got := storagePropKey("LayoutKind"); got != "layout" {
		t.Errorf("storagePropKey(LayoutKind) = %q, want %q", got, "layout")
	}
}

// TestRootLayoutField_SurfacedForProjectRoot verifies the document root gets
// the same layout section every other container has. A project root like
// MainPage has no catalog entry, so VariantFields yields nothing — the
// inspector surfaces the Container LayoutKind row for it when marked root.
// Nested project widgets are opaque atoms and must not gain one.
func TestRootLayoutField_SurfacedForProjectRoot(t *testing.T) {
	hasLayoutRow := func(in *Inspector) bool {
		for _, r := range in.featuresRows() {
			if s, _ := r.Record["Field"].(string); s == "LayoutKind" {
				return true
			}
		}
		return false
	}

	// Root project widget gains the Layout row.
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "MainPage", ID: "mainPage", Props: map[string]interface{}{}})
	in.SetRootSelected(true)
	if !hasLayoutRow(in) {
		t.Fatal("project root inspector lacks LayoutKind; the top-level widget has no layout section")
	}

	// Same node, not marked root: no layout row (no dead control on an atom).
	plain := NewInspector()
	plain.SetSelection(&models.NodeJSON{Type: "MainPage", ID: "mainPage", Props: map[string]interface{}{}})
	if hasLayoutRow(plain) {
		t.Error("non-root project widget surfaces LayoutKind; nested project atoms must not gain a layout row")
	}

	// A Container root keeps exactly one Layout row (no duplicate).
	box := NewInspector()
	box.SetSelection(&models.NodeJSON{Type: "Container", ID: "root", Props: map[string]interface{}{}})
	box.SetRootSelected(true)
	count := 0
	for _, r := range box.featuresRows() {
		if s, _ := r.Record["Field"].(string); s == "LayoutKind" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("Container root LayoutKind rows = %d, want 1 (no duplicate on roots)", count)
	}

	// The root row edits as a dropdown persisting to the shared "layout" key
	// the canvas/sourcetrip round-trip reads.
	in.SetSelection(&models.NodeJSON{Type: "MainPage", ID: "mainPage", Props: map[string]interface{}{}})
	in.SetRootSelected(true)
	in.setProp("LayoutKind", "Vertical")
	if got, _ := in.node.Props["layout"].(string); got != "Vertical" {
		t.Errorf("root Layout edit persisted as Props[%q] = %v, want layout=Vertical", storagePropKey("LayoutKind"), in.node.Props)
	}
	var layoutField InspectorField
	for _, r := range in.featuresRows() {
		if s, _ := r.Record["Field"].(string); s == "LayoutKind" {
			for _, f := range VariantFields("Container", "", nil) {
				if f.Name == "LayoutKind" {
					layoutField = f
				}
			}
		}
	}
	schema := widgetschemaFieldsFor("Container")
	cell := in.fieldValueCell("ip-test-root-layout", layoutField, schema["LayoutKind"])
	if _, ok := cell.(*inputs.ComboBox); !ok {
		t.Errorf("root Layout cell = %T, want *inputs.ComboBox (a dropdown, not a read-only label)", cell)
	}
}

func fieldNames(fs []InspectorField) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Name
	}
	return out
}

func optionNames(os []widgetschema.EnumOption) []string {
	out := make([]string, len(os))
	for i, o := range os {
		out[i] = o.Name
	}
	return out
}
