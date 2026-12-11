package datasetio

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// wrap embeds an emitted Dataset var in a minimal parseable Go file.
func wrap(varSrc string) []byte {
	return []byte("package pages\n\nimport (\n\t\"example.com/garnish/app/models\"\n\t\"example.com/garnish/app/ops\"\n)\n\n" + varSrc)
}

// roundTrip emits ds, parses it back, and returns the single recovered Dataset.
func roundTrip(t *testing.T, ds models.Dataset) models.Dataset {
	t.Helper()
	src := wrap(Emit(ds))
	got, err := Parse("dataset.go", src)
	if err != nil {
		t.Fatalf("Parse: %v\nsource:\n%s", err, src)
	}
	if len(got) != 1 {
		t.Fatalf("got %d datasets, want 1\nsource:\n%s", len(got), src)
	}
	return got[0]
}

// TestDataset_FilterOpSearchRoundTrips: the wizard's "contains" op
// (models.OpSearch) must survive save → reopen. Both emitFilterOp and
// decodeFilterOp once dropped it to the OpEq default, silently turning a
// contains clause into an equals on the next save.
func TestDataset_FilterOpSearchRoundTrips(t *testing.T) {
	ds := models.Dataset{Name: "t", Filter: map[string]models.Ref{
		"title": {Kind: models.RefKindConstant, Source: "abc", Op: models.OpSearch},
	}}
	got := roundTrip(t, ds)
	if got.Filter["title"].Op != models.OpSearch {
		t.Fatalf("OpSearch degraded to %q on round-trip", got.Filter["title"].Op)
	}
}

// assertDatasetEqual compares the round-trippable fields. Op is compared by
// QueryField (the registry identity); Aggregate by value.
func assertDatasetEqual(t *testing.T, got, want models.Dataset) {
	t.Helper()
	if got.Name != want.Name {
		t.Errorf("Name = %q, want %q", got.Name, want.Name)
	}
	if queryField(got.Op) != queryField(want.Op) {
		t.Errorf("Op QueryField = %q, want %q", queryField(got.Op), queryField(want.Op))
	}
	if !reflect.DeepEqual(got.Filter, want.Filter) {
		t.Errorf("Filter = %#v, want %#v", got.Filter, want.Filter)
	}
	if !reflect.DeepEqual(got.OrderBy, want.OrderBy) {
		t.Errorf("OrderBy = %#v, want %#v", got.OrderBy, want.OrderBy)
	}
	if !reflect.DeepEqual(got.Columns, want.Columns) {
		t.Errorf("Columns = %#v, want %#v", got.Columns, want.Columns)
	}
	if got.Refresh != want.Refresh {
		t.Errorf("Refresh = %#v, want %#v", got.Refresh, want.Refresh)
	}
	if !reflect.DeepEqual(got.Aggregate, want.Aggregate) {
		t.Errorf("Aggregate = %#v, want %#v", got.Aggregate, want.Aggregate)
	}
}

func queryField(op interface{}) string {
	if lq, ok := op.(interface{ QueryField() string }); ok {
		return lq.QueryField()
	}
	return ""
}

func TestRoundTripRowsDataset(t *testing.T) {
	ds := models.Dataset{
		Name: "tickets",
		Op:   ops.ListTickets{},
		Filter: map[string]models.Ref{
			"archived": models.RefConstant("false"),
			"status":   models.RefWidget("status-dropdown", "value"),
			"groupId":  {Kind: models.RefKindWidget, Source: "groups-table", Field: "selectedRow", OnEmpty: models.EmptySkipQuery},
		},
		OrderBy: []models.OrderClause{
			{Field: "createdAt", Dir: models.Desc},
			{Field: "title", Dir: models.Asc},
		},
		Columns: []models.ColumnBinding{{Field: "title"}, {Field: "status"}, {Field: "createdAt"}},
		Refresh: models.RefreshOnEvent("ticketsEvents"),
	}
	assertDatasetEqual(t, roundTrip(t, ds), ds)
}

// A column's FilterSource (enum or relation value-picker) survives the round
// trip, and plain columns stay nil.
func TestRoundTripColumnFilterSource(t *testing.T) {
	ds := models.Dataset{
		Name: "users",
		Op:   ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{
			{Field: "name"}, // plain → free text, FilterSource nil
			{Field: "kind", FilterSource: &models.ColumnFilterSource{
				Kind: "enum", EnumValues: []string{"human", "plugin"},
			}},
			{Field: "groupRole.name", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "groupRoles", LabelField: "name", FKField: "groupRoleId",
			}},
		},
	}
	got := roundTrip(t, ds)
	assertDatasetEqual(t, got, ds)
	if got.Columns[0].FilterSource != nil {
		t.Errorf("plain column should keep a nil FilterSource, got %#v", got.Columns[0].FilterSource)
	}
}

// An action column (unbound Button + handler) and in-cell dropdown columns
// survive save → reopen, and a plain column keeps its zero Action/Dropdown.
func TestRoundTripColumnActionAndDropdown(t *testing.T) {
	ds := models.Dataset{
		Name: "bugs",
		Op:   ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"}, // plain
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
			{Field: "", Action: &models.ColumnAction{Label: "Open", Icon: "open_in_new"}},
		},
	}
	got := roundTrip(t, ds)
	assertDatasetEqual(t, got, ds)
	if got.Columns[0].Action != nil || got.Columns[0].Dropdown != "" {
		t.Errorf("plain column gained Action/Dropdown: %#v", got.Columns[0])
	}
}

