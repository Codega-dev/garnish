package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"
)

// TestBuildTableCard_RendersFieldsSection verifies the TableCard surfaces a
// single "fields" section. Functions and subscribers, which the prior
// incarnation also rendered, are intentionally out of scope — they still
// round-trip through save/load but no longer occupy the inline UI.
func TestBuildTableCard_RendersFieldsSection(t *testing.T) {
	tab := &models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{{Name: "id", Type: "int64"}},
	}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, CardCallbacks{})
	if w == nil {
		t.Fatal("BuildTableCard returned nil")
	}
	if core.FindByID(w, "uml_card_T_hdr_text") == nil {
		t.Fatal("expected editable header text widget for T")
	}
	if core.FindByID(w, "uml_card_T_body0") == nil {
		t.Fatal("expected fields section body for T")
	}
	if core.FindByID(w, "uml_card_T_body1") != nil {
		t.Error("only the fields section should render now")
	}
}

func TestBuildFileCard_OmitsFunctionAndSubscriberSections(t *testing.T) {
	f := &models.File{NodeID: "F", Name: "Avatar"}
	w := BuildFileCard(f, CardCallbacks{})
	if core.FindByID(w, "uml_card_F_body0") == nil {
		t.Fatal("expected fields section")
	}
	if core.FindByID(w, "uml_card_F_body1") != nil {
		t.Error("file card should not render a second section")
	}
}

// TestTableCard_CellEditWritesThroughToProject drives the field grid's
// name cell — committing through the declared Name editor — and confirms
// the edit lands in the bound models.Table via the card's FieldChanged
// binding.
func TestTableCard_CellEditWritesThroughToProject(t *testing.T) {
	tab := &models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{{Name: "id", Type: "int64"}},
	}
	mutated := 0
	cb := CardCallbacks{OnMutate: func() { mutated++ }}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, cb)
	layoutCard(w)

	grid, ok := core.FindByID(w, "uml_T_fields").(*inputs.Tree)
	if !ok || grid == nil {
		t.Fatalf("field grid uml_T_fields not found, got %T", core.FindByID(w, "uml_T_fields"))
	}
	var target *inputs.TreeNode
	for _, n := range grid.VisibleNodes() {
		if n.Label == "id" {
			target = n
		}
	}
	if target == nil {
		t.Fatal("field row id not found in grid")
	}
	fu, ok := grid.Mutator.(inputs.FieldUpdater)
	if !ok {
		t.Fatal("grid Mutator does not implement inputs.FieldUpdater")
	}
	fu.UpdateField(target, "name", "x")

	if tab.Fields[0].Name != "x" {
		t.Errorf("field name not written through; got %q", tab.Fields[0].Name)
	}
	if mutated < 1 {
		t.Errorf("expected OnMutate fired after a cell edit, got %d", mutated)
	}
}

// TestTableCard_AddFieldPersistsToProject confirms the card's AddField —
// the path the grid's "+ Add row" affordance drives — mirrors into the
// bound models.Table. The card self-rebuilds, so OnRebuild stays unfired.
func TestTableCard_AddFieldPersistsToProject(t *testing.T) {
	tab := &models.Table{NodeID: "T", Name: "Teacher"}
	rebuilt := 0
	mutated := 0
	cb := CardCallbacks{
		OnMutate:  func() { mutated++ },
		OnRebuild: func(string, core.Widget) { rebuilt++ },
	}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, cb)
	w.AddField(models.TableField{Name: "email", Type: "string"})

	if len(tab.Fields) != 1 {
		t.Fatalf("expected 1 field after AddField, got %d", len(tab.Fields))
	}
	if tab.Fields[0].Name != "email" {
		t.Errorf("field name = %q, want email", tab.Fields[0].Name)
	}
	if rebuilt != 0 {
		t.Errorf("expected OnRebuild not fired (TableCard self-rebuilds), got %d", rebuilt)
	}
	if mutated != 1 {
		t.Errorf("expected OnMutate fired once, got %d", mutated)
	}
}

// TestTableCard_RemoveFieldPersistsToProject confirms RemoveField — the
// path the grid's hover ✕ drives — mirrors into the bound models.Table.
func TestTableCard_RemoveFieldPersistsToProject(t *testing.T) {
	tab := &models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{
			{Name: "first", Type: "string"},
			{Name: "second", Type: "int"},
		},
	}
	mutated := 0
	cb := CardCallbacks{OnMutate: func() { mutated++ }}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, cb)
	w.RemoveField(0)

	if len(tab.Fields) != 1 {
		t.Fatalf("expected 1 field after RemoveField, got %d (%+v)", len(tab.Fields), tab.Fields)
	}
	if tab.Fields[0].Name != "second" {
		t.Errorf("expected 'second' to remain, got %q", tab.Fields[0].Name)
	}
	if mutated < 1 {
		t.Errorf("expected OnMutate fired after remove, got %d", mutated)
	}
}

// TestTableCard_FieldGridLaysOut verifies the field grid is present and
// lays out to a usable size — readable columns, non-zero height.
func TestTableCard_FieldGridLaysOut(t *testing.T) {
	tab := &models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{
			{Name: "id", Type: "int64"},
			{Name: "name", Type: "string"},
		},
	}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, CardCallbacks{})
	grid := core.FindByID(w, "uml_T_fields")
	if grid == nil {
		t.Fatal("field grid uml_T_fields not found")
	}
	layoutCard(w)
	b := grid.Base().Bounds()
	if b.W < 100 {
		t.Errorf("field grid width %d too narrow for the column set", b.W)
	}
	if b.H < 40 {
		t.Errorf("field grid height %d too short for a header + rows", b.H)
	}
}

