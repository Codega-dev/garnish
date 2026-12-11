package conformance

import (
	"go/ast"
	"go/token"
	"strings"
)

const ruleRawType = "raw-type"

// rawTypeMessage is the advisory finding text: it names the compliant home
// (a theme text style) and, when none fits, says to surface the missing step
// instead of pinning a size.
const rawTypeMessage = "raw type value: pick a theme text style (Typography = theme.UITextStyle...); if none fits, the type scale is missing a step - say so instead of pinning a size"

// rawTypeBacklogPrefix stamps the escalation: a finding in a file with no
// backlog entry, or past that file's entry, is blocking.
const rawTypeBacklogPrefix = "above the raw-type backlog (do not add; the type scale is the owner's decision) - "

// rawTypeSetters are the label size/weight setters whose constant argument is
// a pinned type decision rather than a runtime choice.
var rawTypeSetters = map[string]bool{
	"SetFontSizeRem": true,
	"SetFontSizePx":  true,
	"SetFontWeight":  true,
}

// rawTypeScaledMessage is the finding text for a scaled-text call: a size
// read from a scale factor or the bare base em is a size no role governs.
const rawTypeScaledMessage = "text size is a role: Typography = theme.UITextStyle…, or theme.UIText for text you paint"

// rawTypeScaledAPIs are the glimmer render functions that take (or hand out)
// a raw text scale instead of a role. A garnish call to any of them pins a
// size the type scale does not govern. glimmer's own widget code is checked
// by glimmer's TestUITextReadsARole, so only Consumer-tier (garnish) files
// are scanned for these.
var rawTypeScaledAPIs = map[string]bool{
	"DrawUITextScaled":       true,
	"DrawUITextBoldScaled":   true,
	"MeasureUITextScaled":    true,
	"UICaretOffsets":         true,
	"UILineHeightAtScale":    true,
	"UIBaselineAtScale":      true,
	"MainLineHeightAtScale":  true,
	"MainBaselineAtScale":    true,
	"MeasureTextWidthScaled": true,
	"BaseEm":                 true,
}

// rawTypeAttrKeys are the render.TextAttr fields that pin a size or a weight.
// Bold/Italic/Underline/Proportional/Family/FontFamily are not sizes, so a
// literal carrying only those (e.g. TextAttr{Bold: true}) is not flagged.
var rawTypeAttrKeys = map[string]bool{
	"FontSize": true,
	"Weight":   true,
	"EmPx":     true,
}

