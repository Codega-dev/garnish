package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// The action group carries exactly the buttons the caller named, so the row
// always matches the questions on screen — a detected ticket offers yes/no,
// a proposed fix offers keep/put-back, a settled one offers none.
func TestReviewPanel_SetActionsMatchesTheQuestions(t *testing.T) {
	panel := NewReviewPanel()
	if got := panel.ActionLabels(); len(got) != 0 {
		t.Fatalf("fresh panel action labels = %q, want none", got)
	}
	panel.SetActions([]ReviewAction{
		{ID: "a-yes", Label: "Yes, fix it"},
		{ID: "a-no", Label: "No, it's fine"},
	})
	if got := panel.ActionLabels(); len(got) != 2 || got[0] != "Yes, fix it" || got[1] != "No, it's fine" {
		t.Fatalf("action labels = %q, want the question face", got)
	}
	panel.SetActions(nil)
	if got := panel.ActionLabels(); len(got) != 0 {
		t.Fatalf("cleared action labels = %q, want none", got)
	}
	if g := panel.ActionGroup(); g != nil && g.Base().IsVisible() {
		t.Error("the group is still visible with no actions")
	}
}

// An action's Icon lands on the button's start icon — the same contract as
// Accordion's HeaderAction — while icon-less actions stay text only.
func TestReviewPanel_ActionsCarryIcons(t *testing.T) {
	panel := NewReviewPanel()
	pressed := 0
	panel.SetActions([]ReviewAction{
		{ID: "a-drop", Label: "Drop", Icon: "delete", OnPress: func() { pressed++ }},
		{ID: "a-keep", Label: "Keep"},
	})
	drop, ok := core.FindByID(panel, "a-drop").(*inputs.Button)
	if !ok {
		t.Fatal("no drop button in the action group")
	}
	if drop.Label.IconName != "delete" {
		t.Errorf("drop button icon = %q, want delete", drop.Label.IconName)
	}
	keep, ok := core.FindByID(panel, "a-keep").(*inputs.Button)
	if !ok {
		t.Fatal("no keep button in the action group")
	}
	if keep.Label.IconName != "" {
		t.Errorf("keep button icon = %q, want text only", keep.Label.IconName)
	}
	drop.TriggerClick()
	if pressed != 1 {
		t.Errorf("drop handler ran %d times, want 1", pressed)
	}
}

