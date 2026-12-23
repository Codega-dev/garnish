package cards

import (
	"strconv"
	"strings"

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

func init() {
	// The card's bindable scalar is the state name: a column bound to the
	// card populates the header title, the way a column bound to the
	// ObjectiveCard's title populates it. Without this the graph wizard's
	// Widget step never offers WorkflowStateCard as a node template.
	catalog.DeclareRecordInput("WorkflowStateCard", catalog.BindInput{
		Field: "name", Type: "string", Setter: "SetTitle",
	})
}

// WorkflowStateCard is one workflow state as a card: a header label with
// the kind icon beside the state name (person for human states, terminal
// for automated ones). One label carries both so icon and text share a
// single Typography and can never drift apart in size. The fill follows
// the card's elevation one level above the graph canvas; the border
// carries the category (outline for todo, primary for in-progress,
// success for done, error for dropped). pages/workflow stamps one per
// state.
//
// The chrome is defined in workflow_state_card.glimmer.go (Build),
// including the elevated card frame: Card.AddChild addresses the body
// slot, so Build parents the rows straight into the card body and the
// constructor only resolves the controls the host fills.
//
// **invariant:** every resolved control is nil-tolerated. Build is
// designer-editable, so a renamed or deleted control degrades to a card
// that simply lacks that piece rather than a panic on the workflow path.
// **invariant:** no colour reaches the card except through a theme token.
type WorkflowStateCard struct {
	*core.BaseWidget

	card     *inputs.Card
	title    *inputs.Label
	category string
	kind     string
	stateID  string
	// hovered is set while a foreign outcome drag is over this card;
	// armed while one is active anywhere. Both repaint on change only
	// and swap the card border to Primary (see syncDropChrome).
	hovered bool
	armed   bool
	// handlerRow carries the onEnter picker: a caption label naming the
	// signal plus the handler combobox. Shown for computer states,
	// collapsed otherwise (see updateHandlerVisibility).
	handlerRow   *core.BaseWidget
	handlerCombo *inputs.ComboBox
	// executorRow carries the executor picker plus its caption; modelRow
	// the model picker plus its caption. Both show exactly when the
	// handler row shows (computer states only).
	executorRow   *core.BaseWidget
	executorCombo *inputs.ComboBox
	modelRow      *core.BaseWidget
	modelCombo    *inputs.ComboBox
	// levelRow carries the work-level picker (select variant) plus its
	// caption; shown with the other binding rows on computer states.
	levelRow   *core.BaseWidget
	levelCombo *inputs.ComboBox

	// OnHandlerChanged fires after the user picks or clears the state's
	// handler: the state id plus the newly bound name ("'" on clear).
	// The host persists; stamping via SetWorkflowState never fires it.
	OnHandlerChanged func(stateID, handler string)

	// OnBindingFieldChanged fires after the user picks or clears the
	// state's executor, model or level: the state id, the field name in
	// {"executor","model","level"}, and the newly bound value (for level
	// "" is the ticket's own level, else "1" to "4"). The handler keeps
	// its existing OnHandlerChanged. Programmatic seeding never fires
	// this, matching SetHandler.
	OnBindingFieldChanged func(stateID, field, value string)

	// OnOutcomeDrop fires when a foreign state's outcome badge is
	// dropped on this card: the origin state id, this card's state id,
	// and the event (whose Payload is the outcome word). The host
	// reroutes through its normal policy save. Nil rejects the drop.
	OnOutcomeDrop func(fromID, toID string, ev *core.DropEvent) bool

	// AcceptOutcome gates which origins may land here, in addition to
	// the foreign-origin rule: the host sets it to its connectivity
	// (an outcome only reroutes along an existing move), so hover,
	// accept, and the drop itself all decline unconnected origins.
	// Nil accepts every foreign origin — the standalone behavior.
	AcceptOutcome func(originID string) bool
}

// NewWorkflowStateCard constructs a WorkflowStateCard: runs Build() to
// install the designer-defined rows inside the elevated card chrome,
// then resolves the controls the host fills and wires the pickers.
// Nullary so the project-widget generator can palette-register it.
//
// SetSelf runs before Build so every designer-built child parents to
// the outer card: drop delivery walks hits up via Parent(), and without
// this the walk stops at the inner BaseWidget — which implements no
// DropTarget — so badge drops landing on card chrome would die while
// drops on card padding worked.
func NewWorkflowStateCard() *WorkflowStateCard {
	w := &WorkflowStateCard{BaseWidget: core.NewBaseWidget("workflowStateCard")}
	w.SetSelf(w)
	w.Build()

	w.card, _ = core.FindByID(w, "state-card").(*inputs.Card)
	if w.card != nil {
		w.card.CardVariant = inputs.CardElevated
		w.card.BorderWidth = theme.DimValue{Literal: cardRestBorderW}
	}
	w.title, _ = core.FindByID(w, "state-title").(*inputs.Label)
	if header, ok := core.FindByID(w, "state-header").(*inputs.Container); ok && header != nil {
		header.SetVariant(theme.ContainerPlain)
	}
	if w.title != nil {
		w.title.Typography = theme.UITextStyleSubtitle
		// Pin the glyph to the text size: Label icons resolve at 24px
		// unless IconSize says otherwise, which is exactly the drift
		// this single label exists to prevent.
		if px := theme.Active().Tokens.UITextStyles[theme.UITextStyleSubtitle].FontSize; px > 0 {
			w.title.IconSize = px
		}
	}
	w.handlerRow, _ = core.FindByID(w, "state-handler-row").(*core.BaseWidget)
	w.handlerCombo, _ = core.FindByID(w, "state-handler-combo").(*inputs.ComboBox)
	if w.handlerCombo != nil {
		w.handlerCombo.SetComboVariant(inputs.ComboAutocomplete)
		w.handlerCombo.SetPlaceholder("Pick a handler…")
		w.handlerCombo.SubscribeChanged(func(_ inputs.ComboChangeEvent) {
			w.fireHandlerChanged()
		})
	}
	w.executorRow, _ = core.FindByID(w, "state-executor-row").(*core.BaseWidget)
	w.executorCombo, _ = core.FindByID(w, "state-executor-combo").(*inputs.ComboBox)
	if w.executorCombo != nil {
		w.executorCombo.SetComboVariant(inputs.ComboAutocomplete)
		w.executorCombo.SetPlaceholder("Pick an executor…")
		w.executorCombo.SubscribeChanged(func(_ inputs.ComboChangeEvent) {
			w.fireBindingFieldChanged("executor")
		})
	}
	w.modelRow, _ = core.FindByID(w, "state-model-row").(*core.BaseWidget)
	w.modelCombo, _ = core.FindByID(w, "state-model-combo").(*inputs.ComboBox)
	if w.modelCombo != nil {
		w.modelCombo.SetComboVariant(inputs.ComboAutocomplete)
		w.modelCombo.SetPlaceholder("Pick a model…")
		w.modelCombo.SubscribeChanged(func(_ inputs.ComboChangeEvent) {
			w.fireBindingFieldChanged("model")
		})
	}
	w.levelRow, _ = core.FindByID(w, "state-level-row").(*core.BaseWidget)
	w.levelCombo, _ = core.FindByID(w, "state-level-combo").(*inputs.ComboBox)
	if w.levelCombo != nil {
		// Build lists the labels; the stored values are the level digits
		// ("" for the ticket's own level).
		w.levelCombo.SetOptionPairs(levelOptionPairs(w.levelCombo.Options()))
	}
	w.refresh()
	return w
}

// levelChanged is the level picker's Changed wire (connected in Build): a
// user pick publishes the committed level through OnBindingFieldChanged.
func (c *WorkflowStateCard) levelChanged() { c.fireBindingFieldChanged("level") }

// levelOptionPairs pairs the level picker's labels (in Build order: the
// ticket's own level, then levels 1 to 4) with their stored values: "" for
// the first, "1" to "4" for the rest.
func levelOptionPairs(labels []string) []inputs.ComboOption {
	pairs := make([]inputs.ComboOption, len(labels))
	for i, l := range labels {
		v := ""
		if i > 0 {
			v = strconv.Itoa(i)
		}
		pairs[i] = inputs.ComboOption{Value: v, Label: l}
	}
	return pairs
}

// levelValue words a state's level as the picker's value: "1" to "4", and
// "" (the ticket's own level) for 0 or anything out of range.
func levelValue(level int) string {
	if level < 1 || level > 4 {
		return ""
	}
	return strconv.Itoa(level)
}

// SetTitle fills the header title with the state name, clearing the card
// headline slot so the name renders exactly once — in the shared header
// label beside the kind icon.
func (c *WorkflowStateCard) SetTitle(name string) {
	if c.title != nil {
		c.title.SetText(prettyStateName(name))
	}
	if c.card != nil {
		c.card.SetHeadline("")
	}
}

// SetCategory records the state category, recoloring the border.
func (c *WorkflowStateCard) SetCategory(category string) {
	c.category = category
	c.refresh()
}

// SetActorKind records the state kind, refreshing the header label's
// leading icon.
func (c *WorkflowStateCard) SetActorKind(kind string) {
	c.kind = kind
	c.refresh()
}

// SetWorkflowState fills the card from one workflowgraph state.
func (c *WorkflowStateCard) SetWorkflowState(st workflowgraph.State) {
	if c.title != nil {
		c.title.SetText(prettyStateName(st.Name))
	}
	if c.card != nil {
		c.card.SetHeadline("")
	}
	c.category, c.kind = st.Category, st.Kind
	c.stateID = st.ID
	if c.handlerCombo != nil {
		c.handlerCombo.SetValue(st.Handler)
	}
	if c.executorCombo != nil {
		c.executorCombo.SetValue(st.Executor)
	}
	if c.modelCombo != nil {
		c.modelCombo.SetValue(st.Model)
	}
	c.SetLevel(st.Level)
	c.refresh()
}

// SetStateID records the workflow state's id for save-back. The
// property-addressed path for the id column in pages/workflow; handler
// picks cannot persist without it.
func (c *WorkflowStateCard) SetStateID(id string) {
	c.stateID = id
}

// StateID reports the workflow state's id — the drop scope the card
// accepts outcomes for (any origin except itself).
func (c *WorkflowStateCard) StateID() string { return c.stateID }

// SetArmed flips the armed drop highlight, repainting only on change.
// The host lights this while a foreign outcome drag is active; see
// DropArmed.
func (c *WorkflowStateCard) SetArmed(armed bool) {
	if c.armed == armed {
		return
	}
	c.armed = armed
	c.syncDropChrome()
}

// DropArmed reports whether the armed drop ring is lit — the test seam
// for host-driven arming.
func (c *WorkflowStateCard) DropArmed() bool { return c.armed }

// DropHovered reports whether the hover drop ring is lit — the test
// seam for drag-enter/leave transitions.
func (c *WorkflowStateCard) DropHovered() bool { return c.hovered }

// setHovered flips the hover drop highlight, repainting only on change.
func (c *WorkflowStateCard) setHovered(hovered bool) {
	if c.hovered == hovered {
		return
	}
	c.hovered = hovered
	c.syncDropChrome()
}

// cardRestBorderW / cardDropBorderW are the card border widths at
// rest and while targeted by a badge drag. The width bump carries the
// highlight on already-Primary cards (in_progress borders), where a
// color swap alone would vanish — color and width change together, or
// neither does.
const (
	cardRestBorderW = 2
	cardDropBorderW = 4
)

// syncDropChrome applies the drop highlight through the card's own
// border slot: armed or hovered paints the category border in Primary
// at drop width, disarm restores both via refresh plus the rested
// width. A painted outside ring is not an option — node frames
// rasterise the card into an exactly node-sized cache, so anything
// outside the bounds is cut (leaving only a 1px sliver inside the
// edge). The border swap paints inside the cache, needs no new
// geometry, and reads in the same Primary voice as the selection ring.
func (c *WorkflowStateCard) syncDropChrome() {
	if c.card == nil {
		return
	}
	if c.hovered || c.armed {
		c.card.BorderColor = theme.TokenColor(theme.ColorPrimary)
		c.card.BorderWidth = theme.DimValue{Literal: cardDropBorderW}
	} else {
		c.refresh()
		c.card.BorderWidth = theme.DimValue{Literal: cardRestBorderW}
	}
	// Mark the INNER card, not just the outer composite: the border
	// paints into the inner Container's self-layer, which repaints
	// only on its own flag. Marking the outer card alone re-rasterises
	// the node frame around a stale layer — the highlight computes
	// (flags, fields, acceptance all correct) yet never appears. The
	// mark bubbles outward to the frame regardless.
	c.card.Repaint()
}

// wantsPayload reports whether an outcome drag with the given MIME type
// may land here: any connected state's outcome except this card's own
// (a badge dropped on its own state is a self-route, never a reroute;
// AcceptOutcome carries the host's connectivity when set).
func (c *WorkflowStateCard) wantsPayload(payloadType string) bool {
	origin, ok := workflowgraph.OutcomeMimeState(payloadType)
	if !ok || origin == "" || origin == c.stateID {
		return false
	}
	if c.AcceptOutcome != nil && !c.AcceptOutcome(origin) {
		return false
	}
	return true
}

// AcceptedTypes implements dnd.DropTarget: the bare outcome base, so
// badges from any state resolve here — wantsPayload then gates hover,
// accept, and the drop itself to foreign origins.
func (c *WorkflowStateCard) AcceptedTypes() []string {
	return []string{workflowgraph.OutcomeMimeBase}
}

// OnDragEnter implements dnd.DropTarget: lights the hover ring for
// foreign outcome drags.
func (c *WorkflowStateCard) OnDragEnter(ev *core.DragEvent) {
	c.setHovered(c.wantsPayload(ev.PayloadType))
}

// OnDragOver implements dnd.DropTarget: accepts foreign outcome drags.
func (c *WorkflowStateCard) OnDragOver(ev *core.DragEvent) {
	ev.Accept = c.wantsPayload(ev.PayloadType)
}

// OnDragLeave implements dnd.DropTarget: drops the hover ring.
func (c *WorkflowStateCard) OnDragLeave(_ *core.DragEvent) {
	c.setHovered(false)
}

// OnDrop implements dnd.DropTarget: drops the hover ring and reroutes
// a foreign outcome onto this card's state through OnOutcomeDrop. Own
// state (a self-route), unconnected origins, and a nil callback reject.
func (c *WorkflowStateCard) OnDrop(ev *core.DropEvent) bool {
	c.setHovered(false)
	if !c.wantsPayload(ev.PayloadType) {
		return false
	}
	origin, _ := workflowgraph.OutcomeMimeState(ev.PayloadType)
	if c.OnOutcomeDrop == nil {
		return false
	}
	return c.OnOutcomeDrop(origin, c.stateID, ev)
}

// DropBorderColor reports the card's current border color slot — the
// test seam proving the drop highlight swaps chrome rather than
// painting over it.
func (c *WorkflowStateCard) DropBorderColor() theme.ColorValue {
	if c.card == nil {
		return theme.ColorValue{}
	}
	return c.card.BorderColor
}

// DrawDropRing paints the drop-guidance outline for a badge-drag
// target in absolute canvas space: solid Primary for the hovered
// target, a faint wash for merely armed ones. It delegates to glimmer's
// dnd.DrawDropRing — the shared ring geometry (a 2px ring OUTSIDE the
// bounds with a radius concentric to the widget's own shape) — so
// selection and drop-targeting read as one family instead of two
// inventions, and garnish itself draws nothing. The ring follows the
// accepting bounds — halo or card — so what lights up is what accepts
// the release.
func DrawDropRing(s canvas.Surface, w core.Widget, r render.Rect, hovered bool) {
	dnd.DrawDropRing(s, w, r, hovered)
}

// SetHandler seeds the picker from the state's live handler column (""
// clears). The property-addressed path for the handler binding in
// pages/workflow; stamping never fires OnHandlerChanged (programmatic
// writes don't publish).
func (c *WorkflowStateCard) SetHandler(name string) {
	if c.handlerCombo != nil {
		c.handlerCombo.SetValue(name)
	}
}

// Handler reports the picker's committed value, "" when unbound.
func (c *WorkflowStateCard) Handler() string {
	if c.handlerCombo == nil {
		return ""
	}
	return c.handlerCombo.Value()
}

// SetHandlerOptions replaces the handler picker options with the live
// names (distinct handlers across the kind's workflow), keeping the
// current pick (free-solo shows it even when off-list).
func (c *WorkflowStateCard) SetHandlerOptions(names []string) {
	if c.handlerCombo == nil {
		return
	}
	cur := c.handlerCombo.Value()
	c.handlerCombo.SetOptions(names)
	c.handlerCombo.SetValue(cur)
}

// fireHandlerChanged publishes the picker's committed value through
// OnHandlerChanged: the combo subscriber calls this on user picks and
// clears (programmatic writes never publish, so stamping stays silent),
// and tests call it to simulate a commit.
func (c *WorkflowStateCard) fireHandlerChanged() {
	if c.OnHandlerChanged != nil && c.handlerCombo != nil {
		c.OnHandlerChanged(c.stateID, c.handlerCombo.Value())
	}
}

// SetExecutor seeds the executor picker from the state's live executor
// column ("" clears). Stamping never fires OnBindingFieldChanged,
// matching SetHandler.
func (c *WorkflowStateCard) SetExecutor(name string) {
	if c.executorCombo != nil {
		c.executorCombo.SetValue(name)
	}
}

// Executor reports the executor picker's committed value, "" when unset.
func (c *WorkflowStateCard) Executor() string {
	if c.executorCombo == nil {
		return ""
	}
	return c.executorCombo.Value()
}

// SetExecutorOptions replaces the executor picker options with the live
// names (distinct executors across the kind's workflow), keeping the
// current pick (free-solo shows it even when off-list).
//
// It never publishes through OnBindingFieldChanged: the combo's own
// SetOptions publishes a clear event when the current value is off the new
// list, which the picker's subscriber would take for a user commit. The
// list is therefore swapped only when the pick is on it, and an off-list
// pick is kept as-is (the free-solo value the trigger already shows).
func (c *WorkflowStateCard) SetExecutorOptions(names []string) {
	setComboOptionsQuietly(c.executorCombo, names)
}

// SetModel seeds the model picker from the state's live model column
// ("" clears). Stamping never fires OnBindingFieldChanged, matching
// SetHandler.
func (c *WorkflowStateCard) SetModel(name string) {
	if c.modelCombo != nil {
		c.modelCombo.SetValue(name)
	}
}

// Model reports the model picker's committed value, "" when unset.
func (c *WorkflowStateCard) Model() string {
	if c.modelCombo == nil {
		return ""
	}
	return c.modelCombo.Value()
}

// SetModelOptions replaces the model picker options with the live names
// (distinct models across the kind's workflow), keeping the current pick
// (free-solo shows it even when off-list). Like SetExecutorOptions it never
// publishes through OnBindingFieldChanged.
func (c *WorkflowStateCard) SetModelOptions(names []string) {
	setComboOptionsQuietly(c.modelCombo, names)
}

// setComboOptionsQuietly replaces combo's options without publishing a
// change event. glimmer's SetOptions publishes a clear when the current
// value is off the new list (retainSelectionOnOptionChange); the binding
// pickers subscribe to exactly that event as a user commit, so a
// programmatic option refresh must not reach it. When the pick is off the
// new list the options are left alone: the trigger keeps showing the
// free-solo value, and the list is refreshed once the pick is on it.
func setComboOptionsQuietly(combo *inputs.ComboBox, names []string) {
	if combo == nil {
		return
	}
	cur := combo.Value()
	if cur != "" {
		onList := false
		for _, n := range names {
			if n == cur {
				onList = true
				break
			}
		}
		if !onList {
			return
		}
	}
	combo.SetOptions(names)
	combo.SetValue(cur)
}

// SetLevel seeds the level picker from the state's level (0 selects
// "Ticket's own level"). Stamping never fires OnBindingFieldChanged.
func (c *WorkflowStateCard) SetLevel(level int) {
	if c.levelCombo != nil {
		c.levelCombo.SetValue(levelValue(level))
	}
}

// Level reports the level picker's committed value as a level: 1 to 4, or 0
// for the ticket's own level.
func (c *WorkflowStateCard) Level() int {
	if c.levelCombo == nil {
		return 0
	}
	n, err := strconv.Atoi(c.levelCombo.Value())
	if err != nil || n < 1 || n > 4 {
		return 0
	}
	return n
}

// LevelRow exposes the level picker row, nil before the constructor runs.
// Human states hide it; see LevelVisible.
func (c *WorkflowStateCard) LevelRow() core.Widget {
	if c.levelRow == nil {
		return nil
	}
	return c.levelRow
}

// LevelVisible reports whether the level row shows: exactly the states
// the handler row shows for.
func (c *WorkflowStateCard) LevelVisible() bool {
	if c.levelRow == nil {
		return false
	}
	return c.levelRow.IsVisible()
}

// LevelCombo exposes the level picker for host styling and assertions.
func (c *WorkflowStateCard) LevelCombo() *inputs.ComboBox { return c.levelCombo }

// fireBindingFieldChanged publishes one binding picker's committed value
// through OnBindingFieldChanged: the combo subscriber calls this on user
// picks and clears (programmatic writes never publish, so stamping stays
// silent), and tests call it to simulate a commit. field is one of
// "executor", "model", "level".
func (c *WorkflowStateCard) fireBindingFieldChanged(field string) {
	if c.OnBindingFieldChanged == nil {
		return
	}
	switch field {
	case "executor":
		if c.executorCombo != nil {
			c.OnBindingFieldChanged(c.stateID, field, c.executorCombo.Value())
		}
	case "model":
		if c.modelCombo != nil {
			c.OnBindingFieldChanged(c.stateID, field, c.modelCombo.Value())
		}
	case "level":
		if c.levelCombo != nil {
			c.OnBindingFieldChanged(c.stateID, field, c.levelCombo.Value())
		}
	}
}

// Card exposes the inner card for host styling and assertions.
func (c *WorkflowStateCard) Card() *inputs.Card { return c.card }

// TitleText reports the header title, empty when unresolved.
func (c *WorkflowStateCard) TitleText() string {
	if c.title == nil {
		return ""
	}
	return c.title.Text
}

// ActorIcon reports the header label's icon name, empty when unresolved.
func (c *WorkflowStateCard) ActorIcon() string {
	if c.title == nil {
		return ""
	}
	return c.title.IconName
}

// HandlerRow exposes the onEnter picker row, nil before the constructor
// runs. Human states hide it; see HandlerVisible.
func (c *WorkflowStateCard) HandlerRow() core.Widget {
	if c.handlerRow == nil {
		return nil
	}
	return c.handlerRow
}

// HandlerVisible reports whether the onEnter row shows: exactly the
// computer (plugin) states. Human states hide it (collapsed, never a
// no-op control); see updateHandlerVisibility.
func (c *WorkflowStateCard) HandlerVisible() bool {
	if c.handlerRow == nil {
		return false
	}
	return c.handlerRow.IsVisible()
}

// ExecutorRow exposes the executor picker row, nil before the
// constructor runs. Human states hide it; see ExecutorVisible.
func (c *WorkflowStateCard) ExecutorRow() core.Widget {
	if c.executorRow == nil {
		return nil
	}
	return c.executorRow
}

// ExecutorVisible reports whether the executor row shows: exactly the
// computer (plugin) states, matching HandlerVisible.
func (c *WorkflowStateCard) ExecutorVisible() bool {
	if c.executorRow == nil {
		return false
	}
	return c.executorRow.IsVisible()
}

// ModelRow exposes the model picker row, nil before the constructor
// runs. Human states hide it; see ModelVisible.
func (c *WorkflowStateCard) ModelRow() core.Widget {
	if c.modelRow == nil {
		return nil
	}
	return c.modelRow
}

// ModelVisible reports whether the model row shows: exactly the
// computer (plugin) states, matching HandlerVisible.
func (c *WorkflowStateCard) ModelVisible() bool {
	if c.modelRow == nil {
		return false
	}
	return c.modelRow.IsVisible()
}

// isComputerKind reports whether kind names an automated state; see
// workflowgraph.IsComputerKind.
func isComputerKind(kind string) bool {
	return workflowgraph.IsComputerKind(kind)
}

// refresh reapplies the derived slots — the category border and the
// header label's leading icon — from the stored fields. The headline
// and supporting slots stay cleared so the header label is the top of
// the card and the name renders exactly once.
func (c *WorkflowStateCard) refresh() {
	if c.card != nil {
		c.card.BorderColor = theme.TokenColor(stateCardBorderToken(c.category))
		c.card.SetHeadline("")
		c.card.SetSupporting("")
	}
	if c.title != nil {
		if icon := stateCardIcon(c.kind); c.title.IconName != icon {
			c.title.IconName = icon
			c.title.Repaint()
		}
	}
	c.updateHandlerVisibility()
}

// updateHandlerVisibility shows the onEnter, executor, model, and level rows
// for computer states and collapses them otherwise (a hidden child
// takes no space and never hit-tests, and no add/remove churn disturbs
// the tree). Nil-tolerated for zero cards and designer states where
// Build has not run.
func (c *WorkflowStateCard) updateHandlerVisibility() {
	show := isComputerKind(c.kind)
	if c.handlerRow != nil {
		c.handlerRow.SetVisible(show)
	}
	if c.executorRow != nil {
		c.executorRow.SetVisible(show)
	}
	if c.modelRow != nil {
		c.modelRow.SetVisible(show)
	}
	if c.levelRow != nil {
		c.levelRow.SetVisible(show)
	}
}

// prettyStateName renders a state slug for display: underscores become
// spaces and each word is title-cased ("changes_requested" → "Changes
// Requested"). Display-only — routing, edges, gates, and the record
// bindings all keep the slug.
func prettyStateName(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '_' || r == ' ' })
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
	}
	return strings.Join(words, " ")
}

