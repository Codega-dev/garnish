package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func overflowYCell(t *testing.T, in *Inspector) inputs.PropertyRow {
	t.Helper()
	row, ok := propRowByKey(in.featuresRows(), "fe:OverflowY")
	if !ok {
		t.Fatal("Container has no OverflowY inspector row")
	}
	return row
}

// comboLabel is the label of the option the row's value selects.
func comboLabel(row inputs.PropertyRow) string {
	for _, o := range row.Field.Options {
		if o.Value == row.Value {
			return o.Label
		}
	}
	return ""
}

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
	in.setProp("OverflowY", "OverflowHidden")
	row := overflowYCell(t, in)
	sf := widgetschemaFieldsFor("Container")["OverflowY"]
	j := specOptionFor(row.Field, sf, overflowDefaultIndex(sf))
	if j < 0 {
		t.Fatal("OverflowY offers no Default option")
	}
	in.OnPropertyEdited(inputs.PropertyEdited{Key: row.Key, Field: "OverflowY", Value: row.Field.Options[j].Value})
	if _, ok := n.Props["OverflowY"]; ok {
		t.Errorf("picking Default left the prop: %v", n.Props)
	}
}
