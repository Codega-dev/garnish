package sourcetrip

import (
	"reflect"
	"sort"
	"testing"

	"example.com/garnish/app/widgetschema"
)

// TestSetterDispatchMatchesReflectiveRule is the oracle for the generated
// Field.CallSetter dispatch: for every registry type with a constructor, and
// every field with a Get and no Element, it recomputes the old reflective
// rule (MethodByName("Set"+Name) valid, one non-variadic parameter, declared
// type assignable to it) from the field's declared reflect type and asserts
// CallSetter != nil gives the same answer. A qualifying CallSetter must
// accept the field's own current value and reject an unrelated type.
//
// reflect is used here because this is a test; production code must not.
func TestSetterDispatchMatchesReflectiveRule(t *testing.T) {
	var typeNames []string
	for typeName := range widgetschema.WidgetRegistry {
		typeNames = append(typeNames, typeName)
	}
	sort.Strings(typeNames)
	for _, typeName := range typeNames {
		schema := widgetschema.WidgetRegistry[typeName]
		ctor, ok := widgetschema.Constructors[typeName]
		if !ok {
			t.Logf("no constructor, not covered: %s", typeName)
			continue
		}
		w := ctor("oracle")
		rv := reflect.ValueOf(w)
		for _, f := range schema.ConfigFields {
			if f.Get == nil || len(f.Element) > 0 {
				continue
			}
			declared, ok := declaredFieldType(rv, w, f)
			if !ok {
				t.Errorf("%s.%s: cannot determine declared type", typeName, f.Name)
				continue
			}
			want := reflectiveSetterRule(rv, f.Name, declared)
			if (f.CallSetter != nil) != want {
				t.Errorf("%s.%s: CallSetter != nil = %v, reflective rule = %v",
					typeName, f.Name, f.CallSetter != nil, want)
				continue
			}
			if !want {
				continue
			}
			cur := f.Get(w)
			if cur == nil {
				continue // nil interface: nothing to feed back
			}
			if !f.CallSetter(w, cur) {
				t.Errorf("%s.%s: CallSetter(w, f.Get(w)) = false, want true",
					typeName, f.Name)
			}
			if f.CallSetter(w, struct{}{}) {
				t.Errorf("%s.%s: CallSetter(w, struct{}{}) = true, want false",
					typeName, f.Name)
			}
		}
	}
}

// declaredFieldType returns the field's declared type: the struct field's
// type for plain fields, the getter's result type for method-backed fields.
func declaredFieldType(rv reflect.Value, w interface{}, f widgetschema.Field) (reflect.Type, bool) {
	if f.MethodBacked {
		m := rv.MethodByName(f.Name)
		if !m.IsValid() || m.Type().NumOut() != 1 {
			return nil, false
		}
		return m.Type().Out(0), true
	}
	sf := rv.Elem().FieldByName(f.Name)
	if !sf.IsValid() {
		return nil, false
	}
	return sf.Type(), true
}

// reflectiveSetterRule recomputes the old applySetterMethod admission rule:
// a "Set<Name>" method exists, takes exactly one non-variadic argument, and
// the field's declared type is assignable to it.
func reflectiveSetterRule(rv reflect.Value, name string, declared reflect.Type) bool {
	m := rv.MethodByName("Set" + name)
	if !m.IsValid() {
		return false
	}
	mt := m.Type()
	if mt.NumIn() != 1 || mt.IsVariadic() {
		return false
	}
	return declared.AssignableTo(mt.In(0))
}
