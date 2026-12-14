package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// optionChipTexts reads the from-box's stamped chips: their text, in order.
func optionChipTexts(t *testing.T, f *ColumnEditorForm) []string {
	t.Helper()
	var texts []string
	for _, k := range f.fromBox.Children() {
		c, ok := k.(*inputs.Chip)
		if !ok {
			t.Fatalf("fromBox child %T, want *inputs.Chip", k)
		}
		if got := c.Base().ID(); got != "OptionsFromChip" {
			t.Fatalf("chip id = %q, want OptionsFromChip", got)
		}
		texts = append(texts, c.Text)
	}
	return texts
}

// TestColumnEditorFormOptionChipsFollowTheValueList: the read-only chips are
// stamped rows of the option strings — one per option, in order — and follow
// every edit, including removal, the no-options case, and leaving the value
// list.
func TestColumnEditorFormOptionChipsFollowTheValueList(t *testing.T) {
	f := NewColumnEditorForm("column-editor-form")
	f.SetValueList(true)
	f.SetEditor(inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"low", "normal", "high"}})
	if got := optionChipTexts(t, f); len(got) != 3 || got[0] != "low" || got[1] != "normal" || got[2] != "high" {
		t.Fatalf("chips = %v, want low normal high", got)
	}
	f.SetEditor(inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"low"}})
	if got := optionChipTexts(t, f); len(got) != 1 || got[0] != "low" {
		t.Fatalf("chips = %v, want one low", got)
	}
	f.SetEditor(inputs.CellEditor{Kind: inputs.EditChoice})
	if got := optionChipTexts(t, f); len(got) != 0 {
		t.Fatalf("chips = %v, want none", got)
	}
	f.SetEditor(inputs.CellEditor{Kind: inputs.EditChoice, Options: []string{"low", "normal", "high"}})
	f.SetValueList(false)
	if got := optionChipTexts(t, f); len(got) != 0 {
		t.Fatalf("chips = %v, want none", got)
	}
	if f.fromBox.IsVisible() {
		t.Error("fromBox visible without a value list")
	}
}
