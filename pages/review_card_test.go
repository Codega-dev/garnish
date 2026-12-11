package pages

import (
	"image"
	"strings"
	"testing"

	"example.com/garnish/app/fixset"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"

	"example.com/garnish/cards"
)

// testReviewFix is the stand-in queue entry product tests render — the same
// shape the shot harness stages in review_card_shot.go, duplicated here so
// product tests run without the shots tag.
func testReviewFix() fixset.Fix {
	return fixset.Fix{
		BugID:   "demo",
		Path:    "inputs/container.go",
		Summary: "Replace the bare pixel value with a Space multiple",
	}
}

// The card must never imply you are looking at a change you are not: in the
// BEFORE build the fix is queued but not compiled in, and saying "does this
// look right?" there would be asking about code that isn't running.
func TestReviewCard_TellsYouWhichBuildYouAreIn(t *testing.T) {
	after := ReviewCardFor(testReviewFix(), true)
	before := ReviewCardFor(testReviewFix(), false)

	if got := after.TitleText(); got != "Does this look right?" {
		t.Errorf("with the fix live, title = %q", got)
	}
	if got := before.TitleText(); got == after.TitleText() {
		t.Errorf("the BEFORE build must not reuse the after-build heading (%q)", got)
	}
	if before.TitleText() == "" {
		t.Error("the BEFORE build still needs a heading")
	}
	// The toggle always names the side you'd GET, never the one you have.
	if after.CompareText() == before.CompareText() {
		t.Errorf("the toggle label must differ between faces, both %q", after.CompareText())
	}
	// Build applies the button's variant via catalog.ApplyVariant, which sets a
	// VariantName as well as the enum — but only the ENUM paints. Re-emphasising
	// the toggle by name alone renders identically in both faces, which a shot
	// catches and a name-based assertion does not.
	if after.CompareVariant() == before.CompareVariant() {
		t.Errorf("the toggle's painted variant did not change between faces, both %v",
			after.CompareVariant())
	}
}

// Accepting a fix stops tracking it, leaving the change as an ordinary edit —
// which quietly LOSES the fix if the working tree doesn't currently contain it.
// So the decision must not be reachable from the before build.
func TestReviewCard_NoDecisionInTheBeforeBuild(t *testing.T) {
	before := ReviewCardFor(testReviewFix(), false)
	if before.DecisionVisible() {
		t.Error("keep/put-back offered in the BEFORE build — keeping there discards the fix")
	}
	if after := ReviewCardFor(testReviewFix(), true); !after.DecisionVisible() {
		t.Error("no decision offered in the build that contains the fix")
	}
}

// An instant preview rotates a stack on the canvas; it does not unpatch the
// working tree. So showing the old widget must NOT withdraw the decision — the
// fix is still there to keep. Conflating the two is what the SetShowingFix /
// SetDecidable split exists to prevent.
func TestReviewCard_PreviewingTheOriginalStillLetsYouDecide(t *testing.T) {
	card := ReviewCardFor(testReviewFix(), true)
	card.SetInstant(true)

	card.SetShowingFix(false) // the stack rotated; the tree did not change
	if !card.DecisionVisible() {
		t.Error("previewing the original hid keep/put-back, but the fix is still in the tree")
	}
	if card.TitleText() == "Does this look right?" {
		t.Error("the card still claims to be showing the fix while previewing the original")
	}
}

// A toggle that sometimes costs five seconds and a restart has to say so. One
// unexpected relaunch teaches people not to press it again.
func TestReviewCard_SaysWhenComparingCostsARestart(t *testing.T) {
	instant := ReviewCardFor(testReviewFix(), true)
	instant.SetInstant(true)
	rebuild := ReviewCardFor(testReviewFix(), true)
	rebuild.SetInstant(false)

	if strings.Contains(instant.CompareText(), "restart") {
		t.Errorf("an instant toggle warns about a restart it won't do: %q", instant.CompareText())
	}
	if !strings.Contains(rebuild.CompareText(), "restart") {
		t.Errorf("a toggle that relaunches doesn't say so: %q", rebuild.CompareText())
	}
}

