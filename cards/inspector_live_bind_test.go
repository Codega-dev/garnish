package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestInspector_LiveTreeBoundAndPopulates verifies the live inspector path:
// Build() binds ip-fields / ip-style to the sources, and SetSelection makes
// those sources page rows.
func TestInspector_LiveTreeBoundAndPopulates(t *testing.T) {
	in := NewInspector()
	fields, _ := core.FindByID(in, "ip-fields").(*inputs.PropertyGrid)
	style, _ := core.FindByID(in, "ip-style").(*inputs.PropertyGrid)
	if fields == nil || style == nil {
		t.Fatal("ip-fields/ip-style not found by ID")
	}
	if fields.Source() == nil {
		t.Errorf("ip-fields not bound to a source by bindData()")
	}
	if style.Source() == nil {
		t.Errorf("ip-style not bound to a source by bindData()")
	}

	for _, base := range []string{"Button", "Container", "Tree"} {
		in.SetSelection(&models.NodeJSON{Type: base, ID: "x", Props: map[string]interface{}{}})
		f := 0
		if fields.Source() != nil {
			f = len(pageProps(fields.Source(), "").Items)
		}
		s := 0
		if style.Source() != nil {
			s = len(pageProps(style.Source(), "").Items)
		}
		// A Container has no data fields of its own: its Fields section is
		// the Size rows, which page in the Layout grid beneath ip-fields.
		l := len(pageProps(in.LayoutSource(), "").Items)
		t.Logf("%s: Fields rows=%d  Layout rows=%d  Style rows=%d", base, f, l, s)
		if f+l == 0 {
			t.Errorf("%s: Fields and Layout grid sources have 0 rows after SetSelection", base)
		}
		if base != "Container" && f == 0 {
			t.Errorf("%s: Fields grid source has 0 rows after SetSelection", base)
		}
	}
}

// TestInspector_FilterBarHiddenWhenSelected guards the reported bug: selecting a
// widget shows the Fields section, and no stray "Add filter" bar comes with
// it. A PropertyGrid never builds a filter bar, so none of the five grids may
// carry one.
func TestInspector_FilterBarHiddenWhenSelected(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}})

	if w := core.FindByID(in, "ip-fields"); w == nil || !w.Base().IsVisible() {
		t.Fatal("ip-fields should be visible when a widget is selected")
	}
	ids := []string{"Tree1-filterbar"}
	for _, g := range inspectorGridIDs {
		ids = append(ids, g+"-tree-filterbar")
	}
	for _, id := range ids {
		if w := core.FindByID(in, id); w != nil {
			t.Errorf("%s exists (visible=%v) — no filter bar should be built at all",
				id, w.Base().IsVisible())
		}
	}
	var stray []string
	walkWidgets(in, func(w core.Widget) {
		if strings.HasSuffix(w.Base().ID(), "-filterbar") {
			stray = append(stray, w.Base().ID())
		}
	})
	if len(stray) != 0 {
		t.Errorf("filter bars built: %v", stray)
	}
}

// TestInspector_EmptyStateCollapsesBody: with no selection the body is hidden
// (so it collapses rather than showing orphaned empty grids) and the header
// shows a hint; selecting a widget re-shows the body.
func TestInspector_EmptyStateCollapsesBody(t *testing.T) {
	in := NewInspector()

	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}})
	if w := core.FindByID(in, "ip-layout"); w == nil || !w.Base().IsVisible() {
		t.Errorf("ip-layout should be visible when a widget is selected")
	}

	in.SetSelection(nil)
	for _, id := range bodySectionIDs {
		if w := core.FindByID(in, id); w != nil && w.Base().IsVisible() {
			t.Errorf("%s should be hidden with no selection (avoids orphaned tables)", id)
		}
	}
	if lbl, ok := core.FindByID(in, "ip-header").(*inputs.Label); ok {
		if !lbl.IsVisible() || lbl.Text == "" {
			t.Errorf("ip-header should show a hint with no selection; visible=%v text=%q", lbl.IsVisible(), lbl.Text)
		}
	}
}

// TestInspector_SameKindReselectShowsNewLabel guards the reported bug: two
// inputs of the same kind, edit one's Label, then select the other — the
// Fields grid must show the second widget's own value, not the first's, even
// though both selections share the row key "f:Label".
func TestInspector_SameKindReselectShowsNewLabel(t *testing.T) {
	in := NewInspector()
	node1 := &models.NodeJSON{Type: "TextInput", ID: "a", Props: map[string]interface{}{"Label": "First"}}
	node2 := &models.NodeJSON{Type: "TextInput", ID: "b", Props: map[string]interface{}{"Label": "Second"}}

	in.SetSelection(node1)
	layOutInspector(in, 320, 900)
	if _, ok := core.FindByID(in, "ip-fields-f:Label-val").(*inputs.TextInput); !ok {
		t.Fatal("f:Label row not built for TextInput")
	}
	node1.Props["Label"] = "Edited"

	in.SetSelection(node2)
	layOutInspector(in, 320, 900)
	ti, ok := core.FindByID(in, "ip-fields-f:Label-val").(*inputs.TextInput)
	if !ok {
		t.Fatalf("f:Label value cell is %T, want *TextInput", core.FindByID(in, "ip-fields-f:Label-val"))
	}
	if ti.Text() != "Second" {
		t.Errorf("after reselect same kind: Label cell shows %q, want %q (first widget's value leaked)", ti.Text(), "Second")
	}
}
