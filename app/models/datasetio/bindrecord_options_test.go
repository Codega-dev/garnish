package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// fkBinding is a detail scope with one plain field and one bound to a foreign
// key whose options come from the related table.
func fkBinding() models.RecordBinding {
	return models.RecordBinding{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{
			{Target: "title", Column: "title", Field: "Text"},
			{Target: "assignee", Column: "assigneeId", Options: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name",
				LabelFallback: "email", FKField: "assigneeId",
			}},
		},
	}
}

// A field bound to a foreign key emits the fetch that turns its id into a name.
// Without it the control holds a uuid and an empty option list, and renders as
// nothing selected — which reads as a broken control, not an unbound one.
func TestEmitBindRecords_ForeignKeyFieldLoadsItsOptions(t *testing.T) {
	types := map[string]string{"bug": "Container", "title": "Label", "assignee": "ComboBox"}
	got, err := EmitBindRecords([]models.RecordBinding{fkBinding()}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	for _, want := range []string{
		`bugRec.LoadOptions(gqlsource.ValueQuery{Table: "users", LabelField: "name", Fallback: "email"}`,
		"assignee.SetOptionPairs(gqlsource.ComboOptions(o))",
		// The value side is unchanged: the field still commits the id.
		`assignee.SetValue(databinding.AsString(gqlsource.RecordValue(row, "assigneeId")))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// The plain field gets no fetch.
	if strings.Count(got, "LoadOptions(") != 1 {
		t.Errorf("%d LoadOptions calls, want 1 (only the foreign key needs one):\n%s",
			strings.Count(got, "LoadOptions("), got)
	}
}

// The load rides on the record source, whose Poll the scope container already
// pumps. A second async producer with its own delivery would need a second
// pump, and the generated Build wires exactly one.
func TestEmitBindRecords_OptionsLoadThroughTheScopesOwnPump(t *testing.T) {
	types := map[string]string{"bug": "Container", "title": "Label", "assignee": "ComboBox"}
	got, err := EmitBindRecords([]models.RecordBinding{fkBinding()}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	if !strings.Contains(got, "bug.OnUpdate = bugRec.Poll") {
		t.Errorf("the scope does not pump its source:\n%s", got)
	}
	// The fetch is issued before the binding is installed, so the list is on its
	// way by the time the first row lands.
	loadAt := strings.Index(got, "LoadOptions(")
	bindAt := strings.Index(got, "databinding.BindRecord(")
	if loadAt < 0 || bindAt < 0 || loadAt > bindAt {
		t.Errorf("options are requested after the binding is installed:\n%s", got)
	}
}

// An option source with no table is not a source. It must emit nothing rather
// than a fetch against "".
func TestEmitBindRecords_IncompleteOptionSourceEmitsNoFetch(t *testing.T) {
	types := map[string]string{"bug": "Container", "assignee": "ComboBox"}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{
			{Target: "assignee", Column: "assigneeId", Options: &models.ColumnFilterSource{Kind: "relation"}},
		},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if strings.Contains(got, "LoadOptions(") {
		t.Errorf("emitted a fetch for a source with no table:\n%s", got)
	}
}

// An eligibility filter on the picker rides along — a Users table holding both
// people and service accounts offers only the people as an assignee.
func TestEmitBindRecords_OptionFilterReachesTheQuery(t *testing.T) {
	types := map[string]string{"bug": "Container", "assignee": "ComboBox"}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{
			{Target: "assignee", Column: "assigneeId", Options: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name",
				OptionFilterField: "kind", OptionFilterValue: "person",
			}},
		},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if !strings.Contains(got, `FilterField: "kind", FilterValue: "person"`) {
		t.Errorf("the eligibility filter did not reach the query:\n%s", got)
	}
}

// The option source has to survive the file: it is stored on the field binding,
// and a save/parse that dropped it would silently unbind every foreign-key
// field the next time the page was opened.
func TestRecordRoundTrip_OptionSourceSurvives(t *testing.T) {
	src := EmitRecord(fkBinding())
	parsed, err := ParseRecords("bug.glimmer.go", []byte("package widgets\n\n"+src))
	if err != nil {
		t.Fatalf("ParseRecords: %v\n%s", err, src)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed %d records, want 1", len(parsed))
	}
	var got *models.ColumnFilterSource
	for _, f := range parsed[0].Fields {
		if f.Target == "assignee" {
			got = f.Options
		}
	}
	if got == nil {
		t.Fatalf("the option source did not survive the round trip:\n%s", src)
	}
	want := fkBinding().Fields[1].Options
	if got.Table != want.Table || got.LabelField != want.LabelField ||
		got.LabelFallback != want.LabelFallback || got.FKField != want.FKField {
		t.Errorf("source = %+v, want %+v", got, want)
	}
}

// Every record binding gets write-back and access with no opt-in: the
// foreign-key field writes its FK through the record source's Update and
// subscribes to the ComboBox's change, and each field's access follows the
// row's _access. A property-addressed field whose property is a display-only
// output (a Label's Text) writes nothing, but still gets access.
func TestEmitBindRecords_WriteBackAndAccess(t *testing.T) {
	types := map[string]string{"bug": "Container", "title": "Label", "assignee": "ComboBox"}
	got, err := EmitBindRecords([]models.RecordBinding{fkBinding()}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	for _, want := range []string{
		`Write: func(ctx context.Context, id string, fields map[string]any) error { return bugRec.Update(ctx, id, fields) }`,
		`{WriteField: "assigneeId", Read: func() any { return assignee.Value() }, Subscribe: func(notify func()) func() { return assignee.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() }) }}`,
		`title.SetAccess(databinding.RecordFieldAccess(row, "title", false))`,
		`assignee.SetAccess(databinding.RecordFieldAccess(row, "assigneeId", false))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Count(got, "WriteField:") != 1 {
		t.Errorf("write-back fields = %d, want 1 (only the foreign key):\n%s",
			strings.Count(got, "WriteField:"), got)
	}
}

// A property-addressed field whose property is the widget's bind output
// writes back through that output's accessor: a Checkbox bound to a bool
// column by its Checked property commits the checkedness, not nothing.
func TestEmitBindRecords_PropertyFieldWritesBack(t *testing.T) {
	rb := models.RecordBinding{
		Target: "detail", Op: ops.TableQuery{Field: "plugins"},
		Fields: []models.RecordFieldBinding{
			{Target: "enabled", Column: "enabled", Field: "Checked"},
		},
	}
	types := map[string]string{"detail": "Container", "enabled": "Checkbox"}
	got, err := EmitBindRecords([]models.RecordBinding{rb}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	for _, want := range []string{
		`Write: func(ctx context.Context, id string, fields map[string]any) error { return detailRec.Update(ctx, id, fields) }`,
		`{WriteField: "enabled", Read: func() any { return enabled.Checked() }, Subscribe: func(notify func()) func() { return enabled.SubscribeChanged(func([]int) { notify() }) }}`,
		`enabled.SetAccess(databinding.RecordFieldAccess(row, "enabled", false))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
