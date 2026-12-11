package conformance

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"

	glimtheme "github.com/ricochet2200/glimmer/theme"
)

const ruleUnknownColorToken = "unknown-color-token"

// CheckUnknownColorToken flags a string literal that names a colour token no
// theme defines. `theme.ColorValue{Token: "Tertiary"}` is legal Go — Token is a
// plain string — and ColorToken.Resolve answers (zero, false) for it. The
// reader keeps the value as spelled, and a designer save now refuses the
// document (sourcetrip.InvalidValues; before that it deleted the statement: a
// reference page lost its categorical label colours this way). A misspelt case
// ("primary") behaves the same, and the semantic set has no Secondary or
// Tertiary, so the typo is easy to make. The rule catches the literal before
// anyone opens the file in the designer.
//
// Five spellings name a token, and all five are covered:
//
//   - the value of the keyed element Token: in a composite literal whose type
//     is ColorValue (theme.ColorValue or bare);
//   - the argument of theme.TokenColor("...") / TokenColor("...");
//   - the argument of a conversion theme.ColorToken("...") / ColorToken("...");
//   - any string literal of the form "token:Theme/<name>", wherever it sits
//     (a render.Style *ColorToken field, a catalog.Conditional value, a
//     TokenColor(...).String() result written out as a literal);
//   - the literal argument of theme.ColorRef("...") / ColorRefPtr("...") (or
//     bare), which resolves to transparent / nil at run time when it names
//     nothing.
//
// A ref name is valid when it is a theme.AllColorTokens name, a swatch the
// palette resolves (theme.SwatchForRef / theme.TokenForRef), or the display
// spelling of a token ("Surface Dim" for SurfaceDim — the role palette's
// swatch names, accepted even when no theme is loaded).
//
// A retired name (theme.LegacyColorToken: "SurfaceContainer", renamed to
// SurfaceDim in 2026-11) is still unknown — the designer's reader migrates it
// on read, but source must name the new token — and its finding carries the
// hint "renamed to <new>".
//
// Anything that is not a string literal is never flagged: a variable (Token:
// tok) may carry any value at run time, and only a literal can be checked
// statically. The valid-token list in the message is built from
// theme.AllColorTokens at run time, so the rule cannot drift from the theme.
func CheckUnknownColorToken(cfg Config) []Finding {
	valid := map[string]bool{}
	var names []string
	for _, t := range glimtheme.AllColorTokens() {
		s := string(t)
		if !valid[s] {
			valid[s] = true
			names = append(names, s)
		}
	}
	sort.Strings(names)
	validList := strings.Join(names, ", ")
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleUnknownColorToken, f.Key) {
			return nil
		}
		themeLocal, hasTheme := importsPkg(f, themeImport)
		var out []Finding
		flagged := map[token.Pos]bool{}
		flag := func(pos token.Pos, tok string) {
			if flagged[pos] {
				return // one literal, one finding, whichever form saw it first
			}
			flagged[pos] = true
			line := f.line(pos)
			if ignoredOnLine(f, line, ruleUnknownColorToken) {
				return
			}
			out = append(out, Finding{
				File: f.Abs, Line: line, Rule: ruleUnknownColorToken, Severity: Blocking,
				Message: fmt.Sprintf("unknown colour token %q: %snothing resolves it at run time and a designer save refuses it; valid tokens: %s", tok, legacyHint(tok), validList),
			})
		}
		checkLit := func(e ast.Expr) {
			s, ok := stringLit(e)
			if !ok {
				return // a variable, never flagged
			}
			if !valid[s] {
				flag(e.Pos(), s)
			}
		}
		ast.Inspect(f.AST, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.BasicLit:
				// Any "token:Theme/<name>" literal, wherever it sits.
				if s, ok := stringLit(e); ok && strings.HasPrefix(s, themeRefPrefix) && !validRef(s, valid) {
					flag(e.Pos(), s)
				}
			case *ast.CompositeLit:
				if !isColorValueLit(e, themeLocal, hasTheme) {
					return true
				}
				for _, el := range e.Elts {
					kv, ok := el.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok || key.Name != "Token" {
						continue
					}
					checkLit(kv.Value)
				}
			case *ast.CallExpr:
				if isColorRefCall(e, themeLocal, hasTheme) && len(e.Args) == 1 {
					// A Theme ref literal is already checked as a BasicLit;
					// anything else must still name a resolvable swatch.
					if s, ok := stringLit(e.Args[0]); ok && !strings.HasPrefix(s, themeRefPrefix) && !validRef(s, valid) {
						flag(e.Args[0].Pos(), s)
					}
					return true
				}
				if !isTokenFuncCall(e, themeLocal, hasTheme) {
					return true
				}
				if len(e.Args) != 1 {
					return true
				}
				checkLit(e.Args[0])
			}
			return true
		})
		return out
	})
}

