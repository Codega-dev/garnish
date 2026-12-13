package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// intFieldTestHost wires an Inspector over an unbound Stepper whose
// CompletedThrough whole-number property offers the int record columns
// stage/count: the in-row bind pattern for int properties.
func intFieldTestHost(in *Inspector, commits *[][3]string) {
	in.SetOnBindOptions(func(nodeID, field string) []string {
		if nodeID == "step1" && field == "CompletedThrough" {
			return []string{"stage", "count"}
		}
		return nil
	})
	in.SetOnCommitField(func(nodeID, field, value string) {
		*commits = append(*commits, [3]string{nodeID, field, value})
	})
}

func completedThroughRow(t *testing.T, in *Inspector) data.Row {
	t.Helper()
	for _, r := range in.fieldsRows() {
		if string(r.Key) == "f:CompletedThrough" {
			return r
		}
	}
	t.Fatal("Fields tree has no CompletedThrough row for the Stepper")
	return data.Row{}
}

// TestInspector_IntFieldBindCell: a Stepper's CompletedThrough int property
// inside a record scope offers its int columns in its own Fields row — the
// static number editor beside the column picker — picking a column commits
// the binding, clearing commits "", and typing a number writes the static
// int prop.
func TestInspector_IntFieldBindCell(t *testing.T) {
	node := &models.NodeJSON{Type: "Stepper", ID: "step1", Props: map[string]interface{}{}}
	in := NewInspector()
	in.SetSelection(node)
	var commits [][3]string
	intFieldTestHost(in, &commits)

	row := completedThroughRow(t, in)
	if len(row.Cells) != 2 {
		t.Fatalf("CompletedThrough row should carry name + value cells, got %d", len(row.Cells))
	}
	wrap, ok := row.Cells[1].(*core.BaseWidget)
	if !ok {
		t.Fatalf("CompletedThrough cell = %T, want the number-plus-picker row", row.Cells[1])
	}
	var ti *inputs.TextInput
	var pick *inputs.ComboBox
	for _, ch := range wrap.Children() {
		switch w := ch.(type) {
		case *inputs.TextInput:
			ti = w
		case *inputs.ComboBox:
			pick = w
		}
	}
	if ti == nil || pick == nil {
		t.Fatalf("CompletedThrough cell holds text=%v picker=%v, want both in one row", ti != nil, pick != nil)
	}
	if !comboHasOption(pick, "stage") {
		t.Errorf("CompletedThrough picker offers %v, want the int column stage", pick.Options())
	}

	// Typing a number writes the static int prop.
	ti.SetText("2")
	if got := node.Props["CompletedThrough"]; got != 2 {
		t.Errorf("typing 2 wrote Props[CompletedThrough] = %v (%T), want int 2", got, got)
	}
	if len(commits) != 0 {
		t.Errorf("static typing committed bindings %v, want none", commits)
	}

	// Picking the int column commits the binding; clearing commits "".
	// (Drive the picker the way a user does — type the option in the
	// trigger and settle it — since SetValue only seeds, never publishes.)
	pick.Trigger().SetText("stage")
	pick.CommitPendingText()
	if len(commits) != 1 || commits[0] != [3]string{"step1", "CompletedThrough", "stage"} {
		t.Fatalf("picking stage committed %v, want one (step1, CompletedThrough, stage)", commits)
	}
	pick.ClearSelection()
	if len(commits) != 2 || commits[1] != [3]string{"step1", "CompletedThrough", ""} {
		t.Fatalf("clearing committed %v, want a second (step1, CompletedThrough, \"\")", commits)
	}
}
