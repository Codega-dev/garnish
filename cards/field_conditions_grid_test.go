package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
)

type gridTestCounts struct {
	reloads    int
	lastExpand data.Key
}

func gridTestFC(t *testing.T) (*fieldConditions, *gridTestCounts) {
	t.Helper()
	store := map[string][]catalog.Conditional{}
	counts := &gridTestCounts{}
	fc := &fieldConditions{
		prefix: "fc",
		get: func(field string) []catalog.Conditional {
			cur := store[field]
			out := make([]catalog.Conditional, len(cur))
			copy(out, cur)
			return out
		},
		set: func(field string, rows []catalog.Conditional) {
			store[field] = append([]catalog.Conditional(nil), rows...)
		},
		schema: func(string) predicate.Schema {
			return predicate.SliceSchema([]predicate.Field{{Ref: "status", Kind: predicate.KindText}})
		},
		reload: func() { counts.reloads++ },
		expand: func(key data.Key) { counts.lastExpand = key },
	}
	return fc, counts
}

func noteSpec() catalog.FieldSpec {
	spec := catalog.FieldSpec{Name: "Note", Type: catalog.FieldString, Default: ""}
	spec.Get = func(core.Widget) any { return "" }
	spec.Set = func(core.Widget, any) {}
	return spec
}

// gridCellID is a grid cell id: for row key k and cell suffix, "fc-grid-" + k + "-" + suffix.
func gridCellID(key, suffix string) string {
	return "fc-grid-" + key + "-" + suffix
}

func TestFieldConditionsDecorate(t *testing.T) {
	useLightTheme()
	fc, _ := gridTestFC(t)
	fill, ok := catalog.FieldSpecFor("Tree", "RowFill")
	if !ok {
		t.Fatal("RowFill spec not found")
	}
	row := inputs.PropertyRow{Key: data.Key("sf:RowFill"), Field: fill, Value: fill.Default}
	got := fc.decorate(row, "RowFill", fill)
	if got.Kind != inputs.PropertyValue {
		t.Errorf("Kind = %v; want PropertyValue", got.Kind)
	}
	if len(got.Actions) != 1 || got.Actions[0] != condActionAdd {
		t.Errorf("Actions = %v; want [%s]", got.Actions, condActionAdd)
	}
	fc.add("RowFill", data.Key("sf:RowFill"), "c")
	fc.add("RowFill", data.Key("sf:RowFill"), "c")
	got = fc.decorate(row, "RowFill", fill)
	if got.Kind != inputs.PropertyNote {
		t.Errorf("Kind = %v; want PropertyNote", got.Kind)
	}
	if got.Note != "2 conditions" {
		t.Errorf("Note = %q; want %q", got.Note, "2 conditions")
	}
	if !got.HasKids {
		t.Error("a field with conditions must HasKids")
	}
	if len(got.Actions) != 1 || got.Actions[0] != condActionAdd {
		t.Errorf("Actions = %v; want [%s]", got.Actions, condActionAdd)
	}
	fcEmpty := refsTestFC(predicate.SliceSchema(nil), false)
	gotEmpty := fcEmpty.decorate(row, "RowFill", fill)
	if len(gotEmpty.Actions) != 0 {
		t.Errorf("Actions = %v; want none", gotEmpty.Actions)
	}
	variant := catalog.FieldSpec{Name: "Variant", Type: catalog.FieldEnum}
	unchanged := inputs.PropertyRow{Key: data.Key("v:V"), Field: variant}
	gotV := fc.decorate(unchanged, "Variant", variant)
	if gotV.Key != unchanged.Key || gotV.Kind != inputs.PropertyValue || gotV.Actions != nil {
		t.Error("a spec named Variant is returned unchanged")
	}
	mut := inputs.PropertyRow{Key: data.Key("k"), Field: fill, Actions: []string{"keep"}}
	gotM := fc.decorate(mut, "RowFill", fill)
	if len(mut.Actions) != 1 || mut.Actions[0] != "keep" {
		t.Error("the input row's Actions slice is mutated")
	}
	if len(gotM.Actions) != 2 || gotM.Actions[0] != "keep" || gotM.Actions[1] != condActionAdd {
		t.Errorf("got.Actions = %v; want [keep add-condition]", gotM.Actions)
	}
}

