package variantio

import (
	"fmt"
	"go/ast"
	"sort"
	"strconv"
	"strings"

	"github.com/ricochet2200/glimmer/catalog"
)

// This file codecs FieldConditionals: per-field ordered condition →
// value lists. otherwise stays in FieldOverrides, so add/remove is
// lossless. Order is significant (first match wins) both directions.
// When holds canonical predicate text and Value the field's own
// encoding — both plain strings, so the float-literal hazard behind
// emitFloat does not apply here.

func emitFieldConditionals(v catalog.Variant) string {
	if len(v.FieldConditionals) == 0 {
		return ""
	}
	names := make([]string, 0, len(v.FieldConditionals))
	for k := range v.FieldConditionals {
		names = append(names, k)
	}
	sort.Strings(names)
	fields := make([]string, 0, len(names))
	for _, name := range names {
		rows := v.FieldConditionals[name]
		cells := make([]string, 0, len(rows))
		for _, r := range rows {
			cells = append(cells, fmt.Sprintf("{When: %s, Value: %s}", strconv.Quote(r.When), strconv.Quote(r.Value)))
		}
		fields = append(fields, fmt.Sprintf("%s: []catalog.Conditional{%s}", strconv.Quote(name), strings.Join(cells, ", ")))
	}
	return fmt.Sprintf("FieldConditionals: map[string][]catalog.Conditional{%s}", strings.Join(fields, ", "))
}

// decodeFieldConditionals reconstructs the FieldConditionals section from
// its map literal. Unknown keys are ignored so a newer file stays
// loadable by an older designer.
func decodeFieldConditionals(e ast.Expr) map[string][]catalog.Conditional {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var out map[string][]catalog.Conditional
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		name := stringLit(kv.Key)
		rows, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var list []catalog.Conditional
		for _, relt := range rows.Elts {
			cl := unwrapCompositeLit(relt)
			if cl == nil {
				continue
			}
			var c catalog.Conditional
			for _, fe := range cl.Elts {
				fkv, ok := fe.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				switch identName(fkv.Key) {
				case "When":
					c.When = stringLit(fkv.Value)
				case "Value":
					c.Value = stringLit(fkv.Value)
				}
			}
			list = append(list, c)
		}
		if out == nil {
			out = map[string][]catalog.Conditional{}
		}
		out[name] = list
	}
	return out
}
