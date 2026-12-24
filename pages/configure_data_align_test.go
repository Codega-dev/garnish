package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestAlignmentPickerWritesNames: an unset column opens the alignment picker
// on Auto (index 0); picking Left stores the name sourcetrip round-trips and
// the saved source carries an explicit inputs.ColumnAlignLeft.
func TestAlignmentPickerWritesNames(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}}
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	ct.openColumnDisplay(0, "", core.NewBaseWidget("align-test-anchor"))
	if ct.displayPopover == nil {
		t.Fatal("popover did not open")
	}
	g, _ := core.FindByID(ct.displayPopover, "AlignmentRadio").(*inputs.ButtonGroup)
	if g == nil {
		t.Fatal("AlignmentRadio absent from the popover")
	}
	if g.Active() != 0 {
		t.Errorf("unset column opens at %d, want 0 (Auto)", g.Active())
	}
	if b := g.Button(0); b == nil || b.Text != "Auto" {
		t.Errorf("member 0 = %+v, want Text=%q", b, "Auto")
	}

	g.Select(1)
	m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if m["Align"] != "Left" {
		t.Errorf("Align = %v after picking Left, want \"Left\"", m["Align"])
	}

	node := doc.FindByID("grid")
	// A document "Table" node constructs as *inputs.Tree (catalog alias).
	lines, _, _ := sourcetrip.Emit("*inputs.Tree", "grid", "grid", node.Props)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "Align: inputs.ColumnAlignLeft") {
		t.Errorf("emitted source missing Align: inputs.ColumnAlignLeft:\n%s", joined)
	}
}
