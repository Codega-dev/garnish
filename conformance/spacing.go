package conformance

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

const ruleCustomSpacing = "custom-spacing"

const layoutImport = "github.com/ricochet2200/glimmer/layout"

// layoutGapArgs maps a layout constructor to the argument positions that are
// inter-child spacing and must resolve through tk.Space(mult) rather than a
// bare pixel literal. GridLayout's first arg is a column count, not spacing;
// NewAutoGridLayout's first arg is the minimum column width, a Space multiple.
var layoutGapArgs = map[string][]int{
	"NewVerticalLayout":   {0},
	"NewHorizontalLayout": {0},
	"NewWrapLayout":       {0, 1},
	"NewGridLayout":       {1, 2},
	"NewAutoGridLayout":   {0, 1, 2},
}

// CheckCustomSpacing flags a bare integer literal used as spacing: a field
// value in a render.Box composite literal (padding/margin/inset), a
// BorderWidth in a render.Style literal, or a gap argument to a layout
// constructor. Spacing must come from the theme's spacing scale —
// tk.Space(mult) on the active Tokens — so a global spacing retune applies
// everywhere and the value is legible at the call site (CLAUDE.md §5). A
// token-sourced value is a call or selector, never a literal, so it can't
// match. Allowed literals: 0 (the no-spacing sentinel) everywhere, and 1 on
// BorderWidth (a 1px hairline stroke).
//
// A named spacing constant is the same violation one step removed: an int
// const, var, := local or keyed composite-literal field whose name contains
// pad, gap, inset, margin, gutter or spacing (any case) and whose value is a
// non-zero integer literal is raw pixels behind a name — fitPadding = 40 is
// no more themeable than a bare 40. Such a declaration is flagged so it is
// resolved through tk.Space(mult) or a theme role, or marked with the
// ignore directive when the value must not scale. Names ending in Mult,
// Multiple or Units already speak in Space multiples and are not flagged.
//
// Generated *.glimmer.go files are skipped wholesale: the designer's code
// generator emits their literals, so the fix belongs in the generator
// (gowrite), never in its output. cards/refscreens/ scratch work is out of
// scope and skipped the same way.
//
// Go only: the matcher is AST-based and walkFiles already yields .go files,
// but the rule re-checks the suffix so a future caller passing a synthetic
// Root (or a wider scanner) cannot flag a non-Go path.
//
// An intentionally off-grid value opts out with a line-level override:
//
//	// conformance:ignore custom-spacing <reason>
//	render.Box{Left: 10} // conformance:ignore custom-spacing — optical alignment
//
// A trailing directive covers its own line; a standalone directive covers the
// next line. Prefer the token; the directive is for the exception, with the
// reason in the comment.
//
// Widen this rule by burning down an exemption list, not by loosening the
// matcher (mirrors magic-geometry's stance).
func CheckCustomSpacing(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if !strings.HasSuffix(f.Key, ".go") {
			return nil
		}
		if cfg.exempt(ruleCustomSpacing, f.Key) || strings.HasSuffix(f.Key, ".glimmer.go") {
			return nil
		}
		if isRefscreenKey(f.Key) {
			return nil
		}
		var out []Finding
		renderLocal, hasRender := importsPkg(f, renderImport)
		layoutLocal, hasLayout := importsPkg(f, layoutImport)
		if !hasRender && !hasLayout {
			// The literal checks need their imports, but a named spacing
			// constant is raw pixels in any file — keep walking for it.
			return checkSpacingConstants(f)
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				if !hasRender {
					return true
				}
				out = append(out, checkSpacingLiteral(f, node, renderLocal)...)
			case *ast.CallExpr:
				if !hasLayout {
					return true
				}
				out = append(out, checkLayoutGaps(f, node, layoutLocal)...)
			}
			return true
		})
		out = append(out, checkSpacingConstants(f)...)
		return out
	})
}

// isRefscreenKey reports whether a repo-relative exemption key is under the
// cards/refscreens/ scratch tree: untracked owner scratch work that no rule
// reads.
func isRefscreenKey(key string) bool {
	return key == "cards/refscreens" || strings.HasPrefix(key, "cards/refscreens/")
}

// spacingNameWords are the name fragments that mark a declaration as
// spacing: matched case-insensitively against const, var, := and keyed
// field names.
var spacingNameWords = []string{"pad", "gap", "inset", "margin", "gutter", "spacing"}

// spacingCountSuffixes are the name endings that already speak in Space
// multiples: a padMult is resolved through tk.Space, never raw pixels.
var spacingCountSuffixes = []string{"Mult", "Multiple", "Units"}

// isSpacingName reports whether name declares spacing: it contains one of
// the spacing words (any case) and does not end in a count suffix.
func isSpacingName(name string) bool {
	for _, s := range spacingCountSuffixes {
		if strings.HasSuffix(name, s) {
			return false
		}
	}
	lowered := strings.ToLower(name)
	for _, w := range spacingNameWords {
		if strings.Contains(lowered, w) {
			return true
		}
	}
	return false
}

