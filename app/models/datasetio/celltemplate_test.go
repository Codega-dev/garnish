package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/inputs"
)

// templatedDataset is a rows dataset whose second column renders through a
// catalog widget bound to row fields — the shape the Display step authors
// when the cell type is "Widget".
func templatedDataset() models.Dataset {
	return models.Dataset{
		Name: "bugs", Target: "grid", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "pct", CellTemplate: &inputs.CellTemplate{
				Widget: "ProgressBar",
				Props:  map[string]string{"Value": "pct"},
			}},
		},
	}
}

// TestCellTemplate_RoundTrip: a widget cell template must survive save →
// reopen — widget name and every prop → field mapping.
func TestCellTemplate_RoundTrip(t *testing.T) {
	got := roundTrip(t, templatedDataset())
	if len(got.Columns) != 2 {
		t.Fatalf("Columns = %+v, want 2", got.Columns)
	}
	if got.Columns[0].CellTemplate != nil {
		t.Errorf("plain column gained a template: %+v", got.Columns[0].CellTemplate)
	}
	tmpl := got.Columns[1].CellTemplate
	if tmpl == nil {
		t.Fatalf("templated column lost its template: %+v", got.Columns[1])
	}
	if tmpl.Widget != "ProgressBar" {
		t.Errorf("Widget = %q, want ProgressBar", tmpl.Widget)
	}
	if len(tmpl.Props) != 1 || tmpl.Props["Value"] != "pct" {
		t.Errorf("Props = %v, want map[Value:pct]", tmpl.Props)
	}
}

// TestCellTemplate_EmitsInputsLiteral: the emitted dataset names the glimmer
// type, so the generated file constructs the Tree's template directly.
func TestCellTemplate_EmitsInputsLiteral(t *testing.T) {
	src := Emit(templatedDataset())
	for _, want := range []string{
		`CellTemplate: &inputs.CellTemplate{`,
		`Widget: "ProgressBar"`,
		`"Value": "pct"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted dataset lacks %s:\n%s", want, src)
		}
	}
	parseBody(t, src)
}

// TestCellTemplate_PlainDatasetsUnaffected: columns without a template emit
// exactly as before — no CellTemplate key appears.
func TestCellTemplate_PlainDatasetsUnaffected(t *testing.T) {
	src := Emit(models.Dataset{Name: "t", Target: "t", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{{Field: "title"}}})
	if strings.Contains(src, "CellTemplate") {
		t.Fatalf("plain column must not emit CellTemplate:\n%s", src)
	}
}

// TestCellTemplate_EmptyWidgetDropped: a template that names no widget reads
// back as absent rather than failing the dataset — a stale template never
// blanks a column.
func TestCellTemplate_EmptyWidgetDropped(t *testing.T) {
	got, err := Parse("dataset.go", []byte("package pages\n\nimport (\n\t\"example.com/garnish/app/models\"\n\t\"example.com/garnish/app/ops\"\n\t\"github.com/ricochet2200/glimmer/inputs\"\n)\n\nvar T = models.Dataset{Name: \"t\", Columns: []models.ColumnBinding{{Field: \"x\", CellTemplate: &inputs.CellTemplate{Widget: \"\"}}}}\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 || len(got[0].Columns) != 1 {
		t.Fatalf("got %+v, want one dataset with one column", got)
	}
	if got[0].Columns[0].CellTemplate != nil {
		t.Errorf("empty-widget template must read back absent: %+v", got[0].Columns[0].CellTemplate)
	}
}

// TestCellTemplate_RoundTripsVariantAndSet: a template carrying a fixed look
// (Variant) and fixed data (Set) survives save → reopen, emitted in the
// Widget, Variant, Set order.
func TestCellTemplate_RoundTripsVariantAndSet(t *testing.T) {
	tmpl := &inputs.CellTemplate{
		Widget:  "Button",
		Variant: "Close",
		Set:     map[string]string{"IconName": "close", "Tooltip": "Remove"},
	}
	ds := models.Dataset{
		Name: "bugs", Target: "grid", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "actions", CellTemplate: tmpl},
		},
	}
	src := Emit(ds)
	const want = `CellTemplate: &inputs.CellTemplate{Widget: "Button", Variant: "Close", Set: map[string]string{"IconName": "close", "Tooltip": "Remove"}}`
	if !strings.Contains(src, want) {
		t.Errorf("emitted dataset lacks %s:\n%s", want, src)
	}
	got := roundTrip(t, ds)
	if len(got.Columns) != 2 {
		t.Fatalf("Columns = %+v, want 2", got.Columns)
	}
	back := got.Columns[1].CellTemplate
	if !reflect.DeepEqual(back, tmpl) {
		t.Errorf("round trip:\n got: %+v\nwant: %+v", back, tmpl)
	}
}
