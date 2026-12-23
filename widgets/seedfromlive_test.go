package widgets

import (
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// oldStructToMap is a copy of the previous reflective implementation, kept
// here only so SeedFromLive can be compared against it.
func oldStructToMap(v reflect.Value) map[string]interface{} {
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
					sub = append(sub, oldStructToMap(fv.Index(j)))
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

func oldSeedSlice(v any) []interface{} {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Slice {
		return []interface{}{}
	}
	out := make([]interface{}, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out = append(out, oldStructToMap(rv.Index(i)))
	}
	return out
}

// fillExportedValue mirrors app/widgetschema's helper for tests.
func fillExportedValue(t reflect.Type, depth int) reflect.Value {
	v := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.Pointer:
		p := reflect.New(t.Elem())
		p.Elem().Set(fillExportedValue(t.Elem(), depth))
		return p
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			sf := t.Field(i)
			if !sf.IsExported() || sf.Type.Kind() == reflect.Func {
				continue
			}
			v.Field(i).Set(fillExportedValue(sf.Type, depth))
		}
	case reflect.Slice:
		if depth <= 0 {
			return reflect.MakeSlice(t, 0, 0)
		}
		s := reflect.MakeSlice(t, 1, 1)
		s.Index(0).Set(fillExportedValue(t.Elem(), depth-1))
		return s
	case reflect.Array:
		for i := 0; i < t.Len(); i++ {
			v.Index(i).Set(fillExportedValue(t.Elem(), depth))
		}
	case reflect.Map:
		m := reflect.MakeMap(t)
		if t.Key().Kind() == reflect.String && t.Elem().Kind() == reflect.Interface {
			m.SetMapIndex(reflect.ValueOf("key").Convert(t.Key()), reflect.ValueOf("value"))
		}
		return m
	case reflect.Bool:
		v.SetBool(true)
	case reflect.String:
		v.SetString("filled")
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(7)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v.SetUint(3)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1.5)
	}
	return v
}

func TestSeedFromLive_MatchesOldStructToMap(t *testing.T) {
	// Tree columns with every exported field set.
	colType := reflect.TypeOf(inputs.TreeColumn{})
	colVal := fillExportedValue(colType, 3)
	col := colVal.Interface().(inputs.TreeColumn)

	tt := inputs.NewTree("t")
	tt.SetColumns([]inputs.TreeColumn{col})

	gotCols := SeedFromLive(tt, func(core.Widget) any { return tt.Columns() })
	wantCols := oldSeedSlice(tt.Columns())
	if !reflect.DeepEqual(gotCols, wantCols) {
		t.Fatalf("columns mismatch:\n got %#v\nwant %#v", gotCols, wantCols)
	}

	// Nested tree rows with every exported field set.
	rowType := reflect.TypeOf((*inputs.TreeNode)(nil))
	rowVal := fillExportedValue(rowType, 3)
	row := rowVal.Interface().(*inputs.TreeNode)

	root := &inputs.TreeNode{Label: "Items", Expanded: true, Children: []*inputs.TreeNode{row}}
	tt2 := inputs.NewTree("t2")
	tt2.SetRoot(root)

	gotRows := SeedFromLive(tt2, func(core.Widget) any {
		if tt2.Root() != nil {
			return tt2.Root().Children
		}
		return []*inputs.TreeNode(nil)
	})
	wantRows := oldSeedSlice(tt2.Root().Children)
	if !reflect.DeepEqual(gotRows, wantRows) {
		t.Fatalf("rows mismatch:\n got %#v\nwant %#v", gotRows, wantRows)
	}
}
