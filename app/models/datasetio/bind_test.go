package datasetio

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// parseBody confirms the generated bindData body is valid Go by splicing it
// into a method.
func parseBody(t *testing.T, src string) {
	t.Helper()
	file := "package p\nfunc (recv *T) bindData() {\n" + src + "\n}\n"
	if _, err := parser.ParseFile(token.NewFileSet(), "bind.go", file, 0); err != nil {
		t.Fatalf("emitted bindData is not valid Go: %v\n%s", err, src)
	}
}

func bindContext(types map[string]string) BindContext {
	return BindContext{
		Reg:      catalog.New(),
		RecvVar:  "p",
		NodeType: func(id string) string { return types[id] },
	}
}

// TestEmitBindData_LockedColumn covers the SQL-view case: a displayed column
// whose field is pinned by a constant filter is marked NoFilter at runtime, so
// its funnel is hidden; a column driven by a user-facing (widget) operand is
// left filterable.
func TestEmitBindData_LockedColumn(t *testing.T) {
	types := map[string]string{"tickets-table": "Table", "status-dropdown": "ComboBox"}
	datasets := []models.Dataset{{
		Name: "ticketsTable", Target: "tickets-table", Op: ops.ListTickets{},
		Columns: []models.ColumnBinding{{Field: "templateId"}, {Field: "title"}, {Field: "status"}},
		Filter: map[string]models.Ref{
			"templateId": {Kind: models.RefKindConstant, Source: "bug"},
			"status":     {Kind: models.RefKindWidget, Source: "status-dropdown", Field: "value"},
		},
		Refresh: models.RefreshManual,
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	// Column 0 (templateId) is constant-locked → funnel suppressed.
	if !strings.Contains(got, "tickets_table.SetColumnNoFilter(0, true)") {
		t.Errorf("locked column 0 should be marked NoFilter:\n%s", got)
	}
	// Column 2 (status) is driven by a widget operand → still filterable.
	if strings.Contains(got, "tickets_table.SetColumnNoFilter(2, true)") {
		t.Errorf("widget-operand column 2 must stay filterable:\n%s", got)
	}
}

// TestEmitBindData_FuncSource: a function-backed container source emits a
// SetSource on the target that calls the chosen page method (p.FieldsSource())
// and stamps each Row's Cells — no gqlsource wiring (a clause-free dataset
// gets no filter wrapper either).
func TestEmitBindData_FuncSource(t *testing.T) {
	types := map[string]string{"fields": "Container"}
	datasets := []models.Dataset{{
		Name:       "fields",
		Target:     "fields",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "fields.SetSource(p.FieldsSource(), func() (core.Widget, func(data.Row)) {") {
		t.Errorf("want SetSource calling the page method p.FieldsSource():\n%s", got)
	}
	if !strings.Contains(got, "row.AddChild(cell)") {
		t.Errorf("func source must stamp each row's cells:\n%s", got)
	}
	if strings.Contains(got, "gqlsource.NewFromDataset") {
		t.Errorf("func source must not build a gqlsource:\n%s", got)
	}
	// A function-source-only page touches neither cfg (no gqlsource /
	// appsettings) nor ctx (nothing watches); declaring them is a "declared
	// and not used" compile error, so the preamble must be omitted entirely.
	if strings.Contains(got, "cfg :=") {
		t.Errorf("func-source-only bindData must not declare an unused cfg:\n%s", got)
	}
	if strings.Contains(got, "ctx :=") {
		t.Errorf("func-source-only bindData must not declare an unused ctx:\n%s", got)
	}
	// The body must not open with a blank line once the preamble is dropped.
	if strings.HasPrefix(got, "\n") {
		t.Errorf("bindData body should not start with a blank line:\n%q", got)
	}
}

// TestEmitBindData_TableSourceDeclaresPreamble: a live table source uses cfg
// (gqlsource) and, being non-manual, watches — so bindData still declares both
// cfg and ctx. Guards the preamble-omission fix against over-trimming.
func TestEmitBindData_TableSourceDeclaresPreamble(t *testing.T) {
	types := map[string]string{"grid": "Tree"}
	datasets := []models.Dataset{{
		Name: "grid", Target: "grid", Op: ops.ListTickets{},
		Columns: []models.ColumnBinding{{Field: "title"}},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "cfg := appsettings.Load()") {
		t.Errorf("table source must declare cfg:\n%s", got)
	}
	if !strings.Contains(got, "ctx, cancel := context.WithCancel(context.Background())") {
		t.Errorf("watched table source must declare a cancellable ctx:\n%s", got)
	}
	if !strings.Contains(got, "p.AddUnmountCancel(cancel)") {
		t.Errorf("the cancel must be registered on the page receiver:\n%s", got)
	}
}

// TestEmitBindData_FuncSourcePackage: a package-level function source emits a
// bare call with no receiver.
func TestEmitBindData_FuncSourcePackage(t *testing.T) {
	types := map[string]string{"list": "Container"}
	datasets := []models.Dataset{{
		Name:       "list",
		Target:     "list",
		SourceFunc: &models.FuncSource{Name: "PackageSource"},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "list.SetSource(PackageSource(), func()") {
		t.Errorf("package func source must emit a bare call:\n%s", got)
	}
}

// TestEmitBindData_FuncSourceFilteredTree: constant filter clauses on a
// function source wrap the Tree's SetSource in inputs.FilterSource — the
// client-side counterpart of a table query's push-down, so the target can't
// tell a filtered source from a smaller one. Dynamic (context/widget)
// operands are skipped; ops map is→RowEq (zero value, omitted),
// contains→RowContains.
func TestEmitBindData_FuncSourceFilteredTree(t *testing.T) {
	types := map[string]string{"grid": "Tree"}
	datasets := []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "VariantMatrixSource"},
		Filter: map[string]models.Ref{
			"Variant": models.RefConstant("primary"),
			"Text":    {Kind: models.RefKindConstant, Source: "sub", Op: models.OpSearch},
			"Skip":    {Kind: models.RefKindContext, Source: "user", Field: "id"},
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	want := `grid.SetSource(inputs.FilterSource(p.VariantMatrixSource(), ` +
		`data.RowClause{Field: "Text", Op: data.RowContains, Value: "sub"}, ` +
		`data.RowClause{Field: "Variant", Value: "primary"}))`
	if !strings.Contains(got, want) {
		t.Errorf("want filtered Tree SetSource:\n%s\ngot:\n%s", want, got)
	}
}

// TestEmitBindData_FuncSourceFilteredContainer: the stamping-container form
// filters at the data level (no Columns() to forward) — the item template
// wraps data.FilterRows(fn, …) unchanged.
func TestEmitBindData_FuncSourceFilteredContainer(t *testing.T) {
	types := map[string]string{"cards": "Container"}
	datasets := []models.Dataset{{
		Name:       "cards",
		Target:     "cards",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
		Filter:     map[string]models.Ref{"State": models.RefConstant("open")},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	want := `cards.SetSource(data.FilterRows(p.FieldsSource(), data.RowClause{Field: "State", Value: "open"}), func() (core.Widget, func(data.Row)) {`
	if !strings.Contains(got, want) {
		t.Errorf("want filtered container SetSource:\n%s\ngot:\n%s", want, got)
	}
}

// TestEmitBindData_FuncSourceTree: a function source targeting a Tree emits a
// one-arg SetSource — the Tree reads the source's Columns() + each Row's Cells
// directly — not the container item-template form.
func TestEmitBindData_FuncSourceTree(t *testing.T) {
	types := map[string]string{"grid": "Tree"}
	datasets := []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "grid.SetSource(p.FieldsSource())") {
		t.Errorf("want one-arg Tree SetSource(p.FieldsSource()):\n%s", got)
	}
	if strings.Contains(got, "func() (core.Widget, func(data.Row))") {
		t.Errorf("a Tree func source must NOT emit the container item template:\n%s", got)
	}
}

// TestEmitBindData_FuncSourceEmptyConstantSkipped: a constant filter clause with
// a blank value is the designer's "clause added, value not yet typed" placeholder
// (addClause seeds RefConstant("")). It must NOT wrap the source — an equals-""
// clause would reject every row (the Variants Fields table blanked because of it).
func TestEmitBindData_FuncSourceEmptyConstantSkipped(t *testing.T) {
	types := map[string]string{"grid": "Tree"}
	datasets := []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
		Filter: map[string]models.Ref{
			"Field": models.RefConstant(""),
			"Show":  models.RefConstant(""),
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if strings.Contains(got, "FilterSource") || strings.Contains(got, "RowClause") {
		t.Errorf("blank-value constant clauses must be skipped, not emitted as a filter:\n%s", got)
	}
	if !strings.Contains(got, "grid.SetSource(p.FieldsSource())") {
		t.Errorf("want unfiltered one-arg Tree SetSource(p.FieldsSource()):\n%s", got)
	}
}

func TestEmitBindData_RowsAndScalar(t *testing.T) {
	types := map[string]string{
		"tickets-table":   "Table",
		"count-label":     "Label",
		"status-dropdown": "ComboBox",
		"groups-table":    "Table",
	}
	datasets := []models.Dataset{
		{
			Name: "ticketsTable", Target: "tickets-table", Op: ops.ListTickets{},
			Columns: []models.ColumnBinding{{Field: "title"}, {Field: "status"}},
			Filter: map[string]models.Ref{
				"status":  {Kind: models.RefKindWidget, Source: "status-dropdown", Field: "value", OnEmpty: models.EmptyDropClause},
				"groupId": {Kind: models.RefKindWidget, Source: "groups-table", Field: "selectedRow", OnEmpty: models.EmptySkipQuery},
			},
			Refresh: models.RefreshOnEvent("ticketsEvents"),
		},
		{
			Name: "countLabel", Target: "count-label", Op: ops.ListTickets{},
			Aggregate: &models.Aggregate{Func: models.AggCount},
			Filter: map[string]models.Ref{
				"status": {Kind: models.RefKindWidget, Source: "status-dropdown", Field: "value"},
			},
		},
	}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		"cfg := appsettings.Load()",
		"ctx, cancel := context.WithCancel(context.Background())",
		"p.AddUnmountCancel(cancel)",
		// widgets resolved once
		`tickets_table, _ := core.FindByID(p, "tickets-table").(*inputs.Tree)`,
		`count_label, _ := core.FindByID(p, "count-label").(*inputs.Label)`,
		`status_dropdown, _ := core.FindByID(p, "status-dropdown").(*inputs.ComboBox)`,
		`groups_table, _ := core.FindByID(p, "groups-table").(*inputs.Tree)`,
		// rows binding — columns zip the live widget columns with Display
		"ticketsTableSrc := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), TicketsTableDataset, gqlsource.FieldsFromColumns(tickets_table.Columns(), TicketsTableDataset.Fields()))",
		"ticketsTableSrc.SetAuthFailFn(authstate.Fail)",
		"tickets_table.SetSource(ticketsTableSrc)",
		"ticketsTableBinding := databinding.Bind(databinding.Config{Source: ticketsTableSrc,",
		"tickets_table.SubscribeReload(ticketsTableBinding.Refresh)",
		"tickets_table.SubscribeUpdate(ticketsTableBinding.Poll)",
		"tickets_table.OnAppear = func() { ticketsTableSrc.Activate() }",
		"go ticketsTableSrc.Watch(ctx)",
		`status_dropdown.Value()`,
		"OnEmpty: databinding.SkipQuery",
		// scalar binding
		`countLabelSrc := gqlsource.NewAggregateSource(gqlsource.AggregateConfig{Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: "ticketsAggregate", Func: gqlsource.AggCount})`,
		"databinding.BindValue(databinding.ValueConfig{Source: countLabelSrc,",
		"func(v float64) { count_label.SetText(databinding.FormatScalar(v)) }",
		"count_label.SubscribeUpdate(countLabelBinding.Poll)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
}

// TestEmitBindData_CreateDeleteInsert covers the write path: a Dataset.Create
// maps form widgets into an OnCreate insert (pattern 2), and an Insertable +
// Deletable target installs a gqlsource.Mutator whose Insert zips the draft
// cells onto Display fields → Create (pattern 1) and whose Delete defers to a
// page OnDeleteRow override, else confirms → delete → reload.
func TestEmitBindData_CreateDeleteInsert(t *testing.T) {
	types := map[string]string{
		"people-tree":  "Tree",
		"people-name":  "TextInput",
		"people-email": "TextInput",
	}
	datasets := []models.Dataset{{
		Name: "peopleTree", Target: "people-tree", Op: ops.TableQuery{Field: "persons"},
		Columns: []models.ColumnBinding{{Field: "name"}, {Field: "email"}},
		Create: &models.CreateSpec{Fields: map[string]models.Ref{
			"name":  models.RefWidget("people-name", "value"),
			"email": models.RefWidget("people-email", "value"),
		}},
	}}
	bc := bindContext(types)
	bc.Deletable = func(id string) bool { return id == "people-tree" }
	bc.Insertable = func(id string) bool { return id == "people-tree" }
	bc.Editable = func(id string) bool { return id == "people-tree" }
	got, err := EmitBindData(datasets, bc)
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		`people_name, _ := core.FindByID(p, "people-name").(*inputs.TextInput)`,
		// pattern 2: form create via OnCreate / Create()
		"people_tree.SubscribeCreate(func() {",
		`input := map[string]any{"email": people_email.Text(), "name": people_name.Text()}`,
		"peopleTreeSrc.Create(context.Background(), input)",
		// pattern 1 + edit: one mutator (delete is handled by tree.OnDelete in Wire())
		"people_treeMutator := gqlsource.Mutator{",
		"people_tree.Mutator = people_treeMutator",
		"Insert: func(cells []string, done func(ok bool)) {",
		"for i, f := range PeopleTreeDataset.Fields() {",
		"peopleTreeSrc.Create(context.Background(), fields)",
		"UpdateByField: func(n *inputs.TreeNode, field, text string) {",
		// The write field comes from a per-Field WriteFields map (so a relation
		// dropdown can commit its FK id rather than the displayed label path).
		`people_treeWriteFields := map[string]string{"name": "name", "email": "email"}`,
		"f := people_treeWriteFields[field]",
		"peopleTreeSrc.Update(context.Background(), id, map[string]any{f: text})",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
}

// TestEmitBindData_ActionAndDropdownCells covers action columns (button factory
// + RowAction handlers) and in-cell dropdowns (enum/relation/transitions), plus
// the auto-installed Update mutator a dropdown-only table needs.
func TestEmitBindData_ActionAndDropdownCells(t *testing.T) {
	types := map[string]string{"bugs-tree": "Tree"}
	datasets := []models.Dataset{{
		Name: "bugs", Target: "bugs-tree", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "severity", Dropdown: "options", FilterSource: &models.ColumnFilterSource{
				Kind: "enum", EnumValues: []string{"low", "high"},
			}},
			{Field: "assignee.name", Dropdown: "options", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "persons", LabelField: "name", FKField: "assigneeId",
			}},
			{Field: "state.name", Dropdown: "transitions", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "stateId",
			}},
			{Field: "", Action: &models.ColumnAction{Label: "Delete"}},
			{Field: "", Action: &models.ColumnAction{Label: "Assign"}},
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types)) // not Editable, but has dropdowns
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		// dropdown cell factory
		"bugs_tree.Designer.CellDropdownFor = func(n *inputs.TreeNode, col int) *inputs.CellDropdown {",
		"bugsTransitions := gqlsource.NewTransitionOptions(",
		`gqlsource.ComboOptions(bugsColumnOptions.For(1))`,                   // enum severity
		`Value: gqlsource.FormatRecordValue(n.Record, "assigneeId")`,         // relation commits FK id
		"opts := gqlsource.AllowedMoves(n.Record, bugsTransitions.For(cur))", // transitions per-row, narrowed by _access
		// The cell shows the current state spelled the way the states in its
		// own dropdown are — raw here would read "fix_proposed" beside a list
		// offering "Fix Proposed".
		`Display: gqlsource.StateLabel(gqlsource.FormatRecordValue(n.Record, "state.name"))`,
		// async pump rebuilds cells as options land
		"bugsTransitions.Drain()",
		"bugs_tree.InvalidateColumnCells(3)",
		"bugsDropReady",
		// action button factory (presentation only — behaviour is a cased
		// RowAction wire emitted into Build(), not into bindData)
		"bugs_tree.Designer.CellFromType = func(n *inputs.TreeNode, col int, typeName string) core.Widget {",
		"bugs_tree.FireRowAction(4, n)",
		"bugs_tree.FireRowAction(5, n)",
		// a dropdown-only (non-Editable) table still gets an Update mutator
		"bugs_treeMutator := gqlsource.Mutator{",
		"UpdateByField: func(n *inputs.TreeNode, field, text string) {",
		`bugs_treeWriteFields := map[string]string{"title": "title", "severity": "severity", `,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
	// The handler moved out of bindData: an action button's behaviour is a
	// cased RowAction wire in Build(). A subscription here would run twice.
	if strings.Contains(got, "SubscribeRowAction") {
		t.Errorf("bindData must not subscribe RowAction:\n%s", got)
	}
}

// TestEmitBindData_NoMutatorWhenPlain confirms a target that is neither
// Insertable nor Deletable gets no mutator block.
func TestEmitBindData_NoMutatorWhenPlain(t *testing.T) {
	types := map[string]string{"people-tree": "Tree"}
	datasets := []models.Dataset{{Name: "peopleTree", Target: "people-tree", Op: ops.TableQuery{Field: "persons"}}}
	got, err := EmitBindData(datasets, bindContext(types)) // Deletable/Insertable nil
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	if strings.Contains(got, ".Mutator =") {
		t.Errorf("plain target should emit no Mutator:\n%s", got)
	}
}

func TestEmitBindData_ManualOmitsWatch(t *testing.T) {
	datasets := []models.Dataset{{
		Name: "ticketsTable", Target: "tickets-table", Op: ops.ListTickets{},
		Refresh: models.RefreshManual,
	}}
	got, err := EmitBindData(datasets, bindContext(map[string]string{"tickets-table": "Table"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if strings.Contains(got, ".Watch(") {
		t.Errorf("RefreshManual should not start a Watch:\n%s", got)
	}
	if strings.Contains(got, "context.WithCancel") || strings.Contains(got, "AddUnmountCancel") {
		t.Errorf("no Watch → no ctx or unmount cancel needed:\n%s", got)
	}
	if !strings.Contains(got, "Manual: true") {
		t.Errorf("RefreshManual should set Manual: true:\n%s", got)
	}
}

func TestEmitBindData_UnknownWidgetErrors(t *testing.T) {
	datasets := []models.Dataset{{Name: "x", Target: "ghost", Op: ops.ListTickets{}}}
	_, err := EmitBindData(datasets, bindContext(map[string]string{}))
	if err == nil {
		t.Fatal("expected an error for a dataset targeting an unknown widget")
	}
}

// A column with a FilterSource gets value-picker wiring: a gqlsource.ColumnOptions
// built from the per-column specs, installed behind the Tree's filter-options
// hook and warmed in the background. Plain columns get no spec.
func TestEmitBindData_ColumnFilterOptions(t *testing.T) {
	types := map[string]string{"users-table": "Table"}
	datasets := []models.Dataset{{
		Name: "usersTable", Target: "users-table", Op: ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{
			{Field: "name"}, // plain → free text, no spec
			{Field: "kind", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"human", "plugin"}}},
			{Field: "groupRole.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "groupRoles", LabelField: "name", FKField: "groupRoleId"}},
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		"usersTableColumnOptions := gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{",
		`1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsEnum, EnumValues: []string{"human", "plugin"}}`,
		// The relation filters by label among the roles users reference, and the
		// source lowers each picked label to the ids carrying it.
		`2: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsRelation, Table: "groupRoles", Field: "name", FKTable: "users", FKField: "groupRoleId"}`,
		"usersTableSrc.SetRelationLabels(usersTableColumnOptions)",
		"users_table.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {",
		"opts := usersTableColumnOptions.FilterOptions(col)",
		"out[i] = inputs.ComboOption{Value: o.Value, Label: o.Label}",
		"go usersTableColumnOptions.PrefetchWhen(context.Background(), usersTableSrc.Activated())",
		// Plain column → capped distinct-values lookup.
		`0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "users", Field: "name"}`,
		// Over-cap columns fall back to free text.
		"usersTableColumnOptions.Overflow(col)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
	// The funnels need no binding clauses: the Tree hands its rules to the
	// gqlsource, which ANDs them with the authored Filter (here: none).
	for _, absent := range []string{
		`Key: "name"`,
		`Key: "kind"`,
		`Key: "groupRoleId"`,
	} {
		if strings.Contains(got, absent) {
			t.Errorf("a funnel must not become a binding clause, found %q:\n%s", absent, got)
		}
	}
}

// Plain scalar columns get a capped distinct-values lookup (the smart funnel:
// low cardinality lists, high cardinality overflows to free text).
func TestEmitBindData_PlainColumnsDistinct(t *testing.T) {
	types := map[string]string{"users-table": "Table"}
	datasets := []models.Dataset{{
		Name: "usersTable", Target: "users-table", Op: ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{{Field: "name"}, {Field: "email"}},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		`0: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "users", Field: "name"}`,
		`1: gqlsource.ColumnOptionSpec{Kind: gqlsource.OptionsDistinct, Table: "users", Field: "email"}`,
		"usersTableColumnOptions.Overflow(col)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plain-column distinct missing %q:\n%s", want, got)
		}
	}
	// The funnels reach the source through the Tree, not binding clauses.
	for _, absent := range []string{`Key: "name"`, `Key: "email"`} {
		if strings.Contains(got, absent) {
			t.Errorf("a funnel must not become a binding clause, found %q:\n%s", absent, got)
		}
	}
}

// Distinct lookups skip "id" (unique per row) and relationship paths (a ".",
// which can't be grouped on directly). A dataset of only those emits no options.
func TestEmitBindData_DistinctSkipsIdAndPaths(t *testing.T) {
	types := map[string]string{"users-table": "Table"}
	datasets := []models.Dataset{{
		Name: "usersTable", Target: "users-table", Op: ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{{Field: "id"}, {Field: "groupRole.name"}},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	if strings.Contains(got, "NewColumnOptions") {
		t.Errorf("id + relationship-path columns should emit no options:\n%s", got)
	}
}

// TestEmitMutatorWritesByField: the emitted Mutator commits by the column's
// Field, not its index, so permuting the tree's columns after the binding was
// generated still writes each edited column's own field. The write map is keyed
// by Field (relation dropdowns map to their FK), and the index-keyed Update only
// translates a column with no Field of its own through the dataset's order.
func TestEmitMutatorWritesByField(t *testing.T) {
	got, err := EmitBindData(relationDropdownDataset(), bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		"UpdateByField: func(n *inputs.TreeNode, field, text string) {",
		`bugs_treeWriteFields := map[string]string{"title": "title", "assignee.name": "assigneeId"}`,
		"f := bugs_treeWriteFields[field]",
		"bugs_treeMutator.UpdateField(n, fs[col], text)",
		"bugs_tree.Mutator = bugs_treeMutator",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
	// No lookup indexes the write map by position.
	if strings.Contains(got, "WriteFields[col]") {
		t.Errorf("write fields are still indexed by column:\n%s", got)
	}
	// A column with no Field has no entry and never writes.
	ds := relationDropdownDataset()
	ds[0].Columns = append(ds[0].Columns, models.ColumnBinding{})
	got2, err := EmitBindData(ds, bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got2, `bugs_treeWriteFields := map[string]string{"title": "title", "assignee.name": "assigneeId"}`) {
		t.Errorf("a Field-less column gained a write entry:\n%s", got2)
	}
}
