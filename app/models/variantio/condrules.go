package variantio

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
)

// This file codecs the ChildRules section: declarative conditional-format
// rules on a Variant value. Like FieldOverrides they are plain data —
// ints, strings, string slices, and theme.ColorValue slots — so they ride
// the same emit/parse machinery with no new import surface. Rule order is
// significant (first match wins) and is preserved both directions; the
// operator travels as its canonical word (inputs.FilterOp.String), never
// an ordinal.

// emitCondRules renders v's ChildRules as a composite literal, or "" when
// empty. Order is preserved.
func emitCondRules(v catalog.Variant) string {
	if len(v.ChildRules) == 0 {
		return ""
	}
	rs := make([]string, 0, len(v.ChildRules))
	for _, r := range v.ChildRules {
		var parts []string
		parts = append(parts, fmt.Sprintf("Column: %d", r.Column))
		if r.Ref != "" {
			parts = append(parts, "Ref: "+strconv.Quote(r.Ref))
		}
		parts = append(parts, "Op: "+strconv.Quote(r.Op))
		if r.Value != "" {
			parts = append(parts, "Value: "+strconv.Quote(r.Value))
		}
		if len(r.Values) > 0 {
			quoted := make([]string, len(r.Values))
			for i, s := range r.Values {
				quoted[i] = strconv.Quote(s)
			}
			parts = append(parts, "Values: []string{"+strings.Join(quoted, ", ")+"}")
		}
		if len(r.States) > 0 {
			quoted := make([]string, len(r.States))
			for i, s := range r.States {
				quoted[i] = strconv.Quote(s)
			}
			parts = append(parts, "States: []string{"+strings.Join(quoted, ", ")+"}")
		}
		if !r.Fill.IsZero() {
			parts = append(parts, "Fill: "+emitColorValueVal(r.Fill))
		}
		if !r.Border.IsZero() {
			parts = append(parts, "Border: "+emitColorValueVal(r.Border))
		}
		if r.Opacity != 0 {
			parts = append(parts, "Opacity: "+emitFloat(r.Opacity))
		}
		if r.NoBorder {
			parts = append(parts, "NoBorder: true")
		}
		if r.Tag != "" {
			parts = append(parts, "Tag: "+strconv.Quote(r.Tag))
		}
		rs = append(rs, "catalog.CondRule{"+strings.Join(parts, ", ")+"}")
	}
	return "ChildRules: []catalog.CondRule{" + strings.Join(rs, ", ") + "}"
}

// emitFloat renders f as a Go float literal, forcing a '.' or exponent so a
// whole-number float (0.65 is fine; 1.0 is the hazard) never re-parses as an
// INT token and changes dynamic type on reload.
func emitFloat(f float64) string {
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}

// decodeCondRules reconstructs the ChildRules section from its composite
// literal. Unknown keys are ignored so a newer file stays loadable by an
// older designer.
func decodeCondRules(e ast.Expr) []catalog.CondRule {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []catalog.CondRule
	for _, elt := range lit.Elts {
		cl := unwrapCompositeLit(elt)
		if cl == nil {
			continue
		}
		var r catalog.CondRule
		for _, fe := range cl.Elts {
			kv, ok := fe.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			switch identName(kv.Key) {
			case "Column":
				r.Column = intLit(kv.Value)
			case "Ref":
				r.Ref = stringLit(kv.Value)
			case "Op":
				r.Op = stringLit(kv.Value)
			case "Value":
				r.Value = stringLit(kv.Value)
			case "Values":
				r.Values = decodeStringSlice(kv.Value)
			case "States":
				r.States = decodeStringSlice(kv.Value)
			case "Fill":
				if cv, ok := decodeColorValuePtr(kv.Value); ok {
					r.Fill = *cv
				}
			case "Border":
				if cv, ok := decodeColorValuePtr(kv.Value); ok {
					r.Border = *cv
				}
			case "Opacity":
				r.Opacity = floatLit(kv.Value)
			case "NoBorder":
				r.NoBorder = identName(kv.Value) == "true"
			case "Tag":
				r.Tag = stringLit(kv.Value)
			}
		}
		out = append(out, r)
	}
	return out
}

// floatLit reads a FLOAT (or INT, widened) basic literal. Anything else is 0.
func floatLit(e ast.Expr) float64 {
	bl, ok := e.(*ast.BasicLit)
	if !ok {
		return 0
	}
	switch bl.Kind {
	case token.FLOAT:
		f, err := strconv.ParseFloat(bl.Value, 64)
		if err != nil {
			return 0
		}
		return f
	case token.INT:
		return float64(intLit(e))
	}
	return 0
}