// checkSpacingConstants flags named spacing constants: an int const, var,
// := local or keyed composite-literal field whose name marks it as spacing
// and whose value is a non-zero integer literal. The fix is the same
// token the literal checks point at — tk.Space(mult) or a theme role —
// and the escape hatch is the same line-level directive, for a value that
// must not scale.
func checkSpacingConstants(f parsedFile) []Finding {
	var out []Finding
	ast.Inspect(f.AST, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GenDecl:
			if node.Tok != token.CONST && node.Tok != token.VAR {
				return true
			}
			for _, spec := range node.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					var v ast.Expr
					if i < len(vs.Values) {
						v = vs.Values[i]
					} else if len(vs.Values) == 1 {
						v = vs.Values[0]
					}
					if v == nil {
						continue
					}
					out = append(out, checkSpacingNamedValue(f, name.Name, v)...)
				}
			}
		case *ast.AssignStmt:
			if node.Tok != token.DEFINE {
				return true
			}
			for i, lhs := range node.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				rhs := assignRHS(node, i)
				if rhs == nil {
					continue
				}
				out = append(out, checkSpacingNamedValue(f, id.Name, rhs)...)
			}
		case *ast.CompositeLit:
			for _, el := range node.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				k, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				out = append(out, checkSpacingNamedValue(f, k.Name, kv.Value)...)
			}
		}
		return true
	})
	return out
}

// checkSpacingNamedValue flags one named value when it is a spacing name
// holding a non-zero integer literal: the finding points at the value, so
// the directive covers the declaration line it sits on.
func checkSpacingNamedValue(f parsedFile, name string, v ast.Expr) []Finding {
	if !isSpacingName(name) {
		return nil
	}
	lit, ok := v.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT || lit.Value == "0" {
		return nil
	}
	line := f.line(lit.Pos())
	if ignoredOnLine(f, line, ruleCustomSpacing) {
		return nil
	}
	return []Finding{{
		File: f.Abs, Line: line, Rule: ruleCustomSpacing, Severity: Blocking,
		Message: fmt.Sprintf("custom spacing: spacing constant %s = %s is raw pixels — "+
			"resolve it through tk.Space(mult) or a theme role, or mark it "+
			"`// conformance:ignore custom-spacing <reason>` if it must not scale",
			name, lit.Value),
	}}
}

// checkSpacingLiteral flags bare int literals in render.Box fields and the
// BorderWidth field of a render.Style literal.
func checkSpacingLiteral(f parsedFile, cl *ast.CompositeLit, renderLocal string) []Finding {
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || x.Name != renderLocal {
		return nil
	}
	var out []Finding
	switch sel.Sel.Name {
	case "Box":
		for _, el := range cl.Elts {
			// Support both keyed (Left: 8) and positional (render.Box{8, ...})
			// forms; report the field name when it's keyed.
			val, field := el, ""
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				val = kv.Value
				if k, ok := kv.Key.(*ast.Ident); ok {
					field = k.Name
				}
			}
			lit, ok := val.(*ast.BasicLit)
			if !ok || lit.Kind != token.INT || lit.Value == "0" {
				continue
			}
			line := f.line(lit.Pos())
			if ignoredOnLine(f, line, ruleCustomSpacing) {
				continue
			}
			where := "render.Box"
			if field != "" {
				where += "." + field
			}
			out = append(out, Finding{
				File: f.Abs, Line: line, Rule: ruleCustomSpacing, Severity: Blocking,
				Message: "custom spacing: literal " + lit.Value + " for " + where +
					" — use tk.Space(mult) on the active theme Tokens",
			})
		}
	case "Style":
		for _, el := range cl.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			k, ok := kv.Key.(*ast.Ident)
			if !ok || k.Name != "BorderWidth" {
				continue
			}
			// 0 = no border, 1 = hairline; both are legible constants.
			lit, ok := kv.Value.(*ast.BasicLit)
			if ok && lit.Kind == token.INT && lit.Value != "0" && lit.Value != "1" {
				if line := f.line(lit.Pos()); !ignoredOnLine(f, line, ruleCustomSpacing) {
					out = append(out, Finding{
						File: f.Abs, Line: line, Rule: ruleCustomSpacing, Severity: Blocking,
						Message: "custom spacing: literal " + lit.Value + " for render.Style.BorderWidth" +
							" — a stroke is spacing; use tk.Space(mult) (e.g. tk.Space(0.5) for 2px)",
					})
				}
			}
		}
	}
	return out
}

// checkLayoutGaps flags bare int literals in the gap arguments of the layout
// constructors. 0 (no gap) and 1 (hairline) stay legible as literals.
func checkLayoutGaps(f parsedFile, call *ast.CallExpr, layoutLocal string) []Finding {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != layoutLocal {
		return nil
	}
	idxs, ok := layoutGapArgs[sel.Sel.Name]
	if !ok {
		return nil
	}
	var out []Finding
	for _, idx := range idxs {
		if idx >= len(call.Args) {
			continue
		}
		lit, ok := call.Args[idx].(*ast.BasicLit)
		if ok && lit.Kind == token.INT && lit.Value != "0" && lit.Value != "1" {
			if line := f.line(lit.Pos()); !ignoredOnLine(f, line, ruleCustomSpacing) {
				out = append(out, Finding{
					File: f.Abs, Line: line, Rule: ruleCustomSpacing, Severity: Blocking,
					Message: fmt.Sprintf("custom spacing: literal %s gap passed to layout.%s — use tk.Space(mult) on the active theme Tokens",
						lit.Value, sel.Sel.Name),
				})
			}
		}
	}
	return out
}
