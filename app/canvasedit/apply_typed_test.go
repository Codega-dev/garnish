package canvasedit

import (
	"math"
	"reflect"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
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

func reflectAsFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case bool:
		return 0, false
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	default:
		rv := reflect.ValueOf(v)
		if rv.IsValid() && rv.CanInt() {
			return float64(rv.Int()), true
		}
		if rv.IsValid() && rv.CanFloat() {
			return rv.Float(), true
		}
		return 0, false
	}
}

func reflectEqualValue(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	af, oka := reflectAsFloat(a)
	bf, okb := reflectAsFloat(b)
	if oka && okb {
		return af == bf
	}
	return false
}

func TestAsFloatMatchesReflect(t *testing.T) {
	check := func(where string, v any) {
		got, gotOK := asFloat(v)
		want, wantOK := reflectAsFloat(v)
		same := got == want || (math.IsNaN(got) && math.IsNaN(want))
		if gotOK != wantOK || !same {
			t.Errorf("%s %#v: asFloat = (%v, %v), want (%v, %v)", where, v, got, gotOK, want, wantOK)
		}
	}
	for _, f := range allCatalogFieldsForTypedTest() {
		check(f.Name+" default", f.Default)
		for _, opt := range f.Options {
			check(f.Name+" option "+opt.Label, opt.Value)
		}
	}
}

func TestEqualValueMatchesReflect(t *testing.T) {
	check := func(where string, a, b any) {
		got := equalValue(a, b)
		want := reflectEqualValue(a, b)
		if got != want {
			t.Errorf("%s: equalValue(%#v, %#v) = %v, want %v", where, a, b, got, want)
		}
	}
	for _, f := range allCatalogFieldsForTypedTest() {
		check(f.Name+" self", f.Default, f.Default)
		for _, opt := range f.Options {
			check(f.Name+" option "+opt.Label+" self", opt.Value, opt.Value)
			check(f.Name+" option "+opt.Label+" vs default", f.Default, opt.Value)
		}
	}
}
