package pages

import (
	"image"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestReviewZoomShowsBothImages(t *testing.T) {
	z := NewReviewZoom()
	for _, id := range []string{"review-zoom-candidate", "review-zoom-baseline"} {
		if core.FindByID(z, id) == nil {
			t.Fatalf("missing %q", id)
		}
	}
	candTitle, ok := core.FindByID(z, "review-zoom-candidate-title").(*inputs.Label)
	if !ok {
		t.Fatal("missing review-zoom-candidate-title label")
	}
	if candTitle.Text != "Candidate" {
		t.Errorf("candidate title = %q, want %q", candTitle.Text, "Candidate")
	}
	baseTitle, ok := core.FindByID(z, "review-zoom-baseline-title").(*inputs.Label)
	if !ok {
		t.Fatal("missing review-zoom-baseline-title label")
	}
	if baseTitle.Text != "Baseline" {
		t.Errorf("baseline title = %q, want %q", baseTitle.Text, "Baseline")
	}
	candImg, ok := core.FindByID(z, "review-zoom-candidate-img").(*inputs.Image)
	if !ok {
		t.Fatal("missing review-zoom-candidate-img image")
	}
	baseImg, ok := core.FindByID(z, "review-zoom-baseline-img").(*inputs.Image)
	if !ok {
		t.Fatal("missing review-zoom-baseline-img image")
	}
	a := image.NewRGBA(image.Rect(0, 0, 4, 4))
	b := image.NewRGBA(image.Rect(0, 0, 4, 4))
	z.SetImages(a, b)
	if candImg.Source != a {
		t.Error("candidate image Source was not set to a")
	}
	if baseImg.Source != b {
		t.Error("baseline image Source was not set to b")
	}
	z.SetImages(nil, nil)
	if candImg.Source != nil {
		t.Error("candidate image Source was not cleared")
	}
	if baseImg.Source != nil {
		t.Error("baseline image Source was not cleared")
	}
}

func TestWireActionsComposesNothing(t *testing.T) {
	r := NewModels()
	r.wireActions()
	r.wireActions()
	counts := map[string]int{}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		counts[w.ID()]++
		var children []core.Widget
		if owner, ok := w.(core.AllChildrenOwner); ok {
			children = owner.AllChildren()
		} else {
			children = w.Children()
		}
		for _, c := range children {
			walk(c)
		}
	}
	walk(r)
	if got := counts["review-marks-label"]; got != 1 {
		t.Errorf("review-marks-label occurs %d times, want 1", got)
	}
	if got := counts["review-marks"]; got != 1 {
		t.Errorf("review-marks occurs %d times, want 1", got)
	}
	if got := counts["review-zoom"]; got != 1 {
		t.Errorf("review-zoom occurs %d times, want 1 (hidden placeholder; RemoveAction only detaches group buttons)", got)
	}
}
