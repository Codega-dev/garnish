package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// fieldRow returns the row (Fields or Features tree) whose value cell has
// the given ID, plus its name-column label. Both tables are two-column
// trees — name label, value editor — so a test that wants "how is this
// field presented" needs both.
func fieldRow(in *Inspector, valueID string) (name *inputs.Label, value core.Widget, ok bool) {
	for _, src := range []inputs.DataSource{in.FieldsSource(), in.FeaturesSource()} {
		for _, r := range pageAll(src).Items {
			if len(r.Cells) != 2 || r.Cells[1] == nil || r.Cells[1].Base().ID() != valueID {
				continue
			}
			lbl, _ := r.Cells[0].(*inputs.Label)
			return lbl, r.Cells[1], true
		}
	}
	return nil, nil, false
}

func hasFieldRow(in *Inspector, valueID string) bool {
	_, _, ok := fieldRow(in, valueID)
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
	lbl, val, ok := fieldRow(in, "ip-f-val-HelperText")
	if !ok {
		t.Fatal("HelperText should be surfaced as a field row")
	}
	if _, isInput := val.(*inputs.TextInput); !isInput {
		t.Errorf("HelperText should render as a TextInput, got %T", val)
	}
	if lbl == nil || lbl.Text != "Helper text" {
		t.Errorf("HelperText row should be named %q, got %v", "Helper text", lbl)
	}

	// An enum field renders as a ComboBox.
	if _, val, ok := fieldRow(in, "ip-fe-val-Type"); !ok {
		t.Error("Type should be surfaced as a field row")
	} else if _, isCombo := val.(*inputs.ComboBox); !isCombo {
		t.Errorf("Type should render as a ComboBox, got %T", val)
	}

	// Single-line: row bounds do nothing, and neither would a fixed height or a
	// vertical stretch — none of the three may be offered.
	for _, id := range []string{"ip-fe-val-MinRows", "ip-fe-val-MaxRows", "ip-size-val-fixedH", "ip-size-val-stretchV"} {
		if hasFieldRow(in, id) {
			t.Errorf("%s must be hidden while Multiline is off — it does nothing on a single-line input", id)
		}
	}
	for _, id := range []string{"ip-size-val-fixedW", "ip-size-val-stretchH"} {
		if !hasFieldRow(in, id) {
			t.Errorf("%s should be offered on a single-line input", id)
		}
	}

	// Multiline on: the row bounds become live, and so does the vertical
	// stretch. Fixed Height stays hidden — rows and pixels are one control in
	// two units, and the row policy owns it (see sizingRows).
	node.Props["Multiline"] = true
	in.SetSelection(node)
	for _, id := range []string{"ip-fe-val-MinRows", "ip-fe-val-MaxRows", "ip-size-val-stretchV"} {
		if !hasFieldRow(in, id) {
			t.Errorf("%s should be offered once Multiline is on", id)
		}
	}
	if hasFieldRow(in, "ip-size-val-fixedH") {
		t.Error("Fixed Height must stay hidden while MaxRows owns the height")
	}
}
