package pages

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func thiVisible(t *testing.T, root core.Widget, id string) bool {
	t.Helper()
	w := core.FindByID(root, id)
	if w == nil {
		return false
	}
	v, ok := w.(interface{ IsVisible() bool })
	if !ok {
		t.Fatalf("%s (%T) has no IsVisible", id, w)
	}
	return v.IsVisible()
}

// TestTabHeaderInspectorStampsMenuItems: an action entry's menu items stamp
// from the declared ip-menu-item row; edits, deletes and adds write back
// through the card's item wires. The empty, spacer and tab states show only
// their own controls.
func TestTabHeaderInspectorStampsMenuItems(t *testing.T) {
	btn := func(id, text string) models.NodeJSON {
		return models.NodeJSON{Type: "Button", ID: id, Props: map[string]interface{}{"text": text}}
	}
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"action"},
			"tabLabels": []interface{}{"Menu"},
		},
		Children: []models.NodeJSON{{
			Type:     "Container",
			ID:       "menu",
			Children: []models.NodeJSON{btn("m1", "a"), btn("m2", "b"), btn("m3", "c")},
		}},
	}
	changes := 0
	body := RenderTabHeaderInspectorBody(parent, 0, nil, func() { changes++ }, nil, nil)
	if !thiVisible(t, body, "ip-menu-items") {
		t.Fatal("ip-menu-items hidden for an action entry")
	}
	rows := core.FindByID(body, "ip-menu-items-rows").(*inputs.Container)
	inputsOf := func() []*inputs.TextInput {
		var out []*inputs.TextInput
		for _, r := range rows.Children() {
			if ti, ok := core.FindByID(r, "ip-menu-item-text").(*inputs.TextInput); ok {
				out = append(out, ti)
			}
		}
		return out
	}
	texts := func() []string {
		out := []string{}
		for _, ti := range inputsOf() {
			out = append(out, ti.Text())
		}
		return out
	}
	menuTexts := func() []string {
		out := []string{}
		for _, c := range parent.Children[0].Children {
			s, _ := c.Props["text"].(string)
			out = append(out, s)
		}
		return out
	}
	if got := texts(); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("stamped rows = %v, want [a b c]", got)
	}
	if changes != 0 {
		t.Errorf("stamping fired onChange %d times, want 0", changes)
	}

	// Type bb into the second row.
	inputsOf()[1].SetText("bb")
	if got := parent.Children[0].Children[1].Props["text"]; got != "bb" {
		t.Errorf("second button text = %v, want bb", got)
	}
	if changes == 0 {
		t.Error("editing an item did not call onChange")
	}

	// Delete the first row.
	firstDel := core.FindByID(rows.Children()[0], "ip-menu-item-del").(*inputs.Button)
	firstDel.TriggerClick()
	if got := texts(); !slices.Equal(got, []string{"bb", "c"}) {
		t.Fatalf("after delete rows = %v, want [bb c]", got)
	}
	if got := menuTexts(); !slices.Equal(got, []string{"bb", "c"}) {
		t.Fatalf("after delete menu = %v, want [bb c]", got)
	}

	// + Add item.
	core.FindByID(body, "ip-menu-items-add-btn").(*inputs.Button).TriggerClick()
	if got := len(inputsOf()); got != 3 {
		t.Fatalf("after add rows = %d (%v), want 3", got, texts())
	}
	if got := len(parent.Children[0].Children); got != 3 {
		t.Fatalf("after add menu children = %d, want 3", got)
	}

	// Delete all.
	for len(rows.Children()) > 0 {
		before := len(rows.Children())
		core.FindByID(rows.Children()[0], "ip-menu-item-del").(*inputs.Button).TriggerClick()
		if len(rows.Children()) >= before {
			t.Fatalf("delete did not shrink rows (%d)", before)
		}
	}
	if got := len(parent.Children[0].Children); got != 0 {
		t.Fatalf("after delete-all menu children = %d, want 0", got)
	}
	if got := len(inputsOf()); got != 0 {
		t.Fatalf("after delete-all rows = %d, want 0", got)
	}

	// Empty selection: only th-empty shows.
	empty := RenderTabHeaderInspectorBody(nil, 0, nil, func() {}, nil, nil)
	for _, c := range empty.(*TabHeaderInspector).Children() {
		want := c.ID() == "th-empty"
		if got := thiVisible(t, empty, c.ID()); got != want {
			t.Errorf("empty body: %s visible = %v, want %v", c.ID(), got, want)
		}
	}

	// Spacer: no label, icon or badge.
	spacer := &models.NodeJSON{Type: "TabView", ID: "tv", Props: map[string]interface{}{"tabKinds": []interface{}{"spacer"}}}
	body = RenderTabHeaderInspectorBody(spacer, 0, nil, func() {}, nil, nil)
	for _, id := range []string{"th_label", "ed_tabhdr_icon", "ed_tabhdr_badge", "ip-menu-items"} {
		if thiVisible(t, body, id) {
			t.Errorf("spacer body shows %s", id)
		}
	}

	// Tab: badge shown, no menu items.
	tab := &models.NodeJSON{
		Type:     "TabView",
		ID:       "tv",
		Props:    map[string]interface{}{"tabLabels": []interface{}{"Inbox"}},
		Children: []models.NodeJSON{{Type: "Container", ID: "tab0"}},
	}
	body = RenderTabHeaderInspectorBody(tab, 0, nil, func() {}, nil, nil)
	if thiVisible(t, body, "ip-menu-items") {
		t.Error("tab body shows ip-menu-items")
	}
	if !thiVisible(t, body, "ed_tabhdr_badge") {
		t.Error("tab body hides the Badge count row ed_tabhdr_badge")
	}
	if !thiVisible(t, body, "th_label") || !thiVisible(t, body, "ed_tabhdr_icon") {
		t.Error("tab body hides the label or icon editor")
	}
}
