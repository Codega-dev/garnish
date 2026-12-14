package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// rowKeys lists the rows' keys as strings, for key assertions.
func rowKeys(rows []inputs.PropertyRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(r.Key)
	}
	return out
}

// sectionIDs are the inspector's declared per-selection section Containers.
var sectionIDs = []string{"ip-sec-tabhdr", "ip-sec-stephdr", "ip-sec-print", "ip-sec-onclick", "ip-sec-content", "ip-sec-data", "ip-sec-record", "ip-sec-fieldbind", "ip-sec-special"}

// synIDs lists the ids under root that start with "ip-synthetic-syn:" and
// end in "-name": one per synthetic row the grid laid out.
func synIDs(root core.Widget) []string {
	var out []string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		id := w.Base().ID()
		if strings.HasPrefix(id, "ip-synthetic-syn:") && strings.HasSuffix(id, "-name") {
			out = append(out, id)
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(root)
	return out
}

func visibleByID(t *testing.T, root core.Widget, id string) bool {
	t.Helper()
	w := core.FindByID(root, id)
	if w == nil {
		t.Fatalf("%q not found in the inspector", id)
	}
	return w.Base().IsVisible()
}

// TestInspectorSectionsFollowSelection selects a Splitter, a StackedWidget, a
// Button and a tab rail entry on the designer's canvas (then nothing), and
// checks the declared sections and synthetic rows the inspector lays out:
// several rows, fewer, none; the special section alone for a rail entry;
// everything hidden with no selection.
func TestInspectorSectionsFollowSelection(t *testing.T) {
	d := newTestDesigner(t)
	c := d.ActiveCanvas()
	if c == nil || d.inspectorChrome == nil {
		t.Fatal("setup: designer has no canvas or inspector chrome")
	}
	in := d.inspectorChrome
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	ids := map[string]string{}
	for _, typ := range []string{"Splitter", "StackedWidget", "Button", "TabView"} {
		if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: typ}) {
			t.Fatalf("setup: OnDrop refused %s", typ)
		}
		for _, ch := range c.Doc().Root.Children {
			if ch.Type == typ {
				ids[typ] = ch.ID
			}
		}
		if ids[typ] == "" {
			t.Fatalf("setup: no %s child after the drop", typ)
		}
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	sel := func(id string) {
		t.Helper()
		c.SelectNode(id)
		d.refreshInspector()
		in.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 900})
	}

	// Splitter: several synthetic rows.
	sel(ids["Splitter"])
	for _, id := range []string{"ip-synthetic-syn:split-name", "ip-synthetic-syn:handle-name"} {
		if core.FindByID(in, id) == nil {
			t.Errorf("Splitter: %q missing (rows %v)", id, synIDs(in))
		}
	}
	if !visibleByID(t, in, "ip-sec-print") {
		t.Error("Splitter: ip-sec-print should be visible")
	}
	if visibleByID(t, in, "ip-sec-onclick") {
		t.Error("Splitter: ip-sec-onclick should be hidden")
	}

	// StackedWidget: fewer — only the active row.
	sel(ids["StackedWidget"])
	if got := synIDs(in); len(got) != 1 || got[0] != "ip-synthetic-syn:active-name" {
		t.Errorf("StackedWidget: synthetic row ids = %v, want only ip-synthetic-syn:active-name", got)
	}

	// Button: none; the on-click section holds its card.
	sel(ids["Button"])
	if got := synIDs(in); len(got) != 0 {
		t.Errorf("Button: synthetic row ids = %v, want none", got)
	}
	if visibleByID(t, in, "ip-synthetic") {
		t.Error("Button: ip-synthetic should be hidden")
	}
	if !visibleByID(t, in, "ip-sec-onclick") {
		t.Error("Button: ip-sec-onclick should be visible")
	}
	oc := core.FindByID(in, "ip-sec-onclick")
	if core.FindByID(oc, "ip_onclick") == nil {
		t.Error("Button: ip-sec-onclick should hold ip_onclick")
	}
	if core.FindByID(oc, "ip-sec-onclick-empty") != nil {
		t.Error("Button: ip-sec-onclick still holds its EmptyState")
	}

	// No selection: everything hidden.
	c.SelectNode("")
	d.refreshInspector()
	in.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 900})
	for _, id := range append(append([]string{}, sectionIDs...), "ip-synthetic", "custom-fields") {
		if visibleByID(t, in, id) {
			t.Errorf("no selection: %q should be hidden", id)
		}
	}

	// A tab rail entry: only the special section.
	cn := c.FindCanvasNode(ids["TabView"])
	if cn == nil {
		t.Fatal("setup: no canvas node for the TabView")
	}
	tv, ok := cn.Widget.(*inputs.TabView)
	if !ok {
		t.Fatalf("setup: TabView node is %T", cn.Widget)
	}
	btn := tv.HeaderButton(0)
	if btn == nil || btn.Bounds().IsEmpty() {
		t.Fatal("setup: tab 0 header button has no bounds")
	}
	mid := render.Point{X: btn.Bounds().X + btn.Bounds().W/2, Y: btn.Bounds().Y + btn.Bounds().H/2}
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
	if _, _, ok := c.SelectedTabHeader(); !ok {
		t.Fatalf("setup: header click did not arm a rail selection (selected=%q)", c.Selected())
	}
	d.refreshInspector()
	in.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 900})
	for _, id := range sectionIDs {
		want := id == "ip-sec-special"
		if got := visibleByID(t, in, id); got != want {
			t.Errorf("rail entry: %q visible = %v, want %v", id, got, want)
		}
	}
	if visibleByID(t, in, "ip-synthetic") {
		t.Error("rail entry: ip-synthetic should be hidden")
	}
}

// TestSyntheticEditsWriteProps pins applySyntheticEdit per row: the active
// page, the explorer root and the container scroll axes.
func TestSyntheticEditsWriteProps(t *testing.T) {
	stack := &models.NodeJSON{Type: "StackedWidget", Props: map[string]any{}}
	if !applySyntheticEdit(stack, inputs.PropertyEdited{Key: "syn:active", Value: 2}) {
		t.Error("syn:active 2 should apply")
	}
	if got, _ := stack.Props["active"].(int); got != 2 {
		t.Errorf("active = %v, want 2", stack.Props["active"])
	}
	if applySyntheticEdit(stack, inputs.PropertyEdited{Key: "syn:active", Value: -1}) {
		t.Error("syn:active -1 should be refused")
	}
	if got, _ := stack.Props["active"].(int); got != 2 {
		t.Errorf("active = %v after a refused -1, want 2", stack.Props["active"])
	}

	fe := &models.NodeJSON{Type: "FileExplorer", Props: map[string]any{"root": "lib"}}
	if !applySyntheticEdit(fe, inputs.PropertyEdited{Key: "syn:root", Value: ""}) {
		t.Error("syn:root \"\" should apply")
	}
	if _, has := fe.Props["root"]; has {
		t.Errorf("root = %v, want deleted", fe.Props["root"])
	}

	ct := &models.NodeJSON{Type: "Container", Props: map[string]any{}}
	if !applySyntheticEdit(ct, inputs.PropertyEdited{Key: "syn:scroll", Value: "Both"}) {
		t.Error("syn:scroll Both should apply")
	}
	for _, k := range []string{"OverflowX", "OverflowY"} {
		if ct.Props[k] != "OverflowAuto" {
			t.Errorf("%s = %v, want OverflowAuto", k, ct.Props[k])
		}
	}
}
