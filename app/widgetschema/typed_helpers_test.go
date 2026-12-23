package widgetschema

import (
	"math"
	"reflect"
	"strings"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	_ "github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/datetime"
	_ "github.com/ricochet2200/glimmer/dialogs"
	_ "github.com/ricochet2200/glimmer/dock"
	_ "github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	_ "github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	_ "github.com/ricochet2200/glimmer/uml"
)

func allCatalogFieldSpecs() []glimcat.FieldSpec {
	var out []glimcat.FieldSpec
	for _, w := range glimcat.All() {
		out = append(out, w.Fields...)
		out = append(out, w.Features...)
		out = append(out, w.Style...)
		for _, ck := range w.ChildKinds {
			out = append(out, ck.Specs...)
		}
	}
	out = append(out, glimcat.CommonFields()...)
	return out
}

func allSchemaFields() []Field {
	var out []Field
	var walk func([]Field)
	walk = func(fs []Field) {
		for _, f := range fs {
			out = append(out, f)
			walk(f.Element)
		}
	}
	walk(BaseWidgetSchema.ConfigFields)
	walk(StyleSchema.ConfigFields)
	for _, w := range WidgetRegistry {
		walk(w.ConfigFields)
	}
	return out
}

// TestTypedHelpers_CatalogDefaultsAndOptions pins GoTypeOf and IsZero against
// reflect for every catalog default and enum option value. A glimmer type the
// generator does not know makes GoTypeOf return "" and fails here.
func TestTypedHelpers_CatalogDefaultsAndOptions(t *testing.T) {
	check := func(where string, v any) {
		if v == nil {
			if GoTypeOf(nil) != "" {
				t.Errorf("%s: GoTypeOf(nil) = %q, want empty", where, GoTypeOf(nil))
			}
			if !IsZero(nil) {
				t.Errorf("%s: IsZero(nil) = false", where)
			}
			return
		}
		rt := reflect.TypeOf(v)
		if got, want := GoTypeOf(v), rt.String(); got != want {
			t.Errorf("%s: GoTypeOf(%#v) = %q, want %q", where, v, got, want)
		}
		if got, want := IsZero(v), reflect.ValueOf(v).IsZero(); got != want {
			t.Errorf("%s: IsZero(%#v) = %v, want %v", where, v, got, want)
		}
	}
	for _, fs := range allCatalogFieldSpecs() {
		check("catalog "+fs.Name+" default", fs.Default)
		for i, opt := range fs.Options {
			check("catalog "+fs.Name+" option "+opt.Label, opt.Value)
			_ = i
		}
	}
}

// TestTypedHelpers_SchemaEnumOptions checks EnumOf/EnumInt round-trips and
// reflect type/zero membership for every enum option the generated schema
// carries.
func TestTypedHelpers_SchemaEnumOptions(t *testing.T) {
	for _, f := range allSchemaFields() {
		for _, opt := range f.EnumOptions {
			v, ok := EnumOf(f.GoType, opt.Value)
			if !ok {
				t.Errorf("%s.%s option %s: EnumOf(%q, %d) not supported", f.Name, f.Name, opt.Name, f.GoType, opt.Value)
				continue
			}
			if got := GoTypeOf(v); got != f.GoType {
				t.Errorf("%s.%s option %s: GoTypeOf = %q, want %q", f.Name, opt.Name, opt.Name, got, f.GoType)
			}
			if got, want := IsZero(v), reflect.ValueOf(v).IsZero(); got != want {
				t.Errorf("%s.%s option %s: IsZero = %v, want %v", f.Name, opt.Name, opt.Name, got, want)
			}
			n, ok := EnumInt(v)
			if !ok || n != opt.Value {
				t.Errorf("%s.%s option %s: EnumInt = (%d, %v), want (%d, true)", f.Name, opt.Name, opt.Name, n, ok, opt.Value)
			}
		}
	}
}

