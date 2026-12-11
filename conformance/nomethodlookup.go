package conformance

import (
	"go/ast"
	"strings"
)

const ruleNoMethodLookup = "no-reflect-method-lookup"

// CheckNoReflectMethodLookup flags a Consumer-tier (garnish) file that
// imports "reflect" and calls a MethodByName or Method selector — a
// reflective method lookup. Without type information it cannot tell
// reflect.Value.Method from another Method, so the reflect import narrows
// it. A comment mention is correctly ignored because the check reads call
// expressions, not text. Framework-tier (glimmer) files are not this rule's
// concern: no-runtime-reflect already forbids importing reflect there.
func CheckNoReflectMethodLookup(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Consumer || cfg.exempt(ruleNoMethodLookup, f.Key) {
			return nil
		}
		importsReflect := false
		for _, imp := range f.AST.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "reflect" {
				importsReflect = true
				break
			}
		}
		if !importsReflect {
			return nil
		}
		var out []Finding
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name != "MethodByName" && sel.Sel.Name != "Method" {
				return true
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(sel.Sel.Pos()), Rule: ruleNoMethodLookup, Severity: Blocking,
				Message: "a reflective method lookup anywhere in the program makes the Go linker keep every exported method of every type; " +
					"it cost about 20 MB of the browser binary — generate a typed call instead (see widgetschema Field.CallSetter)",
			})
			return true
		})
		return out
	})
}
