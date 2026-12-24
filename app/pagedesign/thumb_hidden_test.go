package pagedesign

import (
	"image"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

const thumbHiddenFixture = `package pagedesigntest

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (root *Alt) Build() {
	title := inputs.NewLabel("title", "Hello settings")
	root.AddChild(title)
	ok := inputs.NewButton("ok", "Save")
	root.AddChild(ok)
	secret := inputs.NewButton("secret", "Delete")
	secret.SetVisible(false)
	root.AddChild(secret)
}
`

func TestThumbnailSkipsHiddenWidget(t *testing.T) {
	_, rects, err := RenderThumbnail(thumbHiddenFixture, ThumbW, ThumbH, false)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, r := range rects {
		ids[r.ID] = true
	}
	for _, want := range []string{"title", "ok"} {
		if !ids[want] {
			t.Errorf("rects = %+v, want id %q", rects, want)
		}
	}
	if ids["secret"] {
		t.Errorf("rects = %+v, must not contain the hidden button secret", rects)
	}
}

const thumbHiddenSubtreeFixture = `package pagedesigntest

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (root *Alt) Build() {
	box := inputs.NewContainer("box")
	box.SetVisible(false)
	inner := inputs.NewLabel("inner", "Hidden inside")
	box.AddChild(inner)
	root.AddChild(box)
}
`

func TestThumbnailSkipsHiddenSubtree(t *testing.T) {
	_, rects, err := RenderThumbnail(thumbHiddenSubtreeFixture, ThumbW, ThumbH, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rects {
		if r.ID == "box" || r.ID == "inner" {
			t.Fatalf("rects = %+v, must not contain the hidden container or its subtree", rects)
		}
	}
}

func TestThumbnailHiddenTabKeepsLabels(t *testing.T) {
	reg := catalog.New()
	node := &models.NodeJSON{
		Type:  "TabView",
		ID:    "tabs",
		Props: map[string]interface{}{"tabLabels": []string{"One", "Two", "Three"}},
		Children: []models.NodeJSON{
			{Type: "Label", ID: "tab0", Props: map[string]interface{}{"Text": "one"}},
			{Type: "Label", ID: "tab1", Props: map[string]interface{}{"Text": "two", "Visible": false}},
			{Type: "Label", ID: "tab2", Props: map[string]interface{}{"Text": "three"}},
		},
	}
	var placed []thumbPlaced
	w := thumbMaterialize(reg, node, &placed)
	tv, ok := w.(*inputs.TabView)
	if !ok {
		t.Fatalf("thumbMaterialize = %T, want *inputs.TabView", w)
	}
	if got := tv.HeaderButton(0); got == nil || got.Text != "One" {
		t.Errorf("HeaderButton(0): want label One, got %+v", got)
	}
	if got := tv.HeaderButton(1); got == nil || got.Text != "Three" {
		t.Errorf("HeaderButton(1): want label Three (the hidden tab keeps its own index), got %+v", got)
	}
	if got := tv.HeaderButton(2); got != nil {
		t.Errorf("HeaderButton(2): want no third tab, got %+v", got)
	}
}

const thumbShownFixture = `package pagedesigntest

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (root *Alt) Build() {
	title := inputs.NewLabel("title", "Hello settings")
	root.AddChild(title)
	ok := inputs.NewButton("ok", "Save")
	ok.SetVisible(true)
	root.AddChild(ok)
}
`

func TestThumbnailShownWidgetsUnchanged(t *testing.T) {
	a, _, err := RenderThumbnail(thumbFixture, ThumbW, ThumbH, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := RenderThumbnail(thumbShownFixture, ThumbW, ThumbH, false)
	if err != nil {
		t.Fatal(err)
	}
	if !sameThumbPix(a, b) {
		t.Fatal("an explicit SetVisible(true) changed the rendered pixels")
	}
}

func sameThumbPix(a, b image.Image) bool {
	ab, bb := a.Bounds(), b.Bounds()
	if ab != bb {
		return false
	}
	for y := ab.Min.Y; y < ab.Max.Y; y++ {
		for x := ab.Min.X; x < ab.Max.X; x++ {
			if a.At(x, y) != b.At(x, y) {
				return false
			}
		}
	}
	return true
}