// isColorValueLit reports whether lit builds a ColorValue: theme.ColorValue
// under the file's local theme name (or the literal spelling "theme" when the
// file does not import the theme package), or a bare ColorValue.
func isColorValueLit(lit *ast.CompositeLit, themeLocal string, hasTheme bool) bool {
	if lit.Type == nil {
		return false
	}
	switch t := lit.Type.(type) {
	case *ast.Ident:
		return t.Name == "ColorValue"
	case *ast.SelectorExpr:
		if t.Sel.Name != "ColorValue" {
			return false
		}
		x, ok := t.X.(*ast.Ident)
		if !ok {
			return false
		}
		if hasTheme {
			return x.Name == themeLocal
		}
		return x.Name == "theme"
	}
	return false
}

// isTokenFuncCall reports whether call is TokenColor(...) or a ColorToken(...)
// conversion: theme.TokenColor / theme.ColorToken under the file's local
// theme name (or the literal spelling "theme" without the import), or a bare
// TokenColor / ColorToken.
func isTokenFuncCall(call *ast.CallExpr, themeLocal string, hasTheme bool) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name == "TokenColor" || fun.Name == "ColorToken"
	case *ast.SelectorExpr:
		if fun.Sel.Name != "TokenColor" && fun.Sel.Name != "ColorToken" {
			return false
		}
		x, ok := fun.X.(*ast.Ident)
		if !ok {
			return false
		}
		if hasTheme {
			return x.Name == themeLocal
		}
		return x.Name == "theme"
	}
	return false
}

// themeRefPrefix opens a reference into the built-in Theme palette.
var themeRefPrefix = glimtheme.EncodeColorRef(glimtheme.ThemePaletteName, "")

// validRef reports whether ref, the literal a colour ref slot holds, names a
// token or a swatch: a Theme ref whose name is a token or a token's display
// spelling, or any ref the palette registry resolves.
func validRef(ref string, valid map[string]bool) bool {
	if pal, name, ok := glimtheme.ParseColorRef(ref); ok && pal == glimtheme.ThemePaletteName {
		if valid[name] || tokenDisplayNames()[name] {
			return true
		}
	}
	if _, ok := glimtheme.SwatchForRef(ref); ok {
		return true
	}
	_, ok := glimtheme.TokenForRef(ref)
	return ok
}

// tokenDisplayNames is the set of display spellings of the colour tokens —
// a space before each upper-case letter that follows a lower-case one
// (SurfaceDim → "Surface Dim"), the form the role palette names
// its swatches. Independent of the active theme, so the check is static.
func tokenDisplayNames() map[string]bool {
	out := map[string]bool{}
	for _, t := range glimtheme.AllColorTokens() {
		var b strings.Builder
		s := string(t)
		for i, r := range s {
			if i > 0 && r >= 'A' && r <= 'Z' && s[i-1] >= 'a' && s[i-1] <= 'z' {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
		}
		out[b.String()] = true
	}
	return out
}

// isColorRefCall reports whether call is theme.ColorRef(...) /
// theme.ColorRefPtr(...) under the file's local theme name (or the literal
// spelling "theme" without the import), or a bare ColorRef / ColorRefPtr.
func isColorRefCall(call *ast.CallExpr, themeLocal string, hasTheme bool) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name == "ColorRef" || fun.Name == "ColorRefPtr"
	case *ast.SelectorExpr:
		if fun.Sel.Name != "ColorRef" && fun.Sel.Name != "ColorRefPtr" {
			return false
		}
		x, ok := fun.X.(*ast.Ident)
		if !ok {
			return false
		}
		if hasTheme {
			return x.Name == themeLocal
		}
		return x.Name == "theme"
	}
	return false
}

// legacyHint names the replacement of a retired token name (bare or as a
// Theme ref), "renamed to SurfaceDim; ", or is empty for any other name.
func legacyHint(tok string) string {
	name := tok
	if pal, n, ok := glimtheme.ParseColorRef(tok); ok && pal == glimtheme.ThemePaletteName {
		name = n
	}
	if repl, ok := glimtheme.LegacyColorToken(name); ok {
		return "renamed to " + string(repl) + "; "
	}
	return ""
}
