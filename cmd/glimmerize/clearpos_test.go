//go:build go1.26

package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"testing"

	"golang.org/x/tools/go/packages"
)

// TestClearPosClearsEveryASTNodeType builds one value of every exported go/ast
// node type that has a position field, sets all its position fields, runs
// clearPos, and checks that every position field is zero. The list of node
// types comes from the go/ast package through go/types, so a type a new Go
// version adds fails this test until clearPos covers it.
func TestClearPosClearsEveryASTNodeType(t *testing.T) {
	posType := reflect.TypeOf(token.NoPos)
	registry := posNodeRegistry()
	names := astPosNodeTypes(t)
	if len(names) == 0 {
		t.Fatal("go/types reported no go/ast node types with position fields")
	}
	for _, name := range names {
		typ, ok := registry[name]
		if !ok {
			t.Errorf("go/ast node type %s has position fields but is missing from the test registry; add it to clearPos", name)
			continue
		}
		v := reflect.New(typ).Elem()
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Type() == posType {
				f.SetInt(1)
			}
		}
		node, ok := v.Addr().Interface().(ast.Node)
		if !ok {
			t.Fatalf("%s does not implement ast.Node", name)
		}
		clearPos(node)
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Type() == posType && f.Int() != int64(token.NoPos) {
				t.Errorf("clearPos left %s.%s = %d", name, typ.Field(i).Name, f.Int())
			}
		}
	}
}

// astPosNodeTypes returns the exported go/ast node types that have a
// token.Pos field, using go/types over the standard library package.
func astPosNodeTypes(t *testing.T) []string {
	t.Helper()
	loaded, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedTypes}, "go/ast")
	if err != nil {
		t.Fatalf("load go/ast: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Types == nil {
		t.Fatalf("load go/ast: got %d packages", len(loaded))
	}
	pkg := loaded[0].Types
	nodeObj := pkg.Scope().Lookup("Node")
	if nodeObj == nil {
		t.Fatal("go/ast has no Node type")
	}
	nodeIface, ok := nodeObj.Type().Underlying().(*types.Interface)
	if !ok {
		t.Fatalf("go/ast.Node is not an interface: %T", nodeObj.Type().Underlying())
	}
	var names []string
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		if obj == nil || !obj.Exported() {
			continue
		}
		tn, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}
		named, ok := types.Unalias(tn.Type()).(*types.Named)
		if !ok {
			continue
		}
		st, ok := named.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		hasPos := false
		for i := 0; i < st.NumFields(); i++ {
			if isTokenPosType(st.Field(i).Type()) {
				hasPos = true
				break
			}
		}
		if !hasPos {
			continue
		}
		if !types.Implements(types.NewPointer(named), nodeIface) {
			continue
		}
		names = append(names, name)
	}
	return names
}

func isTokenPosType(typ types.Type) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "go/token" && obj.Name() == "Pos"
}

// posNodeRegistry maps every go/ast node type's name to its reflect.Type so the
// test can construct one with reflect. A node type reported by go/types that is
// missing here fails TestClearPosClearsEveryASTNodeType.
func posNodeRegistry() map[string]reflect.Type {
	nodes := []ast.Node{
		(*ast.Comment)(nil),
		(*ast.FieldList)(nil),
		(*ast.BadExpr)(nil),
		(*ast.Ident)(nil),
		(*ast.Ellipsis)(nil),
		(*ast.BasicLit)(nil),
		(*ast.CompositeLit)(nil),
		(*ast.ParenExpr)(nil),
		(*ast.IndexExpr)(nil),
		(*ast.IndexListExpr)(nil),
		(*ast.SliceExpr)(nil),
		(*ast.TypeAssertExpr)(nil),
		(*ast.CallExpr)(nil),
		(*ast.StarExpr)(nil),
		(*ast.UnaryExpr)(nil),
		(*ast.BinaryExpr)(nil),
		(*ast.KeyValueExpr)(nil),
		(*ast.ArrayType)(nil),
		(*ast.StructType)(nil),
		(*ast.FuncType)(nil),
		(*ast.InterfaceType)(nil),
		(*ast.MapType)(nil),
		(*ast.ChanType)(nil),
		(*ast.BadStmt)(nil),
		(*ast.EmptyStmt)(nil),
		(*ast.LabeledStmt)(nil),
		(*ast.SendStmt)(nil),
		(*ast.IncDecStmt)(nil),
		(*ast.AssignStmt)(nil),
		(*ast.GoStmt)(nil),
		(*ast.DeferStmt)(nil),
		(*ast.ReturnStmt)(nil),
		(*ast.BranchStmt)(nil),
		(*ast.BlockStmt)(nil),
		(*ast.IfStmt)(nil),
		(*ast.CaseClause)(nil),
		(*ast.SwitchStmt)(nil),
		(*ast.TypeSwitchStmt)(nil),
		(*ast.CommClause)(nil),
		(*ast.SelectStmt)(nil),
		(*ast.ForStmt)(nil),
		(*ast.RangeStmt)(nil),
		(*ast.ImportSpec)(nil),
		(*ast.TypeSpec)(nil),
		(*ast.BadDecl)(nil),
		(*ast.GenDecl)(nil),
		(*ast.File)(nil),
		(*ast.Directive)(nil),
	}
	m := make(map[string]reflect.Type, len(nodes))
	for _, n := range nodes {
		typ := reflect.TypeOf(n).Elem()
		m[typ.Name()] = typ
	}
	return m
}
