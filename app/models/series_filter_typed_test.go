package models

import (
	"reflect"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/diagram"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/theme"
)

func allCatalogFieldsForTypedTest() []glimcat.FieldSpec {
	var out []glimcat.FieldSpec
	out = append(out, glimcat.CommonFields()...)
	for _, w := range glimcat.All() {
		out = append(out, w.AllFields()...)
		for _, ck := range w.ChildKinds {
			out = append(out, ck.Specs...)
		}
	}
	return out
}

func reflectSeriesWidgetValue(v any) (string, bool) {
	if s, ok := seriesScalar(v); ok {
		return s, true
	}
	if rv := reflect.ValueOf(v); rv.IsValid() && rv.Kind() == reflect.String {
		return rv.String(), true
	}
	return "", false
}

func TestSeriesWidgetValueMatchesReflect(t *testing.T) {
	check := func(where string, v any) {
		got, gotOK := seriesWidgetValue(v)
		want, wantOK := reflectSeriesWidgetValue(v)
		if got != want || gotOK != wantOK {
			t.Errorf("%s %#v: seriesWidgetValue = (%q, %v), want (%q, %v)", where, v, got, gotOK, want, wantOK)
		}
	}
	for _, f := range allCatalogFieldsForTypedTest() {
		check(f.Name+" default", f.Default)
		for _, opt := range f.Options {
			check(f.Name+" option "+opt.Label, opt.Value)
		}
	}
}

func TestSeriesWidgetValueNamedStrings(t *testing.T) {
	for _, v := range []any{
		charts.ScatterDrag("pan"),
		data.Key("row-1"),
		diagram.Kind("class"),
		diagram.ParticipantKind("actor"),
		diagram.Shape("box"),
		diagram.XYOrientation("vertical"),
		editors.MetaExportFlag("exported"),
		editors.MetaFieldType("string"),
		editors.MetaStandard("section"),
		files.Ref("main"),
		theme.ColorToken("primary"),
		theme.DimToken("gap"),
	} {
		got, ok := seriesWidgetValue(v)
		if !ok || got == "" {
			t.Errorf("seriesWidgetValue(%#v) = (%q, %v), want its text", v, got, ok)
		}
	}
}

// Every named string type a catalog output returns must be understood by
// seriesWidgetValue's type switch.
func TestSeriesWidgetValueKnowsEveryCatalogOutputNamedString(t *testing.T) {
	for _, w := range glimcat.All() {
		if len(w.Outputs) == 0 {
			continue
		}
		if w.New == nil {
			t.Fatalf("%s declares outputs but has no constructor", w.Name)
		}
		inst := w.New("typed-output-probe-" + w.Name)
		rt := reflect.TypeOf(inst)
		for _, o := range w.Outputs {
			m, ok := rt.MethodByName(o.Accessor)
			if !ok {
				t.Fatalf("%s.%s: output accessor %s not found on %v", w.Name, o.Field, o.Accessor, rt)
			}
			out := m.Type.Out(0)
			if out.Kind() != reflect.String || out.PkgPath() == "" {
				continue
			}
			zero := reflect.Zero(out).Interface()
			if _, ok := seriesWidgetValue(zero); !ok {
				t.Errorf("%s.%s returns named string type %s, which seriesWidgetValue does not handle", w.Name, o.Field, out)
			}
		}
	}
}
