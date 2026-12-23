package models

import (
	"fmt"
	"image/color"
	"reflect"
	"testing"
	"time"
	"unsafe"

	"example.com/garnish/app/ops"
	"example.com/garnish/app/propvalue"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestDocumentEqualWalksEveryField is the field-coverage pin for Equal: it
// builds a fully-populated Document twice, changes one leaf of every field
// reachable from Document through reflection in the second, and requires
// Equal to report false for each change. A field added to Document without a
// case in equal.go is not compared, so its mutation still reads equal and this
// test fails. Unexported fields count too: RefreshPolicy.kind decides how a
// dataset reloads, and DeepEqual sees it, so Equal must.
func TestDocumentEqualWalksEveryField(t *testing.T) {
	base := fullDocument()
	// A second, independent document: Clone shares the backing arrays of
	// nested slices (a Wire's SignalParamTypes), so mutating a leaf through
	// a clone would change the base too and hide a missing comparison.
	clone := fullDocument()
	if !clone.Equal(base) {
		t.Fatal("a clone of the full document does not Equal it")
	}

	walkMutate(t, base, clone, reflect.ValueOf(base).Elem(), reflect.ValueOf(clone).Elem(), "Document")
}

// fullDocument builds one Document with every field populated, so the walk
// reaches every slice element, map entry and nested struct.
func fullDocument() *Document {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	return &Document{
		Version: 1,
		Root: NodeJSON{
			Type: "Container",
			ID:   "root",
			Props: map[string]interface{}{
				"layout":  "Vertical",
				"spacing": 8,
				"title":   "Root",
			},
			Children: []NodeJSON{{
				Type:  "Button",
				ID:    "btn",
				Props: map[string]interface{}{"text": "Go", "onClick": "handleClick"},
			}},
		},
		Wires: []Wire{{
			SenderID:         "btn",
			SenderType:       "Button",
			SignalName:       "Clicked",
			SignalParamTypes: []string{"Row"},
			ReceiverID:       "root",
			Method:           "handle",
			PassSignalParam:  true,
			Args:             []Arg{{Type: "string", Value: "x", FromSignal: true, FromSignalIdx: 0, FromSignalField: "state", FromSignalColumn: "state"}},
		}},
		Datasets: []Dataset{{
			Name:    "rows",
			Op:      ops.TableQuery{Field: "tickets"},
			Filter:  map[string]Ref{"state": RefWidget("w", "value")},
			OrderBy: []OrderClause{{Field: "createdAt", Dir: Desc}},
			Refresh: RefreshOnEvent("ticketsEvents"),
			Columns: []ColumnBinding{
				{Field: "title"},
				{Field: "assignee", Func: &FuncCall{Func: "label", Args: []string{"a"}}, FilterSource: &ColumnFilterSource{Kind: "relation", Table: "users", LabelField: "name", EnumValues: []string{"x"}}, Action: &ColumnAction{Label: "Go"}, Dropdown: "options", Values: &ColumnValues{Source: "schema"}, CellTemplate: &inputs.CellTemplate{Widget: "ProgressBar"}},
			},
			Levels: []LevelBinding{{Table: "tickets", Label: "title", ParentField: "userId", ParentValue: "id", Extra: []string{"id"}, Columns: []string{"title"}, ReadOnly: true}},
			Target: "tree",
			ItemBindings: []RecordFieldBinding{
				{Target: "item", Column: "title", Func: &FuncCall{Func: "label", Args: []string{"a"}}, TabIndex: 1, Display: "state.name", Format: "fence:markdown", Options: &ColumnFilterSource{Kind: "enum", EnumValues: []string{"open"}}},
			},
			ItemWires:   []ItemWire{{Sender: "item", Signal: "Clicked", Method: "onItem", Args: []string{"title"}, PassKey: true, PassPayload: false}},
			SampleRows:  []map[string]any{{"id": "r1", "title": "One"}},
			SourceFunc:  &FuncSource{Recv: "Page", Name: "Rows"},
			Create:      &CreateSpec{Fields: map[string]Ref{"title": RefConstant("New")}},
			StaticItems: []string{"a", "b"},
			Targets:     []string{"combo"},
			Aggregate:   &Aggregate{Func: AggCount, Column: "amount", Format: "currency", Decimals: 2, FromFraction: true},
			Series:      &SeriesSpec{Relative: "6h", Bucket: "1h", Aggregates: []string{"avg"}, Fill: "NONE", GroupBy: []SeriesGroupBy{{Column: "host", Depth: 1}}, ValueColumn: "value", Unit: "%", Format: "number", Decimals: 1, FromFraction: true, QueryField: "pluginHealthSeries", Filter: "eq(state,done)", Start: now, End: now.Add(time.Hour)},
			ChartLayers: []ChartLayer{{Mark: "line", X: "time", Y: "value", Stat: "linreg", Window: 3, Alpha: 0.5, Horizontal: true}},
			Board:       &BoardSpec{TitleField: "title", BadgeField: "state", Move: BoardMoveSave, MoveMethod: "onMove"},
			BoardLanes:  []BoardLane{{Key: "todo", Title: "To do", WipLimit: 5}},
			Timeline:    &TimelineSpec{ActorField: "author", ActionField: "verb", TitleField: "title", Marks: []inputs.ValueIcon{{Value: "done", Icon: "check", Label: "Done"}}},
			Edge:        &EdgeSource{Table: "edges", FromField: "from", ToField: "to", LabelField: "label", Filter: map[string]Ref{"kind": RefConstant("owns")}, SampleRows: []map[string]any{{"from": "a", "to": "b"}}},
			GraphLayout: map[string]NodePosition{"n1": {X: 10, Y: 20}},
			GraphPins:   &GraphPinFields{XField: "px", YField: "py"},
			UML:         &UMLSpec{ClassField: "name", AttrsField: "attrs"},
			UMLEdges:    &UMLEdge{Table: "links", FromField: "from", ToField: "to", KindField: "kind", SampleRows: []map[string]any{{"from": "a"}}},
			Schema:      &SchemaSpec{Fields: []SchemaField{{Field: "state", Label: "State", Kind: SchemaKindChoice, Options: []string{"open", "done"}}}},
		}},
		RecordBindings: []RecordBinding{{
			Op:      ops.TableQuery{Field: "tickets"},
			Key:     RefWidget("tree", "selectedRow"),
			Fields:  []RecordFieldBinding{{Target: "form", Column: "title"}},
			Target:  "form",
			Refresh: RefreshOnEvent("ticketsEvents"),
		}},
		Conditions: []FieldConditions{{
			Target: "btn",
			Field:  "Title",
			Rows:   []catalog.Conditional{{When: "eq(state,done)", Value: "Done"}},
		}},
		Tables: []Table{{
			NodeID: "t1", Name: "Ticket", Kind: "table", TenantID: "tn", X: 1, Y: 2,
			Fields:      []TableField{{Name: "id", Type: "int", EnumValues: []string{"a", "b"}, Nullable: true, Validators: "required", Unique: true, Filter: true, Sort: true, Hidden: false, Default: "0", Reference: "", Check: "", Description: "key"}},
			Functions:   []Function{{Name: "Close", Params: []TableField{{Name: "id", Type: "int"}}, ReturnType: "void"}},
			Subscribers: []Subscriber{{Name: "OnClose", EventType: "update", Handler: "onClose"}},
		}},
		Blobs:      []BlobNode{{NodeID: "b1", Name: "Blob", TenantID: "tn", X: 3, Y: 4, Fields: []TableField{{Name: "doc", Type: "string"}}, Functions: []Function{{Name: "Find", ReturnType: "void"}}, Subscribers: []Subscriber{{Name: "S", EventType: "insert"}}}},
		Files:      []File{{NodeID: "f1", Name: "File", TenantID: "tn", X: 5, Y: 6, Fields: []TableField{{Name: "meta", Type: "string"}}}},
		Series:     []Series{{NodeID: "s1", Name: "Series", TenantID: "tn", X: 7, Y: 8, Fields: []TableField{{Name: "ts", Type: "time"}}, Functions: []Function{{Name: "Q", ReturnType: "void"}}, Subscribers: []Subscriber{{Name: "S", EventType: "insert"}}}},
		Tenants:    []Tenant{{NodeID: "tn", Name: "Acme", X: 1, Y: 2, W: 3, H: 4}},
		References: []Reference{{FromNodeID: "t1", ToNodeID: "b1"}},
		ShownGroups: []string{
			"frag:ops",
		},
		ShownTables:  []string{"t1"},
		HiddenGroups: []string{"legacy"},
		Pinned:       []string{"t1"},
		EdgeWaypoints: []EdgeWaypoints{
			{FromNodeID: "t1", ToNodeID: "b1", FromAnchor: "owner_user_id", Points: []NodePosition{{X: 1, Y: 2}}},
		},
		ThemeIconOverrides: map[string]string{"save": "content_save"},
		Variants: []catalog.Variant{{
			Base:            "Button",
			Name:            "Ghost",
			Summary:         "A ghost button",
			FieldOverrides:  []catalog.FieldOverride{{Field: "Filled", Value: false}},
			InspectorFields: []string{"Title"},
			Descendants:     []catalog.DescendantRule{{Role: "label", Base: "Text", Overrides: []catalog.FieldOverride{{Field: "Muted", Value: true}}}},
			ChildRules:      []catalog.CondRule{{Column: 0, Ref: "state", Op: "equals", Value: "done", Values: []string{"x"}, Fill: theme.ColorValue{Token: "bg"}, Border: theme.ColorValue{Literal: colorRGBA()}, Opacity: 0.5, NoBorder: true, States: []string{"selected"}, Tag: "palette"}},
			FieldConditionals: map[string][]catalog.Conditional{
				"Title": {{When: "eq(state,done)", Value: "Done"}},
			},
			Owner: "project:x",
		}},
	}
}

// colorRGBA is a literal colour for the CondRule fixture.
func colorRGBA() color.RGBA { return color.RGBA{R: 1, G: 2, B: 3, A: 255} }

// walkMutate changes one leaf of the document under test and requires Equal to
// notice it: base is the untouched document, clone the one mutated. Every
// field, slice element, map entry and interface value reachable from Document
// is visited, exported and unexported alike. Each slot carries a put that
// writes a value back to where the slot lives and on to the real document, so
// an unexported field (RefreshPolicy.kind), an interface-held operation and a
// map entry (an unaddressable copy) are all reached. After a change Equal must
// report false; the leaf is then restored and Equal must report true again.
func walkMutate(t *testing.T, base, clone *Document, bv, cv reflect.Value, path string) {
	t.Helper()
	(&slot{
		t: t, base: base, clone: clone,
		bv: bv, cv: cv,
		put: func(v reflect.Value) { cv.Set(v) },
	}).walk(path)
}

// slot is one node of the walk: bv is the same place in the untouched
// document (read for its shape), cv is the value under test, and put writes a
// value of cv's type back to the document.
type slot struct {
	t           *testing.T
	base, clone *Document
	bv, cv      reflect.Value
	put         func(reflect.Value)
}

// walk visits one slot and recurses into it.
func (s *slot) walk(path string) {
	s.t.Helper()
	for s.bv.IsValid() && s.bv.Kind() == reflect.Interface && !s.bv.IsNil() {
		s.bv = s.bv.Elem()
	}
	if s.cv.IsValid() && s.cv.Kind() == reflect.Interface {
		if s.cv.IsNil() {
			return
		}
		// An interface holds a copy: walk the dynamic value and write it
		// back through the interface.
		dyn := s.cv.Elem()
		inner := reflect.New(dyn.Type()).Elem()
		inner.Set(dyn)
		parent := s.put
		(&slot{
			t: s.t, base: s.base, clone: s.clone, bv: s.bv, cv: inner,
			put: func(v reflect.Value) {
				wrapped := reflect.New(s.cv.Type()).Elem()
				wrapped.Set(v)
				parent(wrapped)
			},
		}).walk(path)
		return
	}
	if s.cv.IsValid() && s.cv.Kind() == reflect.Ptr && !s.cv.IsNil() {
		// A pointer's pointee is settable and shared with the document.
		pointee := s.cv.Elem()
		s.cv = pointee
		s.put = func(v reflect.Value) { pointee.Set(v) }
	}
	s.bv, s.cv = derefPtr(s.bv), derefPtr(s.cv)
	if !s.bv.IsValid() || !s.cv.IsValid() {
		return
	}
	if !s.cv.CanSet() {
		if !s.cv.CanAddr() {
			return
		}
		// An unexported field is settable only through its address.
		// DeepEqual sees these fields, so Equal must too.
		settable := reflect.NewAt(s.cv.Type(), unsafe.Pointer(s.cv.UnsafeAddr())).Elem()
		parent := s.put
		s.cv = settable
		s.put = func(v reflect.Value) {
			settable.Set(v)
			parent(settable)
		}
	}
	bt := s.bv.Type()
	switch bt.Kind() {
	case reflect.String:
		s.mutate("changed", path)
	case reflect.Bool:
		s.mutate(!s.cv.Bool(), path)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		s.mutate(s.cv.Int()+1, path)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		s.mutate(s.cv.Uint()+1, path)
	case reflect.Float32, reflect.Float64:
		s.mutate(s.cv.Float()+1, path)
	case reflect.Struct:
		if bt == reflect.TypeOf(propvalue.Opaque{}) {
			return // a stand-in for a value the walk fills opaquely
		}
		if bt == reflect.TypeOf(time.Time{}) {
			s.mutate(s.cv.Interface().(time.Time).Add(time.Hour), path)
			return
		}
		for i := 0; i < bt.NumField(); i++ {
			f := i
			field := s.cv.Field(f)
			// A field reached from an unexported parent is read-only;
			// take a settable view over its address.
			settable := field
			if field.CanAddr() {
				settable = reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
			}
			(&slot{
				t: s.t, base: s.base, clone: s.clone,
				bv: s.bv.Field(f), cv: settable,
				put: func(v reflect.Value) {
					settable.Set(v)
					s.put(s.cv)
				},
			}).walk(path + "." + bt.Field(f).Name)
		}
	case reflect.Map:
		s.walkMap(path)
	case reflect.Slice, reflect.Array:
		if bt.Elem().Kind() == reflect.Uint8 {
			return // bytes are not a document value
		}
		for i := 0; i < s.bv.Len(); i++ {
			e := i
			(&slot{
				t: s.t, base: s.base, clone: s.clone,
				bv: s.bv.Index(e), cv: s.cv.Index(e),
				put: func(v reflect.Value) {
					s.cv.Index(e).Set(v)
					s.put(s.cv)
				},
			}).walk(fmt.Sprintf("%s[%d]", path, e))
		}
	}
}

// walkMap changes one entry of every map. An entry is an unaddressable copy,
// so it is walked as a copy whose put rebuilds the map with the changed entry
// and writes it back through s.put.
func (s *slot) walkMap(path string) {
	s.t.Helper()
	for _, k := range s.bv.MapKeys() {
		key := k
		ek := path + "[" + keyString(key) + "]"
		saved := s.cv.MapIndex(key)
		putEntry := func(v reflect.Value) {
			nm := reflect.MakeMap(s.cv.Type())
			for _, kk := range s.cv.MapKeys() {
				nm.SetMapIndex(kk, s.cv.MapIndex(kk))
			}
			if v.IsValid() {
				nm.SetMapIndex(key, v)
			}
			s.put(nm)
		}
		entry := reflect.New(s.cv.Type().Elem()).Elem()
		entry.Set(saved)
		(&slot{
			t: s.t, base: s.base, clone: s.clone,
			bv: s.bv.MapIndex(key), cv: entry, put: putEntry,
		}).walk(ek)
		putEntry(saved) // restore the entry whatever the walk left
	}
}

// mutate writes val where the slot lives, requires Equal to notice the
// difference from base, then restores the old value and requires Equal to
// agree again.
func (s *slot) mutate(val any, path string) {
	s.t.Helper()
	vv := reflect.ValueOf(val)
	if !vv.IsValid() {
		return
	}
	if vv.Type() != s.cv.Type() {
		// A named type (refreshKind, FilterOp, a named string): the
		// walk's fresh value is of the underlying type.
		if !vv.Type().ConvertibleTo(s.cv.Type()) {
			return
		}
		vv = vv.Convert(s.cv.Type())
	}
	if vv.Interface() == s.cv.Interface() {
		return
	}
	saved := reflect.New(s.cv.Type()).Elem()
	saved.Set(s.cv)
	s.put(vv)
	if s.clone.Equal(s.base) {
		s.t.Errorf("Equal did not notice the change at %s (set to %v)", path, vv)
	}
	s.put(saved)
	if !s.clone.Equal(s.base) {
		s.t.Errorf("restoring %s did not bring Equal back to true", path)
	}
}

// derefPtr returns v's pointee when v is a non-nil pointer, else v.
func derefPtr(v reflect.Value) reflect.Value {
	if v.IsValid() && v.Kind() == reflect.Ptr && !v.IsNil() {
		return v.Elem()
	}
	return v
}

// keyString renders a map key for the walk's path label.
func keyString(k reflect.Value) string {
	if k.Kind() == reflect.String {
		return k.String()
	}
	return "?"
}

// TestDocumentEqualTypedPropValues covers the typed, uncomparable values
// sourcetrip, goread and the canvas put into NodeJSON.Props. Each is set as a
// prop on a document and on its clone; Equal must read them equal, and a
// changed element must read unequal. The list is the one app/propvalue's
// Equal handles: every slice type there ([]any, []string, []int, []float64,
// []bool, []map[string]any), the maps they nest in, and an opaque struct that
// falls back to ==. A new prop type added to the producers without a case in
// propvalue fails here.
func TestDocumentEqualTypedPropValues(t *testing.T) {
	list := []any{
		[]any{"a", 1, true, 1.5, nil},
		[]string{"Tab 1", "Tab 2"},
		[]int{1, 2, 3},
		[]float64{1.5, 2.5},
		[]bool{true, false},
		[]map[string]any{{"Label": "Row 1"}, {"Label": "Row 2"}},
		map[string]any{"Kind": "enum", "Options": []string{"a", "b"}},
		map[string]any{"Rows": []any{map[string]any{"Label": "Row 1"}}},
		propvalue.Opaque{Name: "n", N: 1},
		inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"a", "b"}, Required: true},
		&inputs.CellTemplate{Widget: "ProgressBar", Set: map[string]string{"value": "pct"}},
	}
	for _, v := range list {
		doc := &Document{Root: NodeJSON{Type: "Container", ID: "root", Props: map[string]interface{}{"prop": v}}}
		clone := doc.Clone()
		if !clone.Equal(doc) {
			t.Errorf("a clone carrying prop %T does not Equal its document", v)
			continue
		}
		changed := &Document{Root: NodeJSON{Type: "Container", ID: "root", Props: map[string]interface{}{"prop": changedProp(v)}}}
		if clone.Equal(changed) {
			t.Errorf("a changed prop %T still reads equal", v)
		}
	}
}

