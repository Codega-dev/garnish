package variantio

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

// Parse reads the variants file source and reconstructs the []catalog.Variant
// that Emit wrote. It walks the init() body for catalog.RegisterVariant(
// catalog.Variant{…}) calls. Unknown fields are ignored so a newer file stays
// loadable by an older designer. Returns nil (no error) when the file has no
// registrations.
func Parse(filename string, src []byte) ([]catalog.Variant, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}

	readQualifiers(file)

	var out []catalog.Variant
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "init" || fn.Body == nil {
			continue
		}
		for _, stmt := range fn.Body.List {
			if lit := registeredLit(stmt); lit != nil {
				out = append(out, decodeVariant(lit))
			}
		}
	}
	return out, nil
}

// registeredLit is the literal of a catalog.RegisterVariant(catalog.Variant{…})
// statement, nil for any other.
func registeredLit(stmt ast.Stmt) *ast.CompositeLit {
	es, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok || !isSelector(call.Fun, "catalog", "RegisterVariant") || len(call.Args) != 1 {
		return nil
	}
	lit, _ := call.Args[0].(*ast.CompositeLit)
	return lit
}

func decodeVariant(lit *ast.CompositeLit) catalog.Variant {
	var v catalog.Variant
	// Base first: decoding an enum field override needs it to resolve the
	// field's enum type (independent of key order in the literal).
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok && identName(kv.Key) == "Base" {
			v.Base = stringLit(kv.Value)
		}
	}
	if w, ok := catalog.Get(v.Base); ok {
		v.Base = w.Name // as the catalog calls it, when the file has another name of it
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch identName(kv.Key) {
		case "Base":
			// handled above
		case "Name":
			v.Name = stringLit(kv.Value)
		case "Owner":
			v.Owner = stringLit(kv.Value)
		case "Summary":
			v.Summary = stringLit(kv.Value)
		case "FieldOverrides":
			v.FieldOverrides = decodeFieldOverrides(v.Base, kv.Value)
		case "InspectorFields":
			v.InspectorFields = decodeStringSlice(kv.Value)
		case "ChildRules":
			v.ChildRules = decodeCondRules(kv.Value)
		case "FieldConditionals":
			v.FieldConditionals = decodeFieldConditionals(kv.Value)
		case "Descendants":
			v.Descendants = decodeDescendants(kv.Value)
		}
	}
	return v
}

// decodeStyleValueLit reconstructs a theme.ColorValue / theme.DimValue field-
// override value from its value composite literal (theme.ColorValue{…}). Returns
// nil for any other composite type.
func decodeStyleValueLit(cl *ast.CompositeLit) any {
	switch {
	case isSelector(cl.Type, "theme", "ColorValue"):
		if cv, ok := decodeColorValuePtr(cl); ok {
			return *cv
		}
	case isSelector(cl.Type, "theme", "DimValue"):
		if dv, ok := decodeDimValuePtr(cl); ok {
			return *dv
		}
	}
	return nil
}

// decodeColorValuePtr reads theme.ColorValue{Token: theme.ColorToken("…")} or
// {Literal: color.RGBA{…}} (with or without a leading &).
func decodeColorValuePtr(e ast.Expr) (*theme.ColorValue, bool) {
	lit := unwrapCompositeLit(e)
	if lit == nil {
		return nil, false
	}
	var cv theme.ColorValue
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch identName(kv.Key) {
		case "Token":
			name := tokenArg(kv.Value)
			if tok, legacy := theme.LegacyColorToken(name); legacy {
				// A retired token name is rewritten on read so the next save
				// writes the new one.
				name = string(tok)
			}
			cv.Token = theme.ColorToken(name)
		case "Literal":
			cv.Literal.R, cv.Literal.G, cv.Literal.B, cv.Literal.A = decodeRGBA(kv.Value)
		}
	}
	return &cv, true
}

func decodeDimValuePtr(e ast.Expr) (*theme.DimValue, bool) {
	lit := unwrapCompositeLit(e)
	if lit == nil {
		return nil, false
	}
	var dv theme.DimValue
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch identName(kv.Key) {
		case "Token":
			dv.Token = theme.DimToken(tokenArg(kv.Value))
		case "Literal":
			dv.Literal = intLit(kv.Value)
		}
	}
	return &dv, true
}

