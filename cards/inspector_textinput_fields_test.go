package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// fieldRow returns the row keyed key from the Fields, Features or Layout
// grid's source.
func fieldRow(in *Inspector, key string) (inputs.PropertyRow, bool) {
	for _, src := range []inputs.PropertySource{in.FieldsSource(), in.FeaturesSource(), in.LayoutSource()} {
		if r, ok := propRowByKey(pageProps(src, "").Items, key); ok {
			return r, true
		}
	}
	return inputs.PropertyRow{}, false
}

func hasFieldRow(in *Inspector, key string) bool {
	_, ok := fieldRow(in, key)
	return ok
}

// TestInspector_TextInputFieldChrome pins how a TextInput's fields are
// presented, and — the part that matters — that no control is offered which
// would do nothing in the selected node's current state (CLAUDE.md §4).
//
// Single-line is a per-INSTANCE property, not a per-type one: MinRows / MaxRows
// are read only when Multiline is on, and conversely a multiline box is the one
// TextInput that genuinely needs a vertical stretch. Keying either off the type
// alone gets both wrong at once.
func TestInspector_TextInputFieldChrome(t *testing.T) {
	in := NewInspector()
	node := &models.NodeJSON{Type: "TextInput", ID: "people-name", Props: map[string]interface{}{}}
	in.SetSelection(node)

	// A string field renders as a TextInput with its humanised name in the
	// name column.
	row, ok := fieldRow(in, "f:HelperText")
	if !ok {
		t.Fatal("HelperText should be surfaced as a field row")
	}
	if row.Field.Type != catalog.FieldString {
		t.Errorf("HelperText should edit as a string, got %v", row.Field.Type)
	}
	if row.Label != "Helper text" {
		t.Errorf("HelperText row should be named %q, got %q", "Helper text", row.Label)
	}

	// An enum field edits as a dropdown.
	if row, ok := fieldRow(in, "fe:Type"); !ok {
		t.Error("Type should be surfaced as a field row")
	} else if row.Field.Type != catalog.FieldEnum {
		t.Errorf("Type should edit as an enum, got %v", row.Field.Type)
	}

	// Single-line: row bounds do nothing, and neither would a fixed height or a
	// vertical stretch — none of the three may be offered.
	for _, id := range []string{"fe:MinRows", "fe:MaxRows", "size:fixedH", "size:stretchV"} {
		if hasFieldRow(in, id) {
			t.Errorf("%s must be hidden while Multiline is off — it does nothing on a single-line input", id)
		}
	}
	for _, id := range []string{"size:fixedW", "size:stretchH"} {
		if !hasFieldRow(in, id) {
			t.Errorf("%s should be offered on a single-line input", id)
		}
	}

	// Multiline on: the row bounds become live, and so does the vertical
	// stretch. Fixed Height stays hidden — rows and pixels are one control in
	// two units, and the row policy owns it (see sizingRows).
	node.Props["Multiline"] = true
	in.SetSelection(node)
	for _, id := range []string{"fe:MinRows", "fe:MaxRows", "size:stretchV"} {
		if !hasFieldRow(in, id) {
			t.Errorf("%s should be offered once Multiline is on", id)
		}
	}
	if hasFieldRow(in, "size:fixedH") {
		t.Error("Fixed Height must stay hidden while MaxRows owns the height")
	}
}
