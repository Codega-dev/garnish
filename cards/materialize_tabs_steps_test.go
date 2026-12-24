package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestMaterializeStepperUsesAuthoredStepLabels(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Stepper", ID: "s", Children: []models.NodeJSON{
		{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "Source"}},
		{Type: "Container", ID: "s1", Props: map[string]interface{}{"stepLabel": "Filter"}},
	}})
	w := Materialize(catalog.New(), doc)
	st, ok := core.FindByID(w, "s").(*inputs.Stepper)
	if !ok || st == nil {
		t.Fatalf("materialized %T, want *inputs.Stepper s", core.FindByID(w, "s"))
	}
	if got := st.StepLabel(0); got != "Source" {
		t.Errorf("StepLabel(0) = %q, want Source", got)
	}
	if got := st.StepLabel(1); got != "Filter" {
		t.Errorf("StepLabel(1) = %q, want Filter", got)
	}
}

func TestMaterializeTabViewKeepsAuthoredEmptyLabelAndSpacer(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"A", ""},
			"tabKinds":  []interface{}{"tab", "tab", "spacer"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "c1"},
		},
	})
	w := Materialize(catalog.New(), doc)
	tv, ok := core.FindByID(w, "tv").(*inputs.TabView)
	if !ok || tv == nil {
		t.Fatalf("materialized %T, want *inputs.TabView tv", core.FindByID(w, "tv"))
	}
	if btn := core.FindByID(w, "tv_tab_"); btn == nil {
		t.Error(`core.FindByID(w, "tv_tab_") is nil, want *inputs.Button`)
	} else if _, ok := btn.(*inputs.Button); !ok {
		t.Errorf("tv_tab_ type = %T, want *inputs.Button", btn)
	}
	if b := core.FindByID(w, "tv_tab_Tab 2"); b != nil {
		t.Errorf("core.FindByID(w, \"tv_tab_Tab 2\") = %v, want nil", b)
	}
	if !tv.IsSpacer(2) {
		t.Error("tv.IsSpacer(2) = false, want true")
	}
}
