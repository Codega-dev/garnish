package conformance

import (
	"go/ast"
	"go/token"
	"strings"
)

const ruleSingleActiveSignal = "single-active-signal"

// CheckSingleActiveSignal flags a checked/selected state that paints two
// active demarcations on the same rect: a fill plus an outline or focus ring,
// or an underline indicator plus an outline.
//
// The surviving signal is fill/underline only: an icon button keeps its
// checked fill, a tab keeps its underline bar, and the outline/focus ring is
// suppressed when checked. The BorderWidth-on-Checked half is mechanically
// fixable (BorderWidth 0); a focus-ring call co-located with a checked fill is
// flagged at the ring so a human or AI can guard it — detfix declines that
// half rather than guessing the guard condition.
func CheckSingleActiveSignal(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleSingleActiveSignal, f.Key) || strings.HasSuffix(f.Key, ".glimmer.go") {
			return nil
		}
		var out []Finding
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			out = append(out, checkSingleActiveFunc(f, fn)...)
		}
		return out
	})
}

func checkSingleActiveFunc(f parsedFile, fn *ast.FuncDecl) []Finding {
	var hasStyleBg, hasCheckedWord, hasStateLayer bool
	var hasFillRect, hasIndicator bool
	var outlinePos []token.Pos
	var ringPos []token.Pos
	if fn.Name != nil && strings.Contains(fn.Name.Name, "Indicator") {
		hasIndicator = true
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CompositeLit:
			if isCheckedFillStyle(node, f) {
				hasStyleBg = true
			}
			if pos, ok := nonzeroBorderWidth(node, f); ok {
				outlinePos = append(outlinePos, pos)
			}
		case *ast.CallExpr:
			if isCheckedFillCall(node, f) {
				hasStateLayer = true
			}
			if isOutlineOrRingCall(node, f) {
				ringPos = append(ringPos, node.Pos())
			}
			if isUnderlineCall(node, f) {
				hasFillRect = true
			}
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "scCheckedFill" {
				hasCheckedWord = true
			}
		case *ast.Ident:
			if strings.Contains(node.Name, "Indicator") {
				hasIndicator = true
			}
			switch node.Name {
			case "Checked", "CheckedHover", "CheckedPressed":
				hasCheckedWord = true
			}
		}
		return true
	})
	checkedFill := hasStateLayer || (hasCheckedWord && hasStyleBg)
	underline := hasFillRect && hasIndicator
	var out []Finding
	if checkedFill {
		for _, pos := range outlinePos {
			out = append(out, Finding{
				File: f.Abs, Line: f.line(pos), Rule: ruleSingleActiveSignal, Severity: Blocking,
				Message: "single active signal: checked/selected paints fill plus BorderWidth outline — keep the fill only; set BorderWidth 0 when checked",
			})
		}
		for _, pos := range ringPos {
			out = append(out, Finding{
				File: f.Abs, Line: f.line(pos), Rule: ruleSingleActiveSignal, Severity: Blocking,
				Message: "single active signal: checked/selected fill co-located with focus-ring/outline call — keep the fill only; suppress the ring when checked (human/AI evaluation, detfix declines)",
			})
		}
	}
	if underline {
		for _, pos := range outlinePos {
			out = append(out, Finding{
				File: f.Abs, Line: f.line(pos), Rule: ruleSingleActiveSignal, Severity: Blocking,
				Message: "single active signal: tab underline plus BorderWidth outline — keep the underline only; set BorderWidth 0 on the tab button",
			})
		}
		for _, pos := range ringPos {
			// A focus ring on a tab row is only wrong when it coincides with
			// the active tab; the static check cannot tell focused from
			// active, so it files rather than autofixes.
			out = append(out, Finding{
				File: f.Abs, Line: f.line(pos), Rule: ruleSingleActiveSignal, Severity: Blocking,
				Message: "single active signal: tab underline co-located with focus-ring/outline call — keep the underline only when checked (human/AI evaluation, detfix declines)",
			})
		}
	}
	return out
}

// isCheckedFillStyle reports a render.Style literal that paints a state fill:
// a BackgroundColor alongside a Checked-family marker is not required — the
// caller conjoins this with a Checked signal in the same function.
func isCheckedFillStyle(cl *ast.CompositeLit, f parsedFile) bool {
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
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		if k.Name == "BackgroundColor" {
			return true
		}
	}
	return false
}

// nonzeroBorderWidth returns the position of a BorderWidth field with a
// non-zero integer literal.
func nonzeroBorderWidth(cl *ast.CompositeLit, f parsedFile) (token.Pos, bool) {
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return token.NoPos, false
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || sel.Sel.Name != "Style" {
		return token.NoPos, false
	}
	renderLocal, ok := importsPkg(f, renderImport)
	if !ok || x.Name != renderLocal {
		return token.NoPos, false
	}
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok || k.Name != "BorderWidth" {
			continue
		}
		if lit, ok := kv.Value.(*ast.BasicLit); ok && lit.Kind == token.INT && lit.Value != "0" {
			return lit.Pos(), true
		}
	}
	return token.NoPos, false
}

// isCheckedFillCall reports ApplyStateLayer/WithOpacity state-fill helpers.
func isCheckedFillCall(call *ast.CallExpr, f parsedFile) bool {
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
	return sel.Sel.Name == "ApplyStateLayer" || sel.Sel.Name == "WithOpacity"
}

// isOutlineOrRingCall reports outline/focus-ring paint calls.
func isOutlineOrRingCall(call *ast.CallExpr, f parsedFile) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if sel.Sel.Name == "DrawRoundedOutline" || sel.Sel.Name == "DrawFocusRing" || sel.Sel.Name == "drawFocusRing" {
		if pkg, ok := sel.X.(*ast.Ident); ok {
			if renderLocal, hasRender := importsPkg(f, renderImport); hasRender && pkg.Name == renderLocal {
				return true
			}
			// Unqualified drawFocusRing is the Button method — same signal.
			if sel.Sel.Name == "drawFocusRing" {
				return true
			}
		}
		if sel.Sel.Name == "drawFocusRing" {
			return true
		}
	}
	return false
}

// isUnderlineCall reports a full-width FillRect — the tab underline bar.
func isUnderlineCall(call *ast.CallExpr, f parsedFile) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if sel.Sel.Name != "FillRect" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	renderLocal, ok := importsPkg(f, renderImport)
	return ok && pkg.Name == renderLocal
}
