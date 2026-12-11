package conformance

import (
	"go/ast"
	"go/token"
	"strconv"
)

const ruleIconButtonContent = "icon-button-content"

const catalogImport = "github.com/ricochet2200/glimmer/catalog"

// structuralButtonCalls are the calls a button variable flows through as
// pure structure — construction, variant application, and parenting. They
// say nothing about whether the button shows a glyph, so they never count
// as dressing evidence.
var structuralButtonCalls = map[string]bool{
	"NewButton": true, "ApplyVariant": true,
	"AddChild": true, "RemoveChild": true, "InsertChild": true, "SetParent": true,
}

// iconCandidate is an empty-text Button construction: its position and the
// widget-ID suffix that joins it to wire() dressing.
type iconCandidate struct {
	pos    token.Pos
	suffix string
}

// CheckIconButtonContent flags an Icon-variant Button with empty text that
// shows no glyph assignment in its file: no SetStartIcon / SetIconName call, no IconName /
// Icon assignment, no SetText/SetLabel rescue, and the button never passed
// to another call (the wire() helper idiom, e.g. styleToolbarButton) nor
// resolved via FindByID for dressing. Build-declared button vars are
// typically re-resolved in wire() through FindByID instead of reused, so
// candidates and dressing are joined by widget-ID suffix (".back"), not by
// variable — tracking vars alone would false-positive on exactly the
// dressed buttons this rule must excuse.
func CheckIconButtonContent(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleIconButtonContent, f.Key) {
			return nil
		}
		inputsLocal, ok := importsPkg(f, inputsImport)
		if !ok {
			return nil
		}
		catalogLocal, ok := importsPkg(f, catalogImport)
		if !ok {
			return nil
		}
		cands := map[string]iconCandidate{} // button var -> candidate
		iconVars := map[string]bool{}       // vars with the Icon variant applied
		resolved := map[string]string{}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			// v := inputs.NewButton(id, "") — track empty-text buttons.
			if id, ok := assign.Lhs[0].(*ast.Ident); ok {
				if call, ok := assign.Rhs[0].(*ast.CallExpr); ok && isPkgCall(call, inputsLocal, "NewButton") {
					if len(call.Args) >= 2 {
						if text, ok := stringLit(call.Args[1]); ok && text == "" {
							cands[id.Name] = iconCandidate{pos: call.Pos(), suffix: idSuffix(call.Args[0])}
						}
					}
				}
			}
			// d.f = core.FindByID(id-expr) (through an optional assertion) or
			// b = core.FindByID(id-expr): remember the suffix so later
			// dressing joins by widget, not by variable.
			if name, suffix, ok := findByIDTarget(assign); ok && suffix != "" {
				resolved[name] = suffix
			}
			return true
		})
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			// catalog.ApplyVariant(v, "Button", "Icon").
			if isPkgCall(call, catalogLocal, "ApplyVariant") && len(call.Args) >= 3 {
				if v, ok := call.Args[0].(*ast.Ident); ok {
					if a, ok := stringLit(call.Args[1]); ok && a == "Button" {
						if b, ok := stringLit(call.Args[2]); ok && b == "Icon" {
							iconVars[v.Name] = true
						}
					}
				}
			}
			return true
		})
		// dressed reports whether name (a candidate var or a resolved alias)
		// shows glyph evidence elsewhere in the file.
		resolves := func(e ast.Expr) (string, bool) {
			switch t := e.(type) {
			case *ast.Ident:
				if _, ok := cands[t.Name]; ok {
					return t.Name, true
				}
				if s, ok := resolved[t.Name]; ok {
					return candidateBySuffix(cands, s)
				}
			case *ast.SelectorExpr:
				if s, ok := resolved[t.Sel.Name]; ok {
					return candidateBySuffix(cands, s)
				}
			}
			return "", false
		}
		dressed := map[string]bool{}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.AssignStmt:
				if len(node.Lhs) != 1 {
					return true
				}
				// v.IconName = "glyph" / v.Icon = img / v.SetText.. via field
				// assignment: only the content slots count, not OnClick etc.
				if sel, ok := node.Lhs[0].(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "Icon":
						if v, ok := resolves(sel.X); ok {
							dressed[v] = true
						}
					case "IconName":
						if len(node.Rhs) == 1 {
							if s, ok := stringLit(node.Rhs[0]); ok && s != "" {
								if v, ok := resolves(sel.X); ok {
									dressed[v] = true
								}
							}
						}
					case "Text":
						if len(node.Rhs) == 1 {
							if s, ok := stringLit(node.Rhs[0]); ok && s != "" {
								if v, ok := resolves(sel.X); ok {
									dressed[v] = true
								}
							}
						}
					}
				}
			case *ast.CallExpr:
				name := callName(node)
				if structuralButtonCalls[name] {
					return true
				}
				// X.SetStartIcon / X.SetIconName dresses X; X.SetText/SetLabel rescues
				// an empty-text button with content.
				if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "SetIconName":
						// The setter spelling of IconName = "glyph": an
						// empty name shows nothing.
						if len(node.Args) == 1 {
							if name, lit := stringLit(node.Args[0]); lit && name == "" {
								return true
							}
						}
						if v, ok := resolves(sel.X); ok {
							dressed[v] = true
						}
						return true
					case "SetStartIcon", "SetText", "SetLabel":
						if v, ok := resolves(sel.X); ok {
							dressed[v] = true
						}
						return true
					}
				}
				// Any other call taking the button is the wire-helper
				// dressing idiom — evidence the glyph lives elsewhere.
				for _, a := range node.Args {
					if v, ok := resolves(argExpr(a)); ok {
						dressed[v] = true
					}
				}
			}
			return true
		})
		var out []Finding
		for v, c := range cands {
			if !iconVars[v] || dressed[v] {
				continue
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(c.pos), Rule: ruleIconButtonContent, Severity: Advisory,
				Message: "Icon button with empty text shows no glyph in this file — set it with SetStartIcon (or dress it in wire() via FindByID) or hide the control per no-dead-controls",
			})
		}
		return out
	})
}

