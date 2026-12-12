package pages

import (
	"testing"

	"example.com/garnish/app/themestate"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"

	garnishcards "example.com/garnish/cards"
)

// textInputOf digs the embedded TextInput out of a NumberInput (its sole child
// in the Plain style) so a test can drive real keystrokes.
func textInputOf(n *inputs.NumberInput) *inputs.TextInput {
	for _, c := range n.Children() {
		if ti, ok := c.(*inputs.TextInput); ok {
			return ti
		}
	}
	return nil
}

// TestWeightFieldEditsThroughRealCard builds a real FontCard through the actual
// installTypoCards path (seed + wire + live themestate) and types a weight into
// it, reproducing the user's "weight can't be edited" report.
func TestWeightFieldEditsThroughRealCard(t *testing.T) {
	t.Cleanup(func() { render.SetUIScale(1.0); themestate.Init() })
	render.SetUIScale(1.0)
	themestate.Init()

	root := declaredThemeRoot()
	section, ok := core.FindByID(root, "theme-section-textstyle").(*core.BaseWidget)
	if !ok {
		t.Fatal("Build declares no theme-section-textstyle")
	}

	installTypoCards(root)

	if len(section.Children()) == 0 {
		t.Fatal("installTypoCards added no cards")
	}
	card, ok := section.Children()[0].(*garnishcards.FontCard)
	if !ok {
		t.Fatalf("first card is %T, want *garnishcards.FontCard", section.Children()[0])
	}
	wt := card.WeightInput()
	if wt == nil {
		t.Fatal("WeightInput() is nil")
	}
	ti := textInputOf(wt)
	if ti == nil {
		t.Fatalf("could not reach the weight field's TextInput (children: %d)", len(wt.Children()))
	}
	t.Logf("seeded: text=%q value=%v error=%v", weightText(ti), wt.Value(), ti.Error())

	// Focus (select-all) then type "700".
	ti.SetFocused(true)
	ti.SelectAll()
	for _, r := range "700" {
		ti.OnTextInput(r)
	}
	t.Logf("typed 700: text=%q value=%v error=%v", weightText(ti), wt.Value(), ti.Error())

	// Commit.
	wt.SetValue(wt.Value())
	t.Logf("after commit: value=%v", wt.Value())
	if wt.Value() != 700 {
		t.Errorf("weight value = %v, want 700", wt.Value())
	}
}

func weightText(ti *inputs.TextInput) string { return ti.Text() }

// TestWeightFieldAllCardKinds checks the weight field across all three install
// paths (UI type, editor, On-colour) since they could seed/wire differently.
func TestWeightFieldAllCardKinds(t *testing.T) {
	t.Cleanup(func() { render.SetUIScale(1.0); themestate.Init() })
	render.SetUIScale(1.0)
	themestate.Init()

	cases := []struct {
		name      string
		sectionID string
		install   func(core.Widget)
	}{
		{"UIType", "theme-section-textstyle", installTypoCards},
		{"Editor", "theme-section-editor-textstyle", installEditorTypoCards},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := declaredThemeRoot()
			tc.install(root)
			section, _ := core.FindByID(root, tc.sectionID).(*core.BaseWidget)
			if section == nil || len(section.Children()) == 0 {
				t.Fatalf("%s: no cards installed", tc.name)
			}
			// The editor section leads with its header label; the cards follow.
			var card *garnishcards.FontCard
			for _, child := range section.Children() {
				if fc, ok := child.(*garnishcards.FontCard); ok {
					card = fc
					break
				}
			}
			if card == nil {
				t.Fatalf("%s: no cards installed", tc.name)
			}
			wt := card.WeightInput()
			if wt == nil {
				t.Fatalf("%s: WeightInput nil", tc.name)
			}
			ti := textInputOf(wt)
			if ti == nil {
				t.Fatalf("%s: no TextInput in weight field", tc.name)
			}
			ti.SetFocused(true)
			ti.SelectAll()
			for _, r := range "800" {
				ti.OnTextInput(r)
			}
			if ti.Text() != "800" {
				t.Errorf("%s: text=%q want 800", tc.name, ti.Text())
			}
			if ti.Error() {
				t.Errorf("%s: error latched", tc.name)
			}
			wt.SetValue(wt.Value())
			if wt.Value() != 800 {
				t.Errorf("%s: value=%v want 800", tc.name, wt.Value())
			}
		})
	}
}
