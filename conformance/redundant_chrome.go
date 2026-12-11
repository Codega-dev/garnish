package conformance

import (
	"go/ast"
	"go/token"
	"strings"
)

const ruleRedundantChrome = "redundant-chrome"

// CheckRedundantChrome flags a wrapper container that paints its own
// background/border/radius around a differently-shaped selection highlight,
// with asymmetric padding between the two boxes.
//
// The menu case is the exemplar: an outer paper with rounded corners and
// Top/Bottom-only padding wrapping sharp full-bleed rows. The corners follow
// the design token (theme.ShapeRadius role), so the chrome must go one way or
// the other — and the resolution is deletion (the outer box should not exist),
// which takes judgment about which surface survives. This rule therefore
// files the bug for a human or AI to evaluate; there is no deterministic fix.
func CheckRedundantChrome(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleRedundantChrome, f.Key) || strings.HasSuffix(f.Key, ".glimmer.go") {
			return nil
		}
		if _, ok := importsPkg(f, renderImport); !ok {
			return nil
		}
		var outerPos token.Pos
		var outerOK bool
		var innerPos token.Pos
		var innerOK bool
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				if isAsymmetricOuterBox(node, f) {
					if !outerOK {
						outerPos, outerOK = node.Pos(), true
					}
				}
				if isInnerHighlightStyle(node, f) {
					if !innerOK {
						innerPos, innerOK = node.Pos(), true
					}
				}
			case *ast.CallExpr:
				if isInnerHighlightCall(node, f) {
					if !innerOK {
						innerPos, innerOK = node.Pos(), true
					}
				}
			}
			return true
		})
		if outerOK && innerOK {
			at := outerPos
			if f.line(outerPos) == 0 {
				at = innerPos
			}
			return []Finding{{
				File: f.Abs, Line: f.line(at), Rule: ruleRedundantChrome, Severity: Blocking,
				Message: "redundant chrome: outer container paints rounded background/border with vertical-only padding around a differently-shaped selection highlight — remove the outer box so the highlight is the surface, resolved from the widget's shape role (theme.ShapeRadius); filed for human/AI evaluation, no autofix",
			}}
		}
		return nil
	})
}

// isAsymmetricOuterBox reports a render.Box literal with vertical-only
// padding: Top and/or Bottom non-zero while Left and Right are absent or zero.
// Symmetric padding (the ButtonIcon Space(2) box) does not match.
func isAsymmetricOuterBox(cl *ast.CompositeLit, f parsedFile) bool {
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || sel.Sel.Name != "Box" {
		return false
	}
	renderLocal, ok := importsPkg(f, renderImport)
	if !ok || x.Name != renderLocal {
		return false
	}
	vals := map[string]string{}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return false // positional form — not the wrapper pattern
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.INT {
			vals[k.Name] = lit.Value
		} else {
			vals[k.Name] = "expr" // token-sourced — counts as non-zero, symmetric-safe
		}
	}
	top := vals["Top"]
	bottom := vals["Bottom"]
	left, hasLeft := vals["Left"]
	right, hasRight := vals["Right"]
	vert := (top != "" && top != "0") || (bottom != "" && bottom != "0")
	side := (hasLeft && left != "0") || (hasRight && right != "0")
	return vert && !side
}

// isInnerHighlightStyle reports a render.Style literal that paints a
// highlight surface (background plus a corner radius).
func isInnerHighlightStyle(cl *ast.CompositeLit, f parsedFile) bool {
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || sel.Sel.Name != "Style" {
		return false
	}
	renderLocal, ok := importsPkg(f, renderImport)
	if !ok || x.Name != renderLocal {
		return false
	}
	var bg, radius bool
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch k.Name {
		case "BackgroundColor":
			bg = true
		case "BorderRadius":
			radius = true
		}
	}
	return bg && radius
}

// isInnerHighlightCall reports a rounded-fill/outline paint call — the inner
// selection surface drawn with a different shape than its wrapper.
func isInnerHighlightCall(call *ast.CallExpr, f parsedFile) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	renderLocal, ok := importsPkg(f, renderImport)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != renderLocal {
		return false
	}
	return sel.Sel.Name == "DrawRoundedFilled" || sel.Sel.Name == "DrawRoundedOutline"
}
