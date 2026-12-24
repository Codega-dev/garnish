package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const callbackBundleSrc = `package inputs

type GanttTimescale struct {
	PixelsPerDay float64
	TickLabel    func() string
}

type Hooks struct {
	Name    string
	OnEvent func()
}

type Plain struct{ N int }

type Tree struct {
	TimelineScale *GanttTimescale
	Designer      Hooks
	Plain         *Plain
}
`

// A named data struct keeps its place in the schema when it gains an optional
// callback; a bundle of callbacks stays out. Before this rule Tree and
// FileExplorer lost TimelineScale when GanttTimescale gained TickLabel.
func TestIsCallbackBundle(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "inputs.go", callbackBundleSrc, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{Importer: importer.Default()}).Check("inputs", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tree := pkg.Scope().Lookup("Tree").Type().Underlying().(*types.Struct)
	want := map[string]bool{"TimelineScale": false, "Designer": true, "Plain": false}
	for i := 0; i < tree.NumFields(); i++ {
		fd := tree.Field(i)
		if got := isCallbackBundle(fd.Type()); got != want[fd.Name()] {
			t.Errorf("isCallbackBundle(%s) = %v, want %v", fd.Name(), got, want[fd.Name()])
		}
	}
}
