package conformance

import (
	"go/ast"
	"strings"
)

const ruleLiteralShapeRole = "literal-shape-role"

// themeImport is the glimmer theme package, home of ShapeRadius(role, w, h).
const themeImport = "github.com/ricochet2200/glimmer/theme"

// shapeRoleNames are the render.ShapeRole constants. A corner radius must be
// resolved from the WIDGET's own shape — theme.ShapeRadius(w.Shape(), w, h) — so
// it stays overridable (SetShape / a variant shape field) and a related surface
// (a control and the popup it owns) can be made to match it. A bare role literal
// at the draw site hardcodes the shape, defeating both.
var shapeRoleNames = map[string]bool{
	"Sharp": true, "Soft": true, "Pill": true, "ShapeInherit": true,
}

// CheckLiteralShapeRole flags theme.ShapeRadius(render.<Role>, …): the shape role
// must come from the widget (w.Shape() or a variant shape field), not a
// hardcoded render.Sharp/Soft/Pill/ShapeInherit constant. Hardcoding the role is
// precisely why a ComboBox popup renders a different corner radius than its
// trigger — each surface resolves the role independently instead of sharing the
// widget's, so nothing forces them equal. Companion to magic-geometry: that rule
// catches a literal radius NUMBER; this one catches a literal radius ROLE. The
// role should live on the widget so it's overridable, which is both the fix and
// the mechanism for finding these. Advisory: an internal decoration that
// legitimately picks a fixed role is a false positive worth exempting, not a
// build break. Generated *.glimmer.go files are skipped.
func CheckLiteralShapeRole(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleLiteralShapeRole, f.Key) || strings.HasSuffix(f.Key, ".glimmer.go") {
			return nil
		}
		themeLocal, ok := importsPkg(f, themeImport)
		if !ok {
			return nil
		}
		renderLocal, ok := importsPkg(f, renderImport)
		if !ok {
			return nil
		}
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != themeLocal || sel.Sel.Name != "ShapeRadius" {
				return true
			}
			role, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok {
				return true
			}
			rx, ok := role.X.(*ast.Ident)
			if !ok || rx.Name != renderLocal || !shapeRoleNames[role.Sel.Name] {
				return true
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(role.Pos()), Rule: ruleLiteralShapeRole, Severity: Advisory,
				Message: "shape role hardcoded: theme.ShapeRadius(render." + role.Sel.Name +
					", …) — resolve the role from the widget (w.Shape() or a variant shape field) so it's overridable and a related surface (e.g. a control and the popup it owns) can match it",
			})
			return true
		})
		return out
	})
}
