package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// pinLightTheme runs the test against the Light theme (SpacingBase 4) so the
// pixel suffixes in role labels are deterministic, restoring the previous
// theme afterwards.
func pinLightTheme(t *testing.T) {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
}

// withComboLayers installs a headless dispatcher with popup and overlay
// layers, which ComboBox.Open needs to host its dropdown.
func withComboLayers(t *testing.T) {
	t.Helper()
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prev) })
	d := dispatch.ActiveDispatcher()
	d.AttachPopupLayer(popup.NewLayer())
	d.AttachOverlayLayer(overlay.NewLayer())
}

// spaceRoleField renders the theme.SpaceValue inspector row for a prop value,
// failing the test when onChange fires during the build.
func spaceRoleField(t *testing.T, prop string) (*models.NodeJSON, core.Widget) {
	t.Helper()
	f := widgetschema.Field{Name: "RowH", GoType: "theme.SpaceValue"}
	node := &models.NodeJSON{Type: "Container", ID: "w", Props: map[string]interface{}{"RowH": prop}}
	row := renderFlatField(f, node, nil, func() {
		t.Error("onChange fired without an edit")
	})
	return node, row
}

// findSpacePicker returns the ComboBox in a rendered inspector row.
func findSpacePicker(t *testing.T, row core.Widget) *inputs.ComboBox {
	t.Helper()
	for _, w := range allWidgets(row) {
		if r, ok := w.(*spaceRoleRow); ok {
			return r.ComboBox
		}
	}
	t.Fatal("theme.SpaceValue row produced no spaceRoleRow")
	return nil
}

// findSpaceTip returns the hover tooltip hosted in a rendered inspector row.
func findSpaceTip(t *testing.T, row core.Widget) *inputs.ToolTip {
	t.Helper()
	for _, w := range allWidgets(row) {
		if r, ok := w.(*spaceRoleRow); ok {
			if r.tip == nil {
				t.Fatal("spaceRoleRow hosts no ToolTip")
			}
			return r.tip
		}
	}
	t.Fatal("theme.SpaceValue row hosts no spaceRoleRow")
	return nil
}

// spaceRoleUseOf returns the Use text of the named spacing role.
func spaceRoleUseOf(t *testing.T, name string) string {
	t.Helper()
	for _, r := range theme.SpaceRoles() {
		if r.Name == name {
			return r.Use
		}
	}
	t.Fatalf("no spacing role named %q", name)
	return ""
}

// TestSpaceRoleLabel checks the role option labels at the default theme:
// the Unit/Units word dropped, CamelCase split, pixels appended.
func TestSpaceRoleLabel(t *testing.T) {
	pinLightTheme(t)
	want := map[string]string{
		"InsetUnitSm":       "Inset Sm (8)",
		"InsetUnitMd":       "Inset Md (12)",
		"InsetUnitLg":       "Inset Lg (16)",
		"InsetUnitXL":       "Inset XL (24)",
		"GapUnitTight":      "Gap Tight (4)",
		"GapUnitDefault":    "Gap Default (8)",
		"GapUnitLoose":      "Gap Loose (12)",
		"ScreenMarginUnits": "Screen Margin (16)",
	}
	for _, r := range theme.SpaceRoles() {
		px := theme.Active().Tokens.Space(r.Units)
		if got := spaceRoleLabel(r.Name, px); got != want[r.Name] {
			t.Errorf("spaceRoleLabel(%q, %d) = %q, want %q", r.Name, px, got, want[r.Name])
		}
	}
}

