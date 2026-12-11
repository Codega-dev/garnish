package widgetschema

import "testing"

func TestBaseSchemaHasShape(t *testing.T) {
	for _, f := range BaseWidgetSchema.ConfigFields {
		if f.Name != "Shape" {
			continue
		}
		if !f.MethodBacked {
			t.Error("Shape not MethodBacked")
		}
		want := []string{"ShapeInherit", "Sharp", "Soft", "Pill"}
		if len(f.EnumOptions) != len(want) {
			t.Fatalf("options = %+v", f.EnumOptions)
		}
		for i, o := range f.EnumOptions {
			if o.Name != want[i] || o.Value != int64(i) {
				t.Errorf("option %d = %+v", i, o)
			}
		}
		return
	}
	t.Fatal("no Shape field")
}
