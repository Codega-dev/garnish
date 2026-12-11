package gowrite

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// containerDoc builds a page with a bound container: a "cards" Container
// whose first child is the item template (a Container holding a Label), plus
// the dataset that stamps it per row.
func containerDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Container", ID: "card", Children: []models.NodeJSON{
			{Type: "Label", ID: "card-title", Props: map[string]interface{}{"Text": "Title"}},
		}},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "tickets"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "card-title", Column: "title", Field: "Text"},
		},
		SampleRows: []map[string]any{
			{"id": "t1", "title": "First ticket", "estimate": 3.5, "done": false},
			{"id": "t2", "title": "Second ticket", "owner": map[string]any{"name": "Ada"}},
		},
	}}
	return doc
}

// TestEmitFile_ContainerRowsDataset checks the widget-per-row emission: the
// dataset var carries ItemBindings + SampleRows, and bindData wires the
// container through SetSource with an item-template closure whose updater
// populates the bound Label from Row.Record.
func TestEmitFile_ContainerRowsDataset(t *testing.T) {
	src, err := EmitFile(catalog.New(), containerDoc(), "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var BoardCardsDataset = models.Dataset{",
		`ItemBindings: []models.RecordFieldBinding{`,
		`{Target: "card-title", Column: "title", Field: "Text"}`,
		"SampleRows: []map[string]any{",
		`"title": "First ticket"`,
		`"owner": map[string]any{"name": "Ada"}`,
		"gqlsource.FieldsFromNames(BoardCardsDataset.ItemFields())",
		"cards.SetSource(cardsSrc, func() (core.Widget, func(data.Row)) {",
		"return card, func(r data.Row) {",
		`databinding.SetWidgetField(card_title, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "title")))`,
		"cards.OnUpdate = cardsBinding.Poll",
		`"github.com/ricochet2200/glimmer/data"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q", want)
		}
	}
	if t.Failed() {
		t.Logf("emitted file:\n%s", got)
	}
}

// TestEmitFile_ContainerRowsMultiWidget checks item 4's emit path for widgets
// beyond Label/Badge: an Image field binds via SetPath (string) and a
// ProgressBar via SetValue (float64 → AsFloat). Both are only bindable because
// glimmer now registers their bind inputs — this guards the coercer selection.
func TestEmitFile_ContainerRowsMultiWidget(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Container", ID: "card", Children: []models.NodeJSON{
			{Type: "Image", ID: "avatar"},
			{Type: "ProgressBar", ID: "bar"},
		}},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "tickets"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "avatar", Column: "photo", Field: "Path"},
			{Target: "bar", Column: "progress", Field: "Value"},
		},
	}}
	src, err := EmitFile(catalog.New(), doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		`databinding.SetWidgetField(avatar, "Image", "Path", databinding.AsString(gqlsource.RecordValue(r.Record, "photo")))`,
		`databinding.SetWidgetField(bar, "ProgressBar", "Value", databinding.AsFloat(gqlsource.RecordValue(r.Record, "progress")))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q", want)
		}
	}
	if t.Failed() {
		t.Logf("emitted file:\n%s", got)
	}
}

// TestRoundTrip_ContainerDataset re-reads the emitted page: the dataset —
// including ItemBindings and SampleRows — must parse back identically, and a
// second emit must be byte-stable (saves without a sample refresh don't
// churn).
func TestRoundTrip_ContainerDataset(t *testing.T) {
	reg := catalog.New()
	doc := containerDoc()
	src, err := EmitFile(reg, doc, "pages", "Board")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	parsed, err := goread.ParseSource("board.glimmer.go", src, reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(parsed.Datasets))
	}
	want := doc.Datasets[0]
	gotDs := parsed.Datasets[0]
	if !reflect.DeepEqual(gotDs.ItemBindings, want.ItemBindings) {
		t.Errorf("ItemBindings = %#v, want %#v", gotDs.ItemBindings, want.ItemBindings)
	}
	// Numbers round-trip as float64 (3.5 stays 3.5); everything else exact.
	if !reflect.DeepEqual(gotDs.SampleRows, want.SampleRows) {
		t.Errorf("SampleRows = %#v, want %#v", gotDs.SampleRows, want.SampleRows)
	}

	again, err := EmitFile(reg, parsed, "pages", "Board")
	if err != nil {
		t.Fatalf("re-EmitFile: %v", err)
	}
	if string(again) != string(src) {
		t.Errorf("second emit differs from first:\n--- first ---\n%s\n--- second ---\n%s", src, again)
	}
}