func decodeFieldOverrides(base string, e ast.Expr) []catalog.FieldOverride {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []catalog.FieldOverride
	for _, elt := range lit.Elts {
		cl, ok := elt.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var fo catalog.FieldOverride
		var valueExpr ast.Expr
		for _, fe := range cl.Elts {
			kv, ok := fe.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			switch identName(kv.Key) {
			case "Field":
				fo.Field = stringLit(kv.Value)
			case "Value":
				valueExpr = kv.Value
			}
		}
		if fo.Field == "" {
			continue
		}
		// An enum override is a pkg.Const selector (e.g. inputs.OverflowAuto),
		// or the bare Const when the enum lives in the file's own package
		// (a package may not import itself, so Emit strips that qualifier);
		// resolve it to the typed value via the field's schema. Anything else is
		// a scalar literal.
		if sel, ok := valueExpr.(*ast.SelectorExpr); ok {
			if val, ok := decodeEnumConst(base, fo.Field, sel.Sel.Name); ok {
				fo.Value = val
				out = append(out, fo)
				continue
			}
		}
		if id, ok := valueExpr.(*ast.Ident); ok {
			if val, ok := decodeEnumConst(base, fo.Field, id.Name); ok {
				fo.Value = val
				out = append(out, fo)
				continue
			}
		}
		fo.Value = decodeScalar(valueExpr)
		out = append(out, fo)
	}
	return out
}

// ── literal helpers ──────────────────────────────────────────────────────────

func isSelector(e ast.Expr, pkg, sel string) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != sel {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && id.Name == pkg
}

func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func stringLit(e ast.Expr) string {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(bl.Value)
	if err != nil {
		return ""
	}
	return s
}

func intLit(e ast.Expr) int {
	// Handle an optional unary minus (negative literal).
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		return -intLit(u.X)
	}
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.INT {
		return 0
	}
	n, err := strconv.ParseInt(bl.Value, 0, 0)
	if err != nil {
		return 0
	}
	return int(n)
}

// tokenArg reads the string argument of theme.ColorToken("…") / theme.DimToken("…").
func tokenArg(e ast.Expr) string {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	return stringLit(call.Args[0])
}

// unwrapCompositeLit strips a leading & (address-of) and returns the composite
// literal, or nil if e is not one.
func unwrapCompositeLit(e ast.Expr) *ast.CompositeLit {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	if cl, ok := e.(*ast.CompositeLit); ok {
		return cl
	}
	return nil
}

func decodeRGBA(e ast.Expr) (r, g, b, a uint8) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		val := uint8(intLit(kv.Value))
		switch identName(kv.Key) {
		case "R":
			r = val
		case "G":
			g = val
		case "B":
			b = val
		case "A":
			a = val
		}
	}
	return
}

// decodeScalar reconstructs a bool / string / int / float64 field-override
// value from its literal. Returns nil for anything unrecognised.
func decodeScalar(e ast.Expr) any {
	switch x := e.(type) {
	case *ast.Ident:
		switch x.Name {
		case "true":
			return true
		case "false":
			return false
		}
	case *ast.BasicLit:
		switch x.Kind {
		case token.STRING:
			s, err := strconv.Unquote(x.Value)
			if err == nil {
				return s
			}
		case token.INT:
			if n, err := strconv.ParseInt(x.Value, 0, 0); err == nil {
				return int(n)
			}
		case token.FLOAT:
			if f, err := strconv.ParseFloat(x.Value, 64); err == nil {
				return f
			}
		}
	case *ast.UnaryExpr:
		if x.Op == token.SUB {
			switch inner := decodeScalar(x.X).(type) {
			case int:
				return -inner
			case float64:
				return -inner
			}
		}
	case *ast.CompositeLit:
		// A style-field override value: theme.ColorValue{…} / theme.DimValue{…}.
		return decodeStyleValueLit(x)
	}
	return nil
}

func decodeStringSlice(e ast.Expr) []string {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []string
	for _, elt := range lit.Elts {
		if s := stringLit(elt); s != "" {
			out = append(out, s)
		}
	}
	return out
}
