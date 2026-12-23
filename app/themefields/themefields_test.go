package themefields

import (
	"image/color"
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func kindOf(t reflect.Type) (Kind, bool) {
	switch {
	case t == reflect.TypeOf(color.RGBA{}):
		return KindColor, true
	case t == reflect.TypeOf(render.ShapeRole(0)):
		return KindShape, true
	case t.Kind() == reflect.Int:
		return KindInt, true
	case t.Kind() == reflect.Float64:
		return KindFloat, true
	}
	return 0, false
}

// TestFieldsCoverTokensInOrder uses reflection on theme.Tokens to check that
// the generated list names every exported token field in declaration order.
// The only exported fields with no token kind are the three array tables.
func TestFieldsCoverTokensInOrder(t *testing.T) {
	noKind := map[string]bool{
		"Categorical":      true,
		"UITextStyles":     true,
		"EditorTextStyles": true,
	}
	tokensType := reflect.TypeOf(theme.Tokens{})
	var want []Field
	for i := 0; i < tokensType.NumField(); i++ {
		f := tokensType.Field(i)
		if !f.IsExported() {
			continue
		}
		kind, ok := kindOf(f.Type)
		if !ok {
			if !noKind[f.Name] {
				t.Errorf("theme.Tokens.%s (%s) has no themefields kind; extend genthemefields or the list", f.Name, f.Type)
			}
			continue
		}
		want = append(want, Field{Name: f.Name, Kind: kind})
	}
	if !reflect.DeepEqual(Fields, want) {
		t.Errorf("Fields does not match theme.Tokens in declaration order:\n got %v\nwant %v", Fields, want)
	}
}

// TestReadersReturnTokenValues checks every generated reader returns the
// named field's actual value from a built theme, and that a reader for the
// wrong kind reports false.
func TestReadersReturnTokenValues(t *testing.T) {
	tokens := themes.Light().Tokens
	v := reflect.ValueOf(tokens)
	for _, f := range Fields {
		fv := v.FieldByName(f.Name)
		if !fv.IsValid() {
			t.Errorf("Field %q names no theme.Tokens field", f.Name)
			continue
		}
		switch f.Kind {
		case KindColor:
			want := fv.Interface().(color.RGBA)
			got, ok := f.Color(tokens)
			if !ok || got != want {
				t.Errorf("%s.Color() = %+v, %v; want %+v, true", f.Name, got, ok, want)
			}
			if _, ok := f.Int(tokens); ok {
				t.Errorf("%s.Int() reported true for a colour field", f.Name)
			}
		case KindInt:
			want := int(fv.Int())
			got, ok := f.Int(tokens)
			if !ok || got != want {
				t.Errorf("%s.Int() = %d, %v; want %d, true", f.Name, got, ok, want)
			}
			if _, ok := f.Color(tokens); ok {
				t.Errorf("%s.Color() reported true for an int field", f.Name)
			}
		case KindFloat:
			want := fv.Float()
			got, ok := f.Float(tokens)
			if !ok || got != want {
				t.Errorf("%s.Float() = %v, %v; want %v, true", f.Name, got, ok, want)
			}
			if _, ok := f.Int(tokens); ok {
				t.Errorf("%s.Int() reported true for a float field", f.Name)
			}
		case KindShape:
			want := fv.Interface().(render.ShapeRole)
			got, ok := f.Shape(tokens)
			if !ok || got != want {
				t.Errorf("%s.Shape() = %v, %v; want %v, true", f.Name, got, ok, want)
			}
			if _, ok := f.Int(tokens); ok {
				t.Errorf("%s.Int() reported true for the shape field", f.Name)
			}
		}
	}
}
