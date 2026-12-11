package conformance

import (
	"go/ast"
	"strings"
)

// CheckCatalogCompletenessAgainst is the static core of the catalog-drift
// rule: given the set of constructor names the live catalog already knows, it
// flags any exported glimmer widget constructor in source that is missing from
// it. It is pure AST — the caller supplies `registered` — so it stays in the
// Ebiten-free base package; conformance/runtime wraps it with the live
// catalog.All() lookup.
//
// Only Framework-tier (glimmer) files are checked — glimmer widgets are the
// catalog-registered ones; garnish's own UI widgets are not designer entries.
//
// A preset constructor is not drift: a New* that returns *T where New<T> is
// registered builds a pre-populated shape of a widget the catalog already
// carries (NewDialogActionsGroup and NewSegmentedGroup return *ButtonGroup,
// NewTable returns *Tree). glimmer's KB (docs/kb/glimmer-files-and-catalog.md,
// "What an entry carries") says pre-populated shapes are constructors, not
// catalog entries, and the catalog registers the base widget once (there is
// no Preset kind), so the rule must not ask for them to be registered.
func CheckCatalogCompletenessAgainst(cfg Config, registered map[string]bool) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if f.Tier != Framework || cfg.exempt(RuleCatalogDrift, f.Key) {
			return nil
		}
		var out []Finding
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			if !fn.Name.IsExported() || !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			if !firstParamIsString(fn) || !returnsPointer(fn) {
				continue
			}
			if registered[fn.Name.Name] {
				continue
			}
			if t := returnedTypeName(fn); t != "" && registered["New"+t] {
				continue // a preset of a registered base widget
			}
			out = append(out, Finding{
				File: f.Abs, Line: f.line(fn.Name.Pos()), Rule: RuleCatalogDrift, Severity: Advisory,
				Message: "widget constructor " + fn.Name.Name + " is not registered in the catalog — add catalog.Register(...) so the API digest and designer palette see it (or leave unregistered if it is an internal widget)",
			})
		}
		return out
	})
}

// firstParamIsString reports whether fn's first parameter is a bare `string`
// (the glimmer widget-constructor id convention: New<Widget>(id string, …)).
func firstParamIsString(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
		return false
	}
	id, ok := fn.Type.Params.List[0].Type.(*ast.Ident)
	return ok && id.Name == "string"
}

// returnsPointer reports whether fn returns exactly one pointer value (the
// concrete *Widget a constructor yields).
func returnsPointer(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
		return false
	}
	_, ok := fn.Type.Results.List[0].Type.(*ast.StarExpr)
	return ok
}

// returnedTypeName returns T for a constructor returning a same-package *T,
// or "" for anything else (a qualified *pkg.T, a generic, a non-pointer).
func returnedTypeName(fn *ast.FuncDecl) string {
	if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
		return ""
	}
	star, ok := fn.Type.Results.List[0].Type.(*ast.StarExpr)
	if !ok {
		return ""
	}
	id, ok := star.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return id.Name
}