// changedProp returns a value of v's own dynamic type that differs from v, so
// the Equal comparison is exercised on the same type rather than on a
// type mismatch.
func changedProp(v any) any {
	switch x := v.(type) {
	case []any:
		return []any{"changed"}
	case []string:
		return []string{"changed"}
	case []int:
		return []int{9}
	case []float64:
		return []float64{9}
	case []bool:
		return []bool{!x[0]}
	case []map[string]any:
		return []map[string]any{{"Label": "changed"}}
	case map[string]any:
		return map[string]any{"Kind": "changed"}
	case propvalue.Opaque:
		return propvalue.Opaque{Name: "changed", N: 1}
	case inputs.CellEditor:
		return inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"changed"}, Required: true}
	case *inputs.CellTemplate:
		return &inputs.CellTemplate{Widget: "changed"}
	}
	return v
}

// TestDocumentCloneKeepsEmptyCollectionsEmpty pins that Clone keeps an empty
// non-nil collection empty in the fields it copies one by one (the others
// normalise to nil on both sides of a comparison): a clone that turned an empty
// list into nil would read as a change to Equal, and the dirty dot would light
// after an undo back to the saved state.
func TestDocumentCloneKeepsEmptyCollectionsEmpty(t *testing.T) {
	doc := &Document{
		Root:               NodeJSON{Type: "Container", ID: "root"},
		ShownGroups:        []string{},
		ShownTables:        []string{},
		HiddenGroups:       []string{},
		Pinned:             []string{},
		ThemeIconOverrides: map[string]string{},
		EdgeWaypoints:      []EdgeWaypoints{{FromNodeID: "a", ToNodeID: "b", Points: []NodePosition{}}},
	}
	clone := doc.Clone()
	if !clone.Equal(doc) || !doc.Equal(clone) {
		t.Errorf("a clone of a document with empty collections does not Equal it")
	}
}