func TestRoundTripCreate(t *testing.T) {
	ds := models.Dataset{
		Name: "peopleTree",
		Op:   ops.ListTickets{},
		Create: &models.CreateSpec{Fields: map[string]models.Ref{
			"name":  models.RefWidget("people-name", "value"),
			"email": models.RefWidget("people-email", "value"),
			"role":  models.RefConstant("member"),
		}},
	}
	got := roundTrip(t, ds)
	if got.Create == nil {
		t.Fatalf("Create lost in round-trip")
	}
	if !reflect.DeepEqual(got.Create.Fields, ds.Create.Fields) {
		t.Errorf("Create.Fields = %#v, want %#v", got.Create.Fields, ds.Create.Fields)
	}
}

func TestRoundTripOperator(t *testing.T) {
	ds := models.Dataset{
		Name: "people",
		Op:   ops.TableQuery{Field: "persons"},
		Filter: map[string]models.Ref{
			"name":  {Kind: models.RefKindConstant, Source: "Ada"}, // default _eq
			"email": {Kind: models.RefKindConstant, Source: "%@x.com", Op: models.OpILike},
		},
	}
	got := roundTrip(t, ds)
	assertDatasetEqual(t, got, ds)
	if got.Filter["name"].Operator() != "_eq" {
		t.Errorf("name op = %q, want _eq (default)", got.Filter["name"].Operator())
	}
	if got.Filter["email"].Op != models.OpILike {
		t.Errorf("email op = %q, want _ilike", got.Filter["email"].Op)
	}
}

func TestRoundTripScalarDataset(t *testing.T) {
	ds := models.Dataset{
		Name: "ticketCount",
		Op:   ops.ListTickets{},
		Filter: map[string]models.Ref{
			"status": models.RefWidget("status-dropdown", "value"),
		},
		Aggregate: &models.Aggregate{Func: models.AggCount},
		Refresh:   models.RefreshOnEvent("ticketsEvents"),
	}
	assertDatasetEqual(t, roundTrip(t, ds), ds)
}

func TestRoundTripSumAggregate(t *testing.T) {
	ds := models.Dataset{
		Name:      "openTotal",
		Op:        ops.ListTickets{},
		Aggregate: &models.Aggregate{Func: models.AggSum, Column: "amount"},
	}
	got := roundTrip(t, ds)
	assertDatasetEqual(t, got, ds)
	if got.Refresh != models.RefreshOnMount {
		t.Errorf("default Refresh = %#v, want RefreshOnMount", got.Refresh)
	}
}

// TestRoundTripFuncSource: a function-backed source (a method on the page type)
// survives emit → parse, carries no Op, and keeps its receiver + name.
func TestRoundTripFuncSource(t *testing.T) {
	ds := models.Dataset{
		Name:       "cards",
		Target:     "cards",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
	}
	got := roundTrip(t, ds)
	if got.SourceFunc == nil {
		t.Fatalf("SourceFunc dropped on round-trip: %+v", got)
	}
	if got.SourceFunc.Recv != "Variants" || got.SourceFunc.Name != "FieldsSource" {
		t.Fatalf("SourceFunc = %+v, want {Variants FieldsSource}", *got.SourceFunc)
	}
	if got.Op != nil {
		t.Errorf("a function source must not carry an Op, got %v", got.Op)
	}
}

// TestRoundTripFuncSourcePackage: a package-level function source (empty Recv)
// round-trips too.
func TestRoundTripFuncSourcePackage(t *testing.T) {
	ds := models.Dataset{
		Name:       "list",
		Target:     "list",
		SourceFunc: &models.FuncSource{Name: "PackageSource"},
	}
	got := roundTrip(t, ds)
	if got.SourceFunc == nil || got.SourceFunc.Recv != "" || got.SourceFunc.Name != "PackageSource" {
		t.Fatalf("package SourceFunc round-trip = %+v", got.SourceFunc)
	}
}

func TestEmitMatchesReferencePattern(t *testing.T) {
	// The emitted var should resemble the hand-written PeopleDataset in
	// pages/people.go (helper-form constant/widget refs, ops.<Op>{} Op).
	ds := models.Dataset{
		Name:    "people",
		Op:      ops.TableQuery{Field: "persons"},
		Refresh: models.RefreshOnEvent("personsEvents"),
	}
	src := Emit(ds)
	for _, want := range []string{
		"var PeopleDataset = models.Dataset{",
		`Name: "people"`,
		`Op:   ops.TableQuery{Field: "persons"}`,
		`Refresh: models.RefreshOnEvent("personsEvents")`,
	} {
		if !contains(src, want) {
			t.Errorf("emitted var missing %q:\n%s", want, src)
		}
	}
}

func TestParseMultipleDatasets(t *testing.T) {
	a := models.Dataset{Name: "a", Op: ops.TableQuery{Field: "persons"}}
	b := models.Dataset{Name: "b", Op: ops.TableQuery{Field: "groups"}}
	src := wrap(Emit(a) + "\n" + Emit(b))
	got, err := Parse("d.go", src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d datasets, want 2", len(got))
	}
	if got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("names = %q,%q, want a,b", got[0].Name, got[1].Name)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
