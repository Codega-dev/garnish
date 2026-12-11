package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func fieldNodeByLabel(t *testing.T, grid *inputs.Tree, label string) *inputs.TreeNode {
	t.Helper()
	for _, n := range grid.VisibleNodes() {
		if n.Label == label {
			return n
		}
	}
	t.Fatalf("no visible node labelled %q", label)
	return nil
}

func gridLabels(grid *inputs.Tree) []string {
	var out []string
	for _, n := range grid.VisibleNodes() {
		out = append(out, n.Label)
	}
	return out
}

// TestTableCard_FieldGridEditsWriteBack drives the declared column editors
// end to end: edits commit through the host Mutator into tc.fields with
// one FieldChange each, the locked id row refuses edits, DeleteRow drops
// the row, and a read-only card declares no editors.
func TestTableCard_FieldGridEditsWriteBack(t *testing.T) {
	tc := NewTableCard(models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{
			{Name: "email", Type: "string"},
			{Name: "kind", Type: "string"},
			{Name: "plan_id", Type: "uuid.UUID"},
		},
	})
	layoutTableCard(tc)

	grid, ok := core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree")
	}
	if got := gridLabels(grid); !equalLabels(got, []string{"id", "email", "kind", "plan_id"}) {
		t.Fatalf("labels = %v, want [id email kind plan_id]", got)
	}

	// The Type column offers uuid.UUID (imported foreign keys carry it).
	typeCol := -1
	for i, c := range grid.Columns() {
		if c.Field == "type" {
			typeCol = i
			found := false
			for _, o := range c.Editor.Options {
				if o == "uuid.UUID" {
					found = true
				}
			}
			if !found {
				t.Errorf("Type column options = %v, want to contain uuid.UUID", c.Editor.Options)
			}
		}
	}
	if typeCol < 0 {
		t.Fatal("no column with Field type")
	}

	// The id row is locked.
	idNode := fieldNodeByLabel(t, grid, "id")
	if !idNode.Disabled {
		t.Error("id row Disabled = false, want true")
	}
	if !idNode.NoDelete {
		t.Error("id row NoDelete = false, want true")
	}

	var got []FieldChange
	tc.SubscribeFieldChanged(func(c FieldChange) { got = append(got, c) })
	fu, ok := grid.Mutator.(inputs.FieldUpdater)
	if !ok {
		t.Fatal("grid Mutator does not implement inputs.FieldUpdater")
	}

	// Committing name = mail on email publishes FieldChangeName.
	fu.UpdateField(fieldNodeByLabel(t, grid, "email"), "name", "mail")
	if len(got) != 1 {
		t.Fatalf("published %d changes after rename, want 1", len(got))
	}
	if got[0].Index != 0 || got[0].What != FieldChangeName {
		t.Errorf("change = %+v, want Index 0 What FieldChangeName", got[0])
	}
	layoutTableCard(tc)
	grid, _ = core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if _, ok := tc.AnchorY("mail"); !ok {
		t.Error("AnchorY(mail) = false after rename + layout, want true")
	}

	// Toggling unique on kind publishes FieldChangeModifier with Unique.
	fu, _ = grid.Mutator.(inputs.FieldUpdater)
	fu.UpdateField(fieldNodeByLabel(t, grid, "kind"), "unique", "true")
	if len(got) != 2 {
		t.Fatalf("published %d changes after toggle, want 2", len(got))
	}
	if got[1].What != FieldChangeModifier || !got[1].Field.Unique {
		t.Errorf("change = %+v, want FieldChangeModifier with Unique true", got[1])
	}

	// An UpdateField on the id row publishes nothing.
	before := len(got)
	fu.UpdateField(fieldNodeByLabel(t, grid, "id"), "name", "nope")
	if len(got) != before {
		t.Errorf("id-row edit published %d changes, want none", len(got)-before)
	}

	// DeleteRow on kind leaves mail plan_id.
	layoutTableCard(tc)
	grid, _ = core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	grid.Mutator.DeleteRow(fieldNodeByLabel(t, grid, "kind"))
	layoutTableCard(tc)
	grid, _ = core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	var names []string
	for _, f := range tc.Table().Fields {
		names = append(names, f.Name)
	}
	if !equalLabels(names, []string{"mail", "plan_id"}) {
		t.Errorf("fields = %v, want [mail plan_id]", names)
	}
	if got := gridLabels(grid); !equalLabels(got, []string{"id", "mail", "plan_id"}) {
		t.Errorf("labels = %v, want [id mail plan_id]", got)
	}

	// Removing the remaining two leaves only id.
	tc.RemoveField(1)
	tc.RemoveField(0)
	layoutTableCard(tc)
	grid, _ = core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if got := gridLabels(grid); !equalLabels(got, []string{"id"}) {
		t.Errorf("labels = %v, want [id]", got)
	}

	// A read-only card has no column with an Editor and Deletable false.
	ro := NewTableCard(models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{{Name: "email", Type: "string"}},
	})
	ro.SetReadOnly(true)
	layoutTableCard(ro)
	roGrid, ok := core.FindByID(ro, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("read-only uml_T_fields is not a *inputs.Tree")
	}
	for _, c := range roGrid.Columns() {
		if c.Editor.Kind != inputs.EditNone {
			t.Errorf("read-only column %q has Editor Kind %v, want EditNone", c.Title, c.Editor.Kind)
		}
	}
	if roGrid.Deletable {
		t.Error("read-only grid Deletable = true, want false")
	}
}
