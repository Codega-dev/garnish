package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestBindPluginFieldRow_OrderAndOmission pins the field-row template:
// title, cell, doc in form order, with nil widgets omitted (editable
// native inputs carry their own label and helper, so they render no
// caption rows).
func TestBindPluginFieldRow_OrderAndOmission(t *testing.T) {
	box := NewPluginFieldRow("cfg-row")
	title := inputs.NewLabel("cfg-title-X", "X")
	cell := inputs.NewLabel("cfg-val-X", "v")
	doc := inputs.NewLabel("cfg-doc-X", "d")
	BindPluginFieldRow(box, title, cell, doc)
	kids := box.Children()
	if len(kids) != 3 || kids[0] != core.Widget(title) || kids[1] != core.Widget(cell) || kids[2] != core.Widget(doc) {
		t.Fatalf("row children = %v, want title/cell/doc in order", kids)
	}
	// An editable native input binds no captions.
	BindPluginFieldRow(box, nil, cell, nil)
	kids = box.Children()
	if len(kids) != 1 || kids[0] != core.Widget(cell) {
		t.Fatalf("row children after rebind = %v, want just the cell", kids)
	}
}

// TestBuildPluginFormChrome_DeclaresAll pins the form chrome: hint,
// banner, rows host, status and save in form order under the outer.
func TestBuildPluginFormChrome_DeclaresAll(t *testing.T) {
	c := NewPluginConfig("cfg-chrome")
	var saved bool
	c.SetOnSave(func(map[string]any) { saved = true })
	if len(c.Children()) != 5 {
		t.Fatalf("chrome children = %d, want hint/banner/host/status/save", len(c.Children()))
	}
	for _, id := range []string{"cfg-chrome-empty", "cfg-chrome-offline", "cfg-chrome-rows", "cfg-chrome-status", "cfg-chrome-save"} {
		if core.FindByID(c, id) == nil {
			t.Errorf("chrome missing %q", id)
		}
	}
	if c.host == nil || c.saveBtn == nil || c.status == nil {
		t.Fatal("chrome refs must resolve")
	}
	save, _ := core.FindByID(c, "cfg-chrome-save").(*inputs.Button)
	if save == nil {
		t.Fatal("save button missing from the declared chrome")
	}
	save.TriggerClick()
	if !saved {
		t.Error("save must fire the commit hook")
	}
}

// TestPluginConfig_StampedRowIDs pins the stamped row shells' ids: one
// shell per schema field in schema order (several), then fewer after a
// reseed, then none for the empty schema.
func TestPluginConfig_StampedRowIDs(t *testing.T) {
	c := NewPluginConfig("cfg-ids")
	c.SetSchema(configTestFields()[:3], map[string]any{}, nil, true)
	host, _ := core.FindByID(c, "cfg-ids-rows").(*inputs.Container)
	if host == nil {
		t.Fatal("stamped rows host missing")
	}
	kids := host.Children()
	if len(kids) != 3 {
		t.Fatalf("stamped rows = %d, want 3", len(kids))
	}
	for i, k := range kids {
		id := k.ID()
		if len(id) < len("cfg-ids-field-") || id[:len("cfg-ids-field-")] != "cfg-ids-field-" {
			t.Errorf("row %d id = %q, want cfg-ids-field-* shell", i, id)
		}
	}
	if core.FindByID(host, "cfg-ids-val-MODEL_DIR") == nil {
		t.Error("first stamped row is not MODEL_DIR")
	}
	// Fewer: a reseed restamps the host around the new fields.
	c.SetSchema(configTestFields()[:1], map[string]any{}, nil, true)
	kids = host.Children()
	if len(kids) != 1 {
		t.Fatalf("stamped rows after reseed = %d, want 1", len(kids))
	}
	if kids[0].ID()[:len("cfg-ids-field-")] != "cfg-ids-field-" {
		t.Errorf("reseeded row id = %q, want cfg-ids-field-* shell", kids[0].ID())
	}
	if core.FindByID(host, "cfg-ids-val-MODEL_DIR") == nil {
		t.Error("reseeded host lost MODEL_DIR")
	}
	// None: the empty schema shows no rows.
	c.SetSchema(nil, nil, nil, true)
	if n := len(host.Children()); n != 0 {
		t.Errorf("stamped rows for empty schema = %d, want none", n)
	}
}
