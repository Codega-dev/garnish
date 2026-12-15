package cards

import (
	"reflect"
	"strconv"
	"testing"

	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestEveryCatalogFieldBuildsACell builds, for every field of every catalog
// widget, both editor cells the designer offers for it — the variants editor's
// (owned and built-in) and the inspector's — and pins the rule that keeps a
// cell from handing the field's Set a value of another type: a field whose
// Default is not the Go type its FieldType's editor writes (a FieldString
// whose Default is a list, a struct or a time, for one — glimmer declares the
// Go types no FieldType carries that way, per its catalog-save-access rule)
// gets a read-only cell or no cell at all, never an editor that commits on
// edit. No field is excluded by name.
//
// Skipped under -short: the walk instantiates every catalog widget and builds
// a cell per field.
func TestEveryCatalogFieldBuildsACell(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped under -short; builds a cell for every field of every catalog widget")
	}
	v := NewVariants()
	in := NewInspector()
	in.node = nil // the cells must show the field's own default, not the sample node's props
	common := catalog.CommonFields()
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
				checkFieldCellBuilds(t, v, in, w.Name, f, schema[f.Name])
			})
		}
	}
}

// checkFieldCellBuilds builds one field's cells and applies the type rule:
// neither cell may panic, and a field whose Default the editor cannot write
// gets a read-only cell or none.
func checkFieldCellBuilds(t *testing.T, v *Variants, in *Inspector, widget string, f catalog.FieldSpec, sf widgetschema.Field) {
	t.Helper()
	mismatch := defaultTypeMismatch(f)
	for _, owned := range []bool{true, false} {
		cell := buildVariantsCell(t, v, widget, f, sf, owned)
		if mismatch {
			assertReadOnlyCell(t, "variants editor", widget, f, cell)
		}
	}
	cell := buildInspectorCell(t, in, widget, f, sf)
	if mismatch {
		assertReadOnlyCell(t, "inspector", widget, f, cell)
	}
}

// buildVariantsCell builds the variants editor's value cell for f. A panic is
// reported and the cell treated as absent, so one bad field does not stop the
// walk.
func buildVariantsCell(t *testing.T, v *Variants, widget string, f catalog.FieldSpec, sf widgetschema.Field, owned bool) (cell core.Widget) {
	t.Helper()
	id := "cell-" + f.Name
	defer func() {
		if r := recover(); r != nil {
			cell = nil
			t.Errorf("variants editor cell for %s.%s panicked (owned=%v): %v", widget, f.Name, owned, r)
		}
	}()
	return v.fieldValueEditor(id, f, sf, f.Default, owned, func(any) {})
}

// buildInspectorCell builds the inspector's value cell for f, addressed as the
// inspector addresses a variant field: Default and Value both the field's
// declared default.
func buildInspectorCell(t *testing.T, in *Inspector, widget string, f catalog.FieldSpec, sf widgetschema.Field) (cell core.Widget) {
	t.Helper()
	id := "cell-" + f.Name
	defer func() {
		if r := recover(); r != nil {
			cell = nil
			t.Errorf("inspector cell for %s.%s panicked: %v", widget, f.Name, r)
		}
	}()
	return in.fieldValueCell(id, InspectorField{
		Name:    f.Name,
		Label:   f.Label,
		Type:    f.Type,
		Default: f.Default,
		Value:   f.Default,
	}, sf)
}

// assertReadOnlyCell pins that a field the editor cannot write got a read-only
// cell or none: a label, a disabled checkbox, or no cell — never a control
// that commits on edit.
func assertReadOnlyCell(t *testing.T, where, widget string, f catalog.FieldSpec, cell core.Widget) {
	t.Helper()
	switch c := cell.(type) {
	case nil:
		return
	case *inputs.Label:
		return
	case *inputs.Checkbox:
		if !c.Enabled {
			return
		}
	}
	t.Errorf("%s built an editable cell for %s.%s, whose Default (%T) is not the type its %s editor writes; the cell must be read-only or absent",
		where, widget, f.Name, f.Default, fieldTypeName(f.Type))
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

// fieldTypeName names a catalog FieldType for a failure message.
func fieldTypeName(ft catalog.FieldType) string {
	switch ft {
	case catalog.FieldString:
		return "FieldString"
	case catalog.FieldBool:
		return "FieldBool"
	case catalog.FieldInt:
		return "FieldInt"
	case catalog.FieldFloat:
		return "FieldFloat"
	case catalog.FieldColor:
		return "FieldColor"
	case catalog.FieldEnum:
		return "FieldEnum"
	case catalog.FieldFunc:
		return "FieldFunc"
	case catalog.FieldDim:
		return "FieldDim"
	case catalog.FieldIcon:
		return "FieldIcon"
	}
	return "FieldType(" + strconv.Itoa(int(ft)) + ")"
}