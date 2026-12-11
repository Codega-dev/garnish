package datasetio

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/predicate"
)

// This file persists and wires instance field conditions (models.FieldConditions):
// each list is a package-level var in the page's sibling .go file, and the
// generated bindConditions method evaluates them. A per-row field's list is
// handed to its widget (catalog.RowConditionalHost), which evaluates rows at
// paint; a widget-level field's list is bound with glimmer/conditions and
// re-evaluated whenever a widget it reads, or its record scope, changes.

// ConditionContext is what EmitBindConditions needs to resolve widgets.
type ConditionContext struct {
	Reg     *catalog.Registry
	RecvVar string
	RootID  string
	// NodeType maps a widget id to its designer type ("" when absent).
	NodeType func(id string) string
	// ScopeOf maps a widget id to the id of its nearest enclosing record
	// scope ("" when it sits in none).
	ScopeOf func(id string) string
}

// ConditionVarName is the package-level var holding one field's conditions:
// <Prefix><Target><Field>Conditions.
func ConditionVarName(fc models.FieldConditions, prefix string) string {
	return prefix + exportedIdent(catalog.VarName(fc.Target)) + exportedIdent(fc.Field) + "Conditions"
}

func exportedIdent(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// goStringLit quotes s, preferring a raw string so a canonical predicate's
// JSON stays readable in the saved file.
func goStringLit(s string) string {
	if !strings.ContainsAny(s, "`\r") {
		return "`" + s + "`"
	}
	return strconv.Quote(s)
}

// EmitConditionVar renders one field's conditions as its var declaration.
func EmitConditionVar(fc models.FieldConditions, prefix string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = models.FieldConditions{\n", ConditionVarName(fc, prefix))
	fmt.Fprintf(&b, "\tTarget: %s,\n\tField:  %s,\n", strconv.Quote(fc.Target), strconv.Quote(fc.Field))
	b.WriteString("\tRows: []catalog.Conditional{\n")
	for _, r := range fc.Rows {
		fmt.Fprintf(&b, "\t\t{When: %s, Value: %s},\n", goStringLit(r.When), strconv.Quote(r.Value))
	}
	b.WriteString("\t},\n}\n")
	return b.String()
}

// ParseConditions reads every `models.FieldConditions{…}` var in src.
func ParseConditions(filename string, src []byte) ([]models.FieldConditions, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, fmt.Errorf("datasetio: parse %s: %w", filename, err)
	}
	var out []models.FieldConditions
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, val := range vs.Values {
				cl, ok := val.(*ast.CompositeLit)
				if !ok || !isQualifiedType(cl.Type, "models", "FieldConditions") {
					continue
				}
				fc, err := decodeFieldConditions(cl)
				if err != nil {
					return nil, err
				}
				out = append(out, fc)
			}
		}
	}
	return out, nil
}

func decodeFieldConditions(cl *ast.CompositeLit) (models.FieldConditions, error) {
	var fc models.FieldConditions
	for _, el := range cl.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Target", "Field":
			v, err := decodeString(kv.Value)
			if err != nil {
				return fc, fmt.Errorf("datasetio: FieldConditions.%s: %w", key.Name, err)
			}
			if key.Name == "Target" {
				fc.Target = v
			} else {
				fc.Field = v
			}
		case "Rows":
			list, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				return fc, fmt.Errorf("datasetio: FieldConditions.Rows is not a slice literal")
			}
			for _, re := range list.Elts {
				rcl, ok := re.(*ast.CompositeLit)
				if !ok {
					continue
				}
				var row glimcat.Conditional
				for _, pe := range rcl.Elts {
					pkv, ok := pe.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					pid, ok := pkv.Key.(*ast.Ident)
					if !ok {
						continue
					}
					v, err := decodeString(pkv.Value)
					if err != nil {
						return fc, fmt.Errorf("datasetio: Conditional.%s: %w", pid.Name, err)
					}
					switch pid.Name {
					case "When":
						row.When = v
					case "Value":
						row.Value = v
					}
				}
				fc.Rows = append(fc.Rows, row)
			}
		}
	}
	return fc, nil
}