// TestSpaceRolePickerSelectsNamedValue covers a stored named role: the picker
// selects its label, the tooltip carries the role's Use text (as does the
// open list's second line), and the build rewrites nothing.
func TestSpaceRolePickerSelectsNamedValue(t *testing.T) {
	pinLightTheme(t)
	withComboLayers(t)
	node, row := spaceRoleField(t, "space:InsetUnitMd")
	picker := findSpacePicker(t, row)
	if got := picker.Options()[picker.Selected]; got != "Inset Md (12)" {
		t.Errorf("picker shows %q selected, want %q", got, "Inset Md (12)")
	}
	if got := picker.Value(); got != "space:InsetUnitMd" {
		t.Errorf("picker value = %q, want space:InsetUnitMd", got)
	}
	if n := len(picker.Options()); n != 8 {
		t.Errorf("picker has %d options, want 8 roles and no extra option", n)
	}
	use := spaceRoleUseOf(t, "InsetUnitMd")
	if tip := findSpaceTip(t, row); tip.Text != use {
		t.Errorf("tooltip text = %q, want the InsetUnitMd Use text %q", tip.Text, use)
	}
	if got := node.Props["RowH"]; got != "space:InsetUnitMd" {
		t.Errorf("prop = %v, want it to keep space:InsetUnitMd when nothing is edited", got)
	}

	// The open list shows the same Use text as the option's second line.
	picker.Layout(render.Rect{X: 10, Y: 10, W: 240, H: 40})
	picker.Open()
	t.Cleanup(picker.Collapse)
	found := false
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if lbl, ok := w.(*inputs.Label); ok && lbl.Text == use {
			found = true
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	if pop := picker.Popup(); pop == nil {
		t.Fatal("picker did not open a popup")
	} else {
		walk(pop)
	}
	if !found {
		t.Errorf("open list shows no second line %q", use)
	}
}

// pressComboKey drives the picker's keyboard handler, the way a user moves
// the dropdown cursor and commits.
func pressComboKey(picker *inputs.ComboBox, key core.Key) {
	picker.Base().OnKeyDown(&core.KeyEvent{Key: key})
}

// TestSpaceRolePickerWritesName covers choosing a role through the open
// dropdown: the prop takes the role's value, onChange fires once, the picker
// closes, and the tooltip follows the new role.
func TestSpaceRolePickerWritesName(t *testing.T) {
	pinLightTheme(t)
	withComboLayers(t)
	f := widgetschema.Field{Name: "RowH", GoType: "theme.SpaceValue"}
	node := &models.NodeJSON{Type: "Container", ID: "w", Props: map[string]interface{}{"RowH": "space:InsetUnitMd"}}
	calls := 0
	row := renderFlatField(f, node, nil, func() { calls++ })
	picker := findSpacePicker(t, row)
	picker.Layout(render.Rect{X: 10, Y: 10, W: 240, H: 40})

	// Inset Md is index 1 of the eight roles; Gap Tight is index 4.
	pressComboKey(picker, core.KeyArrowDown) // opens; cursor sits on Inset Md
	pressComboKey(picker, core.KeyArrowDown) // Inset Lg
	pressComboKey(picker, core.KeyArrowDown) // Inset XL
	pressComboKey(picker, core.KeyArrowDown) // Gap Tight
	pressComboKey(picker, core.KeyEnter)     // choose it
	if picker.Expanded() {
		t.Error("choosing left the dropdown open")
	}
	if got := node.Props["RowH"]; got != "space:GapUnitTight" {
		t.Errorf("prop = %v, want space:GapUnitTight after choosing Gap Tight (4)", got)
	}
	if calls != 1 {
		t.Errorf("onChange fired %d times, want once", calls)
	}
	if got := picker.Options()[picker.Selected]; got != "Gap Tight (4)" {
		t.Errorf("picker shows %q selected, want %q", got, "Gap Tight (4)")
	}
	use := spaceRoleUseOf(t, "GapUnitTight")
	if tip := findSpaceTip(t, row); tip.Text != use {
		t.Errorf("tooltip text = %q, want the GapUnitTight Use text %q", tip.Text, use)
	}
}

// TestSpaceRolePickerKeepsCustomValue covers a stored non-role value: it is
// shown as a leading "<n> units (<px>)" option, selected, with the
// not-a-role note as the tooltip — and the build rewrites nothing.
func TestSpaceRolePickerKeepsCustomValue(t *testing.T) {
	pinLightTheme(t)
	withComboLayers(t)
	node, row := spaceRoleField(t, "space:5")
	picker := findSpacePicker(t, row)
	if got := picker.Options()[picker.Selected]; got != "5 units (20)" {
		t.Errorf("picker shows %q selected, want the stored value as %q", got, "5 units (20)")
	}
	if got := picker.Value(); got != "space:5" {
		t.Errorf("picker value = %q, want the stored space:5 verbatim", got)
	}
	if n := len(picker.Options()); n != 9 {
		t.Errorf("picker has %d options, want the stored value plus 8 roles", n)
	}
	if tip := findSpaceTip(t, row); tip.Text != spaceNonRoleTip {
		t.Errorf("tooltip text = %q, want the not-a-role note %q", tip.Text, spaceNonRoleTip)
	}
	if got := node.Props["RowH"]; got != "space:5" {
		t.Errorf("prop = %v, want it to keep space:5 when nothing is edited", got)
	}

	// A raw pixel value reads as "<px>px".
	rawNode, rawRow := spaceRoleField(t, "12")
	rawPicker := findSpacePicker(t, rawRow)
	if got := rawPicker.Options()[rawPicker.Selected]; got != "12px" {
		t.Errorf("picker shows %q selected, want the raw value as %q", got, "12px")
	}
	if got := rawNode.Props["RowH"]; got != "12" {
		t.Errorf("prop = %v, want it to keep 12 when nothing is edited", got)
	}
}
