package gqlsource

import "testing"

// TestListValuesPerType pins the slice types filter values really carry, one
// case each: []string (a binding's set clause, e.g. {_nin: []string{...}}),
// []any (a JSON-decoded block filter), []int, []float64, []bool and
// []map[string]any. The same contents compare equal, a changed element does
// not, and a nil and an empty list are equal (both render `[]`) — this
// package's own rule, unlike DeepEqual.
func TestListValuesPerType(t *testing.T) {
	cases := []struct {
		name string
		a, b any
		same bool
	}{
		{"[]string", []string{"a", "b"}, []string{"a", "b"}, true},
		{"[]string-changed", []string{"a", "b"}, []string{"a", "c"}, false},
		{"[]any", []any{"a", 1, true}, []any{"a", 1, true}, true},
		{"[]any-changed", []any{"a", 1}, []any{"a", 2}, false},
		{"[]any-nested-map", []any{map[string]any{"k": "v"}}, []any{map[string]any{"k": "v"}}, true},
		{"[]int", []int{1, 2}, []int{1, 2}, true},
		{"[]int-changed", []int{1, 2}, []int{2, 1}, false},
		{"[]float64", []float64{1.5}, []float64{1.5}, true},
		{"[]float64-changed", []float64{1.5}, []float64{2.5}, false},
		{"[]bool", []bool{true, false}, []bool{true, false}, true},
		{"[]bool-changed", []bool{true}, []bool{false}, false},
		{"[]map", []map[string]any{{"a": 1}}, []map[string]any{{"a": 1}}, true},
		{"[]map-changed", []map[string]any{{"a": 1}}, []map[string]any{{"a": 2}}, false},
		{"cross-type-equal", []string{"a", "b"}, []any{"a", "b"}, true},
		{"cross-type-changed", []string{"a"}, []any{"b"}, false},
		{"nil-vs-empty", []string(nil), []string{}, true},
		{"nil-vs-empty-any", []any(nil), []any{}, true},
		{"list-vs-scalar", []string{"a"}, "a", false},
	}
	for _, tc := range cases {
		if got := valueEqual(tc.a, tc.b); got != tc.same {
			t.Errorf("%s: valueEqual(%v, %v) = %v, want %v", tc.name, tc.a, tc.b, got, tc.same)
		}
		if got := valueEqual(tc.b, tc.a); got != tc.same {
			t.Errorf("%s: not symmetric: valueEqual(%v, %v) = %v, want %v", tc.name, tc.b, tc.a, got, tc.same)
		}
	}
}

// TestCloneValueCopiesListedTypes proves cloneValue reallocates every listed
// slice type (a mutation of the caller's slice does not reach the copy) and
// leaves an unlisted one shared, as its comment says.
func TestCloneValueCopiesListedTypes(t *testing.T) {
	strs := []string{"a"}
	if got := cloneValue(strs).([]string); &got[0] == &strs[0] {
		t.Error("[]string shares its backing array with the caller")
	}
	mixed := []any{"a"}
	if got := cloneValue(mixed).([]any); &got[0] == &mixed[0] {
		t.Error("[]any shares its backing array with the caller")
	}
	ints := []int{1}
	if got := cloneValue(ints).([]int); &got[0] == &ints[0] {
		t.Error("[]int shares its backing array with the caller")
	}
	float := []float64{1}
	if got := cloneValue(float).([]float64); &got[0] == &float[0] {
		t.Error("[]float64 shares its backing array with the caller")
	}
	bools := []bool{true}
	if got := cloneValue(bools).([]bool); &got[0] == &bools[0] {
		t.Error("[]bool shares its backing array with the caller")
	}
	maps := []map[string]any{{"a": 1}}
	if got := cloneValue(maps).([]map[string]any); &got[0] == &maps[0] {
		t.Error("[]map[string]any shares its backing array with the caller")
	}
	// An unlisted slice type is returned unchanged: shared, by the documented
	// rule, never silently half-copied.
	unlisted := []int32{1}
	if got := cloneValue(unlisted).([]int32); &got[0] != &unlisted[0] {
		t.Error("an unlisted slice type was copied; the rule is to share it unchanged")
	}
}

// TestSliceLenListedTypes covers asList through sliceLen: every listed type
// reports its length, and an unlisted slice (or a non-slice) reports -1
// instead of being inspected by reflect.
func TestSliceLenListedTypes(t *testing.T) {
	for _, tc := range []struct {
		v    any
		want int
	}{
		{[]string{"a"}, 1}, {[]any{1, 2}, 2}, {[]int{1}, 1},
		{[]float64{1}, 1}, {[]bool{true}, 1}, {[]map[string]any{{}}, 1},
	} {
		if got := sliceLen(tc.v); got != tc.want {
			t.Errorf("sliceLen(%T) = %d, want %d", tc.v, got, tc.want)
		}
	}
	if got := sliceLen([]string{"a", "b"}); got != 2 {
		t.Errorf("sliceLen([]string) = %d, want 2", got)
	}
	if got := sliceLen([]any{1, 2, 3}); got != 3 {
		t.Errorf("sliceLen([]any) = %d, want 3", got)
	}
	if got := sliceLen([]int32{1}); got != -1 {
		t.Errorf("sliceLen(unlisted []int32) = %d, want -1", got)
	}
	if got := sliceLen("x"); got != -1 {
		t.Errorf("sliceLen(string) = %d, want -1", got)
	}
}