// The empty-popover bug: Popover.paperRect sizes its paper from
// content.Measure(render.Constraints{}) — ZERO constraints. Anything in the
// body that collapses under MaxW=0 (a wrapping label, say) takes the whole
// popover down with it and the user gets a blank box.
func TestReviewCard_HasANaturalSizeUnderZeroConstraints(t *testing.T) {
	for _, tc := range []struct {
		name       string
		showingFix bool
	}{{"after", true}, {"before", false}} {
		t.Run(tc.name, func(t *testing.T) {
			body := ReviewCardFor(testReviewFix(), tc.showingFix)
			got := body.Measure(render.Constraints{})

			if got.W <= 0 || got.H <= 0 {
				t.Fatalf("card measured %+v at zero constraints — the popover would render empty", got)
			}
			// Loose floors: enough to hold a sentence and a button. The point is
			// to catch a collapse, not to pin the layout.
			if got.W < 200 || got.H < 80 {
				t.Errorf("card measured %+v at zero constraints — too small to be the real content", got)
			}
			t.Logf("natural size at zero constraints: %+v", got)
		})
	}
}

// A long AI-written summary must not set the popover's width. The card caps
// itself and wraps instead, which only works because BaseWidget.Measure feeds
// Hints.Max.W back into the zero-constraint measurement.
func TestReviewCard_LongSummaryDoesNotStretchTheCard(t *testing.T) {
	short := ReviewCardFor(testReviewFix(), true).Measure(render.Constraints{})

	long := testReviewFix()
	long.Summary = "Replace the bare pixel value with a Space multiple so the whole " +
		"component retunes from SpacingBase instead of drifting away from the grid " +
		"every time somebody nudges a number in this file"
	card := ReviewCardFor(long, true)
	got := card.Measure(render.Constraints{})

	if cap := card.Hints.Max.W; got.W > cap {
		t.Errorf("a long summary measured %d wide, past the card's own cap of %d", got.W, cap)
	}
	if got.H <= short.H {
		t.Errorf("a long summary measured %+v — it should wrap to more height, not be truncated", got)
	}
	t.Logf("short card %+v, long card %+v", short, got)
}

// Load never fails, so the toggle always has a state to flip; this pins the flip
// itself, which is the half of the rebuild toggle that isn't os.Exit.
func TestFixsetOff_IsWhatSuppressesTheFixes(t *testing.T) {
	fixes := []fixset.Fix{testReviewFix()}
	st := fixset.State{}
	if len(st.Live(fixes)) != 1 {
		t.Fatalf("with the toggle on, Live() = %d fixes, want 1", len(st.Live(fixes)))
	}
	st.Off = !st.Off
	if len(st.Live(fixes)) != 0 {
		t.Errorf("with the toggle off, Live() = %d fixes, want none", len(st.Live(fixes)))
	}
}

// The other half of the loop: a question asked before any code exists. Yes is
// what starts a fixing run, so the card must not offer anything that implies a
// change already exists — there is no file to name and nothing to compare.
func TestReviewCard_QuestionFaceOffersOnlyYesAndNo(t *testing.T) {
	card := cards.NewReviewCard()
	card.AskQuestion("Is the handle too small to grab comfortably?")

	if got := card.TitleText(); got != "Is this a bug?" {
		t.Errorf("question face heading = %q", got)
	}
	if !card.DecisionVisible() {
		t.Error("a question with no way to answer it is useless")
	}
	if card.CompareVisible() {
		t.Error("the before/after toggle is offered on a question — there is no 'before', no code exists yet")
	}
	if card.PathVisible() {
		t.Error("a file path is shown on a question — nothing has been written")
	}
}

// Measured under zero constraints for the same reason the fix face is: Popover
// sizes its paper that way, and a collapse renders an empty box.
func TestReviewCard_QuestionFaceHasANaturalSize(t *testing.T) {
	card := cards.NewReviewCard()
	card.AskQuestion("Is the handle too small to grab comfortably?")
	got := card.Measure(render.Constraints{})
	if got.W < 200 || got.H < 60 {
		t.Errorf("question card measured %+v at zero constraints", got)
	}
	t.Logf("question card natural size: %+v", got)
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
