package enumcodec

import (
	"testing"

	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/datetime"
)

// TestEveryEnumHasCodec fails if the widget schema reports an enum GoType (a
// field with EnumOptions) that has no registered codec — the guard against the
// registry drifting out of sync with the schema.
func TestEveryEnumHasCodec(t *testing.T) {
	check := func(fs []widgetschema.Field) {
		for _, f := range fs {
			if len(f.EnumOptions) > 0 && !Registered(f.GoType) {
				t.Errorf("enum GoType %q (field %q) has no codec — add register[%s](%q) in enumcodec.go",
					f.GoType, f.Name, f.GoType, f.GoType)
			}
		}
	}
	check(widgetschema.BaseWidgetSchema.ConfigFields)
	for _, s := range widgetschema.WidgetRegistry {
		check(s.ConfigFields)
	}
}

// TestOrdinalRoundTrip: FromOrdinal then Ordinal returns the input ordinal.
func TestOrdinalRoundTrip(t *testing.T) {
	for _, goType := range []string{"theme.ButtonSize", "inputs.Overflow", "inputs.WidgetColor"} {
		for i := 0; i < 3; i++ {
			v, ok := FromOrdinal(goType, i)
			if !ok {
				t.Fatalf("FromOrdinal(%q,%d): not registered", goType, i)
			}
			got, ok := Ordinal(goType, v)
			if !ok || got != i {
				t.Errorf("round-trip %q ordinal %d → %v → %d", goType, i, v, got)
			}
		}
	}
}

// TestDatetimeModeRegistered: the DateRangePicker's PickerMode Feature enum has a
// codec; Toolbar encodes to its ordinal and decodes back.
func TestDatetimeModeRegistered(t *testing.T) {
	if !Registered("datetime.Mode") {
		t.Fatal("datetime.Mode is not registered")
	}
	if v, ok := FromOrdinal("datetime.Mode", int(datetime.Toolbar)); !ok || v != datetime.Toolbar {
		t.Fatalf("FromOrdinal(Toolbar) = %v, %v", v, ok)
	}
	n, ok := Ordinal("datetime.Mode", datetime.Toolbar)
	if !ok || n != int(datetime.Toolbar) {
		t.Fatalf("Ordinal(Toolbar) = %d, %v", n, ok)
	}
}