func TestTypedHelpers_CatalogOptionsEnumInverse(t *testing.T) {
	for _, fs := range allCatalogFieldSpecs() {
		for _, opt := range fs.Options {
			if opt.Value == nil || isIntegerKind(reflect.TypeOf(opt.Value).Kind()) == false {
				continue
			}
			n, ok := EnumInt(opt.Value)
			if !ok {
				t.Errorf("catalog %s option %s: EnumInt(%#v) not supported", fs.Name, opt.Label, opt.Value)
				continue
			}
			gt := GoTypeOf(opt.Value)
			if gt == "" {
				t.Errorf("catalog %s option %s: GoTypeOf empty for %#v", fs.Name, opt.Label, opt.Value)
				continue
			}
			v, ok := EnumOf(gt, n)
			if !ok {
				t.Errorf("catalog %s option %s: EnumOf(%q, %d) not supported", fs.Name, opt.Label, gt, n)
				continue
			}
			n2, ok := EnumInt(v)
			if !ok || n2 != n {
				t.Errorf("catalog %s option %s: EnumInt(EnumOf(%q,%d)) = (%d,%v), want (%d,true)", fs.Name, opt.Label, gt, n, n2, ok, n)
			}
			if !reflect.DeepEqual(v, opt.Value) {
				t.Errorf("catalog %s option %s: EnumOf = %#v, want %#v", fs.Name, opt.Label, v, opt.Value)
			}
		}
	}
}

// typedElementSamples gives the reflect.Type (via a zero typed slice) for
// every element-slice codec the generated schema carries, including the two
// SeedFromLive tree slices. A new element type without an entry fails the
// coverage test.
var typedElementSamples = map[string]any{
	"[]*inputs.TreeNode":        []*inputs.TreeNode{},
	"[]datetime.PickerShortcut": []datetime.PickerShortcut{},
	"[]files.FileFilter":        []files.FileFilter{},
	"[]files.Place":             []files.Place{},
	"[]inputs.ComboChip":        []inputs.ComboChip{},
	"[]inputs.SliderMark":       []inputs.SliderMark{},
	"[]inputs.TextPart":         []inputs.TextPart{},
	"[]inputs.TreeColumn":       []inputs.TreeColumn{},
	"[]inputs.ValueIcon":        []inputs.ValueIcon{},
	"[]menus.MenuItem":          []menus.MenuItem{},
}

func TestTypedHelpers_ElementCodecsPresent(t *testing.T) {
	for _, key := range []string{"[]*inputs.TreeNode", "[]inputs.TreeColumn"} {
		if _, ok := schemaElementCodecs[key]; !ok {
			t.Errorf("schemaElementCodecs missing SeedFromLive type %q", key)
		}
	}
	for _, f := range allSchemaFields() {
		if len(f.Element) == 0 {
			continue
		}
		if f.FromMaps == nil || f.ToMaps == nil {
			t.Errorf("field %q (%s) has Element but nil FromMaps/ToMaps", f.Name, f.GoType)
		}
		if _, ok := schemaElementCodecs[f.GoType]; !ok {
			t.Errorf("field %q type %q has no generated element codec", f.Name, f.GoType)
		}
	}
	for key := range schemaElementCodecs {
		if _, ok := typedElementSamples[key]; !ok {
			t.Errorf("generated element codec %q has no test sample; add it to typedElementSamples", key)
		}
	}
	for key := range typedElementSamples {
		if _, ok := schemaElementCodecs[key]; !ok {
			t.Errorf("test sample %q has no generated element codec", key)
		}
	}
}

// fillExportedValue builds a value of t with every exported data field
// populated. Slices are non-nil (empty at the recursion floor) so the
// nil-vs-empty slice normalization of ToMaps/FromMaps matches; func fields
// stay nil because the conversion rules omit func() values from maps.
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

func TestTypedHelpers_ElementRoundTrip(t *testing.T) {
	for _, f := range allSchemaFields() {
		if len(f.Element) == 0 {
			continue
		}
		if f.FromMaps == nil || f.ToMaps == nil {
			t.Errorf("field %q (%s): nil FromMaps/ToMaps", f.Name, f.GoType)
			continue
		}
		sample, ok := typedElementSamples[f.GoType]
		if !ok {
			t.Errorf("field %q: no sample for %s", f.Name, f.GoType)
			continue
		}
		st := reflect.TypeOf(sample)
		filled := reflect.MakeSlice(st, 1, 1)
		filled.Index(0).Set(fillExportedValue(st.Elem(), 3))
		orig := filled.Interface()
		maps := f.ToMaps(orig)
		got := f.FromMaps(maps)
		if !reflect.DeepEqual(orig, got) {
			t.Errorf("field %q (%s): round-trip mismatch\n got %#v\nwant %#v", f.Name, f.GoType, got, orig)
		}
	}
	for key, sample := range typedElementSamples {
		codec := schemaElementCodecs[key]
		if codec.FromMaps == nil || codec.ToMaps == nil {
			t.Errorf("codec %q incomplete", key)
			continue
		}
		st := reflect.TypeOf(sample)
		filled := reflect.MakeSlice(st, 1, 1)
		filled.Index(0).Set(fillExportedValue(st.Elem(), 3))
		orig := filled.Interface()
		got := codec.FromMaps(codec.ToMaps(orig))
		if !reflect.DeepEqual(orig, got) {
			t.Errorf("codec %q: round-trip mismatch\n got %#v\nwant %#v", key, got, orig)
		}
	}
}

