package pages

import (
	"image"
	"image/color"
	"testing"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Review page is wired by ID: every widget Wire() touches must exist
// under the Build() tree or be installed by its wire function, or a
// nil-assertion silently disables a control.
// The card itself lives in the review panel widget — the IDs resolve through
// it, which is what keeps the page and the bug ticket showing the same card.
func TestReviewBuildResolvesEveryWiredID(t *testing.T) {
	r := NewModels()
	for _, id := range []string{
		"review-set", "review-set-label", "review-filter", "review-filter-label",
		"review-order", "review-order-label", "review-progress", "review-reload",
		"review-split", "review-left", "review-queue", "review-actions",
		"review-action-group",
		"review-card", "review-col-a", "review-col-b",
		"review-img-a-header", "review-img-b-header",
		"review-img-a", "review-img-b", "review-live-a", "review-live-b",
		"review-cap-a", "review-cap-b", "review-evidence",
		"review-finding", "review-oracle", "review-votes",
		"review-chat",
		"review-marks",
		"review-alert",
	} {
		if core.FindByID(r, id) == nil {
			t.Errorf("Build() is missing %q", id)
		}
	}
	if _, ok := core.FindByID(r, "review-alert").(*inputs.NotificationList); !ok {
		t.Error("review-alert is not a NotificationList")
	}
	// Action buttons are runtime-owned per mode: each mode rebuilds the
	// group via SetActions so it never accumulates stale buttons.
	r.addCardExtras()
	r.wireActions()
	r.wireAskChat()
	r.wireMutants()
	r.setTrainingActionsVisible()
	for _, id := range []string{
		"review-left-ok", "review-right-ok", "review-next",
	} {
		if core.FindByID(r, id) == nil {
			t.Errorf("training mode is missing %q", id)
		}
	}
	r.setMutantActionsVisible(true)
	for _, id := range []string{
		"review-preview", "review-stoppreview", "review-next",
	} {
		if core.FindByID(r, id) == nil {
			t.Errorf("mutants mode is missing %q", id)
		}
	}
	if _, ok := core.FindByID(r, "review-queue").(*inputs.Tree); !ok {
		t.Error("review-queue is not a Tree")
	}
	if _, ok := core.FindByID(r, "review-filter").(*inputs.ComboBox); !ok {
		t.Error("review-filter is not a ComboBox")
	}
}

func TestDecodeDataURI(t *testing.T) {
	if decodeDataURI("") != nil {
		t.Error("empty URI should clear the image")
	}
	if decodeDataURI("docs/shots/x.png") != nil {
		t.Error("a path is not a data URI and must clear, not crash")
	}
	if decodeDataURI("data:image/png;base64,!!!") != nil {
		t.Error("bad base64 must clear, not crash")
	}
	// 1x1 transparent PNG.
	img := decodeDataURI("data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	if img == nil || img.Bounds().Dx() != 1 {
		t.Errorf("valid data URI decoded to %v", img)
	}
}

func TestShowLiveSwapsColumns(t *testing.T) {
	r := NewModels()
	pair, ok := liveMutants["syn-switch-on-off"]
	if !ok {
		t.Fatal("pilot mutant missing from registry")
	}
	it := adjudication.Item{}
	it.Row.FindingID = "syn-switch-on-off"
	it.Row.Widget = "ButtonGroup"
	r.showLive(pair, it)
	imgA := core.FindByID(r, "review-img-a").(*inputs.Image)
	hostA := core.FindByID(r, "review-live-a").(*inputs.Container)
	if imgA.Base().IsVisible() {
		t.Error("PNG column should hide in live mode")
	}
	if !hostA.Base().IsVisible() || len(hostA.Children()) != 1 {
		t.Error("live host should show exactly the clean widget")
	}
	r.showPNGs()
	if !imgA.Base().IsVisible() || hostA.Base().IsVisible() {
		t.Error("PNG mode should restore images and hide hosts")
	}
}

func TestTrimText(t *testing.T) {
	if trimText("short", 10) != "short" {
		t.Error("short text must pass through")
	}
	if got := trimText("abcdefghij", 5); got != "abcde…" {
		t.Errorf("trim = %q", got)
	}
}

func TestMarkRegion(t *testing.T) {
	if markRegion(nil, adjudication.Region{X: 0.1, Y: 0.1, W: 0.5, H: 0.5}) != nil {
		t.Error("nil src must stay nil")
	}
	base := image.NewRGBA(image.Rect(0, 0, 20, 20))
	marked := markRegion(base, adjudication.Region{X: 0.25, Y: 0.25, W: 0.5, H: 0.5})
	same := true
	for x := 0; x < 20 && same; x++ {
		for y := 0; y < 20 && same; y++ {
			if marked.At(x, y) != base.At(x, y) {
				same = false
			}
		}
	}
	if same {
		t.Error("marked copy is pixel-identical to the clean one")
	}
	if base.At(5, 5) != (color.RGBA{}) {
		t.Error("marking must copy, never paint the source")
	}
}
