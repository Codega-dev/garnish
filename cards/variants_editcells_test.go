package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestEveryCatalogFieldBuildsACell builds, for every field of every catalog
// widget, the property rows the designer offers for it: the inspector's and
// the variants editor's. It pins the rule that keeps a row from handing the
// field's Set a value of another type: a field whose Default is not the Go type
// its FieldType's editor writes (a FieldString whose Default is a list, a
// struct or a time; glimmer declares the Go types no FieldType carries that
// way, per its catalog-save-access rule) is read-only. No field is excluded by
// name.
//
// Skipped under -short: the walk instantiates every catalog widget.
func TestEveryCatalogFieldBuildsACell(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped under -short; builds a row for every field of every catalog widget")
	}
	in := NewInspector()
	in.node = nil // the rows must show the field's own default, not the sample node's props
	common := catalog.CommonFields()
	mismatches := 0
	for _, w := range catalog.All() {
		if w.New == nil {
			continue // a kind-only entry: nothing to instantiate
		}
		specs := append(append([]catalog.FieldSpec{}, w.AllFields()...), common...)
		for _, kk := range w.ChildKinds {
			specs = append(specs, kk.Specs...)
		}
		schema := widgetschemaFieldsFor(w.Name)
		for _, f := range specs {
			t.Run(w.Name+"."+f.Name, func(t *testing.T) {
				row := inspectorRow(in, f, schema[f.Name])
				if defaultTypeMismatch(f) && f.Type != catalog.FieldEnum {
					mismatches++
					if !row.ReadOnly {
						t.Errorf("the inspector row for %s.%s is editable, but its Default (%T) is not the type its editor writes", w.Name, f.Name, f.Default)
					}
				}
				buildGrid(t, row)
			})
		}

		v := NewVariants()
		v.base = w.Name
		byName := map[string]catalog.FieldSpec{}
		for _, f := range w.AllFields() {
			byName[f.Name] = f
		}
		t.Run(w.Name+" variant rows", func(t *testing.T) {
			rows := append(v.fieldsRows(), v.styleFieldRows(true)...)
			for _, row := range rows {
				if f, ok := byName[row.Field.Name]; ok && defaultTypeMismatch(f) && !row.ReadOnly {
					t.Errorf("the variants row for %s.%s is editable, but its Default (%T) is not the type its editor writes", w.Name, f.Name, f.Default)
				}
			}
			buildGrid(t, rows...)
		})
	}
	if mismatches == 0 {
		t.Error("no catalog field has a Default its editor cannot write; the walk no longer tests the rule")
	}
}

// inspectorRow is the inspector's row for f, addressed as the inspector
// addresses a variant field: Default and Value both the declared default.
func inspectorRow(in *Inspector, f catalog.FieldSpec, sf widgetschema.Field) inputs.PropertyRow {
	return in.fieldProperty("t", InspectorField{Name: f.Name, Label: f.Label, Type: f.Type, Default: f.Default, Value: f.Default}, sf)
}

// buildGrid lays the rows out in a PropertyGrid, which builds their cells; a
// panic fails the test.
func buildGrid(t *testing.T, rows ...inputs.PropertyRow) {
	t.Helper()
	g := inputs.NewPropertyGrid("pg")
	g.SetSource(inputs.NewPropertySliceSource(rows...))
	g.Measure(render.Constraints{MaxW: 400, MaxH: 2000})
	g.Layout(render.Rect{W: 400, H: 2000})
}

// defaultTypeMismatch reports whether f.Default carries a Go type the editor
// for f.Type cannot represent. A nil Default has no type to disagree with; an
// enum with no options and a func field have no determinate committed type.
func defaultTypeMismatch(f catalog.FieldSpec) bool {
	if f.Default == nil {
		return false
	}
	want, ok := editorGoType(f.Type, f)
	if !ok {
		return false
	}
	return reflect.TypeOf(f.Default) != want
}

// editorGoType returns the Go type the editor for ft commits, and whether that
// type is determinate. Enum fields commit their concrete enum type (taken from
// the first option's value); func fields have no editor.
func editorGoType(ft catalog.FieldType, f catalog.FieldSpec) (reflect.Type, bool) {
	switch ft {
	case catalog.FieldString, catalog.FieldIcon:
		return reflect.TypeOf(""), true
	case catalog.FieldBool:
		return reflect.TypeOf(false), true
	case catalog.FieldInt:
		return reflect.TypeOf(0), true
	case catalog.FieldFloat:
		return reflect.TypeOf(float64(0)), true
	case catalog.FieldColor:
		return reflect.TypeOf(theme.ColorValue{}), true
	case catalog.FieldDim:
		return reflect.TypeOf(theme.DimValue{}), true
	case catalog.FieldEnum:
		if len(f.Options) > 0 && f.Options[0].Value != nil {
			return reflect.TypeOf(f.Options[0].Value), true
		}
		return nil, false
	case catalog.FieldFunc:
		return nil, false
	}
	return nil, false
}
