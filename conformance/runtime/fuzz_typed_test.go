package runtime

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	_ "example.com/garnish/app/catalog"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

func rawFuzzForTest(f glimcat.FieldSpec) []any {
	switch f.Type {
	case glimcat.FieldInt:
		return []any{-1, 0, 1000}
	case glimcat.FieldFloat:
		return []any{-1.0, 0.0, 1e4, math.NaN(), math.Inf(1), math.Inf(-1)}
	case glimcat.FieldBool:
		return []any{true, false}
	case glimcat.FieldString, glimcat.FieldIcon:
		return []any{"", strings.Repeat("x", 512), "a\nb\tc"}
	}
	return nil
}

func reflectFuzzValues(f glimcat.FieldSpec) []any {
	raw := rawFuzzForTest(f)
	if raw == nil {
		return nil
	}
	t := reflect.TypeOf(f.Default)
	out := make([]any, 0, len(raw))
	for _, x := range raw {
		if t == nil {
			out = append(out, x)
			continue
		}
		rv := reflect.ValueOf(x)
		if rv.Type().ConvertibleTo(t) {
			out = append(out, rv.Convert(t).Interface())
		}
	}
	return out
}

func sameFuzzValue(got, want any) bool {
	if reflect.TypeOf(got) != reflect.TypeOf(want) {
		return false
	}
	if want == nil {
		return got == nil
	}
	if reflect.ValueOf(want).Kind() == reflect.Float32 || reflect.ValueOf(want).Kind() == reflect.Float64 {
		g := reflect.ValueOf(got).Float()
		w := reflect.ValueOf(want).Float()
		if math.IsNaN(g) && math.IsNaN(w) {
			return true
		}
		return g == w
	}
	return reflect.DeepEqual(got, want)
}

func allCatalogFieldsForFuzzTest() []glimcat.FieldSpec {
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

func TestFuzzValuesMatchesReflectForEveryCatalogField(t *testing.T) {
	for _, f := range allCatalogFieldsForFuzzTest() {
		got := fuzzValues(f)
		want := reflectFuzzValues(f)
		if len(got) != len(want) {
			t.Errorf("%s (%v, %#v): %d fuzz values, want %d", f.Name, f.Type, f.Default, len(got), len(want))
			continue
		}
		for i := range got {
			if !sameFuzzValue(got[i], want[i]) {
				t.Errorf("%s (%v, %#v): value %d = %#v, want %#v", f.Name, f.Type, f.Default, i, got[i], want[i])
			}
		}
	}
}

func TestFuzzValuesNilDefaultKeepsRaw(t *testing.T) {
	got := fuzzValues(glimcat.FieldSpec{Name: "N", Type: glimcat.FieldInt})
	want := []any{-1, 0, 1000}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nil default fuzz = %#v, want %#v", got, want)
	}
}

func TestFuzzValuesEnumNotFuzzed(t *testing.T) {
	got := fuzzValues(glimcat.FieldSpec{Name: "E", Type: glimcat.FieldEnum, Default: 0})
	if len(got) != 0 {
		t.Errorf("enum field fuzz = %#v, want none", got)
	}
}

func TestFuzzValuesDropsUnconvertibleValues(t *testing.T) {
	got := fuzzValues(glimcat.FieldSpec{Name: "T", Type: glimcat.FieldString, Default: time.Time{}})
	if len(got) != 0 {
		t.Errorf("string fuzz over a time.Time default = %#v, want none", got)
	}
}
