package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// TestRoundTrip_DatasetsRowsAndScalar emits a document carrying both a rows
// Dataset and a scalar (Aggregate) Dataset, then re-reads it: the dataset
// vars must survive as package-level declarations and parse back identically.
func TestRoundTrip_DatasetsRowsAndScalar(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets-table"})
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "count-label"})
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "groups-table"})
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "status-dropdown"})
	doc.Datasets = []models.Dataset{
		{
			Name:   "tickets",
			Target: "tickets-table",
			Op:     ops.ListTickets{},
			Filter: map[string]models.Ref{
				"archived": models.RefConstant("false"),
				"groupId":  {Kind: models.RefKindWidget, Source: "groups-table", Field: "selectedRow", OnEmpty: models.EmptySkipQuery},
			},
			OrderBy: []models.OrderClause{{Field: "createdAt", Dir: models.Desc}},
			Refresh: models.RefreshOnEvent("ticketsEvents"),
		},
		{
			Name:      "ticketCount",
			Target:    "count-label",
			Op:        ops.ListTickets{},
			Aggregate: &models.Aggregate{Func: models.AggCount},
			Filter: map[string]models.Ref{
				"status": models.RefWidget("status-dropdown", "value"),
			},
		},
	}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var BoardTicketsDataset = models.Dataset{",
		"var BoardTicketCountDataset = models.Dataset{",
		`ops.TableQuery{Field: "tickets"}`, // list-query Ops normalize to the canonical TableQuery on emit
		"&models.Aggregate{Func: models.AggCount}",
		`"example.com/garnish/app/models"`,
		`"example.com/garnish/app/ops"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Datasets) != 2 {
		t.Fatalf("expected 2 datasets, got %d", len(parsed.Datasets))
	}
	byName := map[string]models.Dataset{}
	for _, ds := range parsed.Datasets {
		byName[ds.Name] = ds
	}
	rows := byName["tickets"]
	if rows.Op == nil || rows.Op.(interface{ QueryField() string }).QueryField() != "tickets" {
		t.Errorf("rows Op did not round-trip: %+v", rows.Op)
	}
	if rows.Filter["groupId"].OnEmpty != models.EmptySkipQuery {
		t.Errorf("rows groupId OnEmpty = %v, want SkipQuery", rows.Filter["groupId"].OnEmpty)
	}
	if len(rows.OrderBy) != 1 || rows.OrderBy[0].Dir != models.Desc {
		t.Errorf("rows OrderBy did not round-trip: %+v", rows.OrderBy)
	}
	if rows.Refresh.EventName() != "ticketsEvents" {
		t.Errorf("rows Refresh = %+v, want OnEvent(ticketsEvents)", rows.Refresh)
	}
	scalar := byName["ticketCount"]
	if scalar.Aggregate == nil || scalar.Aggregate.Func != models.AggCount {
		t.Errorf("scalar Aggregate did not round-trip: %+v", scalar.Aggregate)
	}
	if scalar.Filter["status"].Kind != models.RefKindWidget {
		t.Errorf("scalar status ref did not round-trip: %+v", scalar.Filter["status"])
	}
}

// TestRoundTrip_BindDataMethodAndCall confirms gowrite emits the bindData
// method + a Build() call to it, goread ignores both (the widget tree is
// unaffected), and a re-save doesn't duplicate them.
func TestRoundTrip_BindDataMethodAndCall(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets-table"})
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "status-dropdown"})
	doc.Datasets = []models.Dataset{{
		Name: "ticketsTable", Target: "tickets-table", Op: ops.ListTickets{},
		Columns: []models.ColumnBinding{{Field: "title"}, {Field: "status"}},
		Filter: map[string]models.Ref{
			"status": {Kind: models.RefKindWidget, Source: "status-dropdown", Field: "value"},
		},
		Refresh: models.RefreshOnEvent("ticketsEvents"),
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"func (board *Board) bindData() {",         // generated method
		"board.bindData()",                         // Build's last data line
		"tickets_table.SetSource(ticketsTableSrc)", // wiring
		"databinding.Bind(databinding.Config{",
		`"example.com/garnish/app/databinding"`, // imports present
		`"example.com/garnish/app/server/gqlsource"`,
		`"example.com/garnish/app/appsettings"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	// goread ignores the bindData method + call: the widget tree is just the
	// two children, and the dataset round-trips.
	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n%s", err, got)
	}
	if len(parsed.Root.Children) != 2 {
		t.Errorf("widget tree should have 2 children (bindData call ignored), got %d", len(parsed.Root.Children))
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("expected 1 dataset, got %d", len(parsed.Datasets))
	}

	// Re-emit from the parsed doc (splice path on the same file) — must not
	// duplicate the method or the call.
	src2, err := splice("board.glimmer.go", src, parsed, catalog.New(), "pages", "Board")
	if err != nil {
		t.Fatalf("splice: %v", err)
	}
	got2 := string(src2)
	if n := strings.Count(got2, "func (board *Board) bindData()"); n != 1 {
		t.Errorf("bindData method count after re-splice = %d, want 1:\n%s", n, got2)
	}
	if n := strings.Count(got2, "board.bindData()"); n != 1 {
		t.Errorf("bindData() call count after re-splice = %d, want 1", n)
	}
	if n := strings.Count(got2, "var BoardTicketsTableDataset"); n != 1 {
		t.Errorf("dataset var count after re-splice = %d, want 1", n)
	}
}

// TestRoundTrip_InvalidTargetDropped confirms a rows dataset whose Target is
// not a Tree/Table/List (e.g. a TextInput mis-bound in the data tab) is
// filtered out — no var, no binding, no Build call — so the output compiles.
func TestRoundTrip_InvalidTargetDropped(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "ok-table"})
	doc.AddChild("root", models.NodeJSON{Type: "TextInput", ID: "bad-input"})
	doc.Datasets = []models.Dataset{
		{Name: "okTable", Target: "ok-table", Op: ops.ListTickets{}},
		{Name: "badInput", Target: "bad-input", Op: ops.ListTickets{}}, // TextInput — not a rows sink
	}
	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "var BoardOkTableDataset") || !strings.Contains(got, "ok_table.SetSource") {
		t.Errorf("valid Table dataset should be emitted:\n%s", got)
	}
	if strings.Contains(got, "BadInputDataset") || strings.Contains(got, "bad_input.SetSource") {
		t.Errorf("invalid TextInput-target dataset must be dropped:\n%s", got)
	}
}

// TestRoundTrip_NoDatasetsUnchanged confirms a dataset-free document emits no
// models/ops imports and no var block (byte-for-byte parity with prior output).
func TestRoundTrip_NoDatasetsUnchanged(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "b"})
	src, err := EmitFile(catalog.New(), doc, "pages", "Plain")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if strings.Contains(got, "models.Dataset") {
		t.Errorf("dataset-free doc should not emit a dataset var:\n%s", got)
	}
	if strings.Contains(got, "app/ops") {
		t.Errorf("dataset-free doc should not import ops:\n%s", got)
	}
}
