package pages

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

func reflectIntValue(v any) (int64, bool) {
	rv := reflect.ValueOf(v)
	if rv.IsValid() && rv.Kind() >= reflect.Int && rv.Kind() <= reflect.Int64 {
		return rv.Int(), true
	}
	return 0, false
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

func TestEnumIntValueMatchesReflect(t *testing.T) {
	check := func(where string, v any) {
		got, gotOK := enumIntValue(v)
		want, wantOK := reflectIntValue(v)
		if gotOK != wantOK || (gotOK && got != want) {
			t.Errorf("%s %#v: enumIntValue = (%d, %v), want (%d, %v)", where, v, got, gotOK, want, wantOK)
		}
	}
	for _, f := range allCatalogFieldsForTest() {
		check(f.Name+" default", f.Default)
		for _, opt := range f.Options {
			check(f.Name+" option "+opt.Label, opt.Value)
		}
	}
}

func TestBindablePropsMatchesReflect(t *testing.T) {
	for _, w := range glimcat.All() {
		var want []string
		for _, f := range w.Fields {
			if f.Type != glimcat.FieldString && f.Type != glimcat.FieldIcon && f.Type != glimcat.FieldBool && f.Type != glimcat.FieldInt {
				continue
			}
			if f.Default != nil && reflectIsList(f.Default) {
				continue
			}
			want = append(want, f.Name)
		}
		var got []string
		for _, f := range bindableProps(w.Name) {
			got = append(got, f.Name)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("bindableProps(%s) = %v, want %v", w.Name, got, want)
		}
	}
}
