package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const promotedSrc = `package w

type Base struct{}

func (b *Base) Visible() bool     { return true }
func (b *Base) SetVisible(v bool) {}

type shell[V any] struct{ v V }

func (s *shell[V]) Value() V     { return s.v }
func (s *shell[V]) SetValue(v V) { s.v = v }

type Picker struct {
	*Base
	*shell[int]
}
`

// A pair promoted through an unexported embedding (a widget family's private
// generic shell) is the widget's own and must reach the schema; one promoted
// from an exported base belongs to that base and must not. Before this rule
// the datetime pickers lost their inspector Value when Plan 131 moved it onto
// pickerShell[V].
func TestCollectMethodFields_PromotedThroughUnexportedEmbeddingIsOwn(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "w.go", promotedSrc, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("w", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	named := pkg.Scope().Lookup("Picker").Type().(*types.Named)
	got := map[string]bool{}
	for _, fe := range collectMethodFields(named, func(*types.Package) string { return "w" }, nil) {
		got[fe.Name] = true
	}
	if !got["Value"] {
		t.Errorf("Value (promoted from the unexported shell) is missing: %v", got)
	}
	if got["Visible"] {
		t.Errorf("Visible (promoted from the exported Base) surfaced as the widget's own: %v", got)
	}
}
