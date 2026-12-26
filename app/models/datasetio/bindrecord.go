package datasetio

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// EmitBindRecords renders the body of a page's generated bindRecords method: it
// resolves every widget a record scope references (the scope container, its
// field widgets, and any master widget the key reads), then per binding builds
// a gqlsource.RecordSource, pumps it off the scope container's OnUpdate, and
// installs databinding.BindRecord to apply fetched columns to the fields. The
// returned text is the statements inside `func (recv *T) bindRecords() {…}`.
//
// Phase 1 wires read-only field population and two key sources: a master
// widget's output (master-detail) and a constant id. A context-key record (the
// double-click-to-detail trigger) is emitted inert until the trigger→context
// provider lands, so the page still compiles.
func EmitBindRecords(records []models.RecordBinding, bc BindContext) (string, error) {
	if len(records) == 0 {
		return "", nil
	}
	recv := bc.RecvVar
	if recv == "" {
		recv = "recv"
	}
	var b strings.Builder
	b.WriteString("\tcfg := appsettings.Load()\n")

	ids, err := collectRecordWidgetIDs(records, bc)
	if err != nil {
		return "", err
	}
	wrote := false
	for _, id := range ids {
		// The root scope is the receiver; looking it up inside itself would
		// declare a variable shadowing the receiver, typed against the page's
		// own struct from another package's perspective. recordVar maps it to
		// RecvVar instead.
		if id == bc.RootID {
			continue
		}
		if !wrote {
			b.WriteString("\n")
			wrote = true
		}
		e := bc.Reg.Get(bc.NodeType(id))
		fmt.Fprintf(&b, "\t%s, _ := core.FindByID(%s, %s).(%s)\n",
			catalog.VarName(id), recv, strconv.Quote(id), e.RegistryKey())
	}

	for _, rb := range records {
		block, err := emitRecordBinding(rb, bc)
		if err != nil {
			return "", err
		}
		b.WriteString("\n")
		b.WriteString(block)
	}
	return b.String(), nil
}

// recordVar is the local Go variable a record binding refers to widget id by:
// the page receiver for the document root, otherwise the name declared by the
// core.FindByID block EmitBindRecords writes.
func recordVar(id string, bc BindContext) string {
	return scopeVarFor(id, bc.RootID, bc.RecvVar)
}

// scopeVarFor is the id→Go var rule both contexts need: the document root IS the
// receiver, so it is never looked up inside itself; anything else is the var the
// binding declared for it. Shared because a RefKindRecord operand resolves the
// same way from a WireContext, and two copies of this rule would drift.
func scopeVarFor(id, rootID, recvVar string) string {
	if id != "" && id == rootID {
		if recvVar != "" {
			return recvVar
		}
		return "recv"
	}
	return catalog.VarName(id)
}

