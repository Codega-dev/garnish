package sourcetrip

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/widgetschema"
)

// TestCtorFieldsNamesTheArgumentFields pins the exported table against the
// constructors it describes: each type's argument field, nil for a type whose
// constructor carries none, and nil for a type with no constructor at all.
func TestCtorFieldsNamesTheArgumentFields(t *testing.T) {
	for typeName, want := range map[string][]string{
		"*inputs.Button":      {"Text"},
		"*inputs.Label":       {"Text"},
		"*inputs.Accordion":   {"Title"},
		"*inputs.Notice":      {"Body"},
		"*inputs.ComboBox":    {"Options"},
		"*inputs.Checkbox":    {"Options"},
		"*inputs.RadioButton": {"Options"},
		"*inputs.ButtonGroup": nil,
		"*inputs.NoSuchType":  nil,
	} {
		if got := CtorFields(typeName); !reflect.DeepEqual(got, want) {
			t.Errorf("CtorFields(%s) = %v, want %v", typeName, got, want)
		}
	}
}

// TestCtorFieldsAreWrittenOnceAsTheArgument pins that the table is the one the
// writer uses: every field CtorFields names is a registry field of its type,
// and an emit carrying a value for it writes the value into the constructor
// call and no separate field or setter line.
func TestCtorFieldsAreWrittenOnceAsTheArgument(t *testing.T) {
	values := map[string]interface{}{
		"Text":    "Ctor value",
		"Title":   "Ctor value",
		"Body":    "Ctor value",
		"Options": []interface{}{"Ctor value"},
	}
	for typeName := range widgetschema.Constructors {
		fields := CtorFields(typeName)
		if len(fields) == 0 {
			continue
		}
		known := map[string]bool{}
		for _, f := range widgetschema.WidgetRegistry[typeName].ConfigFields {
			known[f.Name] = true
		}
		props := map[string]interface{}{}
		for _, f := range fields {
			if !known[f] {
				t.Errorf("%s: CtorFields names %s, which is not a registry field", typeName, f)
			}
			v, ok := values[f]
			if !ok {
				t.Fatalf("%s: no test value for constructor field %s", typeName, f)
			}
			props[f] = v
		}
		lines, _, _ := Emit(typeName, "w", "w", props)
		if len(lines) == 0 || !strings.Contains(lines[0], `"Ctor value"`) {
			t.Errorf("%s: the constructor call does not carry the value: %q", typeName, lines)
		}
		for _, l := range lines[1:] {
			for _, f := range fields {
				if strings.HasPrefix(l, "w."+f+" ") || strings.HasPrefix(l, "w.Set"+f+"(") {
					t.Errorf("%s: %s is written again after the constructor: %q", typeName, f, l)
				}
			}
		}
	}
}
