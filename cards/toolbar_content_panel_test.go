package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
)

// toolbarRowIDs returns the ids of each host child's children, in order:
// one entry per stamped row.
func toolbarRowIDs(p *ToolbarContentPanel) [][]string {
	var out [][]string
	for _, ch := range p.host.Children() {
		var ids []string
		for _, g := range ch.Children() {
			ids = append(ids, g.ID())
		}
		out = append(out, ids)
	}
	return out
}

// TestToolbarContentPanel_ChildIDs: the content host stamps one row per
// entry — several rows, then fewer, then none — with stable child ids for
// representative data.
func TestToolbarContentPanel_ChildIDs(t *testing.T) {
	bar := &models.NodeJSON{Type: "Toolbar", ID: "bar", Children: []models.NodeJSON{
		{Type: "ButtonGroup", ID: "bar-rail-1", Props: map[string]interface{}{
			"members": []interface{}{
				map[string]interface{}{"Label": "Save", "Icon": "save", "OnClick": "save-doc"},
				map[string]interface{}{"Label": "Load"},
			},
		}},
		{Type: "ComboBox", ID: "bar-combo-1", Props: map[string]interface{}{
			"Options": []interface{}{"a", "b"},
		}},
		{Type: "Separator", ID: "bar-sep-1"},
		{Type: "Slider", ID: "bar-slider-1"},
	}}
	var nilDS *models.Dataset
	p := NewToolbarContentPanel(toolbarPanelEnv(&nilDS, bar))
	p.SetDataset(nil)

	// No selection: the prompt note.
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, [][]string{{"tb-content-empty"}}) {
		t.Fatalf("unselected rows = %v, want the empty note", got)
	}

	// A group stamps one member row per entry plus the add affordance.
	p.SetSection("bar-rail-1")
	wantGroup := [][]string{
		{"tb-member-idx-0", "tb-member-label-0", "tb-member-icon-0", "tb-member-del-0"},
		{"tb-member-idx-1", "tb-member-label-1", "tb-member-icon-1", "tb-member-del-1"},
		{"tb-member-add"},
	}
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, wantGroup) {
		t.Fatalf("group rows = %v, want %v", got, wantGroup)
	}

	// Fewer members: drop one and reseed (the shell rebuilds on the
	// structural publish), leaving one member row plus the add row.
	bar.Children[0].Props["members"] = []interface{}{
		map[string]interface{}{"Label": "Save"},
	}
	p.SetSection("bar-rail-1")
	wantFewer := [][]string{
		{"tb-member-idx-0", "tb-member-label-0", "tb-member-icon-0", "tb-member-del-0"},
		{"tb-member-add"},
	}
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, wantFewer) {
		t.Fatalf("group rows after remove = %v, want %v", got, wantFewer)
	}

	// A combo stamps one option row per entry plus its own add affordance.
	p.SetSection("bar-combo-1")
	wantCombo := [][]string{
		{"tb-option-value-0", "tb-option-del-0"},
		{"tb-option-value-1", "tb-option-del-1"},
		{"tb-option-add"},
	}
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, wantCombo) {
		t.Fatalf("combo rows = %v, want %v", got, wantCombo)
	}

	// No options: only the add affordance remains.
	contentSetComboOptions(&bar.Children[1], nil)
	p.SetSection("bar-combo-1")
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, [][]string{{"tb-option-add"}}) {
		t.Fatalf("empty combo rows = %v, want only the add row", got)
	}

	// Dividers and other section kinds stamp their note rows.
	p.SetSection("bar-sep-1")
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, [][]string{{"tb-content-divider"}}) {
		t.Fatalf("divider rows = %v, want the divider note", got)
	}
	p.SetSection("bar-slider-1")
	if got := toolbarRowIDs(p); !reflect.DeepEqual(got, [][]string{{"tb-content-other"}}) {
		t.Fatalf("other rows = %v, want the other note", got)
	}
}