// The panel's child ids follow the data on screen: several actions, then
// fewer, then none; staged evidence in and out; a live widget per column;
// the Build-declared zoom toggle. Every id below is asserted so a second
// composition into the same ids (a duplicate declaration or a leaked row)
// breaks the tree loudly instead of rendering twice.
func TestReviewPanel_ChildIDsFollowRepresentativeData(t *testing.T) {
	panel := NewReviewPanel()
	ids := childIDs(t, panel)
	for _, want := range []string{
		"review-card", "review-actions", "review-action-group",
		"review-marks-label", "review-marks", "review-zoom",
		"review-images", "review-col-a", "review-col-b",
		"review-img-a-header", "review-img-a", "review-live-a", "review-cap-a",
		"review-img-b-header", "review-img-b", "review-live-b", "review-cap-b",
		"review-evidence", "review-finding", "review-oracle", "review-votes",
		"review-chat", "Alert3",
	} {
		if !ids[want] {
			t.Errorf("fresh panel is missing child id %q", want)
		}
	}
	if ids["review_action_group_btn_0"] {
		t.Error("fresh panel still carries the designer placeholder button")
	}
	if zoom, ok := core.FindByID(panel, "review-zoom").(*inputs.Button); !ok {
		t.Fatal("no Build-declared review-zoom button")
	} else if zoom.Base().IsVisible() {
		t.Error("review-zoom starts visible, want hidden until EnsureZoom")
	}

	// Several rows, then fewer, then none.
	panel.SetActions([]ReviewAction{
		{ID: "t-yes", Label: "Yes"},
		{ID: "t-no", Label: "No"},
		{ID: "t-next", Label: "Next"},
	})
	if got := panel.ActionLabels(); len(got) != 3 {
		t.Fatalf("action labels = %q, want 3 rows", got)
	}
	for _, id := range []string{"t-yes", "t-no", "t-next"} {
		if _, ok := core.FindByID(panel, id).(*inputs.Button); !ok {
			t.Errorf("no button with id %q after SetActions", id)
		}
	}
	panel.SetActions([]ReviewAction{{ID: "t-next", Label: "Next"}})
	if got := panel.ActionLabels(); len(got) != 1 || got[0] != "Next" {
		t.Fatalf("action labels = %q, want just Next", got)
	}
	if _, ok := core.FindByID(panel, "t-yes").(*inputs.Button); ok {
		t.Error("t-yes still in the tree after shrinking to one row")
	}
	panel.RemoveAction("t-next")
	if got := panel.ActionLabels(); len(got) != 0 {
		t.Fatalf("action labels = %q, want none after RemoveAction", got)
	}
	if g := panel.ActionGroup(); g != nil && g.Base().IsVisible() {
		t.Error("the group is still visible with no actions")
	}

	// Staged evidence swaps the slot body; clearing it restores the pair.
	panel.SetEvidence(inputs.NewLabel("staged-1", "first"))
	kids := panelEvidenceChildren(t, panel)
	if len(kids) != 1 || kids[0].ID() != "staged-1" {
		t.Fatalf("evidence children = %v, want [staged-1]", childIDList(kids))
	}
	panel.SetEvidence(inputs.NewLabel("staged-2", "second"))
	kids = panelEvidenceChildren(t, panel)
	if len(kids) != 1 || kids[0].ID() != "staged-2" {
		t.Fatalf("evidence children = %v, want [staged-2]", childIDList(kids))
	}
	panel.SetEvidence(nil)
	if kids := panelEvidenceChildren(t, panel); len(kids) != 0 {
		t.Fatalf("evidence children = %v, want none after clear", childIDList(kids))
	}

	// One live widget per column, each removable on its own.
	panel.SetLiveSlot("a", inputs.NewLabel("live-a", "live"))
	if got := panel.LiveSlot("a"); got == nil || got.ID() != "live-a" {
		t.Fatalf("live slot a = %v, want live-a", got)
	}
	panel.SetLiveSlot("b", inputs.NewLabel("live-b", "live"))
	if got := panel.LiveSlot("b"); got == nil || got.ID() != "live-b" {
		t.Fatalf("live slot b = %v, want live-b", got)
	}
	panel.SetLiveSlot("a", nil)
	if got := panel.LiveSlot("a"); got != nil {
		t.Fatalf("live slot a = %v, want nil after clear", got.ID())
	}
	if got := panel.LiveSlot("b"); got == nil || got.ID() != "live-b" {
		t.Fatalf("clearing slot a disturbed slot b: %v", got)
	}
	panel.ClearLive()
	// Clearing hides the hosts but keeps their widgets, so the host can
	// re-show the same live widget without rebinding it.
	for _, id := range []string{"review-live-a", "review-live-b"} {
		host, ok := core.FindByID(panel, id).(*inputs.Container)
		if !ok {
			t.Fatalf("no %s container in the tree", id)
		}
		if host.Base().IsVisible() {
			t.Errorf("%s still visible after ClearLive", id)
		}
	}
	if got := panel.LiveSlot("b"); got == nil || got.ID() != "live-b" {
		t.Fatalf("ClearLive dropped slot b's widget: %v", got)
	}

	// The zoom toggle shows and hides without stacking its handler.
	fires := 0
	panel.EnsureZoom(true, func() { fires++ })
	panel.EnsureZoom(true, func() { fires += 100 })
	zoom, ok := core.FindByID(panel, "review-zoom").(*inputs.Button)
	if !ok {
		t.Fatal("review-zoom left the tree")
	}
	if !zoom.Base().IsVisible() {
		t.Error("review-zoom hidden after EnsureZoom(true)")
	}
	zoom.TriggerClick()
	if fires != 1 {
		t.Errorf("zoom handler ran %d times, want exactly 1 (no stacked subscription)", fires)
	}
	panel.EnsureZoom(false, nil)
	if zoom.Base().IsVisible() {
		t.Error("review-zoom still visible after EnsureZoom(false)")
	}
}

// childIDs collects every descendant id (plus the root) into a set.
func childIDs(t *testing.T, w core.Widget) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	var walk func(core.Widget)
	walk = func(n core.Widget) {
		if n == nil {
			return
		}
		out[n.ID()] = true
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(w)
	return out
}

