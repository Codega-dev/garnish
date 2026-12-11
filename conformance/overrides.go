package conformance

import (
	"go/ast"
	"go/token"
	"path/filepath"
)

const ruleChildrenDraw = "children-draw-pairing"

// recvTypeName returns the base type name of a method receiver (unwrapping
// pointer and generic forms), or "" if it can't be determined.
func recvTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr: // generic receiver T[P]
		return recvTypeName(t.X)
	case *ast.IndexListExpr:
		return recvTypeName(t.X)
	}
	return ""
}

// CheckChildrenDrawPairing flags an exported widget type that defines Children()
// without also defining Draw(). Overriding Children() without Draw() silently
// breaks child paint — Go has no virtual dispatch on the embedded
// BaseWidget.Draw, so the base paint walks the base child list, not the
// override's. Methods are aggregated per package directory (a type may split its
// methods across files).
func CheckChildrenDrawPairing(cfg Config) []Finding {
	type tinfo struct {
		methods     map[string]bool
		childrenPos token.Pos
		file        parsedFile
	}
	byDirType := map[string]map[string]*tinfo{}

	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		dir := filepath.Dir(f.Abs)
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			recv := recvTypeName(fn.Recv.List[0].Type)
			if recv == "" || !ast.IsExported(recv) {
				continue
			}
			types := byDirType[dir]
			if types == nil {
				types = map[string]*tinfo{}
				byDirType[dir] = types
			}
			ti := types[recv]
			if ti == nil {
				ti = &tinfo{methods: map[string]bool{}}
				types[recv] = ti
			}
			ti.methods[fn.Name.Name] = true
			if fn.Name.Name == "Children" {
				ti.childrenPos = fn.Name.Pos()
				ti.file = f
			}
		}
		return nil
	})

	var out []Finding
	for _, types := range byDirType {
		for name, ti := range types {
			if !ti.methods["Children"] || ti.methods["Draw"] {
				continue
			}
			if cfg.exempt(ruleChildrenDraw, ti.file.Key) {
				continue
			}
			out = append(out, Finding{
				File: ti.file.Abs, Line: ti.file.line(ti.childrenPos), Rule: ruleChildrenDraw, Severity: Blocking,
				Message: "type " + name + " overrides Children() without Draw() — child paint silently breaks (no virtual dispatch on embedded BaseWidget.Draw)",
			})
		}
	}
	return out
}
