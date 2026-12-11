package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

func seedTestFuncs(t *testing.T) {
	t.Helper()
	resetFuncs()
	t.Cleanup(resetFuncs)
	RegisterFunc(FuncDef{
		Name: "greet", Args: []string{"string"}, Returns: "string",
		GoName: "greet",
	})
	RegisterFunc(FuncDef{
		Name: "cardTitle", Args: []string{"string", "string", "bool"}, Returns: "string",
		GoName: "cardTitle", Recv: "page",
	})
}

// Registration is explicit and first-write-wins; invalid definitions never
// take down the designer from an init function.
func TestRegisterFunc_Validation(t *testing.T) {
	seedTestFuncs(t)
	if LookupFunc("greet") == nil {
		t.Fatal("registered func not found")
	}
	if LookupFunc("missing") != nil {
		t.Fatal("unknown func resolved")
	}
	RegisterFunc(FuncDef{Name: "greet", Args: []string{"int"}, Returns: "int", GoName: "other"})
	if got := LookupFunc("greet"); got.GoName != "greet" {
		t.Errorf("duplicate registration overwrote, GoName = %q", got.GoName)
	}
	before := len(MatchingFuncs("string"))
	for _, bad := range []FuncDef{
		{Args: []string{"string"}, Returns: "string", GoName: "x"},
		{Name: "bad", Args: []string{"chan int"}, Returns: "string", GoName: "x"},
		{Name: "bad2", Args: []string{"string"}, GoName: "x"},
	} {
		RegisterFunc(bad)
	}
	if got := len(MatchingFuncs("string")); got != before {
		t.Errorf("invalid registrations landed: %d string funcs, want %d", got, before)
	}
}

// MatchingFuncs is the dialog offering: producible type in, name-ordered
// candidates out. New registrations appear with no dialog code.
func TestMatchingFuncs_ByReturnType(t *testing.T) {
	seedTestFuncs(t)
	got := MatchingFuncs("string")
	if len(got) != 2 || got[0].Name != "cardTitle" || got[1].Name != "greet" {
		t.Errorf("string funcs = %v, want [cardTitle greet]", got)
	}
	if len(MatchingFuncs("float64")) != 0 {
		t.Error("float64 funcs should be empty")
	}
}

func TestValidateFuncCall(t *testing.T) {
	seedTestFuncs(t)
	if err := ValidateFuncCall("string", nil); err != nil {
		t.Errorf("nil call should validate, got %v", err)
	}
	for _, tc := range []struct {
		name  string
		input string
		call  *models.FuncCall
	}{
		{"unknown", "string", &models.FuncCall{Func: "nope", Args: []string{"a"}}},
		{"argc", "string", &models.FuncCall{Func: "greet", Args: []string{"a", "b"}}},
		{"empty arg", "string", &models.FuncCall{Func: "greet", Args: []string{""}}},
		{"returns", "int", &models.FuncCall{Func: "greet", Args: []string{"a"}}},
	} {
		if err := ValidateFuncCall(tc.input, tc.call); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
	if err := ValidateFuncCall("string",
		&models.FuncCall{Func: "cardTitle", Args: []string{"n", "v", "c"}}); err != nil {
		t.Errorf("valid call rejected: %v", err)
	}
}

func TestEmitFuncCall_Receivers(t *testing.T) {
	seedTestFuncs(t)
	page := LookupFunc("cardTitle")
	got, err := emitFuncCall(page, "p", "row", []string{"name", "version", "connected"})
	if err != nil {
		t.Fatalf("emitFuncCall: %v", err)
	}
	want := `p.cardTitle(databinding.AsString(gqlsource.RecordValue(row, "name")), databinding.AsString(gqlsource.RecordValue(row, "version")), databinding.AsBool(gqlsource.RecordValue(row, "connected")))`
	if got != want {
		t.Errorf("page call = %s, want %s", got, want)
	}
	pkg := LookupFunc("greet")
	got, err = emitFuncCall(pkg, "p", "r.Record", []string{"name"})
	if err != nil {
		t.Fatalf("emitFuncCall: %v", err)
	}
	if want := `greet(databinding.AsString(gqlsource.RecordValue(r.Record, "name")))`; got != want {
		t.Errorf("package call = %s, want %s", got, want)
	}
}

// A record field with Func feeds the input from the registry function, and
// the args (not an empty Column) join the projection.
func TestEmitBindRecords_FuncField(t *testing.T) {
	seedTestFuncs(t)
	types := map[string]string{"detail-card": "Container", "title-field": "Label"}
	records := []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "plugins"},
		Key:    models.RefConstant("x"),
		Fields: []models.RecordFieldBinding{
			{Target: "title-field", Field: "Text", Func: &models.FuncCall{Func: "cardTitle", Args: []string{"name", "version", "connected"}}},
		},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	want := `databinding.SetWidgetField(title_field, "Label", "Text", p.cardTitle(databinding.AsString(gqlsource.RecordValue(row, "name")), databinding.AsString(gqlsource.RecordValue(row, "version")), databinding.AsBool(gqlsource.RecordValue(row, "connected"))))`
	if !strings.Contains(got, want) {
		t.Errorf("missing func property setter:\n%s", got)
	}
	for _, col := range []string{`"name"`, `"version"`, `"connected"`} {
		if !strings.Contains(got, col) {
			t.Errorf("projection missing arg %s:\n%s", col, got)
		}
	}
}