// emitRecordBinding renders one record binding's block: source, pump, and the
// databinding.BindRecord install.
func emitRecordBinding(rb models.RecordBinding, bc BindContext) (string, error) {
	queryField := rb.QueryField()
	if queryField == "" {
		return "", fmt.Errorf("record binding for %q has no list Op", rb.Target)
	}
	scopeVar := recordVar(rb.Target, bc)
	recVar := scopeVar + "Rec"

	apply, cols, err := emitRecordApply(rb, bc)
	if err != nil {
		return "", err
	}
	keyRead, keySub, err := emitRecordKey(rb.Key, bc)
	if err != nil {
		return "", err
	}

	fieldsLit := make([]string, len(cols))
	for i, c := range cols {
		fieldsLit[i] = strconv.Quote(c)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\t// %s ← %s\n", rb.Target, RecordVarName(rb))
	fmt.Fprintf(&b, "\t%s := gqlsource.NewRecord(gqlsource.RecordConfig{Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: %s, Fields: []string{%s}})\n",
		recVar, strconv.Quote(queryField), strings.Join(fieldsLit, ", "))
	fmt.Fprintf(&b, "\t%s.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })\n", recVar)
	fmt.Fprintf(&b, "\t%s.OnUpdate = %s.Poll\n", scopeVar, recVar)
	if hasTransitionField(rb) {
		trans := transitionsVar(rb, bc)
		fmt.Fprintf(&b, "\t%s := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)\n", trans)
		fmt.Fprintf(&b, "\t%s.WatchTransitions(%s)\n", recVar, trans)
	}
	b.WriteString(emitRecordFieldOptions(rb, recVar, bc))
	// Write-back and access: every record binding gets them, no opt-in.
	// Write sends the one changed field through the record source's Update;
	// Access sets each field widget from the row's _access after each apply.
	writeBack, access, err := emitRecordWriteBack(rb, recVar, bc)
	if err != nil {
		return "", err
	}
	// Attached rather than discarded: the binding is how a host points this
	// scope at a row (see RecordSetterName), and a local would be unreachable
	// from the setter method.
	fmt.Fprintf(&b, "\tdatabinding.AttachRecord(%s, databinding.BindRecord(databinding.RecordConfig{\n", scopeVar)
	fmt.Fprintf(&b, "\t\tSource: %s,\n", recVar)
	if keyRead != "" {
		fmt.Fprintf(&b, "\t\tKey: %s,\n", keyRead)
	}
	if keySub != "" {
		fmt.Fprintf(&b, "\t\tSubscribeKey: %s,\n", keySub)
	}
	fmt.Fprintf(&b, "\t\tApply: %s,\n", apply)
	if writeBack != "" {
		b.WriteString(writeBack)
	}
	if access != "" {
		b.WriteString(access)
	}
	b.WriteString("\t}))\n")
	return b.String(), nil
}

// recordWriteFieldFor is the GraphQL field a record field's change commits
// to — the record-field twin of writeFieldFor (bind_cells.go), under the
// same rule: nothing for a function or a display path with no foreign key,
// the relation's foreign-key field for a relation field, else the column's
// own (scalar) field. A dotted column ("assignee.name") writes nothing: the
// value shown is a display path, not a stored column.
func recordWriteFieldFor(f models.RecordFieldBinding) string {
	if f.Func != nil || f.Column == "" || strings.Contains(f.Column, ".") {
		return ""
	}
	if f.Options != nil && f.Options.Kind == "relation" && f.Options.FKField != "" {
		return f.Options.FKField
	}
	return f.Column
}

// recordWriteOutput resolves the bind output a bound field writes back
// through. A primary-input field writes through the widget's first output,
// as before. A property-addressed field writes through the output whose
// BindInput names the addressed property — the input's Property names the
// Fields property its setter writes, so that match is the only one whose
// accessor reads the value the apply wrote. No match (a display-only
// property like a Label's Text) means the field never writes back.
func recordWriteOutput(e *catalog.Entry, f models.RecordFieldBinding) *catalog.BindOutput {
	if e == nil || len(e.Outputs) == 0 {
		return nil
	}
	if f.Field == "" {
		return &e.Outputs[0]
	}
	for _, in := range e.Inputs {
		if in.Property != f.Field {
			continue
		}
		for i := range e.Outputs {
			if e.Outputs[i].Field == in.Field {
				return &e.Outputs[i]
			}
		}
		return nil
	}
	return nil
}

// emitRecordWriteBack renders the Write and Access fields of the record
// binding's RecordConfig, plus the per-field change subscriptions that drive
// write-back. Access follows the row's _access: a field whose write field is
// in writable is write, otherwise read; a field with no write field is always
// read; a row with no _access leaves a field with a write field writable. A
// transitions field offers only the moves the row allows and is read when
// none is left.
func emitRecordWriteBack(rb models.RecordBinding, recVar string, bc BindContext) (string, string, error) {
	var fields []string
	var accessStmts []string
	for _, f := range rb.Fields {
		if f.Target == "" || f.Column == "" && f.Func == nil {
			continue
		}
		v := recordVar(f.Target, bc)
		wf := recordWriteFieldFor(f)
		isTrans := models.DropdownKindFor(f.Options) == "transitions"
		// Access: a nil row blanks the fields; access still applies (a nil
		// row carries no _access, so a write field stays writable and the
		// person edits a blank form — the cleared state is not a lockout).
		if isTrans {
			accessStmts = append(accessStmts, fmt.Sprintf(
				"%s.SetAccess(databinding.RecordFieldAccess(row, %s, true))", v, strconv.Quote(wf)))
		} else if wf == "" {
			accessStmts = append(accessStmts, fmt.Sprintf("%s.SetAccess(core.AccessRead)", v))
		} else {
			accessStmts = append(accessStmts, fmt.Sprintf(
				"%s.SetAccess(databinding.RecordFieldAccess(row, %s, false))", v, strconv.Quote(wf)))
		}
		if wf == "" || f.Func != nil || f.FenceKind() != "" {
			// No write field, a function, or a fence field: no write-back.
			// A fence value is wrapped in fence markers on apply, so the
			// widget's raw text is not the column value. A property-
			// addressed field (f.Field set) does write back when the
			// property it names is the widget's bind output — see
			// recordWriteOutput below.
			continue
		}
		typ := bc.NodeType(f.Target)
		e := bc.Reg.Get(typ)
		out := recordWriteOutput(e, f)
		if out == nil || out.Subscribe == "" {
			continue
		}
		// The write sends the widget's current value read through its
		// BindOutput accessor (the FK id for a relation field, the text
		// for a text input). The change subscription ignores its payload —
		// the handler re-reads through the accessor.
		arg := out.EventArg
		if needsQualifier(arg) {
			if e.Qualifier != "" {
				arg = qualifyTypeName(arg, e.Qualifier)
			}
		}
		var cb string
		if arg == "" {
			cb = "func() { notify() }"
		} else {
			cb = fmt.Sprintf("func(%s) { notify() }", arg)
		}
		fields = append(fields, fmt.Sprintf(
			"\t\t\t{WriteField: %s, Read: func() any { return %s.%s() }, Subscribe: func(notify func()) func() { return %s.%s(%s) }}",
			strconv.Quote(wf), v, out.Accessor, v, out.Subscribe, cb))
	}
	var b strings.Builder
	if len(fields) > 0 {
		b.WriteString(fmt.Sprintf("\t\tWrite: func(ctx context.Context, id string, fields map[string]any) error { return %s.Update(ctx, id, fields) },\n", recVar))
		b.WriteString("\t\tFields: []databinding.RecordFieldWrite{\n")
		for _, f := range fields {
			b.WriteString(f + ",\n")
		}
		b.WriteString("\t\t},\n")
	}
	// The transition picker's access also needs its option list filtered to
	// the moves the row allows; that happens in Apply (which owns the list),
	// so Access only sets the widget's access from the same row.
	if len(accessStmts) > 0 {
		var ab strings.Builder
		ab.WriteString("\t\tAccess: func(row map[string]any) {\n")
		for _, s := range accessStmts {
			fmt.Fprintf(&ab, "\t\t\t%s\n", s)
		}
		ab.WriteString("\t\t},\n")
		return b.String(), ab.String(), nil
	}
	return b.String(), "", nil
}

// emitRecordFieldOptions renders one LoadOptions call per field bound to a
// foreign-key column: the field holds an id, and the list is what turns that id
// into a name the reader recognises.
//
// The call rides on the record source because the scope already has exactly one
// pump — the container's OnUpdate — and RecordSource.LoadOptions delivers on
// that same Poll, then republishes so the row re-applies against the list. A
// ComboBox resolves SetValue against the options it holds at the time, and the
// row almost always lands first.
func emitRecordFieldOptions(rb models.RecordBinding, recVar string, bc BindContext) string {
	var b strings.Builder
	for _, f := range rb.Fields {
		if f.Field != "" && !takesOptions(bc, f.Target) {
			continue // property-addressed bindings never carry option lists,
			// unless the target renders one (see refreshRecordFieldOptions)
		}
		o := f.Options
		if o == nil || o.Kind != "relation" || o.Table == "" || f.Target == "" {
			continue
		}
		// A transition picker's list depends on the row's CURRENT state, so it
		// can't be fetched once at bind time — it is loaded from inside Apply.
		if models.DropdownKindFor(o) == "transitions" {
			continue
		}
		var args []string
		args = append(args, "Table: "+strconv.Quote(o.Table))
		if o.LabelField != "" {
			args = append(args, "LabelField: "+strconv.Quote(o.LabelField))
		}
		if o.LabelFallback != "" {
			args = append(args, "Fallback: "+strconv.Quote(o.LabelFallback))
		}
		if o.OptionFilterField != "" && o.OptionFilterValue != "" {
			args = append(args, "FilterField: "+strconv.Quote(o.OptionFilterField))
			args = append(args, "FilterValue: "+strconv.Quote(o.OptionFilterValue))
		}
		fmt.Fprintf(&b, "\t%s.LoadOptions(gqlsource.ValueQuery{%s}, func(o []gqlsource.Option) { %s.SetOptionPairs(gqlsource.ComboOptions(o)) })\n",
			recVar, strings.Join(args, ", "), recordVar(f.Target, bc))
	}
	return b.String()
}

// hasTransitionField reports whether any of the scope's fields is a workflow
// transition picker, which is what makes the scope need a transitions cache.
func hasTransitionField(rb models.RecordBinding) bool {
	for _, f := range rb.Fields {
		if models.DropdownKindFor(f.Options) == "transitions" {
			return true
		}
	}
	return false
}

// transitionsVar names the scope's shared transitions cache. One per scope, not
// one per field: the cache is keyed by state id, so two fields on the same
// workflow answer from the same fetches.
func transitionsVar(rb models.RecordBinding, bc BindContext) string {
	return recordVar(rb.Target, bc) + "Trans"
}

// RecordSetterMarker tags a generated record-scope setter in its doc comment.
// The other generated methods are found by name (bindData, bindRecords) when a
// re-save strips the previous data section; a setter's name varies with the
// scope it drives, so it carries a marker instead. Without one, every save
// appended another copy and the file stopped compiling on the second.
const RecordSetterMarker = "garnish:generated record-setter"

// RecordSetterName is the method a page exposes so its host can point one record
// scope at a row: SetRecordID for the scope that IS the page (the reusable
// detail-widget shape, where the whole file is one record), and
// Set<Scope>RecordID for any other, so a page with two scopes names both.
func RecordSetterName(rb models.RecordBinding, bc BindContext) string {
	if rb.Target != "" && rb.Target == bc.RootID {
		return "SetRecordID"
	}
	return "Set" + exportIdent(rb.Target) + "RecordID"
}

// RecordRowSetterName is the push twin of RecordSetterName: the method a host
// calls to hand a scope a row it ALREADY has, rather than an id to go and fetch.
// SetRecord for the scope that IS the page, Set<Scope>Record for any other.
func RecordRowSetterName(rb models.RecordBinding, bc BindContext) string {
	if rb.Target != "" && rb.Target == bc.RootID {
		return "SetRecord"
	}
	return "Set" + exportIdent(rb.Target) + "Record"
}

// EmitRecordSetters renders one setter method per record scope — the seam a
// host drives the scope through when the id comes from outside the page.
//
// It exists because a record scope's id has two sources and only one of them
// lived in the document: a Key reads a master widget ON the page, but a
// reusable detail widget has no master — its host has the selection. Without a
// setter such a widget could only ever show whatever its Key said, which is why
// a keyless scope had to be a legal thing to emit first.
//
// typeName is the page's receiver type; recv its variable.
func EmitRecordSetters(records []models.RecordBinding, typeName string, bc BindContext) string {
	recv := bc.RecvVar
	if recv == "" {
		recv = "recv"
	}
	var b strings.Builder
	for _, rb := range records {
		name := RecordSetterName(rb, bc)
		// The root scope IS the receiver; any other is resolved by id, the same
		// way the binding itself resolves its widgets.
		target := recv
		if rb.Target != bc.RootID {
			target = fmt.Sprintf("core.FindByID(%s, %s)", recv, strconv.Quote(rb.Target))
		}
		fmt.Fprintf(&b, "\n// %s\n", RecordSetterMarker)
		fmt.Fprintf(&b, "// %s points the %q record scope at one row id — the seam a host uses\n", name, rb.Target)
		b.WriteString("// when the id comes from outside this page (a list selection, a route, a\n")
		b.WriteString("// caller). Empty clears the scope. Safe before the data section is wired.\n")
		fmt.Fprintf(&b, "func (%s *%s) %s(id string) {\n", recv, typeName, name)
		fmt.Fprintf(&b, "\tdatabinding.SetRecordID(%s, id)\n", strings.TrimPrefix(target, "\n"))
		b.WriteString("}\n")

		// The push twin. A host that already HOLDS the row — a bound container
		// stamping one of these per row of a page it fetched once — drives the
		// scope with it directly, so a grid of N cards costs one query, not N+1.
		// Both methods carry the marker, so a re-save strips both.
		rowName := RecordRowSetterName(rb, bc)
		fmt.Fprintf(&b, "\n// %s\n", RecordSetterMarker)
		fmt.Fprintf(&b, "// %s drives the %q record scope from a row the caller already has,\n", rowName, rb.Target)
		b.WriteString("// with no query of its own — what a bound container calls on each item it\n")
		b.WriteString("// stamps. A nil row blanks the fields. Safe before the data section is wired.\n")
		fmt.Fprintf(&b, "func (%s *%s) %s(row map[string]any) {\n", recv, typeName, rowName)
		fmt.Fprintf(&b, "\tdatabinding.SetRecordRow(%s, row)\n", strings.TrimPrefix(target, "\n"))
		b.WriteString("}\n")
	}
	return b.String()
}

// emitRecordApply renders the Apply closure — one setter call per field, each
// coercing the record column to the widget's input type — and the deduped
// column projection the source selects.
//
// Values are read with gqlsource.RecordValue, not a map index: a column path
// may be dotted ("assignee.name"), which the query nests into a sub-selection
// and the response returns as a nested object. A flat row["assignee.name"]
// misses it and the field silently shows empty. Mirrors the per-row twin in
// emitItemApply (see bind.go).
func emitRecordApply(rb models.RecordBinding, bc BindContext) (string, []string, error) {
	var stmts []string
	var cols []string
	seen := map[string]bool{}
	for _, f := range rb.Fields {
		if f.Target == "" {
			continue
		}
		if f.Column == "" && f.Func == nil {
			continue
		}
		v := recordVar(f.Target, bc)
		if f.Field != "" {
			stmt, fcols, err := emitFieldBinding(bc, f, v, "row", "record field")
			if err != nil {
				return "", nil, err
			}
			stmts = append(stmts, stmt)
			for _, col := range fcols {
				if !seen[col] {
					seen[col] = true
					cols = append(cols, col)
				}
			}
			continue
		}
		typ := bc.NodeType(f.Target)
		e := bc.Reg.Get(typ)
		if e == nil || len(e.Inputs) == 0 {
			return "", nil, fmt.Errorf("record field widget %q (%s) has no bindable input", f.Target, typ)
		}
		// Option-list-driven controls (transition and foreign-key pickers)
		// keep the primary path: their binding is an options + display +
		// setter trio no single property covers.
		if f.Options == nil && requiresField(bc, f.Target) {
			return "", nil, fmt.Errorf("record field %q: type %s has bindable properties — address one with Field (e.g. Field: %q)", f.Target, typ, PrimaryProperty(bc.NodeType(f.Target)))
		}
		in := e.Inputs[0]

		// A function value short-circuits column coercion: the registry
		// function is applied to its arg columns and the result feeds the
		// setter directly. Column must be empty — one value source per
		// field — and the args join the projection below.
		if f.Func != nil {
			if f.Column != "" {
				return "", nil, fmt.Errorf("record field %q: Func and Column are mutually exclusive", f.Target)
			}
			def := LookupFunc(f.Func.Func)
			if err := ValidateFuncCallForPage(in.Type, f.Func, bc.Prefix); err != nil {
				return "", nil, fmt.Errorf("record field %q: %w", f.Target, err)
			}
			call, err := emitFuncCall(def, bc.RecvVar, "row", f.Func.Args)
			if err != nil {
				return "", nil, fmt.Errorf("record field %q: %w", f.Target, err)
			}
			stmts = append(stmts, fmt.Sprintf("%s.%s(%s)", v, in.Setter, call))
			for _, col := range f.Func.Args {
				if col == "" || seen[col] {
					continue
				}
				seen[col] = true
				cols = append(cols, col)
			}
			continue
		}

		// A fence format short-circuits coercion: the value is wrapped as a
		// fenced block and handed to the field as text, which an editor turns
		// into the widget registered for that fence. Only a text input can
		// carry one, so a fence on a numeric or boolean field is an authoring
		// error worth naming rather than a silently ignored setting.
		if kind := f.FenceKind(); kind != "" {
			if in.Type != "string" {
				return "", nil, fmt.Errorf("record field %q: Format %q needs a field that takes text, but %s binds %s",
					f.Target, f.Format, typ, in.Type)
			}
			stmts = append(stmts, fmt.Sprintf("%s.%s(databinding.AsFence(%s, gqlsource.RecordValue(row, %s)))",
				v, in.Setter, strconv.Quote(kind), strconv.Quote(f.Column)))
			if !seen[f.Column] {
				seen[f.Column] = true
				cols = append(cols, f.Column)
			}
			continue
		}

		coerce, err := recordCoercer(in.Type)
		if err != nil {
			return "", nil, fmt.Errorf("record field %q: %w", f.Target, err)
		}
		// A transition picker re-derives its list from the row, because the legal
		// moves depend on the state the row is currently in. It also paints its
		// trigger from a SEPARATE path: the current state is never one of its own
		// transitions, so nothing in the list is selected and a control that
		// rendered its selection would show nothing on every row. The trigger goes
		// through StateLabel so the state it shows is spelled the way the states
		// in its own dropdown are.
		if models.DropdownKindFor(f.Options) == "transitions" {
			cur := v + "Cur"
			// The list offers only the moves the row's _access allows; a row
			// with no _access answer keeps the legal moves as computed.
			stmts = append(stmts,
				fmt.Sprintf("%s := %s(gqlsource.RecordValue(row, %s))", cur, coerce, strconv.Quote(f.Column)),
				fmt.Sprintf("%s.SetOptionPairs(gqlsource.ComboOptions(gqlsource.AllowedMoves(row, %s.For(%s))))", v, transitionsVar(rb, bc), cur),
				fmt.Sprintf("%s.RenderValue = gqlsource.ConstLabel(gqlsource.StateLabel(gqlsource.FormatRecordValue(row, %s)))", v, strconv.Quote(f.Display)),
				fmt.Sprintf("%s.%s(%s)", v, in.Setter, cur),
			)
		} else {
			stmts = append(stmts, fmt.Sprintf("%s.%s(%s(gqlsource.RecordValue(row, %s)))",
				v, in.Setter, coerce, strconv.Quote(f.Column)))
		}
		for _, col := range []string{f.Column, f.Display} {
			// Display rides in the projection too, or the path the trigger reads
			// isn't in the row and the field paints blank.
			if col == "" || seen[col] {
				continue
			}
			seen[col] = true
			cols = append(cols, col)
		}
	}
	if len(stmts) == 0 {
		return "func(row map[string]any) {}", cols, nil
	}
	var b strings.Builder
	b.WriteString("func(row map[string]any) {\n")
	for _, s := range stmts {
		fmt.Fprintf(&b, "\t\t\t%s\n", s)
	}
	b.WriteString("\t\t}")
	return b.String(), cols, nil
}

// emitRecordKey renders the Key read closure and (for a widget key) the
// SubscribeKey closure. A constant key never changes (no subscribe); a context
// key is inert for now.
//
// An unset key returns no closure at all, and the caller omits both fields:
// BindRecord then installs the source and its Apply without ever fetching, so
// the scope waits for an id instead of failing to exist. That is a real state,
// not a broken one — a scope whose id comes from outside the page (a reusable
// detail widget), and the intermediate state of authoring one, where the table
// is picked before the master. Erroring here skipped the ENTIRE binding, taking
// every field with it, over a step the user hadn't reached yet.
func emitRecordKey(key models.Ref, bc BindContext) (read, subscribe string, err error) {
	if key.IsZero() {
		return "", "", nil
	}
	switch key.Kind {
	case models.RefKindConstant:
		return fmt.Sprintf("func() string { return %s }", strconv.Quote(key.Source)), "", nil
	case models.RefKindWidget:
		typ := bc.NodeType(key.Source)
		if typ == "" {
			return "", "", fmt.Errorf("record key references unknown widget %q", key.Source)
		}
		out := findOutput(bc.Reg, typ, key.Field)
		if out == nil {
			return "", "", fmt.Errorf("record key: %s has no bindable output %q", typ, key.Field)
		}
		keyVar := recordVar(key.Source, bc)
		read = fmt.Sprintf("func() string { return string(%s.%s()) }", keyVar, out.Accessor)
		cb := emitSubscribeCallback(out, bc.Reg, typ)
		subscribe = fmt.Sprintf("func(notify func()) func() { return %s.%s(%s) }", keyVar, out.Subscribe, cb)
		return read, subscribe, nil
	case models.RefKindContext:
		return "func() string { return \"\" }", "", nil
	}
	return "", "", fmt.Errorf("unsupported record key kind %d", key.Kind)
}

func recordCoercer(t string) (string, error) {
	switch t {
	case "string":
		return "databinding.AsString", nil
	case "int":
		return "databinding.AsInt", nil
	case "float64":
		return "databinding.AsFloat", nil
	case "bool":
		return "databinding.AsBool", nil
	}
	return "", fmt.Errorf("unsupported field input type %q", t)
}

// collectRecordWidgetIDs returns every widget id a record binding references —
// scope container, key widget, and field widgets — sorted and deduped.
func collectRecordWidgetIDs(records []models.RecordBinding, bc BindContext) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	add := func(id string) error {
		if id == "" || seen[id] {
			return nil
		}
		if bc.Reg.Get(bc.NodeType(id)) == nil {
			return fmt.Errorf("record binding: widget %q has no known type", id)
		}
		seen[id] = true
		ids = append(ids, id)
		return nil
	}
	for _, rb := range records {
		if err := add(rb.Target); err != nil {
			return nil, err
		}
		if rb.Key.Kind == models.RefKindWidget {
			if err := add(rb.Key.Source); err != nil {
				return nil, err
			}
		}
		for _, f := range rb.Fields {
			if err := add(f.Target); err != nil {
				return nil, err
			}
		}
	}
	sort.Strings(ids)
	return ids, nil
}
