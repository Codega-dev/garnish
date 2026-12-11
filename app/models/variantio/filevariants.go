// FileVariants extracts file-level variant blocks from a Go source file
// without executing it: top-level `var X = catalog.Variant{...}` declarations
// plus catalog.RegisterVariant / RegisterOwnedVariant (and their Try/Builtin
// forms) calls in init() bodies.
//
// This is the file-level variant model: every variant lives in the .glimmer.go
// (or registration file) that declares it, and served plugin panel bytes load
// through here — the plugin binary never executes panel files, so init()
// registration alone would never run at runtime. The caller registers the
// results under the file's owner tag (TryRegisterOwnedVariant) and drops them
// via catalog.UnregisterOwner on unload; variant literals may also carry
// Owner themselves, in which case the call's owner arg wins when non-empty.
// Parse stays the project variants-file path.
package variantio

import (
	"go/ast"
	"go/parser"
	"go/token"

	"github.com/ricochet2200/glimmer/catalog"
)

// FileVariants reads filename's source and returns the variant blocks it
// declares, in source order. Returns nil (no error) when the file declares
// none. Malformed blocks are skipped, never fatal — a half-edited file must
// not break the loader.
func FileVariants(filename string, src []byte) ([]catalog.Variant, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}

	var out []catalog.Variant
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.GenDecl:
			out = append(out, varDeclVariants(decl)...)
		case *ast.FuncDecl:
			out = append(out, initCallVariants(decl)...)
		}
	}
	return out, nil
}

// varDeclVariants decodes top-level `var` specs whose value is a
// catalog.Variant composite literal: `var X = catalog.Variant{...}` and
// grouped `var ( ... )` forms.
func varDeclVariants(decl *ast.GenDecl) []catalog.Variant {
	if decl.Tok != token.VAR {
		return nil
	}
	var out []catalog.Variant
	for _, spec := range decl.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Values) != 1 {
			continue
		}
		lit := unwrapCompositeLit(vs.Values[0])
		if lit == nil || !isSelector(lit.Type, "catalog", "Variant") {
			continue
		}
		out = append(out, decodeVariant(lit))
	}
	return out
}

// initCallVariants decodes catalog variant registration calls in an init()
// body: RegisterVariant / TryRegisterVariant / RegisterBuiltinVariant (one
// composite-lit arg) and RegisterOwnedVariant / TryRegisterOwnedVariant
// (owner string plus literal). Unknown call shapes are ignored.
func initCallVariants(fn *ast.FuncDecl) []catalog.Variant {
	if fn.Name.Name != "init" || fn.Body == nil {
		return nil
	}
	var out []catalog.Variant
	for _, stmt := range fn.Body.List {
		es, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		switch {
		case isSelector(call.Fun, "catalog", "RegisterVariant"),
			isSelector(call.Fun, "catalog", "TryRegisterVariant"),
			isSelector(call.Fun, "catalog", "RegisterBuiltinVariant"),
			isSelector(call.Fun, "catalog", "TryRegisterBuiltinVariant"):
			if len(call.Args) != 1 {
				continue
			}
			if lit := unwrapCompositeLit(call.Args[0]); lit != nil {
				out = append(out, decodeVariant(lit))
			}
		case isSelector(call.Fun, "catalog", "RegisterOwnedVariant"),
			isSelector(call.Fun, "catalog", "TryRegisterOwnedVariant"):
			if len(call.Args) != 2 {
				continue
			}
			lit := unwrapCompositeLit(call.Args[1])
			if lit == nil {
				continue
			}
			v := decodeVariant(lit)
			if owner := stringLit(call.Args[0]); owner != "" {
				v.Owner = owner
			}
			out = append(out, v)
		}
	}
	return out
}
