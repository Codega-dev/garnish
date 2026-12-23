package datasetio

import (
	"reflect"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

func allCatalogFieldsForTest() []glimcat.FieldSpec {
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

func reflectIsList(v any) bool {
	if v == nil {
		return false
	}
	k := reflect.TypeOf(v).Kind()
	return k == reflect.Slice || k == reflect.Array
}

func TestDefaultIsListMatchesReflect(t *testing.T) {
	for _, f := range allCatalogFieldsForTest() {
		want := reflectIsList(f.Default)
		if got := defaultIsList(f.Default); got != want {
			t.Errorf("%s default %#v: defaultIsList = %v, want %v", f.Name, f.Default, got, want)
		}
		for _, opt := range f.Options {
			want := reflectIsList(opt.Value)
			if got := defaultIsList(opt.Value); got != want {
				t.Errorf("%s option %q %#v: defaultIsList = %v, want %v", f.Name, opt.Label, opt.Value, got, want)
			}
		}
	}
}
