package conformance

import (
	"go/ast"
	"go/token"
	"strings"
)

const ruleRawColor = "raw-color"

// colorComposites are the image/color struct types whose channels a literal can
// hardcode. Every one of them is a way of writing a fixed colour, so the rule
// has to know all of them rather than only the RGBA the old line regex matched.
var colorComposites = map[string]bool{
	"RGBA": true, "NRGBA": true, "RGBA64": true, "NRGBA64": true,
	"Gray": true, "Gray16": true, "Alpha": true, "Alpha16": true,
	"CMYK": true, "YCbCr": true,
}

// colorNamed are the package-level colours that are fixed by definition.
var colorNamed = map[string]bool{
	"Black": true, "White": true, "Transparent": true, "Opaque": true,
}

// CheckRawColors flags hardcoded colours in widget code (CLAUDE.md §5): a colour
// must be a token, a derivation of one, or a variant-controlled ColorValue
// field, so that it can be changed without editing code.
//
// It is a single AST walk. The half that used to be a line regex missed every
// form but keyed hex RGBA — positional channels, decimal channels, NRGBA,
// multi-line literals, elided types inside a slice or map, an aliased import —
// and false-positived on any comment that happened to contain the text.
//
// Deliberately NOT flagged:
//
//   - Non-constant channels. color.RGBA{R: tok.Primary.R, …, A: 0x60} is a tint
//     OF a token, which is the correct and most common shape in widget code.
//   - The zero and transparent sentinels, color.RGBA{} and color.RGBA{A: 0}.
//     They mean "no fill" rather than a colour, and ColorValue.IsZero treats a
//     transparent literal as unset, so they could not become fields anyway.
//   - A literal in an authoring position (see literalIsAuthored), which is where
//     a genuine one-off colour is supposed to live.
//
// Generated .glimmer.go files stay in scope. raw-color is deliberately the one
// rule that does not skip them: the designer emits colour as a ColorValue, so a
// bare literal there is always a bug.
func CheckRawColors(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleRawColor, f.Key) {
			return nil
		}
		pkg, ok := importsPkg(f, "image/color")
		if !ok {
			return nil
		}
		var out []Finding
		authored := authoredLiterals(f, pkg)
		elemType := compositeElemTypes(f)

		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.SelectorExpr:
				// color.Black / color.White / color.Transparent / color.Opaque
				x, isIdent := e.X.(*ast.Ident)
				if !isIdent || x.Name != pkg || !colorNamed[e.Sel.Name] {
					return true
				}
				if authored[ast.Node(e)] {
					return true
				}
				out = append(out, Finding{
					File: f.Abs, Line: f.line(e.Pos()), Rule: ruleRawColor, Severity: Blocking,
					Message: "raw " + pkg + "." + e.Sel.Name + " — pull a neutral from theme.Active().Tokens.* (CLAUDE.md §5)",
				})

			case *ast.CompositeLit:
				name, ok := colorCompositeName(e, pkg, elemType)
				if !ok || authored[ast.Node(e)] {
					return true
				}
				if !isHardcoded(e) {
					return true // a tint of a token, or the transparent sentinel
				}
				out = append(out, Finding{
					File: f.Abs, Line: f.line(e.Pos()), Rule: ruleRawColor, Severity: Blocking,
					Message: "raw colour literal " + pkg + "." + name + "{…} — pull from theme.Active().Tokens.*, derive from a token, or put it on the widget as a theme.ColorValue field (CLAUDE.md §5)",
				})
			}
			return true
		})
		return out
	})
}

// colorCompositeName resolves the color type a composite literal builds, whether
// it names the type itself (color.RGBA{…}) or elides it inside a typed
// container ([]color.RGBA{{…}, {…}}) — the shape every palette in the repo uses.
func colorCompositeName(e *ast.CompositeLit, pkg string, elemType map[*ast.CompositeLit]string) (string, bool) {
	if e.Type == nil {
		name, ok := elemType[e]
		return name, ok
	}
	sel, ok := e.Type.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || x.Name != pkg || !colorComposites[sel.Sel.Name] {
		return "", false
	}
	return sel.Sel.Name, true
}

