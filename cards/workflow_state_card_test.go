package cards

import (
	"image"
	"image/color"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// The card is a DropTarget so foreign outcome badges can reroute onto
// the state itself — checked at compile time, since satisfaction is
// implicit and a refactor could otherwise drop it silently.
var _ dnd.DropTarget = (*WorkflowStateCard)(nil)

func TestWorkflowStateCard_ResolvesChildren(t *testing.T) {
	card := NewWorkflowStateCard()
	if card.card == nil {
		t.Error("NewWorkflowStateCard left the card unresolved")
	}
	if card.title == nil {
		t.Error("NewWorkflowStateCard left the header label unresolved")
	}
	if card.Card() == nil || card.Card().CardVariant != inputs.CardElevated {
		t.Error("inner card should be an elevated card so the fill follows elevation")
	}
}

// TestWorkflowStateCard_HeaderSharesIconAndTextSize pins the single-label
// contract: one widget carries the kind glyph and the name under one
// Typography, with the glyph pinned to the text size — two widgets could
// drift apart, one cannot.
func TestWorkflowStateCard_HeaderSharesIconAndTextSize(t *testing.T) {
	card := NewWorkflowStateCard()
	card.SetWorkflowState(workflowgraph.State{Name: "confirmed", Category: "in_progress", Kind: "human"})
	if card.title == nil {
		t.Fatal("header label unresolved")
	}
	if card.title.Typography != theme.UITextStyleSubtitle {
		t.Errorf("header typography = %v, want a single shared Subtitle", card.title.Typography)
	}
	if card.title.IconName != theme.IconPerson {
		t.Errorf("header icon = %q, want the kind glyph on the same label", card.title.IconName)
	}
	if px, want := card.title.IconSize, theme.Active().Tokens.UITextStyles[theme.UITextStyleSubtitle].FontSize; want > 0 && px != want {
		t.Errorf("header IconSize = %d, want the Subtitle px %d", px, want)
	}
}

func TestWorkflowStateCard_SetWorkflowState(t *testing.T) {
	cases := []struct {
		st     workflowgraph.State
		icon   string
		border theme.ColorToken
	}{
		{workflowgraph.State{Name: "detected", Category: "open", Kind: "initial"},
			theme.IconTerminal, theme.ColorOutline},
		{workflowgraph.State{Name: "queued", Category: "todo", Kind: "plugin"},
			theme.IconTerminal, theme.ColorOutline},
		{workflowgraph.State{Name: "confirmed", Category: "in_progress", Kind: "human"},
			theme.IconPerson, theme.ColorPrimary},
		{workflowgraph.State{Name: "implemented", Category: "done", Kind: "human"},
			theme.IconPerson, theme.ColorSuccess},
		{workflowgraph.State{Name: "dismissed", Category: "done", Kind: "plugin"},
			theme.IconTerminal, theme.ColorSuccess},
		{workflowgraph.State{Name: "abandoned", Category: "dropped", Kind: "human"},
			theme.IconPerson, theme.ColorError},
		{workflowgraph.State{Name: "declined", Category: "dropped", Kind: "human"},
			theme.IconPerson, theme.ColorError},
	}
	for _, tc := range cases {
		card := NewWorkflowStateCard()
		card.SetWorkflowState(tc.st)
		if card.TitleText() != prettyStateName(tc.st.Name) {
			t.Errorf("%s title = %q, want the prettified state name", tc.st.Name, card.TitleText())
		}
		if card.Card().Headline() != "" {
			t.Errorf("%s headline = %q, want empty (name lives in the header title)", tc.st.Name, card.Card().Headline())
		}
		if card.Card().Supporting() != "" {
			t.Errorf("%s supporting = %q, want empty (category rides the border)", tc.st.Name, card.Card().Supporting())
		}
		if card.ActorIcon() != tc.icon {
			t.Errorf("%s icon = %q, want %q",
				tc.st.Name, card.ActorIcon(), tc.icon)
		}
		if card.Card().BorderColor != theme.TokenColor(tc.border) {
			t.Errorf("%s border = %v, want token %v", tc.st.Name, card.Card().BorderColor, tc.border)
		}
		if !card.Card().Fill.IsZero() {
			t.Errorf("%s fill = %v, want unset (follows elevation)", tc.st.Name, card.Card().Fill)
		}
	}
}

func TestWorkflowStateCard_RecordInputDeclared(t *testing.T) {
	ins := catalog.DeclaredRecordInputs("WorkflowStateCard")
	if len(ins) == 0 {
		t.Fatal("WorkflowStateCard declares no record input, so the graph wizard never offers it as a node template")
	}
	if ins[0].Setter != "SetTitle" {
		t.Errorf("primary input setter = %q, want SetTitle", ins[0].Setter)
	}
}

// TestWorkflowStateCard_ChildrenParentToCard pins the SetSelf-before-Build
// ordering: every designer-built child must parent to the outer card,
// so drop delivery walking hits up via Parent() reaches the card's
// DropTarget instead of stopping at the inner BaseWidget (which
// implements none, and would let chrome hits die while padding hits
// worked — the halo's SetSelf bug in miniature).
func TestWorkflowStateCard_ChildrenParentToCard(t *testing.T) {
	card := NewWorkflowStateCard()
	if card.Card() == nil {
		t.Fatal("inner card unresolved")
	}
	if got := card.Card().Parent(); got != core.Widget(card) {
		t.Errorf("inner card parent = %T, want the outer *WorkflowStateCard", got)
	}
}

// TestWorkflowStateCard_OutcomeDrop pins card drops: a foreign state's
// outcome badge hovers (ring on), accepts, and reroutes through
// OnOutcomeDrop with (origin, card state, event); the card's own state
// and non-outcome payloads decline at every stage (no hover, no
// accept, drop rejects).
func TestWorkflowStateCard_OutcomeDrop(t *testing.T) {
	card := NewWorkflowStateCard()
	card.SetStateID("s2")

	var gotFrom, gotTo string
	var gotPayload any
	card.OnOutcomeDrop = func(fromID, toID string, ev *core.DropEvent) bool {
		gotFrom, gotTo, gotPayload = fromID, toID, ev.Payload
		return true
	}

	// The drop highlight swaps the card's own border slot (an outside
	// ring would be cut by the node frame's exactly-sized cache), so
	// hover/armed must move BorderColor — and disarm must restore the
	// category-derived color.
	outlineBorder := theme.TokenColor(theme.ColorOutline)
	if got := card.DropBorderColor(); got != outlineBorder {
		t.Fatalf("resting border = %v, want the category-derived %v", got, outlineBorder)
	}
	foreign := &core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s1"), Payload: "success"}
	card.OnDragEnter(foreign)
	if !card.DropHovered() {
		t.Error("foreign drag enter should light hover")
	}
	if got := card.DropBorderColor(); got != theme.TokenColor(theme.ColorPrimary) {
		t.Errorf("hover border = %v, want Primary", got)
	}
	over := &core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s1")}
	card.OnDragOver(over)
	if !over.Accept {
		t.Error("foreign drag over should accept")
	}
	dropEv := &core.DropEvent{PayloadType: workflowgraph.OutcomeMime("s1"), Payload: "success"}
	if !card.OnDrop(dropEv) {
		t.Fatal("foreign drop should accept")
	}
	if gotFrom != "s1" || gotTo != "s2" || gotPayload != "success" {
		t.Errorf("delegate got (%q, %q, %v), want (s1, s2, success)", gotFrom, gotTo, gotPayload)
	}
	if card.DropHovered() {
		t.Error("drop should clear hover")
	}
	if got := card.DropBorderColor(); got != outlineBorder {
		t.Errorf("post-drop border = %v, want the restored %v", got, outlineBorder)
	}

	self := &core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s2")}
	card.OnDragEnter(self)
	if card.DropHovered() {
		t.Error("own-state drag must not light hover (a self-route is never a reroute)")
	}
	if got := card.DropBorderColor(); got != outlineBorder {
		t.Errorf("own-state hover must leave the border at %v, got %v", outlineBorder, got)
	}
	selfOver := &core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s2")}
	card.OnDragOver(selfOver)
	if selfOver.Accept {
		t.Error("own-state drag must not accept")
	}
	if card.OnDrop(&core.DropEvent{PayloadType: workflowgraph.OutcomeMime("s2"), Payload: "success"}) {
		t.Error("own-state drop must reject")
	}

	other := &core.DragEvent{PayloadType: "application/x-other"}
	card.OnDragEnter(other)
	if card.DropHovered() {
		t.Error("non-outcome drag must not light hover")
	}
	if card.OnDrop(&core.DropEvent{PayloadType: "application/x-other"}) {
		t.Error("non-outcome drop must reject")
	}

	card.OnOutcomeDrop = nil
	if card.OnDrop(dropEv) {
		t.Error("nil callback must reject")
	}

	card.SetArmed(true)
	if !card.DropArmed() {
		t.Error("SetArmed(true) should arm")
	}
	if got := card.DropBorderColor(); got != theme.TokenColor(theme.ColorPrimary) {
		t.Errorf("armed border = %v, want Primary", got)
	}
	// The width bump carries the highlight on already-Primary cards
	// (in_progress borders), where a color swap alone would vanish.
	if got := card.Card().BorderWidth.Literal; got != cardDropBorderW {
		t.Errorf("armed border width = %d, want %d", got, cardDropBorderW)
	}
	card.SetArmed(false)
	if card.DropArmed() {
		t.Error("SetArmed(false) should disarm")
	}
	if got := card.DropBorderColor(); got != outlineBorder {
		t.Errorf("disarmed border = %v, want the restored %v", got, outlineBorder)
	}
	if got := card.Card().BorderWidth.Literal; got != cardRestBorderW {
		t.Errorf("disarmed border width = %d, want the rested %d", got, cardRestBorderW)
	}
}

// TestWorkflowStateCard_ArmedBorderPaints pins the highlight end to
// end: an armed card paints Primary pixels along its top border on a
// headless CPU surface, disarmed paints the category Outline. Field
// assertions alone cannot catch a paint path that drops the slot
// (a memoized chrome, a cache that never invalidates), so this draws
// the real widget twice through the same Draw the node frame calls.
func TestWorkflowStateCard_ArmedBorderPaints(t *testing.T) {
	// Paint resolves the Primary token through the active theme, so pin
	// Light: without it the suite's theme is whatever a sibling left
	// behind (often the zero theme, whose Primary is transparent and can
	// never paint).
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	paint := func(armed bool) *image.RGBA {
		card := NewWorkflowStateCard()
		card.SetStateID("s2")
		sz := card.Measure(render.Constraints{MaxW: 400, MaxH: 400})
		card.Layout(render.Rect{X: 20, Y: 20, W: sz.W, H: sz.H})
		card.SetArmed(armed)
		surf := canvas.NewCPUSurface(440, 440)
		surf.FillRect(image.Rect(0, 0, 440, 440), theme.Active().Tokens.Surface)
		card.Draw(surf)
		return surf.Image()
	}
	primary := theme.Active().Tokens.Primary
	close := func(a, b color.RGBA) bool {
		dr := int(a.R) - int(b.R)
		dg := int(a.G) - int(b.G)
		db := int(a.B) - int(b.B)
		return dr*dr+dg*dg+db*db < 40*40
	}
	// Top border band: the 2px outline plus AA bleed on either side.
	countPrimary := func(img *image.RGBA) int {
		n := 0
		for y := 18; y < 25; y++ {
			for x := 20; x < 320; x++ {
				if px := img.RGBAAt(x, y); px.A >= 0x80 && close(px, primary) {
					n++
				}
			}
		}
		return n
	}
	if got := countPrimary(paint(false)); got != 0 {
		t.Errorf("resting card painted %d Primary border pixels — highlight must be arm-gated", got)
	}
	if got := countPrimary(paint(true)); got == 0 {
		t.Error("armed card painted no Primary border pixels — the border swap never reaches paint")
	}
}

// TestWorkflowStateCard_OutcomeDropConnectivity pins the host's
// connectivity gate: with AcceptOutcome set, unconnected origins
// decline at every stage (no hover, no accept, drop rejects) while
// connected ones flow. Nil AcceptOutcome keeps the standalone
// accept-all-foreign behavior pinned above.
func TestWorkflowStateCard_OutcomeDropConnectivity(t *testing.T) {
	card := NewWorkflowStateCard()
	card.SetStateID("s2")
	// Only s1 connects to s2; s9 does not.
	card.AcceptOutcome = func(origin string) bool { return origin == "s1" }

	delegate := false
	card.OnOutcomeDrop = func(_, _ string, _ *core.DropEvent) bool {
		delegate = true
		return true
	}

	card.OnDragEnter(&core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s9")})
	if card.DropHovered() {
		t.Error("unconnected origin must not light hover")
	}
	unconnected := &core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s9")}
	card.OnDragOver(unconnected)
	if unconnected.Accept {
		t.Error("unconnected origin must not accept")
	}
	if card.OnDrop(&core.DropEvent{PayloadType: workflowgraph.OutcomeMime("s9"), Payload: "success"}) {
		t.Error("unconnected origin must reject the drop")
	}
	if delegate {
		t.Error("rejected drop must not delegate")
	}

	card.OnDragEnter(&core.DragEvent{PayloadType: workflowgraph.OutcomeMime("s1")})
	if !card.DropHovered() {
		t.Error("connected origin should light hover")
	}
	if !card.OnDrop(&core.DropEvent{PayloadType: workflowgraph.OutcomeMime("s1"), Payload: "success"}) {
		t.Error("connected origin should drop")
	}
	if !delegate {
		t.Error("connected drop should delegate")
	}
}

func TestWorkflowStateCard_NilTolerant(t *testing.T) {
	card := &WorkflowStateCard{}
	card.SetTitle("x")
	card.SetCategory("done")
	card.SetActorKind("human")
	card.SetWorkflowState(workflowgraph.State{Name: "x"})
	if card.TitleText() != "" || card.ActorIcon() != "" || card.Card() != nil {
		t.Error("zero card should degrade to empty accessors rather than resolving")
	}
}

func TestPrettyStateName(t *testing.T) {
	for slug, want := range map[string]string{
		"detected":           "Detected",
		"changes_requested":  "Changes Requested",
		"fix_proposed":       "Fix Proposed",
		"auto_resolved":      "Auto Resolved",
		"implemented":        "Implemented",
		"in_progress":        "In Progress",
		"":                   "",
		"already Pretty":     "Already Pretty",
		"double__underscore": "Double Underscore",
	} {
		if got := prettyStateName(slug); got != want {
			t.Errorf("prettyStateName(%q) = %q, want %q", slug, got, want)
		}
	}
}

func TestWorkflowStateCard_HandlerSeedsAndFires(t *testing.T) {
	card := NewWorkflowStateCard()
	card.SetWorkflowState(workflowgraph.State{ID: "st-1", Name: "queued", Category: "todo", Kind: "plugin", Handler: "mci.bugs.fix"})
	if got := card.Handler(); got != "mci.bugs.fix" {
		t.Fatalf("Handler = %q, want the state's stored binding", got)
	}
	var gotID, gotHandler string
	card.OnHandlerChanged = func(stateID, handler string) { gotID, gotHandler = stateID, handler }
	card.SetHandler("mci.bugs.assign")
	card.fireHandlerChanged()
	if gotID != "st-1" || gotHandler != "mci.bugs.assign" {
		t.Errorf("OnHandlerChanged = (%q, %q), want (st-1, mci.bugs.assign)", gotID, gotHandler)
	}
}

// TestWorkflowStateCard_StampPathSeedsHandlerAndID drives the exact
// property-addressed stamping pages/workflow uses (one SetWidgetField per
// binding): the handler must seed the picker and the id must land for
// save-back. This is the regression test for two silent failures — an
// undeclared Handler field (seed error ignored) and an unset state id
// (save sent id:"", rejected as invalid uuid syntax).
// TestWorkflowStateCard_ExecutorModelHideOnHumanShowOnComputer pins the
// display rule: the executor and model pickers show exactly when the
// handler row shows (computer states only), collapsing on human states.
func TestWorkflowStateCard_ExecutorModelHideOnHumanShowOnComputer(t *testing.T) {
	human := NewWorkflowStateCard()
	human.SetWorkflowState(workflowgraph.State{ID: "s1", Name: "confirmed", Category: "in_progress", Kind: "human"})
	if human.HandlerVisible() || human.ExecutorVisible() || human.ModelVisible() {
		t.Error("human state should hide handler, executor, and model rows")
	}
	computer := NewWorkflowStateCard()
	computer.SetWorkflowState(workflowgraph.State{ID: "s2", Name: "queued", Category: "todo", Kind: "plugin"})
	if !computer.HandlerVisible() || !computer.ExecutorVisible() || !computer.ModelVisible() {
		t.Error("computer state should show handler, executor, and model rows")
	}
}

// TestWorkflowStateCard_SeedingNeverFiresBindingCallback pins the quiet
// stamping path: programmatic seeds (SetWorkflowState, SetExecutor,
// SetModel) never publish through OnBindingFieldChanged, matching
// SetHandler — only user commits via fireBindingFieldChanged do.
func TestWorkflowStateCard_SeedingNeverFiresBindingCallback(t *testing.T) {
	card := NewWorkflowStateCard()
	fired := false
	card.OnBindingFieldChanged = func(_, _, _ string) { fired = true }
	card.SetWorkflowState(workflowgraph.State{ID: "st-1", Name: "queued", Category: "todo", Kind: "plugin", Handler: "h", Executor: "opencode", Model: "m1"})
	card.SetExecutor("opencode-server")
	card.SetModel("m2")
	card.SetExecutorOptions([]string{"opencode", "local"})
	card.SetModelOptions([]string{"m1", "m2"})
	if fired {
		t.Error("seeding must not fire OnBindingFieldChanged")
	}
	if got := card.Executor(); got != "opencode-server" {
		t.Errorf("Executor = %q, want the seeded value", got)
	}
	if got := card.Model(); got != "m2" {
		t.Errorf("Model = %q, want the seeded value", got)
	}
	var gotField, gotValue, gotID string
	card.OnBindingFieldChanged = func(stateID, field, value string) { gotID, gotField, gotValue = stateID, field, value }
	card.SetExecutor("local")
	card.fireBindingFieldChanged("executor")
	if gotID != "st-1" || gotField != "executor" || gotValue != "local" {
		t.Errorf("callback = (%q, %q, %q), want (st-1, executor, local)", gotID, gotField, gotValue)
	}
	card.SetModel("m9")
	card.fireBindingFieldChanged("model")
	if gotField != "model" || gotValue != "m9" {
		t.Errorf("callback = (%q, %q), want (model, m9)", gotField, gotValue)
	}
}

func TestWorkflowStateCard_StampPathSeedsHandlerAndID(t *testing.T) {
	card := NewWorkflowStateCard()
	row := map[string]any{
		"id": "st-9", "name": "queued", "category": "todo", "kind": "plugin",
		"handler": "mci.bugs.fix",
	}
	for _, b := range []struct{ field, column string }{
		{"Title", "name"}, {"Category", "category"}, {"ActorKind", "kind"},
		{"Handler", "handler"}, {"StateID", "id"},
	} {
		v, ok := row[b.column].(string)
		if !ok {
			t.Fatalf("row missing %q", b.column)
		}
		if err := databinding.SetWidgetField(card, "WorkflowStateCard", b.field, v); err != nil {
			t.Fatalf("SetWidgetField(%q): %v", b.field, err)
		}
	}
	if got := card.Handler(); got != "mci.bugs.fix" {
		t.Errorf("Handler after stamp = %q, want the stored binding", got)
	}
	var gotID, gotHandler string
	card.OnHandlerChanged = func(stateID, handler string) { gotID, gotHandler = stateID, handler }
	card.SetHandler("mci.bugs.assign")
	card.fireHandlerChanged()
	if gotID != "st-9" || gotHandler != "mci.bugs.assign" {
		t.Errorf("OnHandlerChanged = (%q, %q), want (st-9, mci.bugs.assign)", gotID, gotHandler)
	}
}

// TestStateCardLevelPicker pins the work-level picker: a computer state
// with level 3 shows option 4 of 5 selected, choosing "Ticket's own level"
// fires the level binding change, and a human state hides the row.
func TestStateCardLevelPicker(t *testing.T) {
	card := NewWorkflowStateCard()
	card.SetWorkflowState(workflowgraph.State{ID: "s1", Name: "queued", Category: "todo", Kind: "plugin", Level: 3})
	combo := card.LevelCombo()
	if combo == nil || card.LevelRow() == nil {
		t.Fatal("level row or combo missing")
	}
	if combo.ComboVariant() != inputs.ComboSelect {
		t.Errorf("level combo variant = %v, want select", combo.ComboVariant())
	}
	opts := combo.Options()
	want := []string{"Ticket's own level", "1 — one file", "2 — several files in one repository", "3 — across repositories, or judging", "4 — planning"}
	if len(opts) != len(want) {
		t.Fatalf("options = %q, want %q", opts, want)
	}
	for i := range want {
		if opts[i] != want[i] {
			t.Errorf("option %d = %q, want %q", i, opts[i], want[i])
		}
	}
	if combo.Selected != 3 {
		t.Errorf("Selected = %d, want index 3 (option 4 of 5)", combo.Selected)
	}
	if card.Level() != 3 {
		t.Errorf("Level = %d, want 3", card.Level())
	}
	if !card.LevelVisible() {
		t.Error("computer state should show the level row")
	}

	var gotID, gotField, gotValue string
	fired := 0
	card.OnBindingFieldChanged = func(id, field, value string) { gotID, gotField, gotValue = id, field, value; fired++ }
	combo.Selected = 0 // choose "Ticket's own level"
	card.fireBindingFieldChanged("level")
	if fired != 1 || gotID != "s1" || gotField != "level" || gotValue != "" {
		t.Errorf("callback = (%q, %q, %q) x%d, want (s1, level, \"\") once", gotID, gotField, gotValue, fired)
	}
	if card.Level() != 0 {
		t.Errorf("Level = %d after choosing the ticket's own level, want 0", card.Level())
	}
	card.SetLevel(2)
	if fired != 1 {
		t.Error("SetLevel must not fire the callback")
	}

	human := NewWorkflowStateCard()
	human.SetWorkflowState(workflowgraph.State{ID: "s2", Name: "confirmed", Category: "in_progress", Kind: "human", Level: 2})
	if human.LevelVisible() {
		t.Error("human state should hide the level row")
	}
}
