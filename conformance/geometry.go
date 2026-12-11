package conformance

import (
	"go/ast"
	"go/token"
	"strings"
)

const ruleMagicGeometry = "magic-geometry"

// geometryArgs maps a render.Draw* function to the argument positions that are
// geometry which must be resolved through a theme mechanism — a corner radius
// via theme.ShapeRadius(role, w, h), any other painted dimension via
// theme.Space(mult) — rather than a bare pixel literal. Kept deliberately narrow
// (rounded-rect radius + stroke) — the highest-signal, lowest-false-positive
// cases. A literal 0 (square / no-stroke sentinel) or 1 (a 1px hairline stroke)
// is allowed. Widen via exemptions, not by loosening the matcher.
var geometryArgs = map[string][]int{
	"DrawRoundedFilled":  {2},    // (screen, r, radius, col)
	"DrawRoundedOutline": {2, 3}, // (screen, r, radius, strokeWidth, col)
}

// CheckMagicGeometry flags a bare non-zero integer literal used as a corner
// radius or stroke width: the radius/stroke arguments of the render
// rounded-rect calls, and the BorderRadius field of a render.Style composite
// literal. A corner radius must come from theme.ShapeRadius(role, w, h) — the
// widget picks a shape role and the radius derives from its own size; any
// other painted dimension comes from theme.Space(mult) (or a named *Unit
// multiple). A bare pixel literal is the "magic number"; theme.Space(mult) is
// the sanctioned form. Generated *.glimmer.go files are skipped — their
// literals are the code generator's to fix.
func CheckMagicGeometry(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleMagicGeometry, f.Key) || strings.HasSuffix(f.Key, ".glimmer.go") {
			return nil
		}
		renderLocal, ok := importsPkg(f, renderImport)
		if !ok {
			return nil
		}
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CallExpr:
				out = append(out, checkGeometryCall(f, node, renderLocal)...)
			case *ast.CompositeLit:
				out = append(out, checkBorderRadiusLiteral(f, node, renderLocal)...)
			}
			return true
		})
		return out
	})
}

func checkGeometryCall(f parsedFile, call *ast.CallExpr, renderLocal string) []Finding {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != renderLocal {
		return nil
	}
	idxs, ok := geometryArgs[sel.Sel.Name]
	if !ok {
		return nil
	}
	var out []Finding
	for _, idx := range idxs {
		if idx >= len(call.Args) {
			continue
		}
		lit, ok := call.Args[idx].(*ast.BasicLit)
		// 0 is the square / no-stroke sentinel; 1 is a 1px hairline —
		// both are legible constants that don't need a theme mechanism.
		if ok && lit.Kind == token.INT && lit.Value != "0" && lit.Value != "1" {
			out = append(out, Finding{
				File: f.Abs, Line: f.line(lit.Pos()), Rule: ruleMagicGeometry, Severity: Blocking,
				Message: "magic geometry: literal " + lit.Value + " passed to render." + sel.Sel.Name + " — a radius must come from theme.ShapeRadius(role, w, h), any other dimension from theme.Space(mult)",
			})
		}
	}
	return out
}

// checkBorderRadiusLiteral flags a bare int literal in render.Style's
// BorderRadius field — the corner radius belongs to a shape role
// (SetShape / theme.ShapeRadius), not a per-widget pixel constant. 0 (square)
// and 1 stay legible as literals.
func checkBorderRadiusLiteral(f parsedFile, cl *ast.CompositeLit, renderLocal string) []Finding {
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || x.Name != renderLocal || sel.Sel.Name != "Style" {
		return nil
	}
	var out []Finding
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok || k.Name != "BorderRadius" {
			continue
		}
		lit, ok := kv.Value.(*ast.BasicLit)
		if ok && lit.Kind == token.INT && lit.Value != "0" && lit.Value != "1" {
			out = append(out, Finding{
				File: f.Abs, Line: f.line(lit.Pos()), Rule: ruleMagicGeometry, Severity: Blocking,
				Message: "magic geometry: literal " + lit.Value + " for render.Style.BorderRadius — a corner radius comes from a shape role (SetShape / theme.ShapeRadius), not a pixel constant",
			})
		}
	}
	return out
}