// TestDocumentEqualRefDerivedNilVersusEmpty pins DeepEqual's answer for a Ref
// whose Derived is empty rather than nil (configure_data_derived.apply sets
// one): the two documents differ.
func TestDocumentEqualRefDerivedNilVersusEmpty(t *testing.T) {
	mk := func(d []StatePredicate) *Document {
		return &Document{
			Root:     NodeJSON{Type: "Container", ID: "root"},
			Datasets: []Dataset{{Name: "d", Filter: map[string]Ref{"p": {Kind: RefKindDerived, Derived: d}}}},
		}
	}
	if mk(nil).Equal(mk([]StatePredicate{})) {
		t.Error("a nil Derived reads equal to an empty one")
	}
	if !mk([]StatePredicate{}).Equal(mk([]StatePredicate{}).Clone()) {
		t.Error("an empty Derived does not Equal its clone")
	}
}

// TestDocumentEqualOperations covers every operation kind the designer stores
// in a Dataset.Op: the two list-query ops that carry no state (ListTickets,
// ListPersons) and TableQuery, plus one op whose Go type is uncomparable
// (CreateWorkflowTransition, which carries a Roles slice) that exercises
// equalOperation's panic-recovery fallback path. Equal must read identical
// operations as equal and a changed one as unequal.
func TestDocumentEqualOperations(t *testing.T) {
	cases := []struct {
		name string
		op   gql.Operation
	}{
		{"ListTickets", ops.ListTickets{}},
		{"ListPersons", ops.ListPersons{}},
		{"TableQuery", ops.TableQuery{Field: "tickets"}},
		{"CreateWorkflowTransition", ops.CreateWorkflowTransition{FromStateID: "a", ToStateID: "b", Name: "go", Roles: []string{"admin"}}},
	}
	for _, tc := range cases {
		doc := &Document{Root: NodeJSON{Type: "Container", ID: "root"}, Datasets: []Dataset{{Name: "d", Op: tc.op}}}
		clone := doc.Clone()
		if !clone.Equal(doc) {
			t.Errorf("%s: clone does not Equal original", tc.name)
		}
		// A changed op must read unequal. For the comparable ops we swap in
		// a different op of the same family; for the uncomparable one we
		// change a Roles element.
		var changed gql.Operation
		switch v := tc.op.(type) {
		case ops.TableQuery:
			changed = ops.TableQuery{Field: "persons"}
		case ops.CreateWorkflowTransition:
			v.Roles = []string{"user"}
			changed = v
		default:
			changed = ops.TableQuery{Field: "x"}
		}
		changedDoc := &Document{Root: NodeJSON{Type: "Container", ID: "root"}, Datasets: []Dataset{{Name: "d", Op: changed}}}
		if clone.Equal(changedDoc) {
			t.Errorf("%s: changed op still reads equal", tc.name)
		}
	}
}