// TestBuildTableCard_HeaderIsEditable verifies the header swaps to a text
// input on click and writes back to t.Name on commit.
func TestBuildTableCard_HeaderIsEditable(t *testing.T) {
	tab := &models.Table{
		NodeID: "T",
		Name:   "Table",
		Fields: []models.TableField{{Name: "id", Type: "int64"}},
	}
	mutated := 0
	cb := CardCallbacks{OnMutate: func() { mutated++ }}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, cb)

	hdr, ok := core.FindByID(w, "uml_card_T_hdr_text").(*uml.EditableLabel)
	if !ok || hdr == nil {
		t.Fatalf("expected EditableLabel at uml_card_T_hdr_text, got %T", core.FindByID(w, "uml_card_T_hdr_text"))
	}
	commitEditableLabel(t, hdr, "User")
	if tab.Name != "User" {
		t.Errorf("Name = %q after commit, want User", tab.Name)
	}
	if mutated != 1 {
		t.Errorf("expected OnMutate fired once after rename, got %d", mutated)
	}
}

// TestBuildTableCard_DeleteButton_HiddenWhenNoCallback enforces the "no
// dead controls" rule: the trailing delete affordance only appears when
// the card builder has a way to act on a request.
func TestBuildTableCard_DeleteButton_HiddenWhenNoCallback(t *testing.T) {
	tab := &models.Table{NodeID: "T", Name: "Users"}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, CardCallbacks{})
	if got := core.FindByID(w, "uml_card_T_hdr_del"); got != nil {
		t.Errorf("delete button should be hidden when OnRequestDelete is nil; got %T", got)
	}
}

// TestBuildTableCard_DeleteButton_FiresRequestDelete verifies the trailing
// header IconButton invokes OnRequestDelete with the node's id and name.
func TestBuildTableCard_DeleteButton_FiresRequestDelete(t *testing.T) {
	// Use "Orders" — a non-framework table so the read-only guard doesn't fire.
	tab := &models.Table{NodeID: "T", Name: "Orders"}
	var gotID, gotName string
	cb := CardCallbacks{OnRequestDelete: func(id, name string) {
		gotID, gotName = id, name
	}}
	w := BuildTableCard(*tab, func() *models.Table { return tab }, cb)

	btn, ok := core.FindByID(w, "uml_card_T_hdr_del").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatalf("expected IconButton at uml_card_T_hdr_del, got %T",
			core.FindByID(w, "uml_card_T_hdr_del"))
	}
	btn.TriggerClick()
	if gotID != "T" || gotName != "Orders" {
		t.Errorf("OnRequestDelete = (%q, %q), want (T, Orders)", gotID, gotName)
	}
}

func TestReorderFields_Move(t *testing.T) {
	fields := []models.TableField{
		{Name: "a"}, {Name: "b"}, {Name: "c"},
	}
	got := reorderFields(fields, 0, 2)
	want := []string{"b", "c", "a"}
	for i, w := range want {
		if got[i].Name != w {
			t.Errorf("reorder(0,2)[%d] = %q, want %q (full: %v)", i, got[i].Name, w, got)
		}
	}

	got = reorderFields([]models.TableField{{Name: "a"}, {Name: "b"}, {Name: "c"}}, 2, 0)
	want = []string{"c", "a", "b"}
	for i, w := range want {
		if got[i].Name != w {
			t.Errorf("reorder(2,0)[%d] = %q, want %q (full: %v)", i, got[i].Name, w, got)
		}
	}
}

func TestReorderFields_NoOpForOutOfRange(t *testing.T) {
	fields := []models.TableField{{Name: "a"}, {Name: "b"}}
	got := reorderFields(fields, -1, 5)
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("expected unchanged slice, got %+v", got)
	}
}

func TestRemoveField_DropsAtIndex(t *testing.T) {
	fields := []models.TableField{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	got := removeField(fields, 1)
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "c" {
		t.Errorf("removeField(1) = %+v, want [a c]", got)
	}
	got = removeField(fields, 99) // out of range — no-op
	if len(got) != 3 {
		t.Errorf("removeField(99) should be a no-op, got %+v", got)
	}
}

// layoutCard measures and lays out a card so its field grid materialises
// its cell widgets (the Tree builds cells lazily at layout time).
func layoutCard(w core.Widget) {
	w.Base().Measure(render.Constraints{MaxW: 900, MaxH: 600})
	w.Base().Layout(render.Rect{X: 0, Y: 0, W: 900, H: 600})
}

// commitEditableLabel drives the EditableLabel through enter / commit
// without touching internals directly. Click the inner label to enter
// edit (matches the dispatcher path), then drive Enter on the now-
// visible input.
func commitEditableLabel(t *testing.T, el *uml.EditableLabel, value string) {
	t.Helper()
	lbl, ok := core.FindByID(el, el.ID()+"_lbl").(*inputs.Label)
	if !ok || lbl == nil {
		t.Fatalf("inner label not found for %s", el.ID())
	}
	lbl.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft})
	if !el.Editing() {
		t.Fatalf("click should have entered edit mode for %s", el.ID())
	}
	in, ok := core.FindByID(el, el.ID()+"_in").(*inputs.TextInput)
	if !ok || in == nil {
		t.Fatalf("inner TextInput not found for %s after enter-edit", el.ID())
	}
	in.SetText(value)
	in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
}
