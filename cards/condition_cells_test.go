package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestConditionNameCellChildIDs pins the name-cell template: the label
// always, the ⊕ trailing it only when offered — declared once in Build,
// toggled with SetVisible.
func TestConditionNameCellChildIDs(t *testing.T) {
	useLightTheme()

	with := NewConditionNameCell("t-nc")
	with.SetLabel("Status")
	with.SetAddVisible(true)
	kids := with.Children()
	if len(kids) != 2 {
		t.Fatalf("name cell children = %d, want label + add", len(kids))
	}
	if kids[0].ID() != "t-nc-label" || kids[1].ID() != "t-nc-add" {
		t.Errorf("name cell child ids = %q, %q, want t-nc-label + t-nc-add", kids[0].ID(), kids[1].ID())
	}
	if !with.AddVisible() {
		t.Error("the ⊕ must show once offered")
	}

	bare := NewConditionNameCell("t-nc-bare")
	bare.SetLabel("Status")
	if bare.AddVisible() {
		t.Error("a field with nothing to compare shows the bare label, never a dead ⊕")
	}
	if got := core.FindByID(bare, "t-nc-bare-label"); got == nil {
		t.Error("the label keeps its stable id without the ⊕")
	}
	if got := core.FindByID(bare, "t-nc-bare-add"); got == nil {
		t.Error("the ⊕ declares in Build and hides, it is never unmounted")
	}
}

// TestConditionNameCellBinding pins the fieldConditions binding over the
// card: the cell shows the passed label's text, and its ⊕ fires the
// passed button's click (which carries the add).
func TestConditionNameCellBinding(t *testing.T) {
	useLightTheme()

	fc := refsTestFC(nil, true)
	fired := false
	add := inputs.NewButton("t-add", "")
	add.SubscribeClicked(func() { fired = true })
	w := fc.nameCell("t-nc", inputs.NewLabel("t-name", "Status"), add)
	lbl, ok := core.FindByID(w, "t-nc-label").(*inputs.Label)
	if !ok || lbl == nil {
		t.Fatal("the name cell must carry the label under its stable id")
	}
	if lbl.Text != "Status" {
		t.Errorf("label text = %q, want the field name", lbl.Text)
	}
	btn, ok := core.FindByID(w, "t-nc-add").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("the name cell must carry the ⊕ under its stable id")
	}
	if !btn.IsVisible() {
		t.Error("a field with refs must offer the ⊕")
	}
	btn.TriggerClick()
	if !fired {
		t.Error("the cell's ⊕ must fire the add it was bound with")
	}

	plain := fc.nameCell("t-nc-plain", inputs.NewLabel("t-name-plain", "Status"), nil)
	if got := core.FindByID(plain, "t-nc-plain-add").(*inputs.Button); got.IsVisible() {
		t.Error("a nil ⊕ must hide the cell's add button")
	}
}

// TestConditionEditorBodyActionIDs pins the editor template through its
// three shapes: both movers plus Remove (a middle row where the picker is
// hidden), Remove alone (a stranded row's way out), and no actions (the
// hint stands alone with no actions host shown).
func TestConditionEditorBodyActionIDs(t *testing.T) {
	useLightTheme()

	visible := func(w core.Widget, id string) bool {
		v, ok := core.FindByID(w, id).(interface{ IsVisible() bool })
		return ok && v != nil && v.IsVisible()
	}

	full := NewConditionEditorBody("t-full")
	full.SetUpVisible(true)
	full.SetDownVisible(true)
	full.SetRemoveVisible(true)
	for _, id := range []string{"t-full-norefs", "t-full-cond", "t-full-actions", "t-full-up", "t-full-down", "t-full-spacer", "t-full-remove"} {
		if core.FindByID(full, id) == nil {
			t.Errorf("full editor misses child %q", id)
		}
	}
	for _, id := range []string{"t-full-up", "t-full-down", "t-full-spacer", "t-full-remove", "t-full-actions"} {
		if !visible(full, id) {
			t.Errorf("full editor must show %q", id)
		}
	}

	one := NewConditionEditorBody("t-one")
	one.SetRemoveVisible(true)
	if !visible(one, "t-one-remove") || !visible(one, "t-one-actions") {
		t.Error("Remove alone must show the button and its host")
	}
	if visible(one, "t-one-up") || visible(one, "t-one-down") {
		t.Error("a single move must not offer the other direction")
	}

	none := NewConditionEditorBody("t-none")
	if visible(none, "t-none-actions") {
		t.Error("no actions must hide the actions host")
	}
	if visible(none, "t-none-norefs") {
		t.Error("the Condition shows until the host swaps in the hint")
	}
	if !visible(none, "t-none-cond") {
		t.Error("the Condition shows until the host swaps in the hint")
	}
	none.ShowHint(true)
	if !visible(none, "t-none-norefs") || visible(none, "t-none-cond") {
		t.Error("ShowHint must swap the Condition for the empty-schema hint")
	}
}
