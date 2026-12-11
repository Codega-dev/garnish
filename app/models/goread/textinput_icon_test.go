package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// TestParseSource_TextInputLeadingTrailingIcon round-trips a TextInput's
// leading/trailing icon adornments (inspector-editable via the LeadingIcon /
// TrailingIcon catalog fields). They are method-backed string fields, so they
// flow through the generic SetX(v) emit/parse path with no special-casing —
// this guards that the icon-name props survive doc → emit → parse.
func TestParseSource_TextInputLeadingTrailingIcon(t *testing.T) {
	doc := &models.Document{
		Version: models.CurrentVersion,
		Root: models.NodeJSON{
			Type: "Rt", ID: "rt",
			Props: map[string]interface{}{"layout": "Vertical", "spacing": 0},
		},
	}
	doc.AddChild("rt", models.NodeJSON{
		Type: "TextInput", ID: "search",
		Props: map[string]interface{}{
			"Label":        "Search",
			"LeadingIcon":  "search",
			"TrailingIcon": "close",
		},
	})

	src := writeViaCatalog(t, doc)
	got, err := ParseSource("rt.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- src ---\n%s", err, src)
	}
	if len(got.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d\n--- src ---\n%s", len(got.Root.Children), src)
	}
	ti := got.Root.Children[0]
	if ti.Props["LeadingIcon"] != "search" {
		t.Errorf("LeadingIcon: got %v want search\n--- src ---\n%s", ti.Props["LeadingIcon"], src)
	}
	if ti.Props["TrailingIcon"] != "close" {
		t.Errorf("TrailingIcon: got %v want close\n--- src ---\n%s", ti.Props["TrailingIcon"], src)
	}
}
