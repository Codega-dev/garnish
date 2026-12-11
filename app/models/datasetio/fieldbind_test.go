package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	_ "github.com/ricochet2200/glimmer/inputs"
)

// TestEmitFieldBinding_RecordScopeRoot is the forcing scenario end to end:
// a record scope on the Accordion itself, name → Title on the same node.
// The emitted Apply must address the property, and the query must project
// the column.
func TestEmitFieldBinding_RecordScopeRoot(t *testing.T) {
	types := map[string]string{"acc": "Accordion"}
	records := []models.RecordBinding{{
		Target: "acc",
		Op:     ops.TableQuery{Field: "workflowStates"},
		Key:    models.RefConstant("s1"),
		Fields: []models.RecordFieldBinding{
			{Target: "acc", Column: "name", Field: "Title"},
		},
	}}
	got, err := EmitBindRecords(records, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	want := `databinding.SetWidgetField(acc, "Accordion", "Title", databinding.AsString(gqlsource.RecordValue(row, "name")))`
	if !strings.Contains(got, want) {
		t.Errorf("missing property-addressed apply %q:\n%s", want, got)
	}
	if !strings.Contains(got, `"name"`) {
		t.Errorf("projection must select the bound column:\n%s", got)
	}
	// No primary-input setter: the whole point is addressing the property.
	if strings.Contains(got, ".SetTitle(") {
		t.Errorf("property binding must not fall back to the primary setter:\n%s", got)
	}
}

// TestEmitFieldBinding_ItemPath covers the rows-mode twin: a stamped node
// template fed through its row.
func TestEmitFieldBinding_ItemPath(t *testing.T) {
	ds := models.Dataset{
		ItemBindings: []models.RecordFieldBinding{
			{Target: "node", Column: "name", Field: "Title"},
		},
	}
	got, err := emitItemUpdater(ds, bindContext(map[string]string{"node": "Accordion"}))
	if err != nil {
		t.Fatalf("emitItemUpdater: %v", err)
	}
	want := `databinding.SetWidgetField(node, "Accordion", "Title", databinding.AsString(gqlsource.RecordValue(r.Record, "name")))`
	if !strings.Contains(got, want) {
		t.Errorf("missing property-addressed updater %q:\n%s", want, got)
	}
}

// TestEmitFieldBinding_VisibleItemPath covers the common Visible field: a row
// may show or hide a widget per row.
func TestEmitFieldBinding_VisibleItemPath(t *testing.T) {
	ds := models.Dataset{
		ItemBindings: []models.RecordFieldBinding{
			{Target: "pin", Column: "group", Field: "Visible"},
		},
	}
	got, err := emitItemUpdater(ds, bindContext(map[string]string{"pin": "Button"}))
	if err != nil {
		t.Fatalf("emitItemUpdater: %v", err)
	}
	want := `databinding.SetWidgetField(pin, "Button", "Visible", databinding.AsBool(gqlsource.RecordValue(r.Record, "group")))`
	if !strings.Contains(got, want) {
		t.Errorf("missing property-addressed updater %q:\n%s", want, got)
	}
}

// TestEmitFieldBinding_LegacyRefused: a binding that names no property on a
// type WITH bindable properties is refused — the removal this all builds
// toward. It fails loudly so the author addresses a property, never with a
// page that silently shows nothing.
func TestEmitFieldBinding_LegacyRefused(t *testing.T) {
	ds := models.Dataset{
		ItemBindings: []models.RecordFieldBinding{
			{Target: "lbl", Column: "title"},
		},
	}
	_, err := emitItemUpdater(ds, bindContext(map[string]string{"lbl": "Label"}))
	if err == nil {
		t.Fatal("want a refusal for a property-less binding on Label, got nil")
	}
	if !strings.Contains(err.Error(), "bindable properties") {
		t.Errorf("refusal = %q, want it to name the fix", err.Error())
	}
}

// TestEmitFieldBinding_LegacyKept: a type WITHOUT bindable properties keeps
// the primary-input path — opaque atoms and synthetic sinks have no
// property to name.
func TestEmitFieldBinding_LegacyKept(t *testing.T) {
	reg := catalog.New()
	reg.Register(&catalog.Entry{Type: "SynthLegacy", Inputs: []catalog.BindInput{{Field: "value", Type: "string", Setter: "SetValue"}}})
	ds := models.Dataset{
		ItemBindings: []models.RecordFieldBinding{
			{Target: "syn", Column: "title"},
		},
	}
	bc := bindContext(map[string]string{"syn": "SynthLegacy"})
	bc.Reg = reg
	got, err := emitItemUpdater(ds, bc)
	if err != nil {
		t.Fatalf("emitItemUpdater: %v", err)
	}
	if strings.Contains(got, "SetWidgetField") {
		t.Errorf("property-less type must stay on the primary setter:\n%s", got)
	}
	if !strings.Contains(got, ".SetValue(databinding.AsString(gqlsource.RecordValue(r.Record, \"title\")))") {
		t.Errorf("legacy primary-input shape changed:\n%s", got)
	}
}

// TestEmitFieldBinding_FuncValue covers a kind-to-icon style binding: the
// registry function feeds the property, its args join the projection.
func TestEmitFieldBinding_FuncValue(t *testing.T) {
	seedTestFuncs(t)
	ds := models.Dataset{
		ItemBindings: []models.RecordFieldBinding{
			{Target: "acc", Field: "IconName", Func: &models.FuncCall{Func: "greet", Args: []string{"kind"}}},
		},
	}
	got, err := emitItemUpdater(ds, bindContext(map[string]string{"acc": "Accordion"}))
	if err != nil {
		t.Fatalf("emitItemUpdater: %v", err)
	}
	if !strings.Contains(got, `databinding.SetWidgetField(acc, "Accordion", "IconName", `) {
		t.Errorf("function-fed property must route through SetWidgetField:\n%s", got)
	}
}

// TestEmitFieldBinding_Refusals pins the refusal contract: every bad
// address fails the save with a named error, never a silent drop or a
// broken page.
func TestEmitFieldBinding_Refusals(t *testing.T) {
	types := map[string]string{
		"acc":   "Accordion",
		"combo": "ComboBox",
		"nope":  "Nope",
	}
	for _, tc := range []struct {
		name string
		f    models.RecordFieldBinding
		want string
	}{
		{"unknown type", models.RecordFieldBinding{Target: "nope", Column: "c", Field: "Title"}, "no catalog"},
		{"unknown field", models.RecordFieldBinding{Target: "acc", Column: "c", Field: "Nope"}, "no property"},
		{"feature addressed", models.RecordFieldBinding{Target: "acc", Column: "c", Field: "Expanded"}, "data"},
		{"style addressed", models.RecordFieldBinding{Target: "acc", Column: "c", Field: "Fill"}, "data"},
		{"list-valued func", models.RecordFieldBinding{Target: "combo", Field: "Options", Func: &models.FuncCall{Func: "greet", Args: []string{"c"}}}, "holds a list of strings"},
		{"func and column", models.RecordFieldBinding{Target: "acc", Column: "c", Field: "Title", Func: &models.FuncCall{Func: "greet", Args: []string{"c"}}}, "mutually exclusive"},
		{"options with field", models.RecordFieldBinding{Target: "acc", Column: "c", Field: "Title", Options: &models.ColumnFilterSource{Kind: "relation", Table: "t"}}, "option lists"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := models.Dataset{ItemBindings: []models.RecordFieldBinding{tc.f}}
			_, err := emitItemUpdater(ds, bindContext(types))
			if err == nil {
				t.Fatal("want a refusal, got nil")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("refusal = %q, want it to name %q", err.Error(), tc.want)
			}
		})
	}
}

