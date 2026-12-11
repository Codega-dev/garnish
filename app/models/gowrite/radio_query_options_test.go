package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// A ring RadioButton whose options are bound to a query is the "tab strip
// whose labels come from the same data as the list" case: the SelectableList
// family now shares ComboBox's options-binding path (StringAdapter → SetSource),
// so a radio and a Tree pointed at the same table show matching text.
// (The Segmented case moved to the catalog legacy-segmented test: a Segmented
// radio now reads as a ButtonGroup.)
func TestRoundTrip_RadioQueryOptions(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "RadioButton",
		ID:    "kinds",
		Props: map[string]interface{}{"VariantName": "Ring"},
	})
	doc.Datasets = []models.Dataset{{
		Name:    "kinds",
		Target:  "kinds",
		Op:      ops.TableQuery{Field: "ticketKinds"},
		Columns: []models.ColumnBinding{{Field: "name"}},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		`kindsOptions := gqlsource.NewStringAdapter(kindsSrc)`,
		`kinds.SetSource(kindsOptions)`,
		`catalog.ApplyVariant(kinds, "RadioButton", "Ring")`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("board.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n%s", err, got)
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("expected 1 dataset, got %d", len(parsed.Datasets))
	}
	ds := parsed.Datasets[0]
	if ds.Op == nil || ds.Op.(interface{ QueryField() string }).QueryField() != "ticketKinds" {
		t.Errorf("query Op did not round-trip: %+v", ds.Op)
	}
	if len(ds.Columns) != 1 || ds.Columns[0].Field != "name" {
		t.Errorf("label column did not round-trip: %+v", ds.Columns)
	}
}