// stateCardBorderToken maps a state category to its card border token:
// outline for todo/open, primary for in-progress, success for done,
// error for dropped; anything unknown reads as todo.
func stateCardBorderToken(category string) theme.ColorToken {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "in_progress", "inprogress", "in-progress":
		return theme.ColorPrimary
	case "done":
		return theme.ColorSuccess
	case "dropped":
		return theme.ColorError
	default:
		return theme.ColorOutline
	}
}

// stateCardIcon maps a state kind to its header icon: human states get
// the person icon, everything else the terminal one.
func stateCardIcon(kind string) string {
	if strings.EqualFold(strings.TrimSpace(kind), "human") {
		return theme.IconPerson
	}
	return theme.IconTerminal
}

// The card carries no record scope: the host stamps every field through
// SetWorkflowState/SetTitle/SetCategory (see workflow_state_card.go), so a
// Configure-data binding here would re-fetch a row nobody displays. The
// SetRecordID/SetRecord seams below stay — hosts use them to point the
// card at a row id or drive it from a row they already hold.

// garnish:generated record-setter
// SetRecordID points the "workflowStateCard" record scope at one row id — the seam a host uses
// when the id comes from outside this page (a list selection, a route, a
// caller). Empty clears the scope. Safe before the data section is wired.
func (workflowStateCard *WorkflowStateCard) SetRecordID(id string) {
	databinding.SetRecordID(workflowStateCard, id)
}

// garnish:generated record-setter
// SetRecord drives the "workflowStateCard" record scope from a row the caller already has,
// with no query of its own — what a bound container calls on each item it
// stamps. A nil row blanks the fields. Safe before the data section is wired.
func (workflowStateCard *WorkflowStateCard) SetRecord(row map[string]any) {
	databinding.SetRecordRow(workflowStateCard, row)
}
