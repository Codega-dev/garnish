package conformance

import "go/ast"

const ruleTabReinvent = "tab-reinvent"

// CheckTabReinvent flags a hand-rolled tab strip: two or more inputs.Buttons
// driving a StackedWidget in a file that never touches TabView. A Button row
// wired to stack pages loses the tab underline, focus ring, and theme
// reactivity TabView.AddTab keeps. A file that mentions TabView at all is left
// alone — it uses the primitive, even if it also keeps buttons nearby.
//
// In a file that also builds a Drawer, Icon-variant buttons are not counted:
// they are the drawer shell's app-bar chrome (they open the drawer or a menu),
// and the drawer's navigation is what drives the stack.
func CheckTabReinvent(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleTabReinvent, f.Key) {
			return nil
		}
		inputsLocal, ok := importsPkg(f, inputsImport)
		if !ok {
			return nil
		}
		var buttons, iconButtons int
		drawerUsed := false
		var stacked []ast.Node
		tabUsed := false
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CallExpr:
				sel, ok := node.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if sel.Sel.Name == "ApplyVariant" && isIconButtonVariant(node) {
					iconButtons++
					return true
				}
				if sel.Sel.Name == "AddTab" {
					tabUsed = true
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != inputsLocal {
					return true
				}
				switch sel.Sel.Name {
				case "NewButton":
					buttons++
				case "NewStackedWidget":
					stacked = append(stacked, node)
				case "NewDrawer":
					drawerUsed = true
				case "NewTabView":
					tabUsed = true
				}
			case *ast.Ident:
				if node.Name == "TabView" {
					tabUsed = true
				}
			}
			return true
		})
		if drawerUsed {
			buttons -= iconButtons
		}
		if tabUsed || buttons < 2 || len(stacked) == 0 {
			return nil
		}
		var out []Finding
		for _, node := range stacked {
			out = append(out, Finding{
				File: f.Abs, Line: f.line(node.Pos()), Rule: ruleTabReinvent, Severity: Advisory,
				Message: "hand-rolled tabs: buttons drive a StackedWidget instead of a TabView — compose inputs.TabView (AddTab) so the strip keeps its underline, focus ring, and theming",
			})
		}
		return out
	})
}

// isIconButtonVariant reports whether call is
// ApplyVariant(w, "Button", "Icon").
func isIconButtonVariant(call *ast.CallExpr) bool {
	if len(call.Args) != 3 {
		return false
	}
	for i, want := range []string{`"Button"`, `"Icon"`} {
		lit, ok := call.Args[i+1].(*ast.BasicLit)
		if !ok || lit.Value != want {
			return false
		}
	}
	return true
}
