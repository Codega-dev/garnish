package datasetio

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gqlsource"
)

// parseRecordBody confirms the generated bindRecords body is syntactically
// valid Go by splicing it into a method.
func parseRecordBody(t *testing.T, src string) {
	t.Helper()
	file := "package p\nfunc (recv *T) bindRecords() {\n" + src + "\n}\n"
	if _, err := parser.ParseFile(token.NewFileSet(), "bindrecords.go", file, 0); err != nil {
		t.Fatalf("emitted bindRecords is not valid Go: %v\n%s", err, src)
	}
}

func TestEmitBindRecords_MasterDetail(t *testing.T) {
	types := map[string]string{
		"detail-card": "Container",
		"people-tree": "Table",
		"name-field":  "Label",
		"email-field": "Label",
	}
	records := []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "persons"},
		Key:    models.RefWidget("people-tree", "selectedRow"),
		Fields: []models.RecordFieldBinding{
			{Target: "name-field", Column: "name", Field: "Text"},
			{Target: "email-field", Column: "email", Field: "Text"},
		},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	for _, want := range []string{
		"cfg := appsettings.Load()",
		`detail_cardRec := gqlsource.NewRecord(gqlsource.RecordConfig{Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: "persons", Fields: []string{"name", "email"}})`,
		"detail_card.OnUpdate = detail_cardRec.Poll",
		"databinding.BindRecord(databinding.RecordConfig{",
		"Source: detail_cardRec,",
		"return string(people_tree.SelectedRowKey())",
		"people_tree.SubscribeSelectionChanged(",
		`databinding.AsString(gqlsource.RecordValue(row, "name"))`,
		`databinding.AsString(gqlsource.RecordValue(row, "email"))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in emitted body:\n%s", want, got)
		}
	}
}

// TestEmitBindRecords_ActivationTrigger covers the double-click-to-detail
// flow: a record scope keyed off a master tree's activatedRow output emits the
// ActivatedRowKey accessor and the SubscribeActivated subscription, so the
// detail re-fetches when the user opens (double-clicks) a row rather than on
// every selection change. The wiring is fully generic over the catalog output.
func TestEmitBindRecords_ActivationTrigger(t *testing.T) {
	types := map[string]string{
		"detail-card": "Container",
		"people-tree": "Table",
		"name-field":  "Label",
	}
	records := []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "persons"},
		Key:    models.RefWidget("people-tree", "activatedRow"),
		Fields: []models.RecordFieldBinding{{Target: "name-field", Column: "name", Field: "Text"}},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	for _, want := range []string{
		"return string(people_tree.ActivatedRowKey())",
		"people_tree.SubscribeActivated(",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in emitted body:\n%s", want, got)
		}
	}
	// It must NOT fall back to the selection output.
	if strings.Contains(got, "SelectedRowKey") || strings.Contains(got, "SubscribeSelectionChanged") {
		t.Errorf("activation trigger must not emit selection accessors:\n%s", got)
	}
}

func TestEmitBindRecords_ConstantKey(t *testing.T) {
	// A record scope pinned to a fixed id needs no SubscribeKey.
	types := map[string]string{"card": "Container", "lbl": "Label"}
	records := []models.RecordBinding{{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("abc-123"),
		Fields: []models.RecordFieldBinding{{Target: "lbl", Column: "title", Field: "Text"}},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if !strings.Contains(got, `func() string { return "abc-123" }`) {
		t.Errorf("constant key not emitted:\n%s", got)
	}
	if strings.Contains(got, "SubscribeKey:") {
		t.Errorf("constant key should emit no SubscribeKey:\n%s", got)
	}
}

// A record field may bind a RELATIONSHIP path — "assignee.name" rather than the
// raw "assigneeId" uuid — which is how a detail form shows a name instead of a
// key. Two halves have to agree for that to work, and this pins both:
//
//   - the projection carries the dotted path, so the query nests it into a
//     sub-selection (gqlsource.selectionSet) and the server returns a nested
//     object;
//   - the Apply closure reads it with gqlsource.RecordValue, which walks that
//     object. A flat row["assignee.name"] compiles, runs, and quietly sets every
//     joined field to empty — the failure has no error and no log line.
func TestEmitBindRecords_RelationPathFieldReadsThroughRecordValue(t *testing.T) {
	types := map[string]string{
		"detail-card": "Container",
		"owner-name":  "Label",
		"title-field": "Label",
	}
	records := []models.RecordBinding{{
		Target: "detail-card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("t-1"),
		Fields: []models.RecordFieldBinding{
			{Target: "title-field", Column: "title", Field: "Text"},
			{Target: "owner-name", Column: "owner.name", Field: "Text"},
		},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	if strings.Contains(got, `row["owner.name"]`) {
		t.Errorf("relation path read as a flat map key — the joined field will always be empty:\n%s", got)
	}
	for _, want := range []string{
		`Fields: []string{"title", "owner.name"}`,                        // projection nests server-side
		`databinding.AsString(gqlsource.RecordValue(row, "owner.name"))`, // read walks the nested object
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in emitted body:\n%s", want, got)
		}
	}
}

// The read side of the same contract, exercised against a row shaped the way
// the server actually returns one. Guards the assumption the emitted code rests
// on: a nested relationship object, not a flattened "owner.name" key.
func TestRecordValue_ReadsTheNestedShapeTheQueryReturns(t *testing.T) {
	row := map[string]any{
		"id":    "t-1",
		"title": "Dropdown hangs",
		"owner": map[string]any{"name": "Ada", "id": "u-9"},
	}
	if got := gqlsource.RecordValue(row, "owner.name"); got != "Ada" {
		t.Errorf("RecordValue(owner.name) = %v, want Ada", got)
	}
	if got := row["owner.name"]; got != nil {
		t.Errorf("precondition: a flat index should miss the nested value, got %v", got)
	}
}

// A scope with no key yet is a real state, not an error: a reusable detail
// widget whose id arrives from its host, and the halfway point of authoring one
// (pick the table, then the master). It emits the source, the pump, and Apply —
// everything except a Key — so nothing fetches until an id arrives.
//
// Erroring instead skipped the whole binding, so every field went dark over a
// step the user hadn't taken. The comment it left behind was the only sign.
func TestEmitBindRecords_KeylessScopeStillBindsItsFields(t *testing.T) {
	types := map[string]string{
		"bug":         "Container",
		"title-field": "Label",
	}
	records := []models.RecordBinding{{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{{Target: "title-field", Column: "title", Field: "Text"}},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("a keyless scope must still emit: %v", err)
	}
	parseRecordBody(t, got)

	for _, want := range []string{
		"bugRec := gqlsource.NewRecord(",
		"databinding.BindRecord(databinding.RecordConfig{",
		`databinding.AsString(gqlsource.RecordValue(row, "title"))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in emitted body:\n%s", want, got)
		}
	}
	// Anchored on the config field at its own indentation: RecordConfig also
	// carries APIKey, whose name ends in the same three characters.
	if strings.Contains(got, "\n\t\tKey:") {
		t.Errorf("a keyless scope must not emit a Key — it would fetch id \"\":\n%s", got)
	}
	if strings.Contains(got, "SubscribeKey:") {
		t.Errorf("a keyless scope has nothing to subscribe to:\n%s", got)
	}
}

