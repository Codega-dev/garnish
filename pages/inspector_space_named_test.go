package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestInspectorKeepsNamedSpace covers the named-spacing inspector contract: a
// node whose prop is space:InsetUnitLg renders a picker with the role's label
// selected, and building the panel without editing anything leaves the prop's
// string untouched.
func TestInspectorKeepsNamedSpace(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	f := widgetschema.Field{Name: "RowH", GoType: "theme.SpaceValue"}
	node := &models.NodeJSON{Type: "Container", ID: "w", Props: map[string]interface{}{"RowH": "space:InsetUnitLg"}}
	row := renderFlatField(f, node, nil, func() {
		t.Error("onChange fired without an edit")
	})
	var picker *inputs.ComboBox
	for _, w := range allWidgets(row) {
		if r, ok := w.(*spaceRoleRow); ok {
			picker = r.ComboBox
		}
	}
	if picker == nil {
		t.Fatal("renderFlatField(theme.SpaceValue) produced no spaceRoleRow")
	}
	if got := picker.Options()[picker.Selected]; got != "Inset Lg (16)" {
		t.Errorf("picker shows %q selected, want %q (the InsetUnitLg role)", got, "Inset Lg (16)")
	}
	if got := picker.Value(); got != "space:InsetUnitLg" {
		t.Errorf("picker value = %q, want space:InsetUnitLg", got)
	}
	if got := node.Props["RowH"]; got != "space:InsetUnitLg" {
		t.Errorf("prop = %v, want it to keep space:InsetUnitLg when nothing is edited", got)
	}
}