// Func and Column are mutually exclusive on a record field.
func TestEmitBindRecords_FuncWithColumnErrors(t *testing.T) {
	seedTestFuncs(t)
	types := map[string]string{"detail-card": "Container", "title-field": "Label"}
	records := []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "plugins"},
		Key:    models.RefConstant("x"),
		Fields: []models.RecordFieldBinding{
			{Target: "title-field", Column: "name", Field: "Text", Func: &models.FuncCall{Func: "greet", Args: []string{"name"}}},
		},
	}}
	if _, err := EmitBindRecords(records, bindContext(types)); err == nil {
		t.Error("Func+Column should be an emit error")
	}
}

func containerContextWithTemplate(types map[string]string) BindContext {
	bc := bindContext(types)
	bc.EmitItemTemplate = func(ds models.Dataset) (string, string, error) {
		return "\tacc := title\n", "acc", nil
	}
	return bc
}

// An item binding with Func feeds the template input from the registry
// function — the rows-mode mirror of the record path.
func TestEmitBindData_ContainerFuncField(t *testing.T) {
	seedTestFuncs(t)
	types := map[string]string{"cards": "Container", "title": "Label"}
	datasets := []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "pluginRegistrations"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "title", Field: "Text", Func: &models.FuncCall{Func: "greet", Args: []string{"name"}}},
		},
	}}
	got, err := EmitBindData(datasets, containerContextWithTemplate(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if want := `databinding.SetWidgetField(title, "Label", "Text", greet(databinding.AsString(gqlsource.RecordValue(r.Record, "name"))))`; !strings.Contains(got, want) {
		t.Errorf("missing item func property setter:\n%s", got)
	}
	if want := `gqlsource.FieldsFromNames(CardsDataset.ItemFields())`; !strings.Contains(got, want) {
		t.Errorf("container should project ItemFields:\n%s", got)
	}
}

// A tree func column renders through the shared cell factory as a computed
// label — no pre-populated text cell, no action-button behaviour.
func TestEmitBindData_TreeFuncColumn(t *testing.T) {
	seedTestFuncs(t)
	types := map[string]string{"grid": "Tree"}
	datasets := []models.Dataset{{
		Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "pluginRegistrations"},
		Columns: []models.ColumnBinding{
			{Field: "name"},
			{Func: &models.FuncCall{Func: "greet", Args: []string{"name"}}},
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if want := `case 1:`; !strings.Contains(got, want) {
		t.Errorf("factory missing func column case:\n%s", got)
	}
	if want := `return inputs.NewLabel(grid.ID()+"-func1-"+string(grid.RowKeyOf(n)), greet(databinding.AsString(gqlsource.RecordValue(n.Record, "name"))))`; !strings.Contains(got, want) {
		t.Errorf("missing computed label:\n%s", got)
	}
}

// Func columns reject every other cell behaviour on the same column.
func TestEmitBindData_TreeFuncColumnConflicts(t *testing.T) {
	seedTestFuncs(t)
	types := map[string]string{"grid": "Tree"}
	for _, col := range []models.ColumnBinding{
		{Field: "name", Func: &models.FuncCall{Func: "greet", Args: []string{"name"}}},
		{Func: &models.FuncCall{Func: "missing", Args: []string{"name"}}},
		{Func: &models.FuncCall{Func: "greet", Args: []string{"name"}}, Action: &models.ColumnAction{Label: "X"}},
	} {
		datasets := []models.Dataset{{
			Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "t"},
			Columns: []models.ColumnBinding{{Field: "id"}, col},
		}}
		if _, err := EmitBindData(datasets, bindContext(types)); err == nil {
			t.Errorf("conflicting func column %+v should be an emit error", col)
		}
	}
}

// ItemFields carries func args so the rows query selects what the function
// reads — the projection twin of the record path.
func TestItemFields_IncludesFuncArgs(t *testing.T) {
	ds := models.Dataset{ItemBindings: []models.RecordFieldBinding{
		{Target: "a", Column: "name"},
		{Target: "b", Func: &models.FuncCall{Func: "f", Args: []string{"x", "y"}}},
		{Target: "c", Func: &models.FuncCall{Func: "g", Args: []string{"y", "z"}}},
	}}
	got := ds.ItemFields()
	want := []string{"name", "x", "y", "z"}
	if len(got) != len(want) {
		t.Fatalf("ItemFields = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ItemFields = %q, want %q", got, want)
		}
	}
}