// The setter is what a keyless scope is FOR: the page exposes a method its host
// calls, so a reusable detail widget can be pointed at a row by whoever owns
// the selection. Root scope → SetRecordID (the widget IS the record); any other
// scope → a named setter, so a page with two of them can drive both.
func TestEmitRecordSetters_NamesTheScopeItDrives(t *testing.T) {
	bc := bindContext(map[string]string{
		"bug":         "Container",
		"detail-card": "Container",
	})
	bc.RootID = "bug"
	bc.RecvVar = "bug"

	got := EmitRecordSetters([]models.RecordBinding{
		{Target: "bug", Op: ops.TableQuery{Field: "bugs"}},
		{Target: "detail-card", Op: ops.TableQuery{Field: "tickets"}},
	}, "Bug", bc)

	for _, want := range []string{
		"func (bug *Bug) SetRecordID(id string) {",
		"databinding.SetRecordID(bug, id)",
		"func (bug *Bug) SetDetailCardRecordID(id string) {",
		`databinding.SetRecordID(core.FindByID(bug, "detail-card"), id)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in emitted setters:\n%s", want, got)
		}
	}
	// The root's setter must not look the receiver up inside itself.
	if strings.Contains(got, `SetRecordID(core.FindByID(bug, "bug")`) {
		t.Errorf("root setter went through FindByID:\n%s", got)
	}
}

// The binding has to be reachable after bindRecords returns, or the setter has
// nothing to drive — so it is attached to its scope widget rather than dropped.
func TestEmitBindRecords_AttachesTheBindingToItsScope(t *testing.T) {
	bc := bindContext(map[string]string{"bug": "Container", "title-field": "Label"})
	bc.RootID = "bug"
	bc.RecvVar = "bug"
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{{Target: "title-field", Column: "title", Field: "Text"}},
	}}, bc)
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if !strings.Contains(got, "databinding.AttachRecord(bug, databinding.BindRecord(") {
		t.Errorf("binding is not attached to its scope — the setter can never reach it:\n%s", got)
	}
}

// TestEmitRecordSetters_EmitsThePushTwin: every scope gets a row setter beside
// its id setter. The id form makes the scope fetch; the row form hands it a row
// the caller already holds, which is how a bound container stamps a page of
// cards for one query instead of N+1. Both carry the marker, or a re-save would
// strip one and append the other until the file stopped compiling.
func TestEmitRecordSetters_EmitsThePushTwin(t *testing.T) {
	bc := bindContext(map[string]string{
		"bug":         "Container",
		"detail-card": "Container",
	})
	bc.RootID = "bug"
	bc.RecvVar = "bug"

	got := EmitRecordSetters([]models.RecordBinding{
		{Target: "bug", Op: ops.TableQuery{Field: "bugs"}},
		{Target: "detail-card", Op: ops.TableQuery{Field: "tickets"}},
	}, "Bug", bc)

	for _, want := range []string{
		"func (bug *Bug) SetRecord(row map[string]any) {",
		"databinding.SetRecordRow(bug, row)",
		"func (bug *Bug) SetDetailCardRecord(row map[string]any) {",
		`databinding.SetRecordRow(core.FindByID(bug, "detail-card"), row)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in emitted setters:\n%s", want, got)
		}
	}
	// Two scopes × two setters, each marked, so the re-save strip finds all four.
	if n := strings.Count(got, RecordSetterMarker); n != 4 {
		t.Errorf("marker appears %d times, want 4 (one per emitted setter):\n%s", n, got)
	}
}