// TestTypedHelpers_ElementFieldTypes checks every schema element field type,
// and the SeedFromLive tree struct fields, against reflect.
func TestTypedHelpers_ElementFieldTypes(t *testing.T) {
	checkValue := func(label string, v any) {
		if v == nil {
			return
		}
		rt := reflect.TypeOf(v)
		if got := GoTypeOf(v); got != rt.String() {
			t.Errorf("%s: GoTypeOf = %q, want %q", label, got, rt.String())
		}
		if got, want := IsZero(v), reflect.ValueOf(v).IsZero(); got != want {
			t.Errorf("%s: IsZero = %v, want %v", label, got, want)
		}
	}
	for _, f := range allSchemaFields() {
		if len(f.Element) == 0 {
			continue
		}
		sample, ok := typedElementSamples[f.GoType]
		if !ok {
			continue
		}
		st := reflect.TypeOf(sample).Elem()
		for st.Kind() == reflect.Pointer {
			st = st.Elem()
		}
		for _, ef := range f.Element {
			sf, ok := st.FieldByName(ef.Name)
			if !ok {
				t.Errorf("field %q: element struct %s has no field %q", f.Name, st, ef.Name)
				continue
			}
			if ef.GoType == "command" {
				if GoTypeOf((func())(nil)) != "command" {
					t.Errorf("field %q element %q: GoTypeOf(func()) = %q, want command", f.Name, ef.Name, GoTypeOf((func())(nil)))
				}
				continue
			}
			zero := reflect.New(sf.Type).Elem().Interface()
			checkValue("element "+f.GoType+"."+ef.Name, zero)
			if got := GoTypeOf(zero); got != ef.GoType {
				t.Errorf("element %s.%s: GoTypeOf = %q, want schema %q", f.GoType, ef.Name, got, ef.GoType)
			}
			if isIntegerKind(sf.Type.Kind()) {
				n, ok := EnumInt(zero)
				if !ok {
					t.Errorf("element %s.%s: EnumInt(%#v) not supported", f.GoType, ef.Name, zero)
					continue
				}
				v, ok := EnumOf(ef.GoType, n)
				if !ok || !reflect.DeepEqual(v, zero) {
					t.Errorf("element %s.%s: EnumOf(%q,%d) = (%#v,%v), want (%#v,true)", f.GoType, ef.Name, ef.GoType, n, v, ok, zero)
				}
			}
		}
	}
	// SeedFromLive tree structs (no schema Element uses TreeColumn/TreeNode directly).
	for _, sample := range []any{[]inputs.TreeColumn{}, []*inputs.TreeNode{}} {
		st := reflect.TypeOf(sample).Elem()
		for st.Kind() == reflect.Pointer {
			st = st.Elem()
		}
		for i := 0; i < st.NumField(); i++ {
			sf := st.Field(i)
			if !sf.IsExported() || sf.Type.Kind() == reflect.Func {
				continue
			}
			zero := reflect.New(sf.Type).Elem().Interface()
			checkValue(st.String()+"."+sf.Name, zero)
			gt := GoTypeOf(zero)
			if gt == "" {
				t.Errorf("%s.%s: type %s not supported by GoTypeOf", st, sf.Name, sf.Type)
			}
			if isIntegerKind(sf.Type.Kind()) {
				n, ok := EnumInt(zero)
				if !ok {
					t.Errorf("%s.%s: EnumInt(%#v) not supported", st, sf.Name, zero)
					continue
				}
				if v, ok := EnumOf(gt, n); !ok || !reflect.DeepEqual(v, zero) {
					t.Errorf("%s.%s: EnumOf(%q,%d) = (%#v,%v), want (%#v,true)", st, sf.Name, gt, n, v, ok, zero)
				}
			}
		}
	}
}

