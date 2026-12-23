package themeconfig

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func oldDecoderAccepts(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64, reflect.String, reflect.Bool,
		reflect.Struct, reflect.Ptr, reflect.Array, reflect.Slice:
		return true
	}
	return false
}

// TestEveryAcceptedStyleFieldDecodes uses reflection on render.Style to check
// testdata/full_style.go covers every exported field the old decoder accepted,
// then parses it and checks every field decoded to the expected value.
func TestEveryAcceptedStyleFieldDecodes(t *testing.T) {
	path := filepath.Join("testdata", "full_style.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	styleType := reflect.TypeOf(render.Style{})
	for i := 0; i < styleType.NumField(); i++ {
		f := styleType.Field(i)
		if !f.IsExported() {
			continue
		}
		present := strings.Contains(string(src), f.Name+":")
		if oldDecoderAccepts(f.Type) {
			if !present {
				t.Errorf("testdata/full_style.go does not cover accepted render.Style field %s (%s)", f.Name, f.Type)
			}
		} else if present {
			t.Errorf("testdata/full_style.go sets render.Style field %s (%s), which the old decoder rejected", f.Name, f.Type)
		}
	}

	_, overrides, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(overrides) != 1 || overrides[0].Path != "ScrollArea.Track" {
		t.Fatalf("unexpected overrides: %+v", overrides)
	}
	want := render.Style{
		BackgroundColor: &color.RGBA{R: 1, G: 2, B: 3, A: 4},
		BackgroundGradient: &render.Gradient{
			Start:     color.RGBA{5, 6, 7, 8},
			End:       color.RGBA{9, 10, 11, 12},
			Direction: "horizontal",
			Stops: []render.GradientStop{
				{Offset: 0.25, Color: color.RGBA{13, 14, 15, 16}},
				{Offset: 0.75, Color: color.RGBA{17, 18, 19, 20}},
			},
			Angle: 45,
		},
		BackgroundImageFit:   render.BackgroundFit(2),
		TextColor:            &color.RGBA{21, 22, 23, 24},
		StackedLabelColor:    &color.RGBA{25, 26, 27, 28},
		Padding:              render.Box{Left: 31, Top: 32, Right: 33, Bottom: 34},
		Margin:               render.Box{Left: 41, Top: 42, Right: 43, Bottom: 44},
		BorderWidth:          51,
		BorderColor:          &color.RGBA{52, 53, 54, 55},
		BorderRadius:         61,
		BorderRadiusTL:       62,
		BorderRadiusTR:       63,
		BorderRadiusBL:       64,
		BorderRadiusBR:       65,
		Elevation:            66,
		BackgroundColorToken: "token:Surface",
		TextColorToken:       "token:OnSurface",
		BorderColorToken:     "token:Outline",
		GradientStartToken:   "space:1",
		GradientEndToken:     "space:2",
		PaddingTokens:        render.BoxTokens{Left: "pl", Top: "pt", Right: "pr", Bottom: "pb"},
		MarginTokens:         render.BoxTokens{Left: "ml", Top: "mt", Right: "mr", Bottom: "mb"},
	}
	if !reflect.DeepEqual(*overrides[0].Style, want) {
		t.Errorf("decoded style differs:\n got %#v\nwant %#v", *overrides[0].Style, want)
	}
}

type stylePath struct {
	path string
	ptr  **render.Style
}

var stylePtrType = reflect.TypeOf((*render.Style)(nil))

func collectStylePaths(v reflect.Value, prefix string, stack map[reflect.Type]bool, out *[]stylePath) {
	typ := v.Type()
	if typ == stylePtrType {
		if prefix == "" || !v.CanAddr() {
			return
		}
		ptr, ok := v.Addr().Interface().(**render.Style)
		if !ok {
			return
		}
		*out = append(*out, stylePath{path: prefix, ptr: ptr})
		return
	}
	switch typ.Kind() {
	case reflect.Struct:
		if stack[typ] {
			return
		}
		stack[typ] = true
		defer delete(stack, typ)
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			name := f.Name
			if prefix != "" {
				name = prefix + "." + name
			}
			collectStylePaths(v.Field(i), name, stack, out)
		}
	case reflect.Array:
		for i := 0; i < typ.Len(); i++ {
			collectStylePaths(v.Index(i), fmt.Sprintf("%s[%d]", prefix, i), stack, out)
		}
	case reflect.Ptr:
		if !v.IsNil() && typ.Elem().Kind() == reflect.Struct {
			collectStylePaths(v.Elem(), prefix, stack, out)
		}
	}
}

// TestEveryReachableStyleResolvesToSamePointer uses reflection to find every
// *render.Style field reachable from theme.Theme (arrays included) and checks
// resolveStylePtr returns the address of that exact field.
func TestEveryReachableStyleResolvesToSamePointer(t *testing.T) {
	th := &theme.Theme{}
	var paths []stylePath
	collectStylePaths(reflect.ValueOf(th).Elem(), "", map[reflect.Type]bool{}, &paths)
	if len(paths) == 0 {
		t.Fatal("no *render.Style fields found reachable from theme.Theme")
	}
	for _, sp := range paths {
		got, ok := resolveStylePtr(th, sp.path)
		if !ok {
			t.Errorf("resolveStylePtr(%q) = false; %s is reachable", sp.path, sp.path)
			continue
		}
		if got != sp.ptr {
			t.Errorf("resolveStylePtr(%q) returned %p, want address of field %p", sp.path, got, sp.ptr)
		}
	}
}

// TestUnknownOverridePathDroppedInSilence keeps the override contract: a path
// that resolves to no *render.Style is skipped, not an error.
func TestUnknownOverridePathDroppedInSilence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "theme.go")
	src := `//go:build ignore

package theme

import (
	"image/color"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

var Tokens = theme.Tokens{Primary: color.RGBA{1, 2, 3, 4}}
var Overrides = map[string]render.Style{"No.Such.Path": {BorderWidth: 9}}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := Load(path)
	if err != nil {
		t.Fatalf("Load with unknown override path: %v", err)
	}
	if th == nil {
		t.Fatal("Load returned nil theme")
	}
}
