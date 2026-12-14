package pages

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func sectionChildIDs(w core.Widget) []string {
	out := []string{}
	for _, c := range w.Children() {
		out = append(out, c.ID())
	}
	return out
}

func TestOnClickSectionStampsChosenHandlers(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	node := &models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{"onClick": []interface{}{"a", "b", "c"}}}
	section := buildClickFuncEditor(node, func() {}, []string{"a", "b", "c", "d"})
	if section == nil {
		t.Fatal("section nil")
	}
	if !slices.Equal(sectionChildIDs(section), []string{"ip_onclick_hdr", "ed_fld_onClick", "ip_onclick_rows"}) {
		t.Fatalf("child ids = %v", sectionChildIDs(section))
	}
	rows := core.FindByID(section, "ip_onclick_rows").(*inputs.Container)

	labelTexts := func() []string {
		out := []string{}
		for _, r := range rows.Children() {
			if lbl, ok := core.FindByID(r, "ip_onclick_v").(*inputs.Label); ok {
				out = append(out, lbl.Text)
			}
		}
		return out
	}
	if !slices.Equal(labelTexts(), []string{"a", "b", "c"}) {
		t.Fatalf("rows = %v", labelTexts())
	}

	// delete b
	var del *inputs.Button
	for _, r := range rows.Children() {
		if lbl, ok := core.FindByID(r, "ip_onclick_v").(*inputs.Label); ok && lbl.Text == "b" {
			del, _ = core.FindByID(r, "ip_onclick_del").(*inputs.Button)
		}
	}
	if del == nil {
		t.Fatal("delete button for b not found")
	}
	del.TriggerClick()
	if !slices.Equal(labelTexts(), []string{"a", "c"}) {
		t.Fatalf("after delete rows = %v", labelTexts())
	}
	if got, ok := node.Props["onClick"].([]interface{}); !ok || !slices.Equal(got, []interface{}{"a", "c"}) {
		t.Fatalf("prop after delete = %v", node.Props["onClick"])
	}

	// choose d
	combo := core.FindByID(section, "ed_fld_onClick").(*inputs.ComboBox)
	combo.Trigger().SetText("d")
	combo.CommitPendingText()
	if !slices.Equal(labelTexts(), []string{"a", "c", "d"}) {
		t.Fatalf("after pick rows = %v", labelTexts())
	}
	if got, ok := node.Props["onClick"].([]interface{}); !ok || !slices.Equal(got, []interface{}{"a", "c", "d"}) {
		t.Fatalf("prop after pick = %v", node.Props["onClick"])
	}

	// delete all
	for len(rows.Children()) > 0 {
		btn, _ := core.FindByID(rows.Children()[0], "ip_onclick_del").(*inputs.Button)
		if btn == nil {
			t.Fatal("missing delete button")
		}
		btn.TriggerClick()
	}
	if len(rows.Children()) != 0 {
		t.Fatalf("rows not empty: %d", len(rows.Children()))
	}
	if _, ok := node.Props["onClick"]; ok {
		t.Fatalf("onClick still present: %v", node.Props["onClick"])
	}
	if !slices.Equal(sectionChildIDs(section), []string{"ip_onclick_hdr", "ed_fld_onClick", "ip_onclick_rows"}) {
		t.Fatalf("final child ids = %v", sectionChildIDs(section))
	}
}

func TestHeaderSectionsAreDeclared(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	// tab entry
	parent := &models.NodeJSON{
		Type:     "TabView",
		ID:       "tv",
		Children: []models.NodeJSON{{Type: "Container", ID: "tab0"}},
	}
	node := &models.NodeJSON{Type: "Container", ID: "tab0"}
	sec := buildTabHeaderSectionCtx(nil, nil, node, parent, nil, func() {})
	if sec == nil {
		t.Fatal("tab section nil")
	}
	if !slices.Equal(sectionChildIDs(sec), []string{"ip-tabhdr-hdr", "ed_tabhdr_label", "ed_tabhdr_icon", "ed_tabhdr_badge-host"}) {
		t.Fatalf("tab child ids = %v", sectionChildIDs(sec))
	}
	host := core.FindByID(sec, "ed_tabhdr_badge-host").(*inputs.Container)
	if !host.IsVisible() {
		t.Error("badge host hidden for tab entry")
	}

	// action entry
	parent2 := &models.NodeJSON{
		Type:     "TabView",
		ID:       "tv2",
		Props:    map[string]interface{}{"tabKinds": []interface{}{"action"}},
		Children: []models.NodeJSON{{Type: "Container", ID: "act0"}},
	}
	node2 := &models.NodeJSON{Type: "Container", ID: "act0"}
	sec2 := buildTabHeaderSectionCtx(nil, nil, node2, parent2, nil, func() {})
	if sec2 == nil {
		t.Fatal("action section nil")
	}
	if !slices.Equal(sectionChildIDs(sec2), []string{"ip-tabhdr-hdr", "ed_tabhdr_label", "ed_tabhdr_icon", "ed_tabhdr_badge-host"}) {
		t.Fatalf("action child ids = %v", sectionChildIDs(sec2))
	}
	host2 := core.FindByID(sec2, "ed_tabhdr_badge-host").(*inputs.Container)
	if host2.IsVisible() {
		t.Error("badge host visible for action entry")
	}

	// step header
	sparent := &models.NodeJSON{
		Type:     "Stepper",
		ID:       "st",
		Children: []models.NodeJSON{{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "Account"}}},
	}
	snode := &models.NodeJSON{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "Account"}}
	ssec := buildStepHeaderSection(snode, sparent, nil, func() {})
	if ssec == nil {
		t.Fatal("step section nil")
	}
	if !slices.Equal(sectionChildIDs(ssec), []string{"ip-stephdr-hdr", "ed_stephdr_label"}) {
		t.Fatalf("step child ids = %v", sectionChildIDs(ssec))
	}
}
