package conformance

import "go/ast"

const ruleCompose = "compose-not-repaint"

const inputsImport = "github.com/ricochet2200/glimmer/inputs"

var composeConstructors = map[string]bool{"NewImage": true, "NewLabel": true}
var clickHandlers = map[string]bool{"OnMouseDown": true, "OnMouseUp": true, "OnClick": true, "OnPress": true}

// CheckComposeDontRepaint (advisory) flags a bare inputs.Image / inputs.Label
// that has a click handler assigned — a hand-rolled button that loses ripple,
// focus ring, and theme reactivity. Compose a Button instead (use the Icon
// variant for an icon-only button). The var must be initialized from
// inputs.NewImage/NewLabel and later have a handler field assigned in the same file.
func CheckComposeDontRepaint(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleCompose, f.Key) {
			return nil
		}
		inputsLocal, ok := importsPkg(f, inputsImport)
		if !ok {
			return nil
		}
		bare := map[string]bool{} // var names initialized from inputs.NewImage/NewLabel
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			// Track v := inputs.NewImage(...) / inputs.NewLabel(...).
			if id, ok := assign.Lhs[0].(*ast.Ident); ok {
				if call, ok := assign.Rhs[0].(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == inputsLocal && composeConstructors[sel.Sel.Name] {
							bare[id.Name] = true
						}
					}
				}
			}
			// Detect bareVar.OnMouseDown = ... assignment.
			if sel, ok := assign.Lhs[0].(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && bare[id.Name] && clickHandlers[sel.Sel.Name] {
					out = append(out, Finding{
						File: f.Abs, Line: f.line(sel.Pos()), Rule: ruleCompose, Severity: Advisory,
						Message: "inputs.Image/Label with " + sel.Sel.Name + " set is a hand-rolled button — compose a Button (Icon variant for icon-only; keeps ripple, focus ring, theming)",
					})
				}
			}
			return true
		})
		return out
	})
}
