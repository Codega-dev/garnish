package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func overflowYCell(t *testing.T, in *Inspector) *inputs.ComboBox {
	t.Helper()
	var f InspectorField
	for _, vf := range VariantFields("Container", "", nil) {
		if vf.Name == "OverflowY" {
			f = vf
		}
	}
	if f.Name == "" {
		t.Fatal("Container has no OverflowY inspector field")
	}
	cb, ok := in.fieldValueCell("ip-test-ovy", f, widgetschemaFieldsFor("Container")["OverflowY"]).(*inputs.ComboBox)
	if !ok {
		t.Fatal("OverflowY cell is not a ComboBox")
	}
	return cb
}

func comboLabel(cb *inputs.ComboBox) string { return cb.Options()[cb.Selected] }

func TestInspectorShowsEffectiveOverflow(t *testing.T) {
	fixed := inputs.NewContainer("c")
	fixed.SetFixedSize(0, 100)
	free := inputs.NewContainer("c")
	in := NewInspector()
	var live core.Widget = fixed
	in.SetLiveWidgetFor(func(string) core.Widget { return live })

	in.SetSelection(&models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{}})
	if got := comboLabel(overflowYCell(t, in)); got != "Default (Auto)" {
		t.Errorf("fixed height, no prop: %q, want Default (Auto)", got)
	}
	live = free
	if got := comboLabel(overflowYCell(t, in)); got != "Default (Visible)" {
		t.Errorf("unfixed, no prop: %q, want Default (Visible)", got)
	}
	in.SetSelection(&models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{"OverflowY": "OverflowHidden"}})
	if got := comboLabel(overflowYCell(t, in)); got != "Hidden" {
		t.Errorf("explicit Hidden: %q, want Hidden", got)
	}
}

func TestInspectorDefaultDeletesProp(t *testing.T) {
	in := NewInspector()
	n := &models.NodeJSON{Type: "Container", ID: "c", Props: map[string]interface{}{}}
	in.SetSelection(n)
	sf := widgetschemaFieldsFor("Container")["OverflowY"]
	f := InspectorField{Name: "OverflowY"}
	defIdx := -1
	for i, o := range sf.EnumOptions {
		if o.Name == "OverflowDefault" {
			defIdx = i
		}
	}
	in.setProp("OverflowY", "OverflowHidden")
	in.pickEnum(f, sf, defIdx, true, defIdx, func(v any) { in.setProp("OverflowY", v) })
	if _, ok := n.Props["OverflowY"]; ok {
		t.Errorf("picking Default left the prop: %v", n.Props)
	}
}