// CheckRawType flags raw type values the way CheckRawColors flags raw colours:
// a font size or weight must come from a theme text style
// (Typography = theme.UITextStyle...), never from a pinned literal, so that a
// type-scale retune applies everywhere and no variant can silently diverge.
//
// It runs over every root (both tiers) and over .glimmer.go files too: the
// designer emits type through styles, so a pinned size in generated code is a
// bug like a bare colour literal there.
//
// Flagged:
//
//   - a call <x>.SetFontSizeRem(a), <x>.SetFontSizePx(a) or
//     <x>.SetFontWeight(a) whose single argument is a constant;
//   - a keyed element FontSize: a, Weight: a or EmPx: a inside a composite
//     literal whose type is TextAttr (render.TextAttr or glimmer.TextAttr).
//     Assignments to a TextAttr field made later (a.FontSize = 20) are out of
//     scope: the rule does not chase data flow.
//
// "Constant" means a numeric literal (optionally signed, parenthesised, a
// conversion float64(...)/int(...) of one, or + - * / of constants), a
// selector render.Weight<Name>, or an identifier declared by a const in the
// same file whose initialiser is a numeric literal. A variable, a call
// result, a struct field or a function parameter is not constant: the
// argument is chosen at run time (the font card's spinners), so it is not
// flagged.
//
// In garnish's own roots (Consumer tier) it also flags a call to one of
// glimmer's scaled-text APIs (rawTypeScaledAPIs: render.DrawUITextScaled,
// render.UILineHeightAtScale, render.BaseEm, ...), whatever its arguments: a
// text size is a role (Typography = theme.UITextStyle..., or theme.UIText for
// text a widget paints itself). Framework-tier (glimmer) files are skipped
// for this check — glimmer's TestUITextReadsARole covers them, so they are
// not reported twice. cmd/ is not a root, as for every garnish rule.
//
// A line carrying `// conformance:ignore raw-type <reason>` (the same line
// or the line above, via ignoredOnLine) is skipped.
//
// Severity follows the shrink-only backlog (rawtype_backlog.go), copied from
// CheckHandCompose: a file's findings stay Advisory while their count is at
// or under its backlog entry; findings in a file with no entry, or beyond
// its entry, are re-stamped Blocking.
func CheckRawType(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleRawType, f.Key) {
			return nil
		}
		consts := fileConstNumbers(f)
		renderLocal := "render"
		if local, ok := importsPkg(f, renderImport); ok {
			renderLocal = local
		}
		scanScaled := f.Tier == Consumer
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.CallExpr:
				sel, ok := e.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if scanScaled && rawTypeScaledAPIs[sel.Sel.Name] {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == renderLocal {
						line := f.line(e.Pos())
						if !ignoredOnLine(f, line, ruleRawType) {
							out = append(out, Finding{
								File: f.Abs, Line: line, Rule: ruleRawType, Severity: Advisory,
								Message: rawTypeScaledMessage,
							})
						}
					}
					return true
				}
				if !rawTypeSetters[sel.Sel.Name] {
					return true
				}
				if len(e.Args) != 1 || !isTypeConstant(e.Args[0], consts) {
					return true
				}
				line := f.line(e.Args[0].Pos())
				if ignoredOnLine(f, line, ruleRawType) {
					return true
				}
				out = append(out, Finding{
					File: f.Abs, Line: line, Rule: ruleRawType, Severity: Advisory,
					Message: rawTypeMessage,
				})
			case *ast.CompositeLit:
				sel, ok := e.Type.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "TextAttr" {
					return true
				}
				if _, ok := sel.X.(*ast.Ident); !ok {
					return true
				}
				for _, el := range e.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					k, ok := kv.Key.(*ast.Ident)
					if !ok || !rawTypeAttrKeys[k.Name] {
						continue
					}
					if !isTypeConstant(kv.Value, consts) {
						continue
					}
					line := f.line(kv.Value.Pos())
					if ignoredOnLine(f, line, ruleRawType) {
						continue
					}
					out = append(out, Finding{
						File: f.Abs, Line: line, Rule: ruleRawType, Severity: Advisory,
						Message: rawTypeMessage,
					})
				}
			}
			return true
		})
		if len(out) == 0 {
			return nil
		}
		ceiling, listed := rawTypeBacklog[f.Key]
		if !listed {
			for i := range out {
				out[i].Severity = Blocking
				out[i].Message = rawTypeBacklogPrefix + out[i].Message
			}
			return out
		}
		for i := ceiling; i < len(out); i++ {
			out[i].Severity = Blocking
			out[i].Message = rawTypeBacklogPrefix + out[i].Message
		}
		return out
	})
}

// fileConstNumbers collects the names declared by a const in the same file
// whose initialiser is a numeric literal (const big = 20), the only
// identifier form isTypeConstant accepts.
func fileConstNumbers(f parsedFile) map[string]bool {
	out := map[string]bool{}
	for _, decl := range f.AST.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					break
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || (lit.Kind != token.INT && lit.Kind != token.FLOAT) {
					continue
				}
				out[name.Name] = true
			}
		}
	}
	return out
}

// isTypeConstant reports whether e is a pinned type value: a numeric literal
// (optionally signed, parenthesised, a float64(...)/int(...) conversion of
// one, or + - * / of constants), a render.Weight<Name> selector, or a
// same-file numeric const. Anything else — a variable, a parameter, a call
// result, a struct field — is chosen at run time and is not constant.
func isTypeConstant(e ast.Expr, consts map[string]bool) bool {
	switch t := e.(type) {
	case *ast.BasicLit:
		return t.Kind == token.INT || t.Kind == token.FLOAT
	case *ast.ParenExpr:
		return isTypeConstant(t.X, consts)
	case *ast.UnaryExpr:
		if t.Op != token.ADD && t.Op != token.SUB {
			return false
		}
		return isTypeConstant(t.X, consts)
	case *ast.BinaryExpr:
		switch t.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO:
		default:
			return false
		}
		return isTypeConstant(t.X, consts) && isTypeConstant(t.Y, consts)
	case *ast.CallExpr:
		fn, ok := t.Fun.(*ast.Ident)
		if !ok || (fn.Name != "float64" && fn.Name != "int") {
			return false
		}
		if len(t.Args) != 1 {
			return false
		}
		return isTypeConstant(t.Args[0], consts)
	case *ast.SelectorExpr:
		// render.WeightBold and its siblings: a weight enum, pinned by
		// definition. The Sel must extend the Weight stem — a bare .Weight
		// is a struct field read (ts.Weight), chosen at run time.
		if _, ok := t.X.(*ast.Ident); !ok {
			return false
		}
		return len(t.Sel.Name) > len("Weight") && strings.HasPrefix(t.Sel.Name, "Weight")
	case *ast.Ident:
		return consts[t.Name]
	}
	return false
}
