package widgets

import (
	"reflect"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
)

// SeedFromLive reflects over the typed slice returned by get(live) and
// converts each element struct into a map[string]interface{} keyed by
// exported field name. Function-typed fields are skipped (they can't be
// represented as props and the element schema excludes them too). Nested
// slice-of-struct fields recurse. Returns an empty slice when live is nil
// or the value isn't a slice.
func SeedFromLive(live core.Widget, get func(core.Widget) any) []interface{} {
	if live == nil || get == nil {
		return []interface{}{}
	}
	v := reflect.ValueOf(get(live))
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice {
		return []interface{}{}
	}
	out := make([]interface{}, 0, v.Len())
	for i := 0; i < v.Len(); i++ {
		out = append(out, structToMap(v.Index(i)))
	}
	return out
}

// structToMap converts a struct value (or pointer to one) into a
// map[string]interface{} of its exported, non-function fields, recursing
// into nested struct slices. Non-struct values produce an empty map.
func structToMap(v reflect.Value) map[string]interface{} {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return map[string]interface{}{}
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return map[string]interface{}{}
	}
	t := v.Type()
	out := map[string]interface{}{}
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		fv := v.Field(i)
		switch fv.Kind() {
		case reflect.Func:
			continue
		case reflect.Slice:
			if fv.Type().Elem().Kind() == reflect.Struct ||
				(fv.Type().Elem().Kind() == reflect.Pointer && fv.Type().Elem().Elem().Kind() == reflect.Struct) {
				sub := make([]interface{}, 0, fv.Len())
				for j := 0; j < fv.Len(); j++ {
					sub = append(sub, structToMap(fv.Index(j)))
				}
				out[sf.Name] = sub
				continue
			}
			sub := make([]interface{}, 0, fv.Len())
			for j := 0; j < fv.Len(); j++ {
				sub = append(sub, fv.Index(j).Interface())
			}
			out[sf.Name] = sub
		default:
			out[sf.Name] = fv.Interface()
		}
	}
	return out
}

// ColumnPropMap returns the column map at treeNode.Props["Columns"][col],
// creating slots as needed so edits round-trip. ok=false only when col is
// negative or beyond the column slice's current length.
func ColumnPropMap(treeNode *models.NodeJSON, col int) (map[string]interface{}, bool) {
	if treeNode == nil || col < 0 {
		return nil, false
	}
	if treeNode.Props == nil {
		treeNode.Props = map[string]interface{}{}
	}
	rawCols, _ := treeNode.Props["Columns"].([]interface{})
	if col >= len(rawCols) {
		return nil, false
	}
	m, _ := rawCols[col].(map[string]interface{})
	if m == nil {
		m = map[string]interface{}{}
		rawCols[col] = m
		treeNode.Props["Columns"] = rawCols
	}
	return m, true
}
