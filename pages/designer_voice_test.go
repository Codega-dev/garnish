package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// voiceDoc is the surface test's document: a titled label and a button
// stacked under the vertical root.
func voiceDoc() *models.Document {
	doc := models.New()
	doc.Root.Props["layout"] = "vertical"
	doc.Root.Children = []models.NodeJSON{
		{ID: "title", Type: "Label", Props: map[string]any{"Text": "Hello"}},
		{ID: "action", Type: "Button", Props: map[string]any{"Text": "Press"}},
	}
	return doc
}

// The designer's voice surface answers a point with the widget under it and
// where an insert there would go, applies one edit with one undo taking it
// back, lists a type's fields without the Style group, and offers a
// no-fit's variant on the Variants tab.
func TestDesignerVoiceSurface(t *testing.T) {
	d := newTestDesigner(t)
	if (&Designer{}).VoiceSurface() != nil {
		t.Fatal("a designer with no canvas offered a surface")
	}
	doc := voiceDoc()
	d.canvas.Reset(doc)
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	surf := d.VoiceSurface()
	if surf == nil {
		t.Fatal("the wired designer offered no voice surface")
	}

	// TargetAt resolves the widget under a point.
	b := d.canvas.FindCanvasNode("action").Bounds()
	tg, ok := surf.TargetAt(int(b.X+b.W/2), int(b.Y+b.H/2))
	if !ok {
		t.Fatal("TargetAt missed the button at its own centre")
	}
	if tg.NodeID != "action" {
		t.Errorf("TargetAt node = %q, want action", tg.NodeID)
	}
	if tg.Type != "Button" {
		t.Errorf("TargetAt type = %q, want Button", tg.Type)
	}
	if tg.Text != "Press" {
		t.Errorf("TargetAt text = %q, want Press", tg.Text)
	}
	if tg.ParentType != "Container" {
		t.Errorf("insert parent type = %q, want Container", tg.ParentType)
	}
	if tg.Index < 0 || tg.Index > 2 {
		t.Errorf("insert index = %d, want 0..2 under a two-child root", tg.Index)
	}
	// A point outside the canvas resolves to nothing.
	if _, ok := surf.TargetAt(-10, -10); ok {
		t.Error("TargetAt resolved a point outside the canvas")
	}

	// Selected resolves the current selection and its document slot.
	d.canvas.SelectNode("title")
	tg, ok = surf.Selected()
	if !ok {
		t.Fatal("Selected found no target for the selected node")
	}
	if tg.NodeID != "title" || tg.Type != "Label" || tg.Text != "Hello" {
		t.Errorf("Selected = %+v, want title/Label/Hello", tg)
	}
	if tg.ParentID != doc.Root.ID || tg.Index != 0 {
		t.Errorf("Selected slot = %q[%d], want %q[0]", tg.ParentID, tg.Index, doc.Root.ID)
	}

	// Apply inserts, one undo takes it back.
	applied, err := surf.Apply([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Button", Parent: "root", Index: 0},
	}, "test insert")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(applied.Inserted) != 1 {
		t.Fatalf("Apply inserted %d nodes, want 1", len(applied.Inserted))
	}
	if n := len(d.canvas.Doc().Root.Children); n != 3 {
		t.Fatalf("root children after insert = %d, want 3", n)
	}
	if !d.canvas.Undo() {
		t.Fatal("Undo refused the voice insert")
	}
	if n := len(d.canvas.Doc().Root.Children); n != 2 {
		t.Fatalf("root children after undo = %d, want 2", n)
	}

	// The catalog details the requested type's fields but never the
	// Style group, and reports the node's current value.
	cat := surf.Catalog([]string{"Button"})
	if !strings.Contains(cat, "Button:\n") {
		t.Errorf("catalog does not detail the requested Button type:\n%s", cat)
	}
	if !strings.Contains(cat, "Text (string)") {
		t.Errorf("catalog does not detail Button's Text field:\n%s", cat)
	}
	if !strings.Contains(cat, `value: "Press"`) {
		t.Errorf("catalog does not report the button's current Text:\n%s", cat)
	}
	for _, style := range []string{"BorderWidth", "BorderColor", "Elevation", "TextColor"} {
		if strings.Contains(cat, style) {
			t.Errorf("catalog lists Style-group field %q:\n%s", style, cat)
		}
	}

	// A no-fit offers the variant: the node selected, the Variants tab up.
	surf.OfferVariant("action")
	if got := d.canvas.Selected(); got != "action" {
		t.Errorf("selection after OfferVariant = %q, want action", got)
	}
	tabs, _ := core.FindByID(d, "canvas-page-side-tabs").(*inputs.TabView)
	if tabs == nil {
		t.Fatal("the designer has no side tabs")
	}
	idx := -1
	for i := 0; i < tabs.RailLen(); i++ {
		if btn := tabs.HeaderButton(i); btn != nil && btn.ID() == "canvas-page-side-tabs_tab_Variants" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("the side tabs have no Variants tab")
	}
	if tabs.Active() != idx {
		t.Errorf("active side tab = %d, want the Variants tab at %d", tabs.Active(), idx)
	}
}
