package widgetschema

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestRegistry_NotEmpty is a coarse smoke check: the generated registry
// should contain entries for the widgets the inspector definitely needs.
// If genwidgetschema breaks (or scanPackages goes stale), this catches it.
func TestRegistry_NotEmpty(t *testing.T) {
	required := []string{
		"*inputs.Button",
		"*inputs.TextInput",
		"*inputs.Slider",
		"*inputs.Checkbox",
		"*inputs.Container",
		"*inputs.Label",
	}
	for _, k := range required {
		if _, ok := WidgetRegistry[k]; !ok {
			t.Errorf("WidgetRegistry missing %q", k)
		}
	}
}

// TestStyleSchema_HasCoreFields locks in that Style's notable fields make
// it through. If render.Style adds a field, the generator should pick it
// up and the next regen will surface it here too.
func TestStyleSchema_HasCoreFields(t *testing.T) {
	want := map[string]bool{
		"BackgroundColor": false,
		"Padding":         false,
		"BorderWidth":     false,
	}
	for _, f := range StyleSchema.ConfigFields {
		if _, ok := want[f.Name]; ok {
			want[f.Name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("StyleSchema missing field %q", name)
		}
	}
}

// TestSchemaHasSkeletonUnitsAndChipInputPlaceholder pins the fields glimmer
// added after the last registry seed: Skeleton's unit dimensions and
// ChipInput's method-backed Placeholder.
func TestSchemaHasSkeletonUnitsAndChipInputPlaceholder(t *testing.T) {
	skeleton, ok := WidgetRegistry["*inputs.Skeleton"]
	if !ok {
		t.Fatal("WidgetRegistry missing *inputs.Skeleton")
	}
	for _, want := range []struct {
		name   string
		goType string
	}{
		{"WidthUnits", "float64"},
		{"HeightUnits", "float64"},
	} {
		found := false
		for _, f := range skeleton.ConfigFields {
			if f.Name == want.name {
				found = true
				if f.GoType != want.goType {
					t.Errorf("Skeleton.%s GoType = %q, want %q", want.name, f.GoType, want.goType)
				}
				break
			}
		}
		if !found {
			t.Errorf("Skeleton schema missing field %q", want.name)
		}
	}

	chipInput, ok := WidgetRegistry["*inputs.ChipInput"]
	if !ok {
		t.Fatal("WidgetRegistry missing *inputs.ChipInput")
	}
	found := false
	for _, f := range chipInput.ConfigFields {
		if f.Name == "Placeholder" {
			found = true
			if !f.MethodBacked {
				t.Error("ChipInput.Placeholder is not MethodBacked")
			}
			break
		}
	}
	if !found {
		t.Error("ChipInput schema missing field Placeholder")
	}
}

// TestButtonSchema_RoundTrip exercises a real Get/Set on a real widget so
// we'd catch a renamed Glimmer field at test time (the generated closures
// would no longer compile, in fact — this test is belt + suspenders).
func TestButtonSchema_RoundTrip(t *testing.T) {
	btn := inputs.NewButton("test", "")
	schema := WidgetRegistry["*inputs.Button"]
	var textField *Field
	for i := range schema.ConfigFields {
		if schema.ConfigFields[i].Name == "Text" {
			textField = &schema.ConfigFields[i]
			break
		}
	}
	if textField == nil {
		t.Fatal("Button schema missing Text field")
	}
	textField.Set(btn, "hello")
	got := textField.Get(btn)
	if s, _ := got.(string); s != "hello" {
		t.Errorf("Get after Set: got %q, want %q", s, "hello")
	}
}

// TestStyleSchema_NilStyleNoPanic verifies the nil-safe Get/Set in the
// generated StyleSchema closures don't panic when a widget hasn't had a
// Style attached yet.
func TestStyleSchema_NilStyleNoPanic(t *testing.T) {
	btn := inputs.NewButton("test", "")
	// Force a fresh widget into a known no-Style state.
	btn.SetStyle(nil)
	for _, f := range StyleSchema.ConfigFields {
		_ = f.Get(btn) // must not panic; returns nil
		// Set is intentionally a no-op when Style() is nil.
		f.Set(btn, zeroValueForGoType(f.GoType))
	}
}

func zeroValueForGoType(goType string) any {
	switch goType {
	case "string":
		return ""
	case "int":
		return 0
	case "bool":
		return false
	case "float64":
		return 0.0
	}
	// For pointer/struct types the no-op-on-nil-Style codepath ensures
	// we never actually read this; nil is fine.
	var v any = (*render.Style)(nil)
	_ = v
	return nil
}