// panelEvidenceChildren reads the evidence slot's body by id, so the test
// asserts what is on screen rather than reaching into the panel struct.
func panelEvidenceChildren(t *testing.T, panel *ReviewPanel) []core.Widget {
	t.Helper()
	host, ok := core.FindByID(panel, "review-evidence").(*inputs.Container)
	if !ok {
		t.Fatal("no review-evidence container in the tree")
	}
	return host.Children()
}

// childIDList renders a child slice as ids for failure messages.
func childIDList(kids []core.Widget) []string {
	out := make([]string, 0, len(kids))
	for _, k := range kids {
		out = append(out, k.ID())
	}
	return out
}

// Every press publishes through the group signal without saying which button
// it was; the per-button OnPress still records what the answer was.
func TestReviewPanel_ActionsPressedFiresWithoutAnIndex(t *testing.T) {
	panel := NewReviewPanel()
	var answers []string
	pressed := 0
	unsub := panel.SubscribeActionsPressed(func() { pressed++ })
	defer unsub()
	panel.SetActions([]ReviewAction{
		{ID: "a-yes", Label: "Yes", OnPress: func() { answers = append(answers, "yes") }},
		{ID: "a-no", Label: "No", OnPress: func() { answers = append(answers, "no") }},
	})
	yes, ok := core.FindByID(panel, "a-yes").(*inputs.Button)
	if !ok {
		t.Fatal("no yes button in the action group")
	}
	yes.TriggerClick()
	no, ok := core.FindByID(panel, "a-no").(*inputs.Button)
	if !ok {
		t.Fatal("no no button in the action group")
	}
	no.TriggerClick()
	if pressed != 2 {
		t.Errorf("pressed fired %d times for 2 clicks, want 2", pressed)
	}
	if len(answers) != 2 || answers[0] != "yes" || answers[1] != "no" {
		t.Errorf("answers = %q, want the per-button handlers to have run", answers)
	}
}

