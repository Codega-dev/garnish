package conformance

import (
	"go/ast"
	"unicode"
)

const ruleComposedCell = "composed-cell"

// CheckComposedCell flags an unexported widget type with its own Draw and
// Measure methods in a file that also mounts custom Tree cells
// (SetCellFor): a hand-painted cell. Compose a Label (IconName for the
// glyph), an Image, and a Container instead — it keeps ellipsis, tint, and
// state handling that manual text layout reimplements. Exported painters
// (Tree itself, labels, overlays) are legitimate renderers and out of scope;
// the rule reads the cell trio (Draw+Measure on an unexported type beside
// SetCellFor) exactly, so a decorative painter sharing a file with a tree
// can still trip it — Advisory, not Blocking, for that reason.
func CheckComposedCell(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleComposedCell, f.Key) {
			return nil
		}
		hasSetCellFor := false
		methods := map[string]map[string]struct{}{} // type -> method set
		drawPos := map[string]ast.Node{}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CallExpr:
				if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SetCellFor" {
					hasSetCellFor = true
				}
			case *ast.FuncDecl:
				if node.Recv == nil || len(node.Recv.List) == 0 || node.Name == nil {
					return true
				}
				name := recvTypeName(node.Recv.List[0].Type)
				if name == "" {
					return true
				}
				if methods[name] == nil {
					methods[name] = map[string]struct{}{}
				}
				methods[name][node.Name.Name] = struct{}{}
				if node.Name.Name == "Draw" {
					drawPos[name] = node
				}
			}
			return true
		})
		if !hasSetCellFor {
			return nil
		}
		var out []Finding
		for name, ms := range methods {
			if !isUnexportedType(name) {
				continue
			}
			if _, ok := ms["Draw"]; !ok {
				continue
			}
			if _, ok := ms["Measure"]; !ok {
				continue
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(drawPos[name].Pos()), Rule: ruleComposedCell, Severity: Advisory,
				Message: "custom-drawn tree cell — compose a Label (IconName for the glyph) and a Container instead of Draw+Measure; keeps ellipsis, tint, and state handling",
			})
		}
		return out
	})
}

// isUnexportedType reports whether a type name starts with a lowercase
// letter: the package-private cells this rule reads. Exported painters are
// framework renderers, not cells.
func isUnexportedType(name string) bool {
	if name == "" {
		return false
	}
	return unicode.IsLower(rune(name[0]))
}