// TestTypedHelpers_FromMapsRules pins the specified map conversion rules:
// exported names, unknown keys ignored, wrong types zero, non-map items
// skipped, command functions read from names and omitted on write.
func TestTypedHelpers_FromMapsRules(t *testing.T) {
	codec := schemaElementCodecs["[]menus.MenuItem"]
	if codec.FromMaps == nil || codec.ToMaps == nil {
		t.Fatal("[]menus.MenuItem codec missing")
	}
	got := codec.FromMaps([]any{
		map[string]any{
			"Label":    "Open",
			"Disabled": true,
			"OnClick":  "open_file",
			"Unknown":  42,
			"IconName": 99, // wrong type -> zero
			"Items":    []any{map[string]any{"Label": "Child"}},
		},
		"not a map",
	})
	items, ok := got.([]menus.MenuItem)
	if !ok || len(items) != 1 {
		t.Fatalf("FromMaps = %#v, want one MenuItem", got)
	}
	it := items[0]
	if it.Label != "Open" || !it.Disabled || it.IconName != "" {
		t.Errorf("MenuItem = %+v", it)
	}
	if it.OnClick == nil {
		t.Error("OnClick did not bind command.Cmd from string")
	}
	if len(it.Items) != 1 || it.Items[0].Label != "Child" {
		t.Errorf("nested Items = %+v", it.Items)
	}
	maps := codec.ToMaps(items)
	if len(maps) != 1 {
		t.Fatalf("ToMaps = %#v", maps)
	}
	m, _ := maps[0].(map[string]any)
	if _, ok := m["OnClick"]; ok {
		t.Errorf("ToMaps kept func field OnClick: %#v", m)
	}
	if m["Label"] != "Open" || m["Disabled"] != true {
		t.Errorf("ToMaps = %#v", m)
	}
}

func rawFuzzValues() []any {
	return []any{
		-1, 0, 1000,
		-1.0, 0.0, 1e4, math.NaN(), math.Inf(1), math.Inf(-1),
		"", strings.Repeat("x", 512), "a\nb\tc",
		true, false,
	}
}

func isNonFiniteFloat(v any) bool {
	f, ok := v.(float64)
	return ok && (math.IsNaN(f) || math.IsInf(f, 0))
}

func isIntegerKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}

func sameConvertedValue(got, want any) bool {
	if reflect.TypeOf(got) != reflect.TypeOf(want) {
		return false
	}
	if want == nil {
		return got == nil
	}
	switch reflect.TypeOf(want).Kind() {
	case reflect.Float32, reflect.Float64:
		g := reflect.ValueOf(got).Float()
		w := reflect.ValueOf(want).Float()
		if math.IsNaN(g) && math.IsNaN(w) {
			return true
		}
		return g == w
	}
	return reflect.DeepEqual(got, want)
}

// TestTypedHelpers_ConvertLike pins ConvertLike against reflect's
// ConvertibleTo/Convert for every catalog default as the target type and
// every raw value fuzzValues uses.
func TestTypedHelpers_ConvertLike(t *testing.T) {
	type likeCase struct {
		label string
		value any
	}
	var likes []likeCase
	for _, fs := range allCatalogFieldSpecs() {
		if fs.Default != nil {
			likes = append(likes, likeCase{fs.Name + " default", fs.Default})
		}
		for _, opt := range fs.Options {
			if opt.Value != nil {
				likes = append(likes, likeCase{fs.Name + " option " + opt.Label, opt.Value})
			}
		}
	}
	raws := rawFuzzValues()
	for _, lc := range likes {
		lt := reflect.TypeOf(lc.value)
		for _, raw := range raws {
			wantOK := reflect.TypeOf(raw).ConvertibleTo(lt)
			got, gotOK := ConvertLike(lc.value, raw)
			if gotOK != wantOK {
				t.Errorf("ConvertLike(%v(%s), %v(%v)): ok = %v, want %v", reflect.TypeOf(lc.value), lc.label, reflect.TypeOf(raw), raw, gotOK, wantOK)
				continue
			}
			if !wantOK {
				continue
			}
			if isNonFiniteFloat(raw) && isIntegerKind(lt.Kind()) {
				continue // implementation-defined; acceptance compares yes/no only
			}
			want := reflect.ValueOf(raw).Convert(lt).Interface()
			if !sameConvertedValue(got, want) {
				t.Errorf("ConvertLike(%v(%s), %v(%v)) = %#v, want %#v", reflect.TypeOf(lc.value), lc.label, reflect.TypeOf(raw), raw, got, want)
			}
		}
	}
}
