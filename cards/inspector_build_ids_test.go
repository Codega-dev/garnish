package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestInspectorBuildChildIDsForTwoSelections pins the Fields grid's cell ids
// through two selections: a record-bound string row (Accordion Title) is a
// name label beside a command button reading the binding, and a bindable
// bool row (Checkbox Checked) is its checkbox beside the bind action. The
// grid stamps every cell under "ip-fields-<row key>-…", so each child keeps
// its stable per-field id across selections.
func TestInspectorBuildChildIDsForTwoSelections(t *testing.T) {
	// Selection 1: Accordion Title bound to a record column.
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)
	in.reloadSources()
	layOutInspector(in, 320, 900)

	if _, ok := core.FindByID(in, "ip-fields-f:Title-name").(*inputs.Label); !ok {
		t.Errorf("bound Title name cell = %T, want *inputs.Label", core.FindByID(in, "ip-fields-f:Title-name"))
	}
	btn, ok := core.FindByID(in, "ip-fields-f:Title-val").(*inputs.Button)
	if !ok {
		t.Fatalf("bound Title value cell = %T, want *inputs.Button", core.FindByID(in, "ip-fields-f:Title-val"))
	}
	if btn.Text != "name" {
		t.Errorf("bound Title button reads %q, want name", btn.Text)
	}

	// Selection 2: Checkbox Checked offers bool columns through its bind action.
	in2 := NewInspector()
	in2.SetSelection(&models.NodeJSON{Type: "Checkbox", ID: "cb1", Props: map[string]interface{}{}})
	var commits2 [][3]string
	checkboxCheckedTestHost(in2, nil, &commits2)
	in2.reloadSources()
	layOutInspector(in2, 320, 900)

	if _, ok := core.FindByID(in2, "ip-fields-f:Checked-val").(*inputs.Checkbox); !ok {
		t.Errorf("Checked value cell = %T, want *inputs.Checkbox", core.FindByID(in2, "ip-fields-f:Checked-val"))
	}
	if _, ok := core.FindByID(in2, "ip-fields-f:Checked-act-bind").(*inputs.Button); !ok {
		t.Errorf("Checked bind action = %T, want *inputs.Button", core.FindByID(in2, "ip-fields-f:Checked-act-bind"))
	}
}