func TestFieldConditionsKidRows(t *testing.T) {
	useLightTheme()
	fc, _ := gridTestFC(t)
	spec := noteSpec()
	cond0 := catalog.Conditional{When: "status = overdue", Value: "a"}
	cond1 := catalog.Conditional{When: blankWhen(), Value: "b"}
	fc.set("Note", []catalog.Conditional{cond0, cond1})
	otherwise := inputs.PropertyRow{Field: spec, Value: "plain", Toggle: inputs.ToggleOn, Actions: []string{"x"}}
	rows := fc.kidRows("Note", data.Key("f:Note"), spec, func(s string) any { return s }, otherwise)
	wantKeys := []data.Key{"f:Note/c0", "f:Note/c0/use", "f:Note/c1", "f:Note/c1/use", "f:Note/otherwise"}
	wantKinds := []inputs.PropertyRowKind{inputs.PropertyCommand, inputs.PropertyValue, inputs.PropertyCommand, inputs.PropertyValue, inputs.PropertyValue}
	wantLabels := []string{"when", "use", "when", "use", "otherwise"}
	if len(rows) != len(wantKeys) {
		t.Fatalf("kid rows = %d; want %d", len(rows), len(wantKeys))
	}
	for i, r := range rows {
		if r.Key != wantKeys[i] {
			t.Errorf("row %d key = %s; want %s", i, r.Key, wantKeys[i])
		}
		if r.Kind != wantKinds[i] {
			t.Errorf("row %d kind = %v; want %v", i, r.Kind, wantKinds[i])
		}
		if r.Label != wantLabels[i] {
			t.Errorf("row %d label = %q; want %q", i, r.Label, wantLabels[i])
		}
		if !r.Muted {
			t.Errorf("row %d must be Muted", i)
		}
		if r.Toggle != inputs.ToggleNone {
			t.Errorf("row %d toggle = %v; want ToggleNone", i, r.Toggle)
		}
	}
	schema := predicate.SliceSchema([]predicate.Field{{Ref: "status", Kind: predicate.KindText}})
	if want := conditionReading(conditionSummary(cond0.When, schema)); rows[0].Note != want {
		t.Errorf("row 0 note = %q; want %q", rows[0].Note, want)
	}
	if want := conditionReading(conditionSummary(cond1.When, schema)); rows[2].Note != want {
		t.Errorf("row 2 note = %q; want %q", rows[2].Note, want)
	}
	if rows[1].Value != "a" || rows[3].Value != "b" {
		t.Errorf("use values = %v, %v; want a, b", rows[1].Value, rows[3].Value)
	}
	if rows[4].Value != "plain" {
		t.Errorf("otherwise value = %v; want plain", rows[4].Value)
	}
	if rows[4].Actions != nil {
		t.Errorf("otherwise actions = %v; want nil", rows[4].Actions)
	}
}

func TestFieldConditionsHandlers(t *testing.T) {
	useLightTheme()
	pd := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(pd) })
	dispatch.ActiveDispatcher().AttachPopupLayer(popup.NewLayer())
	fc, counts := gridTestFC(t)
	cond0 := catalog.Conditional{When: "status = overdue", Value: "a"}
	cond1 := catalog.Conditional{When: blankWhen(), Value: "b"}
	fc.set("Note", []catalog.Conditional{cond0, cond1})

	ev := inputs.PropertyEdited{Key: data.Key("f:Note/c1/use"), Field: "Note", Value: "z"}
	if !fc.handleEdit(ev, func(v any) string { return v.(string) }) {
		t.Fatal("handleEdit on f:Note/c1/use should be true")
	}
	got := fc.get("Note")
	if len(got) != 2 || got[1].Value != "z" {
		t.Fatalf("condition 1 value = %v; want z", got[1].Value)
	}
	if counts.reloads != 0 {
		t.Fatalf("reload count = %d; want 0", counts.reloads)
	}
	if fc.handleEdit(inputs.PropertyEdited{Key: data.Key("f:Note/otherwise"), Field: "Note", Value: "x"}, func(v any) string { return v.(string) }) {
		t.Error("handleEdit on f:Note/otherwise should be false")
	}
	if fc.handleEdit(inputs.PropertyEdited{Key: data.Key("f:Note"), Field: "Note", Value: "x"}, func(v any) string { return v.(string) }) {
		t.Error("handleEdit on f:Note should be false")
	}
	if !fc.handleAction(inputs.PropertyActionEvent{Key: data.Key("f:Note"), Action: condActionAdd}, func(string) string { return "seed" }) {
		t.Fatal("handleAction add-condition should be true")
	}
	got = fc.get("Note")
	if len(got) != 3 || got[2].Value != "seed" {
		t.Fatalf("added condition value = %v; want seed", got[2].Value)
	}
	if counts.reloads != 1 {
		t.Fatalf("reload count = %d; want 1", counts.reloads)
	}
	if counts.lastExpand != data.Key("f:Note") {
		t.Fatalf("lastExpand = %s; want f:Note", counts.lastExpand)
	}
	if fc.handleAction(inputs.PropertyActionEvent{Key: data.Key("f:Note"), Action: "delete"}, func(string) string { return "seed" }) {
		t.Error("handleAction with delete should be false")
	}
	anchor := core.NewBaseWidget("anchor")
	anchor.SetBounds(render.Rect{W: 100, H: 20})
	if !fc.handleActivated(inputs.PropertyActivated{Key: data.Key("f:Note/c0"), Anchor: anchor}) {
		t.Fatal("handleActivated on f:Note/c0 should be true")
	}
	if fc.open == nil {
		t.Fatal("fc.open should be set")
	}
	t.Cleanup(func() { fc.open.Dismiss() })
	if fc.handleActivated(inputs.PropertyActivated{Key: data.Key("f:Note/c0/use"), Anchor: anchor}) {
		t.Error("handleActivated on f:Note/c0/use should be false")
	}
}