// ConditionBase is the glimmer catalog name of a designer widget type — the
// base whose FieldSpecs a condition's field resolves against.
func ConditionBase(reg *catalog.Registry, nodeType string) string {
	e := reg.Get(nodeType)
	if e == nil {
		return ""
	}
	key := strings.TrimPrefix(e.RegistryKey(), "*")
	if i := strings.LastIndex(key, "."); i >= 0 {
		key = key[i+1:]
	}
	return key
}

// IsPerRowField reports whether nodeType's field is evaluated per row.
func IsPerRowField(reg *catalog.Registry, nodeType, field string) bool {
	spec, ok := glimcat.FieldSpecFor(ConditionBase(reg, nodeType), field)
	return ok && spec.PerRow
}

// conditionRefs lists the refs a field's conditions read, deduped, sorted.
func conditionRefs(rows []glimcat.Conditional) []string {
	seen := map[string]bool{}
	var walk func(n predicate.Node)
	walk = func(n predicate.Node) {
		if n.Ref != "" {
			seen[n.Ref] = true
		}
		for _, a := range n.Args {
			walk(a)
		}
		if n.Arg != nil {
			walk(*n.Arg)
		}
	}
	for _, r := range rows {
		if n, err := predicate.Decode(r.When); err == nil {
			walk(n)
		}
	}
	out := make([]string, 0, len(seen))
	for r := range seen {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// EmitBindConditions renders bindConditions' body for conds (already
// filtered to targets that exist). prefix names the condition vars.
func EmitBindConditions(conds []models.FieldConditions, cc ConditionContext, prefix string) string {
	var b strings.Builder
	// Locals get a "w" prefix: a widget id can equal the receiver's name (a
	// "tickets" table on the Tickets page), which Build() resolves with its
	// own namer — this method's scope is separate, so it needs its own rule.
	varOf := func(id string) string {
		if id != "" && id == cc.RootID {
			return cc.RecvVar
		}
		return "w" + exportedIdent(catalog.VarName(id))
	}
	declared := map[string]bool{cc.RecvVar: true}
	declare := func(id string) bool {
		typ := cc.NodeType(id)
		e := cc.Reg.Get(typ)
		if typ == "" || e == nil {
			return false
		}
		v := varOf(id)
		if !declared[v] {
			declared[v] = true
			fmt.Fprintf(&b, "\t%s, _ := core.FindByID(%s, %s).(%s)\n", v, cc.RecvVar, strconv.Quote(id), e.RegistryKey())
		}
		return true
	}

	var rowConds, widgetConds []models.FieldConditions
	for _, fc := range conds {
		if !declare(fc.Target) {
			continue
		}
		if IsPerRowField(cc.Reg, cc.NodeType(fc.Target), fc.Field) {
			rowConds = append(rowConds, fc)
		} else {
			widgetConds = append(widgetConds, fc)
		}
	}

	// Per-row lists go to the widget, which evaluates every row at paint.
	for _, fc := range rowConds {
		fmt.Fprintf(&b, "\tif %s != nil {\n\t\t%s.SetRowConditionals(%s, %s.Rows)\n\t}\n", varOf(fc.Target), varOf(fc.Target), strconv.Quote(fc.Field), ConditionVarName(fc, prefix))
	}
	if len(widgetConds) == 0 {
		return b.String()
	}

	// Widget-level lists: one resolver per record scope (a "record.x" ref
	// means the row of the scope the target sits in), one Set per resolver.
	type group struct {
		scope string
		conds []models.FieldConditions
	}
	var groups []*group
	byScope := map[string]*group{}
	sources := map[string]map[string]bool{} // widget id → output fields read
	for _, fc := range widgetConds {
		scope := ""
		if cc.ScopeOf != nil {
			scope = cc.ScopeOf(fc.Target)
		}
		g, ok := byScope[scope]
		if !ok {
			g = &group{scope: scope}
			byScope[scope] = g
			groups = append(groups, g)
		}
		g.conds = append(g.conds, fc)
		for _, ref := range conditionRefs(fc.Rows) {
			if strings.HasPrefix(ref, models.RecordRefPrefix) {
				continue
			}
			if id, field, ok := strings.Cut(ref, "."); ok {
				if sources[id] == nil {
					sources[id] = map[string]bool{}
				}
				sources[id][field] = true
			}
		}
	}
	for _, g := range groups {
		if g.scope != "" {
			declare(g.scope)
		}
	}
	var srcIDs []string
	for id := range sources {
		if declare(id) {
			srcIDs = append(srcIDs, id)
		}
	}
	sort.Strings(srcIDs)

	for gi, g := range groups {
		fmt.Fprintf(&b, "\tcondResolve%d := func(ref string) any {\n\t\tswitch ref {\n", gi)
		refs := map[string]bool{}
		for _, fc := range g.conds {
			for _, r := range conditionRefs(fc.Rows) {
				refs[r] = true
			}
		}
		var sorted []string
		for r := range refs {
			sorted = append(sorted, r)
		}
		sort.Strings(sorted)
		for _, ref := range sorted {
			if col, ok := strings.CutPrefix(ref, models.RecordRefPrefix); ok {
				if g.scope == "" {
					continue
				}
				fmt.Fprintf(&b, "\t\tcase %s:\n\t\t\treturn databinding.RecordValueFor(%s, %s)\n", strconv.Quote(ref), varOf(g.scope), strconv.Quote(col))
				continue
			}
			id, field, ok := strings.Cut(ref, ".")
			if !ok || sources[id] == nil || !declared[varOf(id)] {
				continue
			}
			out := findOutput(cc.Reg, cc.NodeType(id), field)
			if out == nil {
				continue
			}
			fmt.Fprintf(&b, "\t\tcase %s:\n\t\t\tif %s == nil {\n\t\t\t\treturn nil\n\t\t\t}\n\t\t\treturn %s.%s()\n",
				strconv.Quote(ref), varOf(id), varOf(id), out.Accessor)
		}
		b.WriteString("\t\t}\n\t\treturn nil\n\t}\n")
		fmt.Fprintf(&b, "\tvar condSet%d conditions.Set\n", gi)
		for _, fc := range g.conds {
			fmt.Fprintf(&b, "\tif %s != nil {\n\t\tif f, _ := conditions.Bind(%s, %s, %s, %s.Rows); f != nil {\n\t\t\tcondSet%d = append(condSet%d, f)\n\t\t}\n\t}\n",
				varOf(fc.Target), varOf(fc.Target), strconv.Quote(ConditionBase(cc.Reg, cc.NodeType(fc.Target))), strconv.Quote(fc.Field),
				ConditionVarName(fc, prefix), gi, gi)
		}
	}
	b.WriteString("\tnotify := func() {\n")
	for gi := range groups {
		fmt.Fprintf(&b, "\t\tcondSet%d.Eval(condResolve%d)\n", gi, gi)
	}
	b.WriteString("\t}\n")
	for _, id := range srcIDs {
		typ := cc.NodeType(id)
		var fields []string
		for f := range sources[id] {
			fields = append(fields, f)
		}
		sort.Strings(fields)
		subscribed := map[string]bool{}
		for _, f := range fields {
			out := findOutput(cc.Reg, typ, f)
			if out == nil || subscribed[out.Subscribe] {
				continue
			}
			subscribed[out.Subscribe] = true
			fmt.Fprintf(&b, "\tif %s != nil {\n\t\t%s.%s(%s)\n\t}\n", varOf(id), varOf(id), out.Subscribe, emitSubscribeCallback(out, cc.Reg, typ))
		}
	}
	for _, g := range groups {
		if g.scope != "" {
			fmt.Fprintf(&b, "\tdatabinding.SubscribeRecordChanged(%s, notify)\n", varOf(g.scope))
		}
	}
	b.WriteString("\tnotify()\n")
	return b.String()
}
