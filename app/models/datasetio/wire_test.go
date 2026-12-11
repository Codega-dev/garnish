package datasetio

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// parseStmts confirms the emitted statement block is syntactically valid Go
// by splicing it into a function body and parsing the file.
func parseStmts(t *testing.T, src string) {
	t.Helper()
	file := "package p\nfunc _() {\n" + src + "\n}\n"
	if _, err := parser.ParseFile(token.NewFileSet(), "wire.go", file, 0); err != nil {
		t.Fatalf("emitted wire is not valid Go: %v\n%s", err, src)
	}
}

func widgetTypes(m map[string]string) func(string) string {
	return func(id string) string { return m[id] }
}

func TestEmitWireRows(t *testing.T) {
	reg := catalog.New()
	ds := models.Dataset{
		Name:   "tickets",
		Target: "tickets-table",
		Op:     ops.ListTickets{},
		Filter: map[string]models.Ref{
			"archived": models.RefConstant("false"),
			"status":   {Kind: models.RefKindWidget, Source: "status-dropdown", Field: "value", OnEmpty: models.EmptyDropClause},
			"groupId":  {Kind: models.RefKindWidget, Source: "groups-table", Field: "selectedRow", OnEmpty: models.EmptySkipQuery},
		},
	}
	got, err := EmitWire(ds, WireContext{
		Reg:       reg,
		SourceVar: "ticketsSrc",
		WidgetType: widgetTypes(map[string]string{
			"status-dropdown": "ComboBox",
			"groups-table":    "Table",
		}),
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	for _, want := range []string{
		"ticketsBinding := databinding.Bind(databinding.Config{",
		"Source: ticketsSrc,",
		`{Key: "archived", Const: "false", Op: "_eq"}`,
		`status_dropdown.Value()`,
		`Op: "_eq"`,
		`status_dropdown.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })`,
		"OnEmpty: databinding.DropClause",
		`groups_table.SelectedRowKey()`,
		`groups_table.SubscribeSelectionChanged(func(*inputs.TreeNode) { notify() })`,
		"OnEmpty: databinding.SkipQuery",
		// The wired-Reload hookup: a Button → table.Reload() re-runs the binding.
		"tickets_table.SubscribeReload(ticketsBinding.Refresh)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted rows wire missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Manual: true") {
		t.Errorf("default (OnMount) policy should not set Manual:\n%s", got)
	}
}

func TestEmitWireManualPolicy(t *testing.T) {
	ds := models.Dataset{
		Name:    "tickets",
		Target:  "tickets-table",
		Op:      ops.ListTickets{},
		Refresh: models.RefreshManual,
	}
	got, err := EmitWire(ds, WireContext{Reg: catalog.New(), SourceVar: "src"})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	if !strings.Contains(got, "Manual: true") {
		t.Errorf("RefreshManual should emit Manual: true:\n%s", got)
	}
	if !strings.Contains(got, "tickets_table.SubscribeReload(ticketsBinding.Refresh)") {
		t.Errorf("manual binding still needs the Reload hookup:\n%s", got)
	}
}

func TestEmitWireValue(t *testing.T) {
	reg := catalog.New()
	ds := models.Dataset{
		Name:      "ticketCount",
		Op:        ops.ListTickets{},
		Aggregate: &models.Aggregate{Func: models.AggCount},
		Filter: map[string]models.Ref{
			"status": {Kind: models.RefKindWidget, Source: "status-dropdown", Field: "value"},
		},
	}
	got, err := EmitWire(ds, WireContext{
		Reg:        reg,
		SourceVar:  "countSrc",
		SinkVar:    "countLabel",
		SinkType:   "Label",
		WidgetType: widgetTypes(map[string]string{"status-dropdown": "ComboBox"}),
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	for _, want := range []string{
		"databinding.BindValue(databinding.ValueConfig{",
		"Source: countSrc,",
		"func(v float64) { countLabel.SetText(databinding.FormatScalar(v)) }",
		`status_dropdown.Value()`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted value wire missing %q:\n%s", want, got)
		}
	}
}

func TestEmitWireValueBadge(t *testing.T) {
	reg := catalog.New()
	ds := models.Dataset{
		Name:      "count",
		Op:        ops.ListTickets{},
		Aggregate: &models.Aggregate{Func: models.AggCount},
	}
	got, err := EmitWire(ds, WireContext{
		Reg:       reg,
		SourceVar: "src",
		SinkVar:   "badge",
		SinkType:  "Badge",
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	if !strings.Contains(got, "func(v float64) { badge.SetCount(int(v)) }") {
		t.Errorf("badge sink should convert to int:\n%s", got)
	}
}

func TestEmitWireUnknownWidgetErrors(t *testing.T) {
	reg := catalog.New()
	ds := models.Dataset{
		Name: "x",
		Op:   ops.ListTickets{},
		Filter: map[string]models.Ref{
			"status": models.RefWidget("ghost", "value"),
		},
	}
	_, err := EmitWire(ds, WireContext{Reg: reg, SourceVar: "src", WidgetType: widgetTypes(nil)})
	if err == nil {
		t.Fatal("expected an error for a filter referencing an unknown widget")
	}
}

// A query nested inside a record scope filters on the row that scope is
// showing — a comment list under the bug it belongs to. Both halves go through
// databinding free functions rather than a widget accessor, which is what lets
// the operand name ANY widget, scoped or not.
func TestEmitWire_RecordScopeOperand(t *testing.T) {
	reg := catalog.New()
	ds := models.Dataset{
		Name:   "comments",
		Target: "comments",
		Op:     ops.TableQuery{Field: "ticketComments"},
		Filter: map[string]models.Ref{
			"ticketId": models.RefRecord("detail-card"),
		},
	}
	got, err := EmitWire(ds, WireContext{
		Reg:        reg,
		SourceVar:  "commentsSrc",
		WidgetType: widgetTypes(map[string]string{"detail-card": "Container"}),
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	for _, want := range []string{
		`{Key: "ticketId", Read: func() any { return databinding.RecordIDFor(detail_card) }`,
		`Subscribe: func(notify func()) func() { return databinding.SubscribeRecordChanged(detail_card, notify) }`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// The root scope IS the receiver, so an operand naming it must not look the
// page up inside itself — core.FindByID(bug, "bug") is a self-shadowing
// declaration typed against the page's own struct, which doesn't compile.
func TestEmitWire_RecordScopeOperandOnTheRootIsTheReceiver(t *testing.T) {
	ds := models.Dataset{
		Name:   "comments",
		Target: "comments",
		Op:     ops.TableQuery{Field: "ticketComments"},
		Filter: map[string]models.Ref{"ticketId": models.RefRecord("bug")},
	}
	got, err := EmitWire(ds, WireContext{
		Reg:        catalog.New(),
		SourceVar:  "commentsSrc",
		WidgetType: widgetTypes(map[string]string{"bug": "Container"}),
		RootID:     "bug",
		RecvVar:    "bug",
	})
	if err != nil {
		t.Fatalf("EmitWire: %v", err)
	}
	parseStmts(t, got)
	if !strings.Contains(got, "databinding.RecordIDFor(bug)") {
		t.Errorf("root scope operand should read the receiver:\n%s", got)
	}
}

// A record operand with no scope named is an authoring hole, not a default —
// emitting RecordIDFor() would not compile, so it has to fail here.
func TestEmitWire_RecordScopeOperandNeedsAScope(t *testing.T) {
	ds := models.Dataset{
		Name:   "comments",
		Target: "comments",
		Op:     ops.TableQuery{Field: "ticketComments"},
		Filter: map[string]models.Ref{"ticketId": {Kind: models.RefKindRecord}},
	}
	if _, err := EmitWire(ds, WireContext{Reg: catalog.New(), SourceVar: "src"}); err == nil {
		t.Error("a record clause naming no scope widget should be an emit error")
	}
}

// TestNeedsQualifierSlices: a slice or pointer is judged by its element, so a
// builtin slice stays as written and a local element type qualifies inside the
// brackets (never "inputs.[]int").
func TestNeedsQualifierSlices(t *testing.T) {
	for _, c := range []struct {
		typ  string
		need bool
	}{
		{"[]int", false}, {"[]string", false}, {"*int", false}, {"[]time.Time", false},
		{"time.Time", false}, {"map[string]int", false}, {"func(int)", false},
		{"[]Foo", true}, {"*Foo", true}, {"Foo", true}, {"[]*Foo", true},
	} {
		if got := needsQualifier(c.typ); got != c.need {
			t.Errorf("needsQualifier(%q) = %v, want %v", c.typ, got, c.need)
		}
	}
	for in, want := range map[string]string{
		"Foo": "inputs.Foo", "*Foo": "*inputs.Foo", "[]Foo": "[]inputs.Foo", "[]*Foo": "[]*inputs.Foo",
	} {
		if got := qualifyTypeName(in, "inputs"); got != want {
			t.Errorf("qualifyTypeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCheckboxConditionEmitsCompilableCode: "Visible when apply-discount is
// checked" emits a bindConditions body whose Checkbox subscription takes the
// []int payload unqualified, and the body parses as Go.
func TestCheckboxConditionEmitsCompilableCode(t *testing.T) {
	reg := catalog.New()
	types := map[string]string{"apply-discount": "Checkbox", "discount-code": "TextInput"}
	fc := models.FieldConditions{Target: "discount-code", Field: "Visible", Rows: []glimcat.Conditional{{
		When:  `v2:{"op":"eq","ref":"apply-discount.checked","val":"true"}`,
		Value: "true",
	}}}
	body := EmitBindConditions([]models.FieldConditions{fc}, ConditionContext{
		Reg: reg, RecvVar: "o", RootID: "root", NodeType: widgetTypes(types),
	}, "OrderLines")
	if strings.Contains(body, "inputs.[]") {
		t.Errorf("subscribe callback qualifies the slice itself:\n%s", body)
	}
	if !strings.Contains(body, "SubscribeChanged(func([]int) { notify() })") {
		t.Errorf("no []int Checkbox subscription:\n%s", body)
	}
	if !strings.Contains(body, "wApply_discount.Checked()") {
		t.Errorf("resolver does not read Checked():\n%s", body)
	}
	parseStmts(t, body)
}
