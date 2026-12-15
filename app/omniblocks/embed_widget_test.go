package omniblocks

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

func childIDList(w core.Widget) []string {
	kids := w.Children()
	ids := make([]string, len(kids))
	for i, k := range kids {
		ids[i] = k.ID()
	}
	return ids
}

func TestEmbedWidgetDeclaresContentAndGear(t *testing.T) {
	lbl := inputs.NewLabel("ph", "x")
	w := newEmbedWidget("e", lbl)

	ids := childIDList(w)
	if len(ids) != 2 || ids[0] != "e.content" || ids[1] != "e-cfg" {
		t.Fatalf("embed children = %v, want [e.content e-cfg]", ids)
	}
	host, _ := core.FindByID(w, "e.content").(*inputs.Container)
	if host == nil {
		t.Fatal("no content container declared")
	}
	kids := host.Children()
	if len(kids) != 1 || kids[0].ID() != "ph" {
		t.Fatalf("container children = %v, want just ph", childIDList(host))
	}
	gear, _ := w.Children()[1].(*inputs.Button)
	if gear == nil {
		t.Fatal("second child is not a button")
	}
	if gear.Base().IsVisible() {
		t.Fatal("gear declared visible; it must stay hidden until installGear + an editable editor")
	}
	if w.gear != nil {
		t.Fatal("w.gear armed before installGear")
	}

	tree := inputs.NewTree("t")
	w.swapContent(tree)
	kids = host.Children()
	if len(kids) != 1 || kids[0].ID() != "t" {
		t.Fatalf("container children after swap = %v, want just t", childIDList(host))
	}
	if lbl.Parent() != nil {
		t.Fatal("swapped-out label still parented; SetContent must unparent it")
	}
	if ids := childIDList(w); len(ids) != 2 || ids[0] != "e.content" || ids[1] != "e-cfg" {
		t.Fatalf("embed children after swap = %v, want [e.content e-cfg]", ids)
	}

	w.installGear(func() {})
	if w.gear == nil {
		t.Fatal("installGear did not arm the gear")
	}
	if w.gear != gear {
		t.Fatal("w.gear is not the e-cfg button")
	}
	if w.gear.Base().IsVisible() {
		t.Fatal("gear visible right after installGear; it stays hidden until the editor is editable")
	}

	w.swapContent(inputs.NewLabel("ph2", "y"))
	kids = host.Children()
	if len(kids) != 1 || kids[0].ID() != "ph2" {
		t.Fatalf("container children after second swap = %v, want just ph2", childIDList(host))
	}
}

func TestEmbedWidgetContentFillsBounds(t *testing.T) {
	r := render.Rect{X: 10, Y: 20, W: 300, H: 200}

	lbl := inputs.NewLabel("ph", "x")
	w := newEmbedWidget("e1", lbl)
	w.Layout(r)
	if b := lbl.Bounds(); b != r {
		t.Fatalf("label bounds = %v, want %v", b, r)
	}

	tree := inputs.NewTree("t1")
	w2 := newEmbedWidget("e2", tree)
	w2.Layout(r)
	if b := tree.Bounds(); b != r {
		t.Fatalf("tree bounds = %v, want %v", b, r)
	}
}
