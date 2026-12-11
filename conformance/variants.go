package conformance

import (
	"go/ast"
	"go/token"
)

const ruleVariantTable = "variant-style-field"

// CheckVariantStyleField (advisory) flags an exported struct with a Variant
// field that declares no style field of its own — no theme.ColorValue or
// theme.DimValue. A variant restyles a widget through FieldOverrides, which
// reach registered catalog.FieldSpecs; a widget whose colours are all derived
// with nothing to overlay them gives a variant nothing to set, which is the
// "default + override knob" shape CLAUDE.md warns against.
//
// It replaces a rule that asked the opposite question — whether the file
// mentioned a <Widget>Styles table. Those tables are gone: style now lives on
// the widget as fields, so the old rule flagged exactly the state this codebase
// is migrating toward. Struct-scoped rather than file-scoped, so it says
// something about the type it names.
//
// A struct with a `Variant string` field beside a `Set map[string]string` is
// plain data that names another widget's variant (glimmer's CellTemplate), not
// a widget with a look of its own, and is not flagged.
func CheckVariantStyleField(cfg Config) []Finding {
	return walkFiles(cfg, func(cfg Config, f parsedFile) []Finding {
		if cfg.exempt(ruleVariantTable, f.Key) {
			return nil
		}
		var out []Finding
		for _, decl := range f.AST.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || !ts.Name.IsExported() {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || st.Fields == nil {
					continue
				}
				variant := variantFieldPos(st)
				if !variant.IsValid() || declaresStyleField(st) || namesAnotherVariant(st) {
					continue
				}
				out = append(out, Finding{
					File: f.Abs, Line: f.line(variant), Rule: ruleVariantTable, Severity: Advisory,
					Message: "type " + ts.Name.Name + " has a Variant field but declares no theme.ColorValue / theme.DimValue style field — a variant restyles through FieldOverrides, so give it a field to overlay (CLAUDE.md §5)",
				})
			}
		}
		return out
	})
}

// variantFieldPos returns the position of the struct's Variant field, or an
// invalid position when it has none.
func variantFieldPos(st *ast.StructType) token.Pos {
	for _, fld := range st.Fields.List {
		for _, nm := range fld.Names {
			if nm.Name == "Variant" {
				return nm.Pos()
			}
		}
	}
	return token.NoPos
}

// declaresStyleField reports whether the struct has at least one field a
// variant could overlay: theme.ColorValue, theme.DimValue or theme.BoxValue.
func declaresStyleField(st *ast.StructType) bool {
	for _, fld := range st.Fields.List {
		sel, ok := fld.Type.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "theme" {
			continue
		}
		switch sel.Sel.Name {
		case "ColorValue", "DimValue", "BoxValue":
			return true
		}
	}
	return false
}

// namesAnotherVariant reports whether the struct has CellTemplate's data
// shape: a `Variant string` field and a `Set map[string]string` field.
func namesAnotherVariant(st *ast.StructType) bool {
	var variant, set bool
	for _, fld := range st.Fields.List {
		for _, nm := range fld.Names {
			switch {
			case nm.Name == "Variant" && isStringType(fld.Type):
				variant = true
			case nm.Name == "Set":
				m, ok := fld.Type.(*ast.MapType)
				set = ok && isStringType(m.Key) && isStringType(m.Value)
			}
		}
	}
	return variant && set
}

// isStringType reports whether e names the built-in string type.
func isStringType(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "string"
}
