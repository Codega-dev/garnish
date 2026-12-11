package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const setterQualSrc = `package w

type Greeter interface{ Greet() string }

type Impl struct{}

func (Impl) Greet() string { return "hi" }

type Base struct{}

func (b *Base) SetPromoted(v string) {}

type Widget struct {
	*Base
	Title    string
	Promoted string
	Items    []byte
	Pair     string
	Count    int
	Handler  Impl
}

func (w *Widget) SetTitle(v string)      {}
func (w *Widget) SetItems(v ...byte)     {}
func (w *Widget) SetPair(a, b string)    {}
func (w *Widget) SetCount(v string)      {}
func (w *Widget) SetHandler(g Greeter)   {}
`

// loadSetterQualWidget type-checks setterQualSrc and returns the Widget
// named type plus a field-type lookup by name.
func loadSetterQualWidget(t *testing.T) (*types.Named, map[string]types.Type) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "w.go", setterQualSrc, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("w", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	named := pkg.Scope().Lookup("Widget").Type().(*types.Named)
	st := named.Underlying().(*types.Struct)
	byName := map[string]types.Type{}
	for i := 0; i < st.NumFields(); i++ {
		byName[st.Field(i).Name()] = st.Field(i).Type()
	}
	return named, byName
}

// TestSetterQualifies mirrors the old reflective applySetterMethod rule
// statically: a promoted setter qualifies, while variadic, multi-parameter,
// and non-assignable setters do not, and a concrete field type assigned to
// an interface parameter does.
func TestSetterQualifies(t *testing.T) {
	named, byName := loadSetterQualWidget(t)
	cases := []struct {
		field string
		goT   string
		want  bool
	}{
		{"Title", "string", true},    // direct SetTitle(string)
		{"Promoted", "string", true}, // SetPromoted promoted from *Base
		{"Items", "[]byte", false},   // SetItems is variadic
		{"Pair", "string", false},    // SetPair takes two parameters
		{"Count", "int", false},      // SetCount takes a string
		{"Handler", "Impl", true},    // Impl implements the Greeter parameter
	}
	for _, c := range cases {
		ft, ok := byName[c.field]
		if !ok {
			t.Fatalf("field %q not found in Widget struct", c.field)
		}
		f := fieldEntry{Name: c.field, GoType: c.goT, FieldType: ft}
		if got := setterQualifies(named, f); got != c.want {
			t.Errorf("setterQualifies(%q) = %v, want %v", c.field, got, c.want)
		}
	}
}

// TestSetterQualifies_SyntheticFieldsHaveNoSetter pins the exclusions:
// synthetic "command" fields and tree-shape element fields carry no typed
// Go value for a setter, even when a same-named method exists.
func TestSetterQualifies_SyntheticFieldsHaveNoSetter(t *testing.T) {
	named, byName := loadSetterQualWidget(t)
	titleT := byName["Title"]
	if setterQualifies(named, fieldEntry{Name: "Title", GoType: "command", FieldType: titleT}) {
		t.Errorf("command-typed field must not qualify")
	}
	if setterQualifies(named, fieldEntry{
		Name: "Title", GoType: "[]NamedStruct", FieldType: titleT,
		Element: []fieldEntry{{Name: "Label", GoType: "string"}},
	}) {
		t.Errorf("element field must not qualify")
	}
}