// compositeElemTypes maps every type-eliding composite literal to the color type
// its parent container declares, so `[]color.RGBA{{R: 0x11, …}}` is caught.
func compositeElemTypes(f parsedFile) map[*ast.CompositeLit]string {
	out := map[*ast.CompositeLit]string{}
	ast.Inspect(f.AST, func(n ast.Node) bool {
		parent, ok := n.(*ast.CompositeLit)
		if !ok || parent.Type == nil {
			return true
		}
		name, ok := containerElemColor(parent.Type)
		if !ok {
			return true
		}
		for _, el := range parent.Elts {
			// A map literal's elements are key: value; the value is the colour.
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if lit, ok := el.(*ast.CompositeLit); ok && lit.Type == nil {
				out[lit] = name
			}
		}
		return true
	})
	return out
}

// containerElemColor names the color type a slice, array or map literal holds.
func containerElemColor(t ast.Expr) (string, bool) {
	var elem ast.Expr
	switch c := t.(type) {
	case *ast.ArrayType:
		elem = c.Elt
	case *ast.MapType:
		elem = c.Value
	default:
		return "", false
	}
	sel, ok := elem.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if _, ok := sel.X.(*ast.Ident); !ok {
		return "", false
	}
	if !colorComposites[sel.Sel.Name] {
		return "", false
	}
	return sel.Sel.Name, true
}

// isHardcoded reports whether EVERY channel is a literal constant and at least
// one is non-zero — the only shape that is actually a fixed colour.
//
// One expression channel is enough to make it a tint OF something:
// color.RGBA{R: tok.Primary.R, G: tok.Primary.G, B: tok.Primary.B, A: 0x60} and
// its positional twin color.RGBA{rc.R, rc.G, rc.B, 255} both follow the theme,
// and they are the most common colour expressions in widget code. Requiring
// only SOME constant channel flags all of them.
//
// All-zero (color.RGBA{}, color.RGBA{A: 0}) is the transparent sentinel: it
// means "no fill" rather than a colour, and ColorValue.IsZero would read it back
// as unset, so it could never become a field either.
func isHardcoded(e *ast.CompositeLit) bool {
	sawNonZero := false
	for _, el := range e.Elts {
		v := el
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			v = kv.Value
		}
		lit, ok := v.(*ast.BasicLit)
		if !ok || lit.Kind != token.INT {
			return false // an expression channel: a tint, not a fixed colour
		}
		if !isZeroLiteral(lit.Value) {
			sawNonZero = true
		}
	}
	return sawNonZero
}

func isZeroLiteral(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimLeft(s, "0")
	return s == ""
}

// authoredLiterals marks the colour literals sitting in an authoring position,
// where a fixed colour is the sanctioned form:
//
//   - the payload of a theme.ColorValue — theme.LiteralColor(c) or
//     theme.ColorValue{Literal: c} — anywhere it is being AUTHORED, which covers
//     a catalog.Variant's FieldOverride (the home for a genuine one-off colour,
//     editable because garnish dev-edits built-in variants in place) and a
//     designer-generated page, where a custom picker choice emits exactly that;
//   - the right-hand side of an assignment to a theme.ColorValue field.
//
// It stays illegal wherever the value flows into paint — a render.Draw* argument
// or a render.Style field — which closes the laundering route of wrapping a
// hardcoded colour in LiteralColor inside Draw.
func authoredLiterals(f parsedFile, pkg string) map[ast.Node]bool {
	out := map[ast.Node]bool{}
	themePkg, hasTheme := importsPkg(f, "github.com/ricochet2200/glimmer/theme")
	if !hasTheme {
		return out
	}
	mark := func(e ast.Expr) {
		ast.Inspect(e, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.CompositeLit, *ast.SelectorExpr:
				out[n] = true
			}
			return true
		})
	}
	ast.Inspect(f.AST, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.CallExpr:
			// theme.LiteralColor(<literal>)
			sel, ok := e.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "LiteralColor" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != themePkg {
				return true
			}
			if insidePaintCall(f, e) {
				return true
			}
			for _, a := range e.Args {
				mark(a)
			}

		case *ast.CompositeLit:
			// theme.ColorValue{Literal: <literal>}
			sel, ok := e.Type.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "ColorValue" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != themePkg {
				return true
			}
			for _, el := range e.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Literal" {
					mark(kv.Value)
				}
			}
		}
		return true
	})
	return out
}

// insidePaintCall reports whether the node sits inside a render.Draw* call, the
// laundering route the carve-out must not open.
func insidePaintCall(f parsedFile, target ast.Node) bool {
	found := false
	ast.Inspect(f.AST, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !strings.HasPrefix(sel.Sel.Name, "Draw") {
			return true
		}
		ast.Inspect(call, func(inner ast.Node) bool {
			if inner == target {
				found = true
			}
			return !found
		})
		return !found
	})
	return found
}
