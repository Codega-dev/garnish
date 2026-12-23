package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

func allCatalogFieldsForTypedTest() []catalog.FieldSpec {
	var out []catalog.FieldSpec
	out = append(out, catalog.CommonFields()...)
	for _, w := range catalog.All() {
		out = append(out, w.AllFields()...)
		for _, ck := range w.ChildKinds {
			out = append(out, ck.Specs...)
		}
	}
	return out
}

func reflectEnumMatchesSchema(f InspectorField, sf widgetschema.Field) bool {
	if f.Type != catalog.FieldEnum || f.Default == nil || sf.GoType == "" {
		return true
	}
	if _, ok := f.Default.(string); ok {
		return true
	}
	return reflect.TypeOf(f.Default).String() == sf.GoType
}

func reflectDefaultMatchesEditorType(ft catalog.FieldType, def any) bool {
	if def == nil {
		return true
	}
	dt := reflect.TypeOf(def)
	switch ft {
	case catalog.FieldString, catalog.FieldIcon:
		return dt == reflect.TypeOf("")
	case catalog.FieldBool:
		return dt == reflect.TypeOf(false)
	case catalog.FieldInt:
		return dt == reflect.TypeOf(0)
	case catalog.FieldFloat:
		return dt == reflect.TypeOf(float64(0))
	case catalog.FieldColor:
		return dt == reflect.TypeOf(theme.ColorValue{})
	case catalog.FieldGradient:
		return dt == reflect.TypeOf(theme.GradientValue{})
	case catalog.FieldDim:
		return dt == reflect.TypeOf(theme.DimValue{})
	default:
		return true
	}
}

func reflectEditorTypeMatchesDefault(f catalog.FieldSpec) bool {
	if f.Default == nil {
		return true
	}
	if f.Type == catalog.FieldEnum {
		if len(f.Options) == 0 || f.Options[0].Value == nil {
			return true
		}
		return reflect.TypeOf(f.Default) == reflect.TypeOf(f.Options[0].Value)
	}
	return reflectDefaultMatchesEditorType(f.Type, f.Default)
}

func TestEnumMatchesSchemaMatchesReflect(t *testing.T) {
	for _, w := range catalog.All() {
		schema := widgetschemaFieldsFor(w.Name)
		for _, f := range w.AllFields() {
			if f.Type != catalog.FieldEnum {
				continue
			}
			inf := InspectorField{Name: f.Name, Label: f.Label, Type: f.Type, Default: f.Default, Value: f.Default}
			sf := schema[f.Name]
			got := enumMatchesSchema(inf, sf)
			want := reflectEnumMatchesSchema(inf, sf)
			if got != want {
				t.Errorf("enumMatchesSchema(%s.%s, %q) = %v, want %v", w.Name, f.Name, sf.GoType, got, want)
			}
		}
	}
}

func TestEditorTypeMatchesDefaultMatchesReflect(t *testing.T) {
	for _, f := range allCatalogFieldsForTypedTest() {
		if got, want := editorTypeMatchesDefault(f), reflectEditorTypeMatchesDefault(f); got != want {
			t.Errorf("editorTypeMatchesDefault(%s %#v) = %v, want %v", f.Name, f.Default, got, want)
		}
	}
}

func TestDefaultMatchesEditorTypeMatchesReflect(t *testing.T) {
	for _, f := range allCatalogFieldsForTypedTest() {
		if got, want := defaultMatchesEditorType(f.Type, f.Default), reflectDefaultMatchesEditorType(f.Type, f.Default); got != want {
			t.Errorf("defaultMatchesEditorType(%s %v %#v) = %v, want %v", f.Name, f.Type, f.Default, got, want)
		}
	}
}

func TestWidgetschemaFieldsForMatchesConcreteTypeKey(t *testing.T) {
	for _, w := range catalog.All() {
		if w.New == nil {
			continue
		}
		want := map[string]bool{}
		for _, f := range widgetschema.BaseWidgetSchema.ConfigFields {
			want[f.Name] = true
		}
		key := reflect.TypeOf(w.New("typed-schema-probe")).String()
		if s, ok := widgetschema.WidgetRegistry[key]; ok {
			for _, f := range s.ConfigFields {
				want[f.Name] = true
			}
		}
		got := widgetschemaFieldsFor(w.Name)
		if len(got) != len(want) {
			t.Errorf("widgetschemaFieldsFor(%s) has %d fields, want %d", w.Name, len(got), len(want))
		}
		for name := range want {
			if _, ok := got[name]; !ok {
				t.Errorf("widgetschemaFieldsFor(%s) missing schema field %q", w.Name, name)
			}
		}
	}
}
