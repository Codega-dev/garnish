package propvalue

import "github.com/ricochet2200/glimmer/inputs"

// Opaque stands in for a value whose dynamic type Equal has no case for (a
// comparable struct such as a theme token). Equal compares two of them with ==
// in its fallback, the path every unlisted type takes, so a test can put one in
// a document's Props.
type Opaque struct {
	Name string
	N    int
}

// Equal reports whether a and b carry the same value. The supported dynamic
// types are nil, bool, every Go number type, string, map[string]any, and the
// slice types below (each recursing into its elements, so a nested value
// compares one structure at a time):
//
//	[]any, []string, []int, []float64, []bool, []map[string]any
//
// and the two typed values the canvas stores in a Tree's Columns props
// (widgets.SeedFromLive keeps a column's struct-valued fields as they are):
// inputs.CellEditor (it holds an Options slice, so == would panic) and
// *inputs.CellTemplate (compared by its pointee, as DeepEqual does).
//
// A value whose dynamic type is outside this list is compared with ==; when
// that comparison would panic (an uncomparable dynamic type such as a slice
// or a map), Equal reports false rather than taking the caller down. A value
// of a different dynamic type is never equal — int 1 is not float64 1 — and
// nil equals only nil.
func Equal(a, b any) bool {
	if a == nil || b == nil {
		// Only a nil interface equals a nil interface. A typed nil
		// (any((map[string]string)(nil))) is not nil here and falls through to
		// its case, where DeepEqual compares it as its own type.
		return a == nil && b == nil
	}
	switch x := a.(type) {
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case int:
		y, ok := b.(int)
		return ok && x == y
	case int8:
		y, ok := b.(int8)
		return ok && x == y
	case int16:
		y, ok := b.(int16)
		return ok && x == y
	case int32:
		y, ok := b.(int32)
		return ok && x == y
	case int64:
		y, ok := b.(int64)
		return ok && x == y
	case uint:
		y, ok := b.(uint)
		return ok && x == y
	case uint8:
		y, ok := b.(uint8)
		return ok && x == y
	case uint16:
		y, ok := b.(uint16)
		return ok && x == y
	case uint32:
		y, ok := b.(uint32)
		return ok && x == y
	case uint64:
		y, ok := b.(uint64)
		return ok && x == y
	case uintptr:
		y, ok := b.(uintptr)
		return ok && x == y
	case float32:
		y, ok := b.(float32)
		return ok && x == y
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case map[string]any:
		y, ok := b.(map[string]any)
		return ok && mapEqual(x, y)
	case []any:
		y, ok := b.([]any)
		return ok && sliceEqual(x, y)
	case []string:
		y, ok := b.([]string)
		return ok && sliceEqual(x, y)
	case []int:
		y, ok := b.([]int)
		return ok && sliceEqual(x, y)
	case []float64:
		y, ok := b.([]float64)
		return ok && sliceEqual(x, y)
	case []bool:
		y, ok := b.([]bool)
		return ok && sliceEqual(x, y)
	case []map[string]any:
		y, ok := b.([]map[string]any)
		return ok && sliceEqual(x, y)
	case inputs.CellEditor:
		y, ok := b.(inputs.CellEditor)
		return ok && cellEditorEqual(x, y)
	case *inputs.CellTemplate:
		y, ok := b.(*inputs.CellTemplate)
		return ok && cellTemplateEqual(x, y)
	}
	// No typed case covers a's dynamic type: fall back to == (structs such
	// as theme.ColorValue compare field-wise; two distinct dynamic types
	// are simply unequal). A slice or map on either side is uncomparable
	// and == panics — recovered into false rather than taking the caller
	// down.
	return uncomparableFalse(a, b)
}

// uncomparableFalse compares a and b with ==, reporting false when the
// comparison would panic (an uncomparable dynamic type such as a slice, a
// map, or a struct holding one).
func uncomparableFalse(a, b any) bool {
	defer func() {
		if recover() != nil {
			// Uncomparable dynamic types panic under ==; the answer
			// for them here is "not equal".
		}
	}()
	return a == b
}

// mapEqual reports whether two any-maps carry the same keys and equal values.
// A nil map differs from an empty one, as DeepEqual answers.
func mapEqual(a, b map[string]any) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if len(a) != len(b) {
		return false
	}
	for k, av := range a {
		bv, ok := b[k]
		if !ok || !Equal(av, bv) {
			return false
		}
	}
	return true
}

// sliceEqual compares two same-typed slices: a nil slice differs from an
// empty one (as DeepEqual answers), then equal lengths, every element pair
// Equal.
func sliceEqual[T any](a, b []T) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

// cellEditorEqual compares two column editors field by field; Options is the
// slice that makes == unusable, and a nil Options differs from an empty one.
func cellEditorEqual(a, b inputs.CellEditor) bool {
	return a.Kind == b.Kind &&
		sliceEqual(a.Options, b.Options) &&
		a.Min == b.Min && a.Max == b.Max &&
		a.HasMin == b.HasMin && a.HasMax == b.HasMax &&
		a.Step == b.Step &&
		a.Required == b.Required &&
		a.Message == b.Message
}

// cellTemplateEqual compares two cell templates by their pointees, as
// DeepEqual does: two nil pointers are equal, a nil and a non-nil are not.
func cellTemplateEqual(a, b *inputs.CellTemplate) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Widget == b.Widget && a.Variant == b.Variant &&
		stringMapEqual(a.Set, b.Set) && stringMapEqual(a.Props, b.Props)
}

// stringMapEqual compares two string maps; a nil map differs from an empty one.
func stringMapEqual(a, b map[string]string) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for k, av := range a {
		if bv, ok := b[k]; !ok || av != bv {
			return false
		}
	}
	return true
}