func TestFieldConditionsGridRowsFollowTheStore(t *testing.T) {
	useLightTheme()
	fc, _ := gridTestFC(t)
	spec := noteSpec()
	base := inputs.PropertyRow{Key: data.Key("f:Note"), Label: "Note", Field: spec, Value: "plain"}
	rows := func() []inputs.PropertyRow {
		return []inputs.PropertyRow{fc.decorate(base, "Note", spec)}
	}
	kids := func(parent data.Key) []inputs.PropertyRow {
		if parent != data.Key("f:Note") || len(fc.get("Note")) == 0 {
			return nil
		}
		return fc.kidRows("Note", parent, spec, func(s string) any { return s }, base)
	}
	src := newPropertyFuncSource(rows, kids)
	grid := inputs.NewPropertyGrid("fc-grid")
	grid.SetActions([]inputs.PropertyAction{condAction})
	grid.SetSource(src)
	for i := 0; i < 3; i++ {
		fc.add("Note", data.Key("f:Note"), "v")
	}
	src.Reload()
	grid.ExpandKey("f:Note")
	grid.Layout(render.Rect{W: 600, H: 600})
	ids := collectChildIDs(grid)
	for _, id := range []string{
		gridCellID("f:Note", "name"),
		gridCellID("f:Note", "val"),
		"fc-grid-f:Note-act-add-condition",
		gridCellID("f:Note/c0", "name"),
		gridCellID("f:Note/c0/use", "val"),
		gridCellID("f:Note/c1", "name"),
		gridCellID("f:Note/c1/use", "val"),
		gridCellID("f:Note/c2", "name"),
		gridCellID("f:Note/c2/use", "val"),
		gridCellID("f:Note/otherwise", "name"),
	} {
		if !ids[id] {
			t.Errorf("missing grid id %q", id)
		}
	}
	fc.remove("Note", 1)
	fc.remove("Note", 1)
	src.Reload()
	grid.ExpandKey("f:Note")
	grid.Layout(render.Rect{W: 600, H: 600})
	ids = collectChildIDs(grid)
	for _, id := range []string{gridCellID("f:Note/c0", "name"), gridCellID("f:Note/c0/use", "val")} {
		if !ids[id] {
			t.Errorf("missing grid id %q", id)
		}
	}
	for id := range ids {
		if strings.Contains(id, "/c1") || strings.Contains(id, "/c2") {
			t.Errorf("stale id %q", id)
		}
	}
	fc.remove("Note", 0)
	src.Reload()
	grid.ExpandKey("f:Note")
	grid.Layout(render.Rect{W: 600, H: 600})
	ids = collectChildIDs(grid)
	if !ids[gridCellID("f:Note", "val")] {
		t.Error("the plain row's value cell must remain")
	}
	for id := range ids {
		if strings.Contains(id, "/c0") || strings.Contains(id, "/otherwise") {
			t.Errorf("stale id %q", id)
		}
	}
}
