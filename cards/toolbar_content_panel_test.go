package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// toolbarVisibleRows returns the child ids of each stamped row of the
// members and options hosts (only while their section is visible), and the
// ids of the visible notes.
func toolbarVisibleRows(p *ToolbarContentPanel) (member [][]string, option [][]string, notes []string) {
	rows := func(host *inputs.Container) [][]string {
		var out [][]string
		for _, ch := range host.Children() {
			var ids []string
			for _, g := range ch.Children() {
				ids = append(ids, g.ID())
			}
			out = append(out, ids)
		}
		return out
	}
	if p.membersSection.IsVisible() {
		member = rows(p.membersHost)
	}
	if p.optionsSection.IsVisible() {
		option = rows(p.optionsHost)
	}
	for _, l := range []*inputs.Label{p.noteEmpty, p.noteDivider, p.noteOther} {
		if l.IsVisible() {
			notes = append(notes, l.ID())
		}
	}
	return member, option, notes
}

// toolbarContentBar builds a bar with a two-member group, a two-option
// combo, a divider and a slider.
func toolbarContentBar() *models.NodeJSON {
	return &models.NodeJSON{Type: "Toolbar", ID: "bar", Children: []models.NodeJSON{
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
}

// TestToolbarContentPanel_ChildIDs: each row shape has its own host that
// stamps one row per entry from its declared template (constant child ids),
// shown by the selected section's kind; the notes are declared and toggled.
func TestToolbarContentPanel_ChildIDs(t *testing.T) {
	bar := toolbarContentBar()
	var nilDS *models.Dataset
	p := NewToolbarContentPanel(toolbarPanelEnv(&nilDS, bar))
	p.SetDataset(nil)

	check := func(what string, wantMember, wantOption [][]string, wantNotes []string) {
		t.Helper()
		m, o, n := toolbarVisibleRows(p)
		if !reflect.DeepEqual(m, wantMember) || !reflect.DeepEqual(o, wantOption) || !reflect.DeepEqual(n, wantNotes) {
			t.Fatalf("%s: members %v options %v notes %v; want %v %v %v", what, m, o, n, wantMember, wantOption, wantNotes)
		}
	}
	memberRow := []string{"tb-member-idx", "tb-member-label", "tb-member-icon", "tb-member-del"}
	optionRow := []string{"tb-option-value", "tb-option-del"}

	// No selection: the prompt note, both sections hidden.
	check("unselected", nil, nil, []string{"tb-content-empty"})
	if p.membersSection.IsVisible() || p.optionsSection.IsVisible() {
		t.Fatal("unselected: both sections must be hidden")
	}

	// A group stamps one member row per entry; its add button shows.
	p.SetSection("bar-rail-1")
	check("group", [][]string{memberRow, memberRow}, nil, nil)
	if add, _ := core.FindByID(p, "tb-member-add").(*inputs.Button); add == nil || !add.IsVisible() {
		t.Fatal("group: tb-member-add must be visible")
	}

	// Fewer members: edit the bar and reselect.
	bar.Children[0].Props["members"] = []interface{}{
		map[string]interface{}{"Label": "Save"},
	}
	p.SetSection("bar-rail-1")
	check("group after remove", [][]string{memberRow}, nil, nil)

	// A combo stamps one option row per entry.
	p.SetSection("bar-combo-1")
	check("combo", nil, [][]string{optionRow, optionRow}, nil)

	// No options: zero rows, the section (and its add button) stays.
	contentSetComboOptions(&bar.Children[1], nil)
	p.SetSection("bar-combo-1")
	if !p.optionsSection.IsVisible() {
		t.Fatal("empty combo: options section must stay visible for its add button")
	}
	check("empty combo", nil, nil, nil)

	// Dividers and other section kinds show their notes.
	p.SetSection("bar-sep-1")
	check("divider", nil, nil, []string{"tb-content-divider"})
	p.SetSection("bar-slider-1")
	check("other", nil, nil, []string{"tb-content-other"})
}

// TestToolbarContentPanel_RowWiresEditTheSelectedSection: the stamped rows'
// item wires edit the selected section — text edits publish data-only,
// re-seeding the stored text publishes nothing, delete publishes structural.
func TestToolbarContentPanel_RowWiresEditTheSelectedSection(t *testing.T) {
	bar := toolbarContentBar()
	var nilDS *models.Dataset
	p := NewToolbarContentPanel(toolbarPanelEnv(&nilDS, bar))
	var got changes
	p.SubscribeChanged(got.record)
	p.SetDataset(nil)
	p.SetSection("bar-rail-1")
	if got != (changes{}) {
		t.Fatalf("seeding published %+v, want nothing", got)
	}

	rows := p.membersHost.Children()
	if len(rows) != 2 {
		t.Fatalf("member rows = %d, want 2", len(rows))
	}
	label, _ := core.FindByID(rows[0], "tb-member-label").(*inputs.TextInput)
	if label == nil {
		t.Fatal("first member row has no tb-member-label")
	}
	label.SetText("Renamed")
	if l := contentMemberLabel(contentMembers(&bar.Children[0])[0]); l != "Renamed" {
		t.Fatalf("member label = %q, want Renamed", l)
	}
	if got.dataOnly != 1 || got.structural != 0 {
		t.Fatalf("label edit published %+v, want one data-only", got)
	}
	got = changes{}
	label.SetText("Renamed")
	p.setMemberLabel("0", "Renamed")
	if got != (changes{}) {
		t.Fatalf("re-seeding the same text published %+v, want nothing", got)
	}

	del, _ := core.FindByID(p.membersHost.Children()[1], "tb-member-del").(*inputs.Button)
	if del == nil {
		t.Fatal("second member row has no tb-member-del")
	}
	del.TriggerClick()
	ms := contentMembers(&bar.Children[0])
	if len(ms) != 1 || contentMemberLabel(ms[0]) != "Renamed" {
		t.Fatalf("members after delete = %v, want only Renamed", ms)
	}
	if got.structural != 1 {
		t.Fatalf("member delete published %+v, want one structural", got)
	}

	// The same for an option row.
	p.SetSection("bar-combo-1")
	got = changes{}
	orows := p.optionsHost.Children()
	if len(orows) != 2 {
		t.Fatalf("option rows = %d, want 2", len(orows))
	}
	val, _ := core.FindByID(orows[0], "tb-option-value").(*inputs.TextInput)
	if val == nil {
		t.Fatal("first option row has no tb-option-value")
	}
	val.SetText("z")
	if opts := contentComboOptions(&bar.Children[1]); !reflect.DeepEqual(opts, []string{"z", "b"}) {
		t.Fatalf("options = %v, want [z b]", opts)
	}
	if got.dataOnly != 1 || got.structural != 0 {
		t.Fatalf("option edit published %+v, want one data-only", got)
	}
	got = changes{}
	p.setOptionValue("0", "z")
	if got != (changes{}) {
		t.Fatalf("re-seeding the same option published %+v, want nothing", got)
	}
	odel, _ := core.FindByID(orows[1], "tb-option-del").(*inputs.Button)
	if odel == nil {
		t.Fatal("second option row has no tb-option-del")
	}
	odel.TriggerClick()
	if opts := contentComboOptions(&bar.Children[1]); !reflect.DeepEqual(opts, []string{"z"}) {
		t.Fatalf("options after delete = %v, want [z]", opts)
	}
	if got.structural != 1 {
		t.Fatalf("option delete published %+v, want one structural", got)
	}
}
