package themeconfig

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// StyleOverride is one entry in the Overrides map: a dotted path (e.g.
// "Button.Hover", "ButtonVariants[0].Normal") and the Style to stamp at
// that path. The path scheme matches resolveStylePtr.
type StyleOverride struct {
	Path  string
	Style *render.Style
}

// Parse reads path with go/parser, finds the top-level Tokens and (optional)
// Overrides var declarations, and decodes their composite literals into
// strongly-typed values using reflection on theme.Tokens / render.Style.
//
// Errors carry file:line so an invalid token in a hand-edited theme file
// points the author at the offending location.
func Parse(path string) (theme.Tokens, []StyleOverride, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return theme.Tokens{}, nil, fmt.Errorf("parse %s: %w", path, err)
	}

	var (
		tokensLit    *ast.CompositeLit
		overridesLit *ast.CompositeLit
	)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
				continue
			}
			cl, ok := vs.Values[0].(*ast.CompositeLit)
			if !ok {
				continue
			}
			switch vs.Names[0].Name {
			case "Tokens":
				tokensLit = cl
			case "Overrides":
				overridesLit = cl
			}
		}
	}

	if tokensLit == nil {
		return theme.Tokens{}, nil, fmt.Errorf("parse %s: no `var Tokens = theme.Tokens{...}` declaration found", path)
	}

	var tokens theme.Tokens
	if err := decodeStruct(fset, tokensLit, reflect.ValueOf(&tokens).Elem()); err != nil {
		return theme.Tokens{}, nil, fmt.Errorf("Tokens: %w", err)
	}

	overrides, err := decodeOverrides(fset, overridesLit)
	if err != nil {
		return theme.Tokens{}, nil, fmt.Errorf("Overrides: %w", err)
	}

	return tokens, overrides, nil
}

// decodeOverrides walks the `map[string]render.Style{...}` literal and
// produces a StyleOverride for each entry. A nil literal (no Overrides
// declaration in the file) is fine — returns nil, nil.
func decodeOverrides(fset *token.FileSet, lit *ast.CompositeLit) ([]StyleOverride, error) {
	if lit == nil {
		return nil, nil
	}
	var out []StyleOverride
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("%s: expected key/value pair", posOf(fset, elt))
		}
		key, ok := stringLit(kv.Key)
		if !ok {
			return nil, fmt.Errorf("%s: override key must be a string literal", posOf(fset, kv.Key))
		}
		valLit, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			return nil, fmt.Errorf("%s: override value must be a render.Style{...} composite literal", posOf(fset, kv.Value))
		}
		var style render.Style
		if err := decodeStruct(fset, valLit, reflect.ValueOf(&style).Elem()); err != nil {
			return nil, fmt.Errorf("override %q: %w", key, err)
		}
		out = append(out, StyleOverride{Path: key, Style: &style})
	}
	return out, nil
}

// posOf returns "file:line" for an AST node, used in error messages.
func posOf(fset *token.FileSet, n ast.Node) string {
	return fset.Position(n.Pos()).String()
}

// stringLit returns the unquoted value of a basic string literal.
func stringLit(e ast.Expr) (string, bool) {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", false
	}
	// strconv.Unquote would handle escapes; theme keys are simple ASCII.
	s := bl.Value
	if len(s) >= 2 && (s[0] == '"' || s[0] == '`') {
		s = s[1 : len(s)-1]
	}
	return s, true
}
