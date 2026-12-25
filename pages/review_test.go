package pages

import (
	"image"
	"image/color"
	"testing"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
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

// TestReviewMutants_RestartDialogQuitsInsteadOfRelaunching pins that the
// restart dialog's confirm button quits with code 0, not a relaunch code.
func TestReviewMutants_RestartDialogQuitsInsteadOfRelaunching(t *testing.T) {
	orig := quitGarnish
	defer func() { quitGarnish = orig }()
	var got int = -1
	quitGarnish = func(code int) { got = code }
	r := NewModels()
	btn := r.restartDialog("Preview?", "Staged. Start garnish again to build with or without the mutant.")
	if btn == nil {
		t.Fatal("restart button not found")
	}
	btn.TriggerClick()
	if got != 0 {
		t.Fatalf("restart button quit with code %d, want 0 (not a relaunch code)", got)
	}
}

// The queue card shows one glanceable line per row, not the row's raw dump:
// the tag prefix and the FIRST/SECOND-image boilerplate go, the observation
// stays.
func TestChangeLineStripsBoilerplate(t *testing.T) {
	desc := "[TextInput/spacing-drift/medium] FIRST image is the candidate under review; SECOND image is the clean baseline of the same shot. Small text field vertical padding balloons far past the dense metric."
	got := changeLine(desc)
	want := "Small text field vertical padding balloons far past the dense metric."
	if got != want {
		t.Errorf("changeLine = %q, want %q", got, want)
	}
}

// The oracle's headline judgment is its first sentence; the
// pixel-by-pixel unchanged ledger after it is dropped.
func TestFirstSentenceKeepsHeadline(t *testing.T) {
	got := firstSentence("Per layout.md, contract requires grid multiples. Pixels show Name label and Jane value share same left x.", 220)
	want := "Per layout.md, contract requires grid multiples."
	if got != want {
		t.Errorf("firstSentence = %q, want %q", got, want)
	}
	if got := firstSentence("", 220); got != "no rationale recorded" {
		t.Errorf("empty rationale = %q", got)
	}
}

// Captions ride under their own column. No spacer pins the actions: the
// row sits directly under the content.
func TestCardExtrasCaptionAndPinActions(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	for _, id := range []string{"review-cap-a", "review-cap-b"} {
		if core.FindByID(r, id) == nil {
			t.Errorf("addCardExtras is missing %q", id)
		}
	}
	if core.FindByID(r, "review-actions-spacer") != nil {
		t.Error("spacer should not be installed")
	}
	card := core.FindByID(r, "review-card")
	if card == nil {
		t.Fatal("no review card")
	}
	// Idempotent: Wire paths must not stack duplicate captions.
	r.addCardExtras()
	for _, colID := range []string{"review-col-a", "review-col-b"} {
		col := core.FindByID(r, colID)
		if col == nil {
			continue
		}
		n := 0
		for _, k := range col.Children() {
			if k.ID() == "review-cap-a" || k.ID() == "review-cap-b" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s holds %d captions, want 1", colID, n)
		}
	}
}

// Exactly one mode's buttons show: the question row for training, the
// preview pair for mutants. A decision control visible in mutants mode
// would record a training judgment on a non-training row.
func TestActionRowShowsOneMode(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.wireActions()
	r.wireAskChat()
	r.wireMutants()
	visible := func(id string) bool {
		w := core.FindByID(r, id)
		return w != nil && w.Base().IsVisible()
	}

	r.setTrainingActionsVisible()
	for _, id := range []string{"review-left-ok", "review-right-ok", "review-next", "review-marks", "review-chat"} {
		if !visible(id) {
			t.Errorf("training hides %q", id)
		}
	}
	for _, id := range append(legacyActions, "review-preview", "review-stoppreview") {
		if visible(id) {
			t.Errorf("training shows %q", id)
		}
	}

	r.setMutantActionsVisible(true)
	for _, id := range []string{"review-preview", "review-stoppreview", "review-next"} {
		if !visible(id) {
			t.Errorf("mutants hides %q", id)
		}
	}
	for _, id := range append(legacyActions, "review-left-ok", "review-right-ok", "review-marks", "review-chat") {
		if visible(id) {
			t.Errorf("mutants shows %q", id)
		}
	}
}

// The columns split the row evenly no matter what the shots measure: a
// wide candidate must not squeeze the baseline.
func TestImageColumnsShareWidth(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	wide := image.NewRGBA(image.Rect(0, 0, 600, 300))
	narrow := image.NewRGBA(image.Rect(0, 0, 120, 300))
	if img, ok := core.FindByID(r, "review-img-a").(*inputs.Image); ok {
		img.Source = wide
	}
	if img, ok := core.FindByID(r, "review-img-b").(*inputs.Image); ok {
		img.Source = narrow
	}
	r.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
	a := core.FindByID(r, "review-col-a").Bounds()
	b := core.FindByID(r, "review-col-b").Bounds()
	if a.W != b.W {
		t.Errorf("column widths differ: %d vs %d", a.W, b.W)
	}
}

// Marks is a switch holding the flag, not a button that fires and forgets:
// the m key and a click agree through it.
func TestMarksToggleHoldsState(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.wireActions()
	sw, ok := core.FindByID(r, "review-marks").(*inputs.ButtonGroup)
	if !ok {
		t.Fatal("marks switch missing")
	}
	if !sw.SwitchOn() {
		t.Error("switch should start on (annotOn defaults true)")
	}
	r.toggleAnnot()
	if sw.SwitchOn() || r.annotOn {
		t.Error("m-key toggle should switch both off")
	}
	r.toggleAnnot()
	if !sw.SwitchOn() || !r.annotOn {
		t.Error("m-key toggle should switch both back on")
	}
}