// candidateBySuffix finds the candidate vars whose widget-ID suffix matches
// s. Empty suffixes never match: an unresolvable ID cannot prove dressing.
func candidateBySuffix(cands map[string]iconCandidate, s string) (string, bool) {
	if s == "" {
		return "", false
	}
	for v, c := range cands {
		if c.suffix != "" && c.suffix == s {
			return v, true
		}
	}
	return "", false
}

// isPkgCall reports whether call is pkgLocal.Name(...).
func isPkgCall(call *ast.CallExpr, pkgLocal, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkgLocal && sel.Sel.Name == name
}

// callName returns the bare function/method name of a call: NewButton,
// ApplyVariant, AddChild, SetStartIcon, or "" when it cannot tell (a func
// value, a chained call). Package qualifiers are dropped — structural calls
// are structural whatever package they come from.
func callName(call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		return fun.Sel.Name
	}
	return ""
}

// argExpr unwraps an argument to the expression worth resolving. Today it is
// the identity — kept as a seam because call-site wrappers (casts,
// address-of) may need unwrapping later.
func argExpr(e ast.Expr) ast.Expr { return e }

// stringLit returns the unquoted value of a string-literal expression.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

// idSuffix returns the trailing string literal of a widget-ID expression:
// "lit" yields lit, X + "lit" yields lit, anything else yields "". Both the
// Build declaration (recv.ID()+".back") and the wire lookup (id+".back")
// reduce to the same suffix, which is what joins them.
func idSuffix(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.BasicLit:
		if s, ok := stringLit(t); ok {
			return s
		}
	case *ast.BinaryExpr:
		if t.Op == token.ADD {
			if s := idSuffix(t.Y); s != "" {
				return s
			}
			return idSuffix(t.X)
		}
	}
	return ""
}

// findByIDTarget reads d.f = …FindByID(id-expr)… (or a plain local) and
// returns the assigned name plus the widget-ID suffix it resolves. The right
// side may wrap the call in a type assertion; only the first FindByID call
// found is read.
func findByIDTarget(assign *ast.AssignStmt) (name, suffix string, ok bool) {
	if len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return "", "", false
	}
	switch lhs := assign.Lhs[0].(type) {
	case *ast.Ident:
		name = lhs.Name
	case *ast.SelectorExpr:
		name = lhs.Sel.Name
	default:
		return "", "", false
	}
	if name == "" || name == "_" {
		return "", "", false
	}
	var found *ast.CallExpr
	ast.Inspect(assign.Rhs[0], func(n ast.Node) bool {
		if found != nil {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "FindByID" {
				found = call
				return false
			}
		}
		return true
	})
	if found == nil {
		return "", "", false
	}
	for _, a := range found.Args {
		if s := idSuffix(a); s != "" {
			return name, s, true
		}
	}
	return "", "", false
}
