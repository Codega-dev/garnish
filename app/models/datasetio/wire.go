package datasetio

import (
	"fmt"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// WireContext carries the names EmitWire needs to generate a reflection-free
// databinding call: the source/sink Go vars, the sink widget type (so the
// value-sink Set call resolves), and a resolver from a filter ref's widget id
// to that widget's type (so EmitWire can look up its bindable output).
type WireContext struct {
	Reg       *catalog.Registry
	SourceVar string // Go var holding the gqlsource.Source / AggregateSource
	SinkVar   string // Go var of the sink widget (value-sink only; "" for rows)
	SinkType  string // sink widget type, e.g. "Label" (value-sink only)
	TargetVar string // Go var of the rows target widget (rows only; "" for value-sink) — derived clauses' state-id host

	// WidgetType returns the widget Type for a filter ref's Source id, so
	// EmitWire can resolve its catalog.Entry.Outputs. Returns "" when the id
	// is unknown (the ref is skipped with a // comment).
	WidgetType func(id string) string

	// RootID / RecvVar resolve a record-scope operand to its Go var — the root
	// scope is the receiver, not a widget looked up inside itself. Mirrors the
	// same two fields on BindContext; see scopeVarFor.
	RootID  string
	RecvVar string
}

// EmitWire renders the databinding statement block that makes ds reactive: a
// rows Dataset emits `<name>Binding := databinding.Bind(Config{…})` plus a
// `<target>.OnReload = <name>Binding.Refresh` hookup so a wired Reload re-runs
// the binding; a scalar (Aggregate) Dataset emits
// `databinding.BindValue(ValueConfig{…})` with the sink's Set closure. The
// RefreshManual policy sets Manual:true so the binding waits for that Reload
// (or any Refresh()) instead of loading on mount. Each widget filter ref
// becomes a typed Read/Subscribe pair from the source widget's BindOutput.
func EmitWire(ds models.Dataset, wc WireContext) (string, error) {
	// Rows datasets host derived operands on the target widget; expose its
	// var to emitFilterBinding (value-sink datasets have no rows target).
	if ds.Aggregate == nil && ds.Target != "" {
		wc.TargetVar = catalog.VarName(ds.Target)
	}
	filters, err := emitFilters(ds, wc)
	if err != nil {
		return "", err
	}
	manual := ""
	if ds.Refresh == models.RefreshManual {
		manual = "\tManual: true,\n"
	}
	bindVar := catalog.VarName(ds.Name) + "Binding"
	var b strings.Builder
	if ds.Aggregate != nil {
		set, err := emitSink(wc, ds.Aggregate)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s := databinding.BindValue(databinding.ValueConfig{\n", bindVar)
		fmt.Fprintf(&b, "\tSource: %s,\n", wc.SourceVar)
		fmt.Fprintf(&b, "\tSet:    %s,\n", set)
		b.WriteString(manual)
		b.WriteString("\tFilters: " + filters + ",\n")
		b.WriteString("})")
		return b.String(), nil
	}
	fmt.Fprintf(&b, "%s := databinding.Bind(databinding.Config{\n", bindVar)
	fmt.Fprintf(&b, "\tSource: %s,\n", wc.SourceVar)
	b.WriteString(manual)
	b.WriteString("\tFilters: " + filters + ",\n")
	b.WriteString("})")
	// A wired Reload (e.g. a Button → table.Reload()) re-evaluates the
	// binding's filter before re-fetching.
	if ds.Target != "" {
		fmt.Fprintf(&b, "\n%s.SubscribeReload(%s.Refresh)", catalog.VarName(ds.Target), bindVar)
	}
	return b.String(), nil
}

// emitFilters renders the []databinding.FilterBinding literal.
func emitFilters(ds models.Dataset, wc WireContext) (string, error) {
	if len(ds.Filter) == 0 {
		return "nil", nil
	}
	var b strings.Builder
	b.WriteString("[]databinding.FilterBinding{\n")
	for _, key := range sortedKeys(ds.Filter) {
		clause, err := emitFilterBinding(key, ds.Filter[key], wc)
		if err != nil {
			return "", err
		}
		b.WriteString("\t\t" + clause + ",\n")
	}
	b.WriteString("\t}")
	return b.String(), nil
}

// emitFilterBinding renders one FilterBinding. Constants fold to Const; widget
// refs become a typed Read accessor + a Subscribe closure read from the source
// widget's BindOutput; context refs are treated as constants for v1.
func emitFilterBinding(key string, ref models.Ref, wc WireContext) (string, error) {
	op := fmt.Sprintf(", Op: %s", strconv.Quote(ref.Operator()))
	switch ref.Kind {
	case models.RefKindRecord:
		// The operand is an enclosing record scope's current row. Both halves go
		// through databinding free functions rather than a widget accessor: the
		// id lives in the binding attached to the scope, not in anything the
		// widget publishes, so this works for ANY widget — including one whose
		// record scope hasn't been set up yet, which then simply reads empty.
		if ref.Source == "" {
			return "", fmt.Errorf("databinding wire: record clause %q names no scope widget", key)
		}
		v := scopeVarFor(ref.Source, wc.RootID, wc.RecvVar)
		read := fmt.Sprintf("func() any { return databinding.RecordIDFor(%s) }", v)
		subscribe := fmt.Sprintf("func(notify func()) func() { return databinding.SubscribeRecordChanged(%s, notify) }", v)
		return fmt.Sprintf("{Key: %s, Read: %s, Subscribe: %s%s%s}",
			strconv.Quote(key), read, subscribe, op, emitOnEmpty(ref.OnEmpty)), nil
	case models.RefKindConstant, models.RefKindContext:
		return fmt.Sprintf("{Key: %s, Const: %s%s%s}", strconv.Quote(key), nullAwareConst(ref), op, emitOnEmpty(ref.OnEmpty)), nil
	case models.RefKindDerived:
		return emitDerivedBinding(key, ref, wc)
	case models.RefKindWidget:
		typ := ""
		if wc.WidgetType != nil {
			typ = wc.WidgetType(ref.Source)
		}
		if typ == "" {
			return "", fmt.Errorf("databinding wire: filter %q references unknown widget %q", key, ref.Source)
		}
		out := findOutput(wc.Reg, typ, ref.Field)
		if out == nil {
			return "", fmt.Errorf("databinding wire: %s has no bindable output %q", typ, ref.Field)
		}
		v := catalog.VarName(ref.Source)
		read := fmt.Sprintf("func() any { return %s.%s() }", v, out.Accessor)
		subscribe := fmt.Sprintf("func(notify func()) func() { return %s.%s(%s) }",
			v, out.Subscribe, emitSubscribeCallback(out, wc.Reg, typ))
		return fmt.Sprintf("{Key: %s, Read: %s, Subscribe: %s%s%s}",
			strconv.Quote(key), read, subscribe, op, emitOnEmpty(ref.OnEmpty)), nil
	}
	return "", fmt.Errorf("databinding wire: unknown ref kind for %q", key)
}

// nullAwareConst renders a constant filter operand: a null test
// (_is_null) carries a real boolean so the engine's Boolean-typed operator
// validates — a quoted "true" would be dropped as the wrong type. Every
// other operand keeps its string form.
func nullAwareConst(ref models.Ref) string {
	switch ref.Operator() {
	case "_is_null", "_is_not_null":
		switch ref.Source {
		case "true":
			return "true"
		case "false":
			return "false"
		}
	}
	return strconv.Quote(ref.Source)
}

// emitDerivedBinding renders one RefKindDerived FilterBinding. The clause
// value is the union of the enabled predicates' workflow-state ids, read live
// from the page's union WorkflowStateIDs cache (constructed beside the source);
// each gated entry contributes only while its switch group is on, and an empty
// union reads nil so OnEmpty (DropClause) omits the clause. Subscribes chain
// every gate's Changed; an ungated predicate needs no subscription.
func emitDerivedBinding(key string, ref models.Ref, wc WireContext) (string, error) {
	if len(ref.Derived) == 0 {
		return "", fmt.Errorf("databinding wire: derived clause %q names no state predicate", key)
	}
	if wc.TargetVar == "" {
		return "", fmt.Errorf("databinding wire: derived clause %q needs a rows target", key)
	}
	op := ref.Operator()
	if ref.Op == "" {
		op = string(models.OpNin) // exclusion is the default; _in must say so
	}
	states := wc.TargetVar + "StateIDs"
	var read, subs []string
	for _, p := range ref.Derived {
		if p.Field == "" {
			return "", fmt.Errorf("databinding wire: derived clause %q has a predicate with no workflow field", key)
		}
		pred := fmt.Sprintf("%s.Matching(%s, %s)", states, strconv.Quote(p.Field), strconv.Quote(p.Value))
		if p.Gate == "" {
			read = append(read, fmt.Sprintf("out = append(out, %s...)", pred))
			continue
		}
		out, gateVar, err := gateBinding(wc, p.Gate)
		if err != nil {
			return "", fmt.Errorf("databinding wire: derived clause %q: %w", key, err)
		}
		read = append(read, fmt.Sprintf("if %s.%s() { out = append(out, %s...) }", gateVar, out.Accessor, pred))
		subs = append(subs, fmt.Sprintf("%s.%s(%s)", gateVar, out.Subscribe, emitSubscribeCallback(out, wc.Reg, wc.WidgetType(p.Gate))))
	}
	readFn := fmt.Sprintf("func() any { var out []string; %s; if len(out) == 0 { return nil }; return out }", strings.Join(read, "; "))
	sub := "nil"
	if len(subs) > 0 {
		sub = derivedSubscribe(subs)
	}
	return fmt.Sprintf("{Key: %s, Read: %s, Subscribe: %s, Op: %s%s}",
		strconv.Quote(key), readFn, sub, strconv.Quote(op), emitOnEmpty(ref.OnEmpty)), nil
}

// derivedSubscribe chains several gate subscriptions into one Subscribe
// closure that releases them all.
func derivedSubscribe(subs []string) string {
	var b strings.Builder
	b.WriteString("func(notify func()) func() {\n")
	for i, s := range subs {
		fmt.Fprintf(&b, "\t\t\tu%d := %s\n", i, s)
	}
	b.WriteString("\t\t\treturn func() {\n")
	for i := range subs {
		fmt.Fprintf(&b, "\t\t\t\tu%d()\n", i)
	}
	b.WriteString("\t\t\t}\n\t\t}")
	return b.String()
}

// gateBinding resolves a gating switch-group id to its bool output and Go
// var, for a derived clause's Read/Subscribe. Any widget with a bool output
// qualifies; anything else (or unknown) is an error, not a silent no-op.
func gateBinding(wc WireContext, id string) (*catalog.BindOutput, string, error) {
	typ := ""
	if wc.WidgetType != nil {
		typ = wc.WidgetType(id)
	}
	if typ == "" {
		return nil, "", fmt.Errorf("gate references unknown widget %q", id)
	}
	e := wc.Reg.Get(typ)
	if e == nil {
		return nil, "", fmt.Errorf("gate references unregistered type %q", typ)
	}
	for i := range e.Outputs {
		if e.Outputs[i].Type == "bool" {
			return &e.Outputs[i], catalog.VarName(id), nil
		}
	}
	return nil, "", fmt.Errorf("%s has no bindable bool output to gate on", typ)
}

// emitSubscribeCallback renders the closure passed to the widget's Subscribe
// method. A nullary subscribe (EventArg=="") takes func(){…}; a typed one
// takes func(<qualified EventArg>){…}. The payload is ignored — the binding
// re-reads via the accessor.
func emitSubscribeCallback(out *catalog.BindOutput, reg *catalog.Registry, widgetType string) string {
	if out.EventArg == "" {
		return "func() { notify() }"
	}
	arg := out.EventArg
	if needsQualifier(arg) {
		if e := reg.Get(widgetType); e != nil && e.Qualifier != "" {
			arg = qualifyTypeName(arg, e.Qualifier)
		}
	}
	return fmt.Sprintf("func(%s) { notify() }", arg)
}

// emitSink renders the value-sink Set closure for a scalar Dataset.
func emitSink(wc WireContext, agg *models.Aggregate) (string, error) {
	if wc.SinkType == "" || wc.SinkVar == "" {
		return "", fmt.Errorf("databinding wire: scalar dataset needs a sink widget (SinkVar/SinkType)")
	}
	return emitSetExpr(wc.Reg, wc.SinkVar, wc.SinkType, agg)
}

// emitSetExpr renders the `func(v float64){ <target>.<Setter>(…) }` closure a
// value-sink uses, converting the float64 result to the target input's type.
// A formatted aggregate turns a string sink into databinding.FormatAs.
func emitSetExpr(reg *catalog.Registry, targetVar, targetType string, agg *models.Aggregate) (string, error) {
	e := reg.Get(targetType)
	if e == nil || len(e.Inputs) == 0 {
		return "", fmt.Errorf("databinding wire: %s declares no bindable input (value-sink)", targetType)
	}
	in := e.Inputs[0]
	var arg string
	switch in.Type {
	case "string":
		if agg == nil || agg.Format == "" {
			arg = "databinding.FormatScalar(v)"
		} else {
			arg = fmt.Sprintf("databinding.FormatAs(v, %s, %d, %t)", strconv.Quote(agg.Format), agg.Decimals, agg.FromFraction)
		}
	case "int":
		arg = "int(v)"
	case "float64":
		arg = "v"
	default:
		return "", fmt.Errorf("databinding wire: unsupported sink input type %q", in.Type)
	}
	return fmt.Sprintf("func(v float64) { %s.%s(%s) }", targetVar, in.Setter, arg), nil
}

func emitOnEmpty(p models.EmptyPolicy) string {
	switch p {
	case models.EmptyDropClause:
		return ", OnEmpty: databinding.DropClause"
	case models.EmptySkipQuery:
		return ", OnEmpty: databinding.SkipQuery"
	default:
		return ""
	}
}

// findOutput returns the BindOutput named field on widgetType, or nil.
func findOutput(reg *catalog.Registry, widgetType, field string) *catalog.BindOutput {
	e := reg.Get(widgetType)
	if e == nil {
		return nil
	}
	for i := range e.Outputs {
		if e.Outputs[i].Field == field {
			return &e.Outputs[i]
		}
	}
	return nil
}

// typeElem strips the leading pointer stars and slice brackets of t, returning
// the prefix and the element type it wraps.
func typeElem(t string) (prefix, elem string) {
	for {
		switch {
		case strings.HasPrefix(t, "*"):
			prefix, t = prefix+"*", t[1:]
		case strings.HasPrefix(t, "[]"):
			prefix, t = prefix+"[]", t[2:]
		default:
			return prefix, t
		}
	}
}

// qualifyTypeName prepends the package qualifier to t's element, preserving
// any leading pointer stars and slice brackets so a pointer type qualifies as
// "*pkg.T" and a slice as "[]pkg.T", not "pkg.*T" or "pkg.[]T".
func qualifyTypeName(t, qualifier string) string {
	prefix, elem := typeElem(t)
	return prefix + qualifier + "." + elem
}

// needsQualifier reports whether a Go type name must be package-qualified to
// reference it from another package. Builtins never need one, and a slice or
// pointer is judged by its element: []int stays []int, []Foo is []inputs.Foo.
// A map or func type is left as written (its parts are not qualified here), as
// is any type already carrying a package.
func needsQualifier(t string) bool {
	_, t = typeElem(t)
	switch t {
	case "string", "int", "int64", "bool", "float64", "float32", "rune", "byte", "any":
		return false
	}
	if strings.HasPrefix(t, "map[") || strings.HasPrefix(t, "func(") || strings.HasPrefix(t, "func ") {
		return false
	}
	return !strings.Contains(t, ".")
}
