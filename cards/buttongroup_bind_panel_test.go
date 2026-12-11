package cards

import (
	"strconv"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestButtonGroupBindPanel_MemberRowIDs pins the manual member rows the
// designed MembersTree shows: one row per member with the declared columns.
// Seeding several rows, then fewer, then none exercises the rebuild.
func TestButtonGroupBindPanel_MemberRowIDs(t *testing.T) {
	node := &models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save", "Icon": "check"},
			map[string]interface{}{"Label": "Cancel"},
			map[string]interface{}{"Label": "Delete", "Icon": "trash"},
		},
	}}
	var nilDS *models.Dataset
	p := NewButtonGroupBindPanel(buttonGroupPanelEnv(&nilDS, node))
	p.SetDataset(nil)

	if p.membersTree == nil {
		t.Fatal("MembersTree missing")
	}
	if p.membersHost == nil || !p.membersHost.IsVisible() {
		t.Fatal("manual rail must show the member list")
	}
	if add, _ := core.FindByID(p, "bg-member-add").(*inputs.Button); add == nil {
		t.Fatal("Add button bg-member-add missing from the designed tree")
	}

	rows := p.membersTree.VisibleNodes()
	if len(rows) != 3 {
		t.Fatalf("member rows = %d, want 3", len(rows))
	}
	wantLabels := []string{"Save", "Cancel", "Delete"}
	wantIcons := []string{"check", "", "trash"}
	for i, row := range rows {
		if row.Label != strconv.Itoa(i) {
			t.Errorf("row %d label = %q, want %d", i, row.Label, i)
		}
		if got := p.membersTree.CellRawValue(row, 1); got != wantLabels[i] {
			t.Errorf("row %d label cell = %v, want %q", i, got, wantLabels[i])
		}
		if got := p.membersTree.CellRawValue(row, 2); got != wantIcons[i] {
			t.Errorf("row %d icon cell = %v, want %q", i, got, wantIcons[i])
		}
	}

	// Fewer: drop to two members and re-mirror; the third row's ids go.
	node.Props["members"] = []interface{}{
		map[string]interface{}{"Label": "Save", "Icon": "check"},
		map[string]interface{}{"Label": "Cancel"},
	}
	p.SetDataset(nil)
	rows = p.membersTree.VisibleNodes()
	if len(rows) != 2 {
		t.Fatalf("member rows after prune = %d, want 2", len(rows))
	}
	wantLabels = []string{"Save", "Cancel"}
	wantIcons = []string{"check", ""}
	for i, row := range rows {
		if row.Label != strconv.Itoa(i) {
			t.Errorf("row %d label = %q, want %d", i, row.Label, i)
		}
		if got := p.membersTree.CellRawValue(row, 1); got != wantLabels[i] {
			t.Errorf("row %d label cell = %v, want %q", i, got, wantLabels[i])
		}
		if got := p.membersTree.CellRawValue(row, 2); got != wantIcons[i] {
			t.Errorf("row %d icon cell = %v, want %q", i, got, wantIcons[i])
		}
	}

	// None: an empty manual list shows no rows but keeps the Add button.
	node.Props["members"] = nil
	p.SetDataset(nil)
	if rows := p.membersTree.VisibleNodes(); len(rows) != 0 {
		t.Fatalf("member rows when empty = %d, want 0", len(rows))
	}
	if add, _ := core.FindByID(p, "bg-member-add").(*inputs.Button); add == nil {
		t.Error("Add button must survive an empty member list")
	}

	// A query rail hides the whole manual list.
	ds := panelDataset("tickets")
	dsp := &ds
	q := NewButtonGroupBindPanel(buttonGroupPanelEnv(dsp, node))
	q.SetDataset(ds)
	if q.membersHost.IsVisible() {
		t.Error("query rail must hide the member list")
	}
}

func TestButtonGroupBindPanel_MemberEditAndDelete(t *testing.T) {
	node := &models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save", "Icon": "check"},
			map[string]interface{}{"Label": "Cancel"},
			map[string]interface{}{"Label": "Delete", "Icon": "trash"},
		},
	}}
	var nilDS *models.Dataset
	p := NewButtonGroupBindPanel(buttonGroupPanelEnv(&nilDS, node))
	p.SetDataset(nil)

	// Edit row 1's label the way the Tree commits.
	m := p.memberRows.Items[1]
	if err := buttonGroupMemberSetField(&m, "label", "Discard"); err != nil {
		t.Fatal(err)
	}
	p.memberRows.Update("1", m)
	if got := memberLabel(p.members()[1]); got != "Discard" {
		t.Errorf("edited label = %q, want Discard", got)
	}
	if mm, ok := p.members()[1].(map[string]interface{}); ok {
		if _, has := mm["Icon"]; has {
			t.Errorf("Icon key was added to member without icon: %v", mm)
		}
	}

	// Delete row 0.
	p.memberRows.Remove("0")
	if len(p.members()) != 2 {
		t.Fatalf("members after delete = %d, want 2", len(p.members()))
	}
	if got := memberLabel(p.members()[0]); got != "Discard" {
		t.Errorf("first member after delete = %q, want Discard", got)
	}
	if got := memberLabel(p.members()[1]); got != "Delete" {
		t.Errorf("second member after delete = %q, want Delete", got)
	}
	// rows re-keyed 0 1
	rows := p.membersTree.VisibleNodes()
	if len(rows) != 2 {
		t.Fatalf("rows after delete = %d, want 2", len(rows))
	}
	for i, row := range rows {
		if row.Label != strconv.Itoa(i) {
			t.Errorf("row %d label = %q, want %d", i, row.Label, i)
		}
	}
}
