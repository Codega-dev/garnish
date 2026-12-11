package conformance

import (
	"go/ast"
	"path"
	"sort"
)

const ruleChildHost = "child-host-contract"

// childHostMethods are the methods a container must declare together. A widget
// that overrides only AddChild still answers the other three through the
// promoted core.BaseWidget ones, which read and write a child list the
// container never lays out or draws — so an InsertChild or RemoveChild aimed at
// it is silently swallowed.
var childHostMethods = []string{"InsertChild", "RemoveChild", "HonorsChildIndex"}

// childHostBaseExempt is the one type that legitimately declares AddChild
// without the rest: core.BaseWidget IS the promoted implementation every other
// widget inherits, and the default (non-slot) answer to "where do my children
// live?" — it must not claim to be a core.ChildHost.
var childHostBaseExempt = map[string]bool{"core#BaseWidget": true}

// CheckChildHostContract (blocking) flags a widget that overrides AddChild to
// route children into its own fields but leaves any of InsertChild /
// RemoveChild / HonorsChildIndex to core.BaseWidget's promoted versions.
//
// This is the rule for the bug class behind "I dragged a widget into it and
// nothing happened": a Dialog routed AddChild to its internal body but not
// RemoveChild, so the designer's drag preview stayed in the body forever, and
// not InsertChild, so an indexed drop vanished. Nothing failed loudly — the
// promoted method wrote to a list the widget never renders.
//
// A widget whose AddChild body is empty is *refusing* children (layout.Responsive
// takes its subtree from its cases, not from callers) and is exempt: it is not a
// core.ChildHost and must not pretend to be one.
func CheckChildHostContract(cfg Config) []Finding {
	type decl struct {
		file string
		line int
	}
	// key: "<package dir>#<TypeName>" — a type's methods can be spread across
	// files, so the verdict is per type, not per file.
	adds := map[string]decl{}
	has := map[string]map[string]bool{}
	exempted := map[string]bool{}

	walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		ast.Inspect(f.AST, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
				return true
			}
			star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				return true
			}
			recv, ok := star.X.(*ast.Ident)
			if !ok {
				return true
			}
			key := path.Dir(f.Key) + "#" + recv.Name
			switch fn.Name.Name {
			case "AddChild":
				if fn.Body != nil && len(fn.Body.List) == 0 {
					exempted[key] = true // refuses children — not a ChildHost
					return true
				}
				adds[key] = decl{file: f.Abs, line: f.line(fn.Name.Pos())}
			default:
				for _, m := range childHostMethods {
					if fn.Name.Name == m {
						if has[key] == nil {
							has[key] = map[string]bool{}
						}
						has[key][m] = true
					}
				}
			}
			return true
		})
		return nil
	})

	keys := make([]string, 0, len(adds))
	for k := range adds {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []Finding
	for _, key := range keys {
		if exempted[key] || childHostBaseExempt[key] || cfg.exempt(ruleChildHost, key) {
			continue
		}
		for _, m := range childHostMethods {
			if has[key][m] {
				continue
			}
			out = append(out, Finding{
				File: adds[key].file, Line: adds[key].line, Rule: ruleChildHost, Severity: Blocking,
				Message: key[len(path.Dir(key))+1:] + " overrides AddChild but not " + m +
					" — the promoted core.BaseWidget." + m + " writes to a child list this widget never lays out or draws, " +
					"so the call is silently swallowed. Route all of AddChild / InsertChild / RemoveChild to the same slots and " +
					"declare HonorsChildIndex (see core.ChildHost); appending on an insert is fine, say so by returning false",
			})
		}
	}
	return out
}
