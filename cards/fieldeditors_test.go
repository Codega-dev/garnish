package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestListEditor_StampsOneRowPerItem pins the stamped list editor: the
// container holds exactly one stamped row per item plus the pinned add
// affordance, and typing into a row joins back without disturbing its
// siblings (no rebuild, so focus never drops).
func TestListEditor_StampsOneRowPerItem(t *testing.T) {
	var got string
	ed := listEditor("le-stamp", []string{"a", "b", "c"}, func(joined string) { got = joined })
	box, ok := ed.(*inputs.Container)
	if !ok || box == nil {
		t.Fatal("listEditor must return its stamped container")
	}
	// Three item rows plus the trailing add button.
	if n := len(box.Children()); n != 4 {
		t.Fatalf("stamped children = %d, want 3 rows + add", n)
	}
	// Every item renders its text input.
	for _, key := range []string{"s1", "s2", "s3"} {
		ti, _ := core.FindByID(box, "le-stamp-item-"+key).(*inputs.TextInput)
		if ti == nil {
			t.Errorf("stamped row %s missing its text input", key)
		}
	}
	// Typing in the middle row joins back; the row count is untouched.
	mid, _ := core.FindByID(box, "le-stamp-item-s2").(*inputs.TextInput)
	if mid == nil {
		t.Fatal("middle row missing")
	}
	mid.SetText("B")
	if got != "a, B, c" {
		t.Errorf("joined = %q, want %q", got, "a, B, c")
	}
	if n := len(box.Children()); n != 4 {
		t.Errorf("stamped children after edit = %d, want rows untouched", n)
	}
	// Delete drops exactly that row; the survivors keep their editors.
	del, _ := core.FindByID(box, "le-stamp-del-s1").(*inputs.Button)
	if del == nil {
		t.Fatal("delete button missing")
	}
	del.TriggerClick()
	if got != "B, c" {
		t.Errorf("joined after delete = %q, want %q", got, "B, c")
	}
	if n := len(box.Children()); n != 3 {
		t.Errorf("stamped children after delete = %d, want 2 rows + add", n)
	}
	if _, ok := core.FindByID(box, "le-stamp-item-s1").(*inputs.TextInput); ok {
		t.Error("deleted row still stamped")
	}
	if keep, _ := core.FindByID(box, "le-stamp-item-s2").(*inputs.TextInput); keep == nil || keep.Text() != "B" {
		t.Error("surviving row lost its editor or its edit")
	}
}