// The designer placeholder Label1/"Description" is gone: a fresh panel has
// no child with that id and no Label carrying that text.
func TestReviewPanel_HasNoLeftoverPlaceholderLabel(t *testing.T) {
	panel := NewReviewPanel()
	if w := core.FindByID(panel, "Label1"); w != nil {
		t.Error("fresh panel still has child id Label1, want the placeholder removed")
	}
	var walk func(n core.Widget)
	walk = func(n core.Widget) {
		if n == nil {
			return
		}
		if lbl, ok := n.(*inputs.Label); ok && lbl.Text == "Description" {
			t.Errorf("fresh panel still has a Label %q with text %q, want the placeholder removed", lbl.ID(), lbl.Text)
		}
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(panel)
}

// The marks label follows the marks switch: hiding the switch hides its
// label too, and showing it shows both, so text mode never orphans "Marks".
func TestReviewPanel_MarksLabelFollowsTheSwitch(t *testing.T) {
	panel := NewReviewPanel()
	panel.SetMarksVisible(false)
	if w := core.FindByID(panel, "review-marks"); w == nil {
		t.Fatal("no review-marks switch in the tree")
	} else if w.Base().IsVisible() {
		t.Error("review-marks still visible after SetMarksVisible(false)")
	}
	if w := core.FindByID(panel, "review-marks-label"); w == nil {
		t.Fatal("no review-marks-label in the tree")
	} else if w.Base().IsVisible() {
		t.Error("review-marks-label still visible after SetMarksVisible(false)")
	}
	panel.SetMarksVisible(true)
	if w := core.FindByID(panel, "review-marks"); w == nil {
		t.Fatal("no review-marks switch in the tree")
	} else if !w.Base().IsVisible() {
		t.Error("review-marks hidden after SetMarksVisible(true)")
	}
	if w := core.FindByID(panel, "review-marks-label"); w == nil {
		t.Fatal("no review-marks-label in the tree")
	} else if !w.Base().IsVisible() {
		t.Error("review-marks-label hidden after SetMarksVisible(true)")
	}
}

// The text-row decision row is six peer answers, so its group wears the
// Outlined segment look rather than the single-primary Filled variant.
func TestReviewPanel_DecisionGroupHasNoPrimary(t *testing.T) {
	panel := NewReviewPanel()
	noop := func() {}
	panel.SetTextActions(noop, noop, noop, noop, noop, noop)
	g := panel.ActionGroup()
	if g == nil {
		t.Fatal("no action group in the tree")
	}
	if got := g.Len(); got != 6 {
		t.Fatalf("action group has %d buttons, want 6", got)
	}
	if g.Variant != theme.ButtonOutlined {
		t.Errorf("action group variant = %v, want Outlined", g.Variant)
	}
	if g.Variant == theme.ButtonFilled {
		t.Error("action group variant is Filled, want Outlined so no single primary is claimed")
	}
}

// The premise label is declared in Build, ahead of the alert: SetPremise
// and HidePremise only write it, so the panel's child count never changes.
func TestReviewPanel_Premise(t *testing.T) {
	panel := NewReviewPanel()
	kids := panel.Children()
	if len(kids) == 0 || kids[0].ID() != "review-premise" {
		t.Fatalf("first child = %v, want review-premise", childIDList(kids))
	}
	lbl, ok := core.FindByID(panel, "review-premise").(*inputs.Label)
	if !ok {
		t.Fatal("no review-premise label in the tree")
	}
	if lbl.Base().IsVisible() {
		t.Error("review-premise starts visible, want hidden")
	}
	panel.SetPremise("x")
	if got := panel.PremiseText(); got != "x" {
		t.Errorf("PremiseText() = %q, want %q", got, "x")
	}
	if !lbl.Base().IsVisible() {
		t.Error("review-premise hidden after SetPremise")
	}
	if got := panel.Children(); len(got) != len(kids) || got[0].ID() != "review-premise" {
		t.Fatalf("children after SetPremise = %v, want first child review-premise, count %d", childIDList(got), len(kids))
	}
	panel.SetPremise("y")
	if got := panel.Children(); len(got) != len(kids) {
		t.Fatalf("children after second SetPremise = %v, want count %d (no second premise child)", childIDList(got), len(kids))
	}
	panel.HidePremise()
	if got := panel.PremiseText(); got != "" {
		t.Errorf("PremiseText() = %q after HidePremise, want empty", got)
	}
	if lbl.Base().IsVisible() {
		t.Error("review-premise still visible after HidePremise")
	}
}

// ShowMessage reaches the banner through ShowInfo.
func TestReviewPanel_ShowMessage(t *testing.T) {
	panel := NewReviewPanel()
	panel.ShowMessage("m")
	if got := panel.MessageText(); got != "m" {
		t.Errorf("MessageText() = %q, want %q", got, "m")
	}
	if !panel.MessageVisible() {
		t.Error("MessageVisible() = false after ShowMessage, want true")
	}
}

// SetEvidence mounts exactly one widget in review-evidence, unmounts the
// previous one on replacement, and restores the image pair when cleared.
func TestReviewPanel_SetEvidenceMountsAndUnmounts(t *testing.T) {
	panel := NewReviewPanel()
	w := inputs.NewLabel("ev-1", "first")
	panel.SetEvidence(w)
	kids := panelEvidenceChildren(t, panel)
	if len(kids) != 1 || kids[0] != w {
		t.Fatalf("evidence children = %v, want only ev-1", childIDList(kids))
	}
	if w.Parent() == nil {
		t.Fatal("ev-1 parent is nil after SetEvidence")
	}
	w2 := inputs.NewLabel("ev-2", "second")
	panel.SetEvidence(w2)
	if w.Parent() != nil {
		t.Errorf("replaced ev-1 parent = %v, want nil after unmount", w.Parent())
	}
	kids = panelEvidenceChildren(t, panel)
	if len(kids) != 1 || kids[0] != w2 {
		t.Fatalf("evidence children = %v, want only ev-2", childIDList(kids))
	}
	panel.SetEvidence(nil)
	if kids := panelEvidenceChildren(t, panel); len(kids) != 0 {
		t.Fatalf("evidence children = %v, want none after SetEvidence(nil)", childIDList(kids))
	}
	if imgs, ok := core.FindByID(panel, "review-images").(*inputs.Container); !ok || !imgs.Base().IsVisible() {
		t.Error("review-images not visible after SetEvidence(nil)")
	}
	if ev, ok := core.FindByID(panel, "review-evidence").(*inputs.Container); !ok || ev.Base().IsVisible() {
		t.Error("review-evidence still visible after SetEvidence(nil)")
	}
}

// Setting a live slot to the widget it already holds leaves it mounted.
func TestReviewPanel_SetLiveSlotSameWidgetStaysMounted(t *testing.T) {
	panel := NewReviewPanel()
	w := inputs.NewLabel("live-a", "live")
	panel.SetLiveSlot("a", w)
	panel.SetLiveSlot("a", w)
	if got := panel.LiveSlot("a"); got != w {
		t.Fatalf("LiveSlot(a) = %v, want the same widget", got)
	}
	host, ok := core.FindByID(panel, "review-live-a").(*inputs.Container)
	if !ok {
		t.Fatal("no review-live-a container in the tree")
	}
	if w.Parent() != core.Widget(host) {
		t.Errorf("live-a parent = %v, want the review-live-a host", w.Parent())
	}
	kids := host.Children()
	if len(kids) != 1 || kids[0] != w {
		t.Fatalf("review-live-a children = %v, want only live-a", childIDList(kids))
	}
}

// The live hosts and evidence slot start hidden: they only hold content some
// of the time, so a fresh card must not render three empty containers.
func TestReviewPanel_SlotsStartHidden(t *testing.T) {
	panel := NewReviewPanel()
	for _, id := range []string{"review-live-a", "review-live-b", "review-evidence"} {
		c, ok := core.FindByID(panel, id).(*inputs.Container)
		if !ok {
			t.Fatalf("no %s container in the tree", id)
		}
		if c.Base().IsVisible() {
			t.Errorf("%s starts visible, want hidden", id)
		}
	}
	panel.SetEvidence(inputs.NewLabel("ev", "x"))
	if c, _ := core.FindByID(panel, "review-evidence").(*inputs.Container); c == nil || !c.Base().IsVisible() {
		t.Error("review-evidence not visible after SetEvidence")
	}
	panel.SetLiveSlot("a", inputs.NewLabel("la", "x"))
	if c, _ := core.FindByID(panel, "review-live-a").(*inputs.Container); c == nil || !c.Base().IsVisible() {
		t.Error("review-live-a not visible after SetLiveSlot")
	}
}

func TestReviewPanelPremiseDeclaredInBuild(t *testing.T) {
	panel := NewReviewPanel()
	lbl, ok := core.FindByID(panel, "review-premise").(*inputs.Label)
	if !ok {
		t.Fatal("no review-premise label right after NewReviewPanel")
	}
	if lbl.Wrap != true {
		t.Error("review-premise Wrap = false, want true")
	}
	kids := panel.Children()
	if len(kids) == 0 || kids[0] != core.Widget(lbl) {
		t.Fatalf("first child = %v, want review-premise label", kids)
	}
	if lbl.Base().IsVisible() {
		t.Error("review-premise visible right after NewReviewPanel, want hidden")
	}
	before := len(kids)
	panel.SetPremise("x")
	if panel.PremiseText() != "x" {
		t.Errorf("PremiseText() = %q, want %q", panel.PremiseText(), "x")
	}
	if !lbl.Base().IsVisible() {
		t.Error("review-premise hidden after SetPremise, want visible")
	}
	if got := len(panel.Children()); got != before {
		t.Errorf("child count = %d after SetPremise, want %d (unchanged)", got, before)
	}
	panel.HidePremise()
	if lbl.Base().IsVisible() {
		t.Error("review-premise visible after HidePremise, want hidden")
	}
	if panel.PremiseText() != "" {
		t.Errorf("PremiseText() = %q after HidePremise, want %q", panel.PremiseText(), "")
	}
}

func TestReviewPanelEvidenceSlotStamped(t *testing.T) {
	panel := NewReviewPanel()
	host, ok := core.FindByID(panel, "review-evidence").(*inputs.Container)
	if !ok {
		t.Fatal("no review-evidence container in the tree")
	}
	images, ok := core.FindByID(panel, "review-images").(*inputs.Container)
	if !ok {
		t.Fatal("no review-images container in the tree")
	}
	w1 := inputs.NewLabel("ev-1", "first")
	panel.SetEvidence(w1)
	kids := host.Children()
	if len(kids) != 1 || kids[0] != core.Widget(w1) {
		t.Fatalf("evidence children = %v, want [w1]", childIDList(kids))
	}
	if !host.Base().IsVisible() {
		t.Error("review-evidence hidden after SetEvidence(w1), want visible")
	}
	if images.Base().IsVisible() {
		t.Error("review-images visible after SetEvidence(w1), want hidden")
	}
	w2 := inputs.NewLabel("ev-2", "second")
	panel.SetEvidence(w2)
	kids = host.Children()
	if len(kids) != 1 || kids[0] != core.Widget(w2) {
		t.Fatalf("evidence children = %v, want [w2]", childIDList(kids))
	}
	if w1.Parent() != nil {
		t.Error("replaced evidence widget still parented, want unparented")
	}
	panel.SetEvidence(nil)
	if kids := host.Children(); len(kids) != 0 {
		t.Fatalf("evidence children = %v, want none after SetEvidence(nil)", childIDList(kids))
	}
	if host.Base().IsVisible() {
		t.Error("review-evidence visible after SetEvidence(nil), want hidden")
	}
	if !images.Base().IsVisible() {
		t.Error("review-images hidden after SetEvidence(nil), want visible")
	}
}

func TestReviewPanelLiveSlotStamped(t *testing.T) {
	panel := NewReviewPanel()
	host, ok := core.FindByID(panel, "review-live-a").(*inputs.Container)
	if !ok {
		t.Fatal("no review-live-a container in the tree")
	}
	img, ok := core.FindByID(panel, "review-img-a").(*inputs.Image)
	if !ok {
		t.Fatal("no review-img-a in the tree")
	}
	w1 := inputs.NewLabel("live-a-1", "first")
	panel.SetLiveSlot("a", w1)
	if panel.LiveSlot("a") != core.Widget(w1) {
		t.Fatalf("LiveSlot(a) = %v, want w1", panel.LiveSlot("a"))
	}
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(w1) {
		t.Fatalf("review-live-a children = %v, want [w1]", childIDList(kids))
	}
	if !host.Base().IsVisible() {
		t.Error("review-live-a hidden after SetLiveSlot(a, w1), want visible")
	}
	if img.Base().IsVisible() {
		t.Error("review-img-a visible after SetLiveSlot(a, w1), want hidden")
	}
	w2 := inputs.NewLabel("live-a-2", "second")
	panel.SetLiveSlot("a", w2)
	if panel.LiveSlot("a") != core.Widget(w2) {
		t.Fatalf("LiveSlot(a) = %v, want w2", panel.LiveSlot("a"))
	}
	if kids := host.Children(); len(kids) != 1 || kids[0] != core.Widget(w2) {
		t.Fatalf("review-live-a children = %v, want [w2]", childIDList(kids))
	}
	if w1.Parent() != nil {
		t.Error("replaced live widget still parented, want unparented")
	}
	panel.SetLiveSlot("a", nil)
	if panel.LiveSlot("a") != nil {
		t.Fatalf("LiveSlot(a) = %v, want nil after clear", panel.LiveSlot("a"))
	}
	if kids := host.Children(); len(kids) != 0 {
		t.Fatalf("review-live-a children = %v, want none after clear", childIDList(kids))
	}
	if host.Base().IsVisible() {
		t.Error("review-live-a visible after SetLiveSlot(a, nil), want hidden")
	}
	if !img.Base().IsVisible() {
		t.Error("review-img-a hidden after SetLiveSlot(a, nil), want visible")
	}
	w3 := inputs.NewLabel("live-b-1", "b")
	panel.SetLiveSlot("b", w3)
	if panel.LiveSlot("b") != core.Widget(w3) {
		t.Fatalf("LiveSlot(b) = %v, want w3", panel.LiveSlot("b"))
	}
}

// Verification record for Epic 1222.3 step 2 (recorded in this in-surface
// file because pages/ is off limits for this task):
//
//	go test ./pages -run 'TestBoardTicketHeader_' -count=10 -v
//
// fails identically on the merged branch (HEAD 0ed2187) and on main at the
// merged commit 75f138c: TestBoardTicketHeader_RecordFollowsSuccessfulChange
// times out at pages/ticket_header_test.go:449 on the first iteration
// (5.02s / 5.04s), while the remaining nine iterations pass. The failure is
// therefore present in main's pages/ code, not introduced by this Epic,
// which changes only cards/ and conformance/. No pages/ or widgets/ file
// was edited to make it pass.