// TestEmitFieldBinding_StringListItemPath covers a list-of-strings property
// (a picker's Options) fed from a column holding a list.
func TestEmitFieldBinding_StringListItemPath(t *testing.T) {
	ds := models.Dataset{
		ItemBindings: []models.RecordFieldBinding{
			{Target: "pick", Column: "fields", Field: "Options"},
			{Target: "pick", Column: "field", Field: "Value"},
		},
	}
	got, err := emitItemUpdater(ds, bindContext(map[string]string{"pick": "ComboBox"}))
	if err != nil {
		t.Fatalf("emitItemUpdater: %v", err)
	}
	want := `databinding.SetWidgetField(pick, "ComboBox", "Options", databinding.AsStrings(gqlsource.RecordValue(r.Record, "fields")))`
	if !strings.Contains(got, want) {
		t.Errorf("missing property-addressed updater %q:\n%s", want, got)
	}
	if i := strings.Index(got, `"Options"`); i < 0 || strings.Index(got, `"Value"`) < i {
		t.Errorf("Options must be emitted before Value:\n%s", got)
	}
}

// TestFieldBinding_RoundTrip pins parse/emit parity for the address: a
// saved page keeps its Field through a load/save cycle.
func TestFieldBinding_RoundTrip(t *testing.T) {
	rb := models.RecordBinding{
		Target: "acc",
		Op:     ops.TableQuery{Field: "workflowStates"},
		Fields: []models.RecordFieldBinding{{Target: "acc", Column: "name", Field: "Title"}},
	}
	src := "package p\nimport (\n\"example.com/garnish/app/models\"\n\"example.com/garnish/app/ops\"\n)\n" + EmitRecord(rb)
	back, err := ParseRecords("roundtrip.go", []byte(src))
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(back) != 1 || len(back[0].Fields) != 1 || back[0].Fields[0].Field != "Title" {
		t.Fatalf("round trip lost the Field address: %+v", back)
	}
}
