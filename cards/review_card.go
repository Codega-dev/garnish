package cards

import (
	"strings"

	"example.com/garnish/app/fixset"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ReviewCard is the entire human surface of the fix-review loop: it names the
// change an AI made, offers to rebuild the app without it so you can *see* the
// difference, and takes the one decision the loop ever asks for — keep it, or
// put it back. It is the body of the popover a review badge opens (see
// canvas_review.go), and a project widget, so its layout is editable in the
// designer like any other .glimmer.go.
//
// The card has two faces, selected by SetShowingFix, because the running build
// either contains the fix or does not and the card must never imply otherwise.
//
// **invariant:** the keep / put-back decision is offered only while the fix is
// in the working tree (SetDecidable). "Keep it" stops tracking the change so it
// survives as an ordinary edit — which silently discards the fix if the tree does
// not currently contain it. Note this is NOT the same question as which version
// is on screen: an instant preview shows the old widget from a shadow package
// while the fix stays in the tree, so deciding there is perfectly safe.
type ReviewCard struct {
	*core.BaseWidget

	// Resolved once from Build's IDs. Every one is nil-tolerated: Build is
	// designer-editable, so a renamed or deleted control must degrade to a card
	// that simply lacks that piece rather than a panic on the review path.
	title   *inputs.Label
	summary *inputs.Label
	where   *inputs.Label
	compare *inputs.Button
	keep    *inputs.Button
	drop    *inputs.Button
	sep     core.Widget
	actions core.Widget

	onKeep    func()
	onDrop    func()
	onCompare func()

	showingFix bool
	instant    bool // comparing is a page flip, not a rebuild and relaunch
}

// reviewCardWidthMult caps the card at a comfortable reading measure. Without a
// cap a long AI-written summary would set the width on its own: Popover sizes
// its paper from Measure(Constraints{}), and an unconstrained wrapping label
// reports its text as one very long line. BaseWidget.Measure feeds Hints.Max.W
// back into that measurement, which is what makes the summary wrap at all.
const reviewCardWidthMult = 70

// reviewCardPadMult is the card's own inset from the popover paper's edge.
const reviewCardPadMult = 3

// NewReviewCard constructs a ReviewCard: runs Build() to install the
// designer-defined layout, resolves the controls, and starts on the face that
// says the fix is in the build — which is what a fresh review always is.
func NewReviewCard() *ReviewCard {
	reviewCard := &ReviewCard{BaseWidget: core.NewBaseWidget("reviewCard")}
	reviewCard.Build()
	tk := theme.Active().Tokens
	reviewCard.Hints.Max.W = tk.Space(reviewCardWidthMult)

	// The card pads itself. Popover insets its body vertically (DropdownPaperPadY)
	// and NOT AT ALL horizontally — bodyRect takes the paper's full width — so
	// without this the text runs into the paper's rounded corners. A plain
	// BaseWidget root ignores Style.Padding, so the layout's InnerPadding is what
	// actually insets the children; the top and bottom are the remainder that
	// brings the paper's 8px up to a square inset.
	if vl, ok := reviewCard.LayoutEngine().(*layout.VerticalLayout); ok {
		pad := tk.Space(reviewCardPadMult)
		vl.InnerPadding = render.Box{
			Left: pad, Right: pad,
			Top: pad - inputs.DropdownPaperPadY(), Bottom: pad - inputs.DropdownPaperPadY(),
		}
	}

	reviewCard.title, _ = core.FindByID(reviewCard, "title").(*inputs.Label)
	reviewCard.summary, _ = core.FindByID(reviewCard, "summary").(*inputs.Label)
	reviewCard.where, _ = core.FindByID(reviewCard, "where").(*inputs.Label)
	reviewCard.compare, _ = core.FindByID(reviewCard, "compare").(*inputs.Button)
	reviewCard.keep, _ = core.FindByID(reviewCard, "keep").(*inputs.Button)
	reviewCard.drop, _ = core.FindByID(reviewCard, "drop").(*inputs.Button)
	reviewCard.sep = core.FindByID(reviewCard, "separator")
	reviewCard.actions = core.FindByID(reviewCard, "actions")

	if reviewCard.compare != nil {
		reviewCard.compare.SubscribeClicked(func() { fire(reviewCard.onCompare) })
	}
	if reviewCard.keep != nil {
		reviewCard.keep.SubscribeClicked(func() { fire(reviewCard.onKeep) })
	}
	if reviewCard.drop != nil {
		reviewCard.drop.SubscribeClicked(func() { fire(reviewCard.onDrop) })
	}

	reviewCard.SetShowingFix(true)
	return reviewCard
}

// SetFix fills in what the card says about the change: the one-line summary the
// gate produced, and where it landed.
func (rc *ReviewCard) SetFix(f fixset.Fix) {
	if rc.summary != nil {
		rc.summary.SetText(f.Summary)
	}
	if rc.where != nil {
		rc.where.SetText(shortPath(f.Path))
	}
}

// SetShowingFix tells the card which build it is being shown in, and reshapes
// it accordingly: with the fix compiled in there is something to decide about,
// without it there is only the way back.
//
// The asymmetry is the invariant on the type, not a styling choice. "Keep it"
// stops tracking the change so it becomes an ordinary uncommitted edit — which
// silently discards the fix if the tree does not currently contain it.
func (rc *ReviewCard) SetShowingFix(on bool) {
	rc.showingFix = on
	if rc.title != nil {
		rc.title.SetText(reviewCardTitle(on))
	}
	if rc.compare != nil {
		rc.compare.SetText(reviewCardCompareLabel(on, rc.instant))
		// Going back is the only thing left to do in the "before" build, so it
		// takes the emphasis the decision buttons carry in the other face.
		//
		// Both halves, because they do different jobs: the enum is what paints
		// (VariantName stopped resolving style when the unified style fields
		// landed — Button.variantStyles reads the enum), and the name is the
		// label catalog.ApplyVariant round-trips through the .glimmer.go file.
		// Setting only the name leaves the button looking exactly as Build left
		// it, which is a silent no-op you can only catch by looking.
		enum, name := reviewCardCompareVariant(on)
		rc.compare.SetVariant(enum)
		rc.compare.SetVariantName(name)
	}
}

// SetDecidable shows or hides the keep / put-back pair. See the type invariant:
// the question is whether the fix is in the working tree, not which version the
// card is currently showing.
func (rc *ReviewCard) SetDecidable(on bool) {
	if rc.sep != nil {
		rc.sep.Base().SetVisible(on)
	}
	if rc.actions != nil {
		rc.actions.Base().SetVisible(on)
	}
}

// SetInstant tells the card whether comparing is a page flip or a rebuild and
// relaunch. It only changes what the toggle is labelled — but a button that
// sometimes costs five seconds and a restart has to say so, or the first
// unexpected restart teaches people not to press it.
func (rc *ReviewCard) SetInstant(on bool) {
	rc.instant = on
	rc.SetShowingFix(rc.showingFix)
}

// SetCompareVisible shows or hides the before/after toggle. The bugs page's
// embedded preview renders both versions side by side, where a flip toggle
// would be a dead control — hosts that show both at once hide it.
func (rc *ReviewCard) SetCompareVisible(on bool) {
	if rc.compare != nil {
		rc.compare.Base().SetVisible(on)
	}
}

// SetOnYes and SetOnNo register the card's two answers. They are named for the
// question rather than the consequence because the card asks two different ones
// and both are yes/no: "does this look right?" answers yes by keeping the fix,
// "is this a bug?" answers yes by starting the fixer.
func (rc *ReviewCard) SetOnYes(fn func()) { rc.onKeep = fn }

// SetOnNo registers the negative answer — put the fix back, or "not a bug".
func (rc *ReviewCard) SetOnNo(fn func()) { rc.onDrop = fn }

// SetOnCompare registers the before/after flip. It costs a rebuild and a
// relaunch, which is why it is a deliberate action and not a hover preview.
func (rc *ReviewCard) SetOnCompare(fn func()) { rc.onCompare = fn }

// AskQuestion puts the card in its suggestion face: a question about the widget,
// asked before any code exists, answered yes or no.
//
// Yes is what starts a fixing run, so the question has to be worth a person's
// attention — this face exists so an agent can check the premise cheaply instead
// of spending a gate on something nobody considers broken.
//
// Everything the other face needs and this one doesn't is hidden rather than
// absent: there is no file to name yet and nothing to compare against, so the
// path line and the before/after toggle go away.
func (rc *ReviewCard) AskQuestion(question string) {
	rc.showingFix, rc.instant = true, true
	if rc.title != nil {
		rc.title.SetText("Is this a bug?")
	}
	if rc.summary != nil {
		rc.summary.SetText(question)
	}
	if rc.where != nil {
		rc.where.Base().SetVisible(false)
	}
	if rc.compare != nil {
		rc.compare.Base().SetVisible(false)
	}
	if rc.sep != nil {
		rc.sep.Base().SetVisible(false)
	}
	if rc.actions != nil {
		rc.actions.Base().SetVisible(true)
	}
	if rc.keep != nil {
		rc.keep.SetText("Yes, fix it")
	}
	if rc.drop != nil {
		rc.drop.SetText("No, it's fine")
	}
}

// TitleText is the heading the card currently shows, and CompareText the label
// on the before/after toggle. DecisionVisible reports whether the keep /
// put-back pair is on offer. All three exist so a test can assert the type's
// invariant without reaching into the child tree by ID; a card whose Build no
// longer declares that control reads as empty or absent rather than panicking.
func (rc *ReviewCard) TitleText() string {
	if rc.title == nil {
		return ""
	}
	return rc.title.Text
}

// CompareText is the current label on the before/after toggle.
func (rc *ReviewCard) CompareText() string {
	if rc.compare == nil {
		return ""
	}
	return rc.compare.Text
}

// DecisionVisible reports whether the keep / put-back pair is on offer.
func (rc *ReviewCard) DecisionVisible() bool {
	return rc.actions != nil && rc.actions.Base().IsVisible()
}

// CompareVisible reports whether the before/after toggle is on offer, and
// PathVisible whether the card names a file. Both are absent on the question
// face — nothing has been written, so there is no before and no path — and both
// are the kind of leftover that a rendered card makes easy to miss.
func (rc *ReviewCard) CompareVisible() bool {
	return rc.compare != nil && rc.compare.Base().IsVisible()
}

// PathVisible reports whether the card is naming a file.
func (rc *ReviewCard) PathVisible() bool {
	return rc.where != nil && rc.where.Base().IsVisible()
}

// CompareVariant is the toggle's effective button variant — the ENUM, because
// that is what actually paints. Reporting the VariantName here would make a
// test pass while the button on screen never changed.
func (rc *ReviewCard) CompareVariant() theme.ButtonVariant {
	if rc.compare == nil {
		return theme.ButtonFilled
	}
	return rc.compare.Variant
}

// reviewCardTitle phrases the card for the build actually running, so it can
// never imply you are looking at a change you are not.
func reviewCardTitle(showingFix bool) string {
	if showingFix {
		return "Does this look right?"
	}
	return "Here's the original"
}

// reviewCardCompareLabel names the other side of the toggle — always the thing
// you would get, never the thing you already have.
func reviewCardCompareLabel(showingFix, instant bool) string {
	label := "Back to the fix"
	if showingFix {
		label = "Show me the before"
	}
	if instant {
		return label
	}
	return label + " (restarts)"
}

// reviewCardCompareVariant is the toggle's emphasis: secondary while there is a
// decision competing for it, primary when it is the only way out. It returns
// the enum that paints and the catalog name that round-trips, which must agree.
func reviewCardCompareVariant(showingFix bool) (theme.ButtonVariant, string) {
	if showingFix {
		return theme.ButtonOutlined, "Outlined"
	}
	return theme.ButtonFilled, "Filled"
}

// shortPath keeps a repo-relative path to its last two segments, so a deep path
// can't stretch the card past the widget it is about.
func shortPath(p string) string {
	parts := strings.Split(p, "/")
	if len(parts) <= 2 {
		return p
	}
	return ".../" + strings.Join(parts[len(parts)-2:], "/")
}

// fire calls fn when it is set. The card's buttons are always live; whether
// they do anything is the host's business.
func fire(fn func()) {
	if fn != nil {
		fn()
	}
}
