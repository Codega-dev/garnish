package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestInspectorBuildChildIDsForTwoSelections pins the converted row
// templates through two selections: a record-bound string row (Accordion
// Title) stamps the marker + value + tooltip, and a bindable bool row
// (Checkbox Checked) stamps the checkbox + picker. Both skeletons are
// declared in their cards' .glimmer.go (not hand-composed in inspector.go),
// so each child keeps its stable per-field id across selections.
func TestInspectorBuildChildIDsForTwoSelections(t *testing.T) {
	// Selection 1: Accordion Title bound to a record column.
	in := NewInspector()
	in.SetSelection(accordionNode())
	var commits [][3]string
	bindTestHost(in, map[string]string{"Title": "name"}, &commits)

	row := titleRow(t, in)
	wrap, ok := row.Cells[1].(*core.BaseWidget)
	if !ok {
		t.Fatalf("bound Title cell = %T, want *core.BaseWidget", row.Cells[1])
	}
	if got := wrap.ID(); got != "ip-f-bind-Title-bound" {
		t.Errorf("bound Title wrap id = %q, want ip-f-bind-Title-bound", got)
	}
	wantBound := []string{"ip-f-bind-Title-mark", "ip-f-bind-Title-val", "ip-f-bind-Title-bound_tooltip"}
	kids := wrap.Children()
	if len(kids) != len(wantBound) {
		t.Fatalf("bound Title children = %d, want %d (%q)", len(kids), len(wantBound), wantBound)
	}
	for i, want := range wantBound {
		if got := kids[i].ID(); got != want {
			t.Errorf("bound Title child %d = %q, want %q", i, got, want)
		}
	}
	if _, ok := kids[0].(*inputs.Label); !ok {
		t.Errorf("bound Title child 0 = %T, want *inputs.Label (marker)", kids[0])
	}
	if _, ok := kids[1].(*inputs.Label); !ok {
		t.Errorf("bound Title child 1 = %T, want *inputs.Label (value)", kids[1])
	}
	if _, ok := kids[2].(*inputs.ToolTip); !ok {
		t.Errorf("bound Title child 2 = %T, want *inputs.ToolTip", kids[2])
	}

	// Selection 2: Checkbox Checked offers bool columns (static + picker).
	in2 := NewInspector()
	in2.SetSelection(&models.NodeJSON{Type: "Checkbox", ID: "cb1", Props: map[string]interface{}{}})
	var commits2 [][3]string
	checkboxCheckedTestHost(in2, nil, &commits2)

	row2 := checkboxCheckedRow(t, in2)
	wrap2, ok := row2.Cells[1].(*core.BaseWidget)
	if !ok {
		t.Fatalf("Checked cell = %T, want *core.BaseWidget", row2.Cells[1])
	}
	if got := wrap2.ID(); got != "ip-f-bind-Checked-boolbind" {
		t.Errorf("Checked wrap id = %q, want ip-f-bind-Checked-boolbind", got)
	}
	wantBool := []string{"ip-f-bind-Checked-static", "ip-f-bind-Checked-bind"}
	kids2 := wrap2.Children()
	if len(kids2) != len(wantBool) {
		t.Fatalf("Checked children = %d, want %d (%q)", len(kids2), len(wantBool), wantBool)
	}
	for i, want := range wantBool {
		if got := kids2[i].ID(); got != want {
			t.Errorf("Checked child %d = %q, want %q", i, got, want)
		}
	}
	if _, ok := kids2[0].(*inputs.Checkbox); !ok {
		t.Errorf("Checked child 0 = %T, want *inputs.Checkbox", kids2[0])
	}
	if _, ok := kids2[1].(*inputs.ComboBox); !ok {
		t.Errorf("Checked child 1 = %T, want *inputs.ComboBox", kids2[1])
	}
}
