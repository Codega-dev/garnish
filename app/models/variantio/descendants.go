package variantio

import (
	"fmt"
	"go/ast"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
)

// This file persists a variant's Descendants section (variant descendant
// styling) through variants_gen.go, mirroring condrules.go: emit renders
// the source section, decode parses it back. Per-override values reuse the
// field-override value scope (emitEnumOverride over the CHILD base, else
// emitScalar), so a descendant enum (e.g. a chip's TextInputOutlined)
// emits as its readable typed constant exactly like a base enum does.

// emitDescendants renders v.Descendants as a source section, or "" when
// the variant carries none (or none of its overrides is emittable).
func emitDescendants(v catalog.Variant, enumPkgs map[string]bool, targetPkg string) string {
	if len(v.Descendants) == 0 {
		return ""
	}
	var rs []string
	for _, d := range v.Descendants {
		var fos []string
		for _, fo := range d.Overrides {
			if expr, ok := emitEnumOverride(d.Base, fo, enumPkgs, targetPkg); ok {
				fos = append(fos, fmt.Sprintf("{Field: %s, Value: %s}", strconv.Quote(fo.Field), expr))
				continue
			}
			lit, ok := emitScalar(fo.Value)
			if !ok {
				continue // unsupported value type — skipped (see package doc)
			}
			fos = append(fos, fmt.Sprintf("{Field: %s, Value: %s}", strconv.Quote(fo.Field), lit))
		}
		if len(fos) == 0 {
			continue
		}
		rs = append(rs, fmt.Sprintf("{Role: %s, Base: %s, Overrides: []catalog.FieldOverride{%s}}",
			strconv.Quote(d.Role), strconv.Quote(d.Base), strings.Join(fos, ", ")))
	}
	if len(rs) == 0 {
		return ""
	}
	return "Descendants: []catalog.DescendantRule{" + strings.Join(rs, ", ") + "}"
}

// decodeDescendants reconstructs a Descendants section: each rule's Role
// and child Base as strings, its Overrides through the child base's
// field decoding (so enum constants resolve against the child's schema,
// not the variant's base).
func decodeDescendants(e ast.Expr) []catalog.DescendantRule {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out []catalog.DescendantRule
	for _, elt := range lit.Elts {
		cl, ok := elt.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var d catalog.DescendantRule
		var overridesExpr ast.Expr
		for _, fe := range cl.Elts {
			kv, ok := fe.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			switch identName(kv.Key) {
			case "Role":
				d.Role = stringLit(kv.Value)
			case "Base":
				d.Base = stringLit(kv.Value)
			case "Overrides":
				overridesExpr = kv.Value
			}
		}
		if d.Role == "" || d.Base == "" {
			continue
		}
		d.Overrides = decodeFieldOverrides(d.Base, overridesExpr)
		out = append(out, d)
	}
	return out
}
