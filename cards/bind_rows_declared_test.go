package cards

import (
	"slices"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestBindPanelsDeclareSlotRows pins the alternative the binding dialog swaps
// in: every slot combo has a hidden BindRow "<combo>Row" as its next sibling,
// and outside the dialog the plain combo is the one that shows.
func TestBindPanelsDeclareSlotRows(t *testing.T) {
	panels := []struct {
		name   string
		panel  core.Widget
		combos []string
	}{
		{"board", NewBoardBindPanel(BindEnv{}), []string{
			"BoardTitle", "BoardBadge", "BoardLabels", "BoardAssignees", "BoardColumn"}},
		{"buttongroup", NewButtonGroupBindPanel(BindEnv{}), []string{"ButtonLabel"}},
		{"container", NewContainerBindPanel(BindEnv{}), []string{"ContainerField"}},
		{"diagram", NewDiagramBindPanel(BindEnv{}), []string{
			"UmlClass", "UmlAttrs", "UmlPackage", "UmlStereo",
			"AssocFrom", "AssocTo", "AssocKind", "AssocLabel"}},
		{"graph", NewGraphBindPanel(BindEnv{}), []string{
			"PinX", "PinY", "EdgeFrom", "EdgeTo", "EdgeLabel"}},
		{"notifications", NewNotificationsBindPanel(BindEnv{}), []string{
			"NotifTitle", "NotifBody", "NotifSeverity", "NotifIcon", "NotifTime",
			"NotifRead", "NotifDismissed", "NotifActionLabel", "NotifActionURL", "NotifScope"}},
	}
	for _, tc := range panels {
		t.Run(tc.name, func(t *testing.T) {
			for _, id := range tc.combos {
				combo, ok := core.FindByID(tc.panel, id).(*inputs.ComboBox)
				if !ok {
					t.Errorf("%s: not a *inputs.ComboBox", id)
					continue
				}
				row, ok := core.FindByID(tc.panel, id+"Row").(*BindRow)
				if !ok {
					t.Errorf("%sRow: not a *BindRow", id)
					continue
				}
				if !combo.IsVisible() {
					t.Errorf("%s: hidden, want visible", id)
				}
				if row.IsVisible() {
					t.Errorf("%sRow: visible, want hidden", id)
				}
				parent := combo.Parent()
				if parent == nil || row.Parent() != parent {
					t.Errorf("%sRow: not in the same parent as %s", id, id)
					continue
				}
				siblings := parent.Children()
				i := slices.Index(siblings, core.Widget(combo))
				if i < 0 || i+1 >= len(siblings) || siblings[i+1] != core.Widget(row) {
					t.Errorf("%sRow: not directly after %s", id, id)
				}
			}
		})
	}
}
