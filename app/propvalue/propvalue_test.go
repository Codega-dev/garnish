package propvalue

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// Equal covers the value shapes garnish puts into NodeJSON.Props: nil, the
// scalars, the slice types the plan lists, and any-maps — recursing through
// nesting. Different dynamic types are never equal (int 1 is not float64 1),
// as with reflect.DeepEqual.
func TestEqual(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b any
		want bool
	}{
		{"nil-nil", nil, nil, true},
		{"nil-vs-value", nil, 0, false},
		{"value-vs-nil", 0, nil, false},
		{"string", "x", "x", true},
		{"string-differs", "x", "y", false},
		{"string-vs-number", "1", 1, false},
		{"bool", true, true, true},
		{"bool-differs", true, false, false},
		{"bool-vs-string", true, "true", false},
		{"int", 3, 3, true},
		{"int-differs", 3, 4, false},
		{"int-vs-float64", 3, float64(3), false},
		{"int-vs-int64", 3, int64(3), false},
		{"int8", int8(3), int8(3), true},
		{"int8-vs-int", int8(3), 3, false},
		{"int16", int16(3), int16(3), true},
		{"int32", int32(3), int32(3), true},
		{"int64", int64(3), int64(3), true},
		{"uint", uint(3), uint(3), true},
		{"uint8", uint8(3), uint8(3), true},
		{"uint16", uint16(3), uint16(3), true},
		{"uint32", uint32(3), uint32(3), true},
		{"uint64", uint64(3), uint64(3), true},
		{"uintptr", uintptr(3), uintptr(3), true},
		{"float32", float32(1.5), float32(1.5), true},
		{"float32-vs-float64", float32(1.5), float64(1.5), false},
		{"float64", 1.5, 1.5, true},
		{"float64-differs", 1.5, 2.5, false},
		{"slice-any", []any{1, "a"}, []any{1, "a"}, true},
		{"slice-any-differs", []any{1, "a"}, []any{1, "b"}, false},
		{"slice-any-length", []any{1}, []any{1, 2}, false},
		{"slice-any-nil-vs-empty", []any(nil), []any{}, false},
		{"slice-string-nil-vs-empty", []string(nil), []string{}, false},
		{"map-nil-vs-empty", map[string]any(nil), map[string]any{}, false},
		{"slice-any-nested-map", []any{map[string]any{"k": 1}}, []any{map[string]any{"k": 1}}, true},
		{"slice-any-nested-differs", []any{map[string]any{"k": 1}}, []any{map[string]any{"k": 2}}, false},
		{"slice-string", []string{"a"}, []string{"a"}, true},
		{"slice-string-differs", []string{"a"}, []string{"b"}, false},
		{"slice-int", []int{1, 2}, []int{1, 2}, true},
		{"slice-int-differs", []int{1, 2}, []int{2, 1}, false},
		{"slice-float64", []float64{1.5}, []float64{1.5}, true},
		{"slice-float64-differs", []float64{1.5}, []float64{2.5}, false},
		{"slice-bool", []bool{true, false}, []bool{true, false}, true},
		{"slice-map", []map[string]any{{"a": 1}}, []map[string]any{{"a": 1}}, true},
		{"slice-map-differs", []map[string]any{{"a": 1}}, []map[string]any{{"a": 2}}, false},
		{"slice-types-differ", []string{"a"}, []any{"a"}, false},
		{"map", map[string]any{"a": 1}, map[string]any{"a": 1}, true},
		{"map-differs", map[string]any{"a": 1}, map[string]any{"a": 2}, false},
		{"map-extra-key", map[string]any{"a": 1}, map[string]any{"a": 1, "b": 2}, false},
		{"map-nested-slice", map[string]any{"a": []int{1}}, map[string]any{"a": []int{1}}, true},
		{"map-nested-differs", map[string]any{"a": []int{1}}, map[string]any{"a": []int{2}}, false},
		{"deep-nesting", map[string]any{"a": []any{map[string]any{"b": []string{"x"}}}}, map[string]any{"a": []any{map[string]any{"b": []string{"x"}}}}, true},
		{"deep-nesting-differs", map[string]any{"a": []any{map[string]any{"b": []string{"x"}}}}, map[string]any{"a": []any{map[string]any{"b": []string{"y"}}}}, false},
	} {
		if got := Equal(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: Equal(%v, %v) = %v, want %v", tc.name, tc.a, tc.b, got, tc.want)
		}
		if got := Equal(tc.b, tc.a); got != tc.want {
			t.Errorf("%s: Equal not symmetric: Equal(%v, %v) = %v, want %v", tc.name, tc.b, tc.a, got, tc.want)
		}
	}
}

// structProp reports whether Equal's fallback path compares a comparable
// struct pair with == without panicking, and reads an uncomparable dynamic
// type (a slice outside the listed types) as false.
func TestEqualFallback(t *testing.T) {
	type point struct{ X, Y int }
	if !Equal(point{1, 2}, point{1, 2}) {
		t.Error("equal structs are not equal")
	}
	if Equal(point{1, 2}, point{3, 4}) {
		t.Error("differing structs are equal")
	}
	// An uncomparable dynamic type outside the listed slices: == panics,
	// Equal must read it as false rather than panic.
	if Equal([]point{{1, 2}}, []point{{1, 2}}) {
		t.Error("unlisted slice type compared equal, want false")
	}
	type withSlice struct{ Items []int }
	if Equal(withSlice{[]int{1}}, withSlice{[]int{1}}) {
		t.Error("struct holding a slice compared equal through the panic path, want false")
	}
}

func TestEqualCellEditorAndTemplate(t *testing.T) {
	ed := func(opts ...string) inputs.CellEditor {
		return inputs.CellEditor{Kind: inputs.EditChoice, Options: opts}
	}
	if !Equal(ed("a", "b"), ed("a", "b")) {
		t.Error("equal CellEditors read unequal")
	}
	if Equal(ed("a"), ed("b")) {
		t.Error("CellEditors with different Options read equal")
	}
	if Equal(inputs.CellEditor{}, inputs.CellEditor{Options: []string{}}) {
		t.Error("nil Options reads equal to empty Options")
	}
	t1 := &inputs.CellTemplate{Widget: "W", Set: map[string]string{"a": "b"}}
	t2 := &inputs.CellTemplate{Widget: "W", Set: map[string]string{"a": "b"}}
	if !Equal(t1, t2) || Equal(t1, &inputs.CellTemplate{Widget: "W"}) {
		t.Error("CellTemplate pointees compared wrongly")
	}
}
