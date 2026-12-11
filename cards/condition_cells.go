package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ConditionNameCell is a field row's name with its ⊕ trailing it: the
// per-field template the inspector and Variants tab stamp beside every
// conditionable field.
//
// The row skeleton (horizontal row, label, add button) is declared in
// condition_cells_name_cell.glimmer.go; this keeps only behaviour. The add
// button declares in Build and toggles with SetAddVisible: a field with no
// refs to compare shows the bare label, never a dead ⊕ (offering it would
// open an editor whose field picker cannot populate).
//
// A bare BaseWidget, not a Container: a Container's default padding would
// push every field name right of the plain rows beside it. A composite
// cell gets no row padding from the Tree (only text cells do), so the
// cell floors at a padded text row's height to keep rows even: one text
// line plus the Tree's default vertical cell inset on both sides.
type ConditionNameCell struct {
	*core.BaseWidget

	label *inputs.Label
	add   *inputs.Button
}

// NewConditionNameCell builds the name cell over id: the field label with
// its trailing ⊕, hidden until SetAddVisible. The host drives the text via
// SetLabel and the ⊕ via SetAddVisible/SubscribeAdd.
func NewConditionNameCell(id string) *ConditionNameCell {
	c := &ConditionNameCell{BaseWidget: core.NewBaseWidget(id)}
	c.Build()
	c.label, _ = core.FindByID(c, id+"-label").(*inputs.Label)
	c.add, _ = core.FindByID(c, id+"-add").(*inputs.Button)
	tk := theme.Active().Tokens
	c.SetMinSize(0, render.UITextHeight+2*tk.Space(3))
	if c.add != nil {
		// The designer carries the glyph name as opaque text, so it sets
		// here in wire: a bare ⊕ for the narrow name column.
		c.add.SetStartIcon("add")
		// Barely there, as the artboard has it: a 5-unit square glyph that
		// spends as little of the narrow name column as a target allows.
		c.add.SetSize(theme.ButtonSizeSmall)
		side := tk.Space(5)
		c.add.SetFixedSize(side, side)
		c.add.SetVisible(false)
	}
	return c
}

// SetLabel sets the field name text.
func (c *ConditionNameCell) SetLabel(text string) {
	if c.label != nil {
		c.label.SetText(text)
	}
}

// SetAddVisible toggles the trailing ⊕.
func (c *ConditionNameCell) SetAddVisible(show bool) {
	if c.add != nil {
		c.add.SetVisible(show)
	}
}

// AddVisible reports whether the trailing ⊕ shows.
func (c *ConditionNameCell) AddVisible() bool {
	return c.add != nil && c.add.IsVisible()
}

// SubscribeAdd registers fn for ⊕ clicks; returns an unsubscribe.
func (c *ConditionNameCell) SubscribeAdd(fn func()) func() {
	if c.add == nil {
		return func() {}
	}
	return c.add.SubscribeClicked(fn)
}

// ConditionEditorBody is the transient condition editor's content: the
// main editor (the empty-schema hint, or the Condition) over the
// move/remove actions.
//
// The skeleton (hint label, Condition, actions bar with its up/down/
// spacer buttons and the remove host) is declared in
// condition_cells_editor_body.glimmer.go; this keeps only behaviour. The
// main editor declares both alternatives and toggles with ShowHint; the
// movers and their spacer declare and toggle with their Set*Visible. The
// Remove button stamps into its host through a 0-or-1-item source instead
// (stamping keeps it structurally absent while hidden — a hidden Build
// child would still answer id lookups). The actions bar hides itself while
// every action hides, so an action-less editor (a single-field schema's
// only row has no moves and its own removal path) reads exactly like the
// hint alone.
//
// id is the condition base id (the caller's prefix + "-cond"): the body
// takes it, and every child appends its suffix (-norefs, -cond, -actions,
// -up, -down, -spacer, -remove-host, -remove).
type ConditionEditorBody struct {
	*inputs.Container

	hint       *inputs.Label
	cond       *inputs.Condition
	actions    *inputs.Container
	up         *inputs.Button
	down       *inputs.Button
	spacer     *inputs.Spacer
	removeHost *inputs.Container
	removeSrc  *editorRemoveSource
	onRemove   func()
	// removeShown is the Remove offer: the stamped button exists exactly
	// while this is true.
	removeShown bool
}

// NewConditionEditorBody builds the editor body over id: the Condition
// showing, the empty-schema hint hidden, every action hidden (Remove
// unstamped). The host picks the main editor via ShowHint (+ the
// Condition setters) and offers moves via the Set*Visible toggles.
func NewConditionEditorBody(id string) *ConditionEditorBody {
	b := &ConditionEditorBody{Container: inputs.NewContainer(id)}
	b.Build()
	b.hint, _ = core.FindByID(b, id+"-norefs").(*inputs.Label)
	b.cond, _ = core.FindByID(b, id+"-cond").(*inputs.Condition)
	b.actions, _ = core.FindByID(b, id+"-actions").(*inputs.Container)
	b.up, _ = core.FindByID(b, id+"-up").(*inputs.Button)
	b.down, _ = core.FindByID(b, id+"-down").(*inputs.Button)
	b.spacer, _ = core.FindByID(b, id+"-spacer").(*inputs.Spacer)
	b.removeHost, _ = core.FindByID(b, id+"-remove-host").(*inputs.Container)
	if b.removeHost != nil {
		b.removeSrc = &editorRemoveSource{}
		b.removeHost.SetSource(b.removeSrc, b.removeItem)
	}
	b.ShowHint(false)
	b.SetUpVisible(false)
	b.SetDownVisible(false)
	b.SetRemoveVisible(false)
	return b
}

// ShowHint swaps the main editor: the empty-schema hint when show is true
// (the field picker could offer nothing, so the editor says what is
// missing instead of opening dead), the Condition otherwise.
func (b *ConditionEditorBody) ShowHint(show bool) {
	if b.hint != nil {
		b.hint.SetVisible(show)
	}
	if b.cond != nil {
		b.cond.SetVisible(!show)
	}
}

// SetConditionSchema swaps the schema the Condition edits against.
func (b *ConditionEditorBody) SetConditionSchema(s predicate.Schema) {
	if b.cond != nil {
		b.cond.SetSchema(s)
	}
}

// SetConditionValue loads canonical predicate text into the Condition
// without publishing.
func (b *ConditionEditorBody) SetConditionValue(text string) {
	if b.cond != nil {
		b.cond.SetValue(text)
	}
}

// SubscribeConditionChanged registers fn for every Condition edit;
// returns an unsubscribe.
func (b *ConditionEditorBody) SubscribeConditionChanged(fn func(inputs.ConditionChangeEvent)) func() {
	if b.cond == nil {
		return func() {}
	}
	return b.cond.SubscribeChanged(fn)
}

// SetUpVisible toggles the move-up action.
func (b *ConditionEditorBody) SetUpVisible(show bool) {
	if b.up != nil {
		b.up.SetVisible(show)
	}
	b.refreshActions()
}

// SetDownVisible toggles the move-down action.
func (b *ConditionEditorBody) SetDownVisible(show bool) {
	if b.down != nil {
		b.down.SetVisible(show)
	}
	b.refreshActions()
}

// SetRemoveVisible offers (true) or withdraws (false) the remove action,
// with its alignment spacer. Offering stamps the Remove button into its
// host; withdrawing unstamps it, so a hidden Remove is absent, not just
// invisible.
func (b *ConditionEditorBody) SetRemoveVisible(show bool) {
	b.removeShown = show
	if b.removeSrc != nil {
		b.removeSrc.SetShown(show)
	}
	b.refreshActions()
}

// SubscribeUp registers fn for move-up clicks; returns an unsubscribe.
func (b *ConditionEditorBody) SubscribeUp(fn func()) func() {
	if b.up == nil {
		return func() {}
	}
	return b.up.SubscribeClicked(fn)
}

// SubscribeDown registers fn for move-down clicks; returns an unsubscribe.
func (b *ConditionEditorBody) SubscribeDown(fn func()) func() {
	if b.down == nil {
		return func() {}
	}
	return b.down.SubscribeClicked(fn)
}

// SubscribeRemove registers fn for remove clicks; returns an unsubscribe.
// The handler runs through a forwarder, so subscribing before or after
// the button stamps never matters.
func (b *ConditionEditorBody) SubscribeRemove(fn func()) func() {
	b.onRemove = fn
	return func() {
		if b.onRemove != nil {
			b.onRemove = nil
		}
	}
}

// refreshActions keeps the actions chrome honest: the bar shows while any
// action shows (an action-less editor hides it, so the hint stands alone),
// and the spacer separates Remove only while Remove shows.
func (b *ConditionEditorBody) refreshActions() {
	any := b.removeShown
	for _, w := range []*inputs.Button{b.up, b.down} {
		if w != nil && w.IsVisible() {
			any = true
			break
		}
	}
	if b.actions != nil {
		b.actions.SetVisible(any)
	}
	if b.spacer != nil {
		b.spacer.SetVisible(b.removeShown)
	}
}

// removeItem is the remove-host's item template: one Remove button per
// stamped row (at most one — the source holds zero or one items). The
// click forwards to the card's Remove handler, so stamping never depends
// on wiring order.
func (b *ConditionEditorBody) removeItem() (core.Widget, func(data.Row)) {
	btn := inputs.NewButton(b.ID()+"-remove", "Remove")
	btn.SetVariant(theme.ButtonText)
	btn.SubscribeClicked(func() {
		if b.onRemove != nil {
			b.onRemove()
		}
	})
	return btn, nil
}

// editorRemoveSource is the remove-host's 0-or-1-item source: empty while
// the editor offers no Remove (a field picker clears instead), one row
// while it does (a picker-less schema strands the row, so Remove is its
// way out). Stamping — not a Build toggle — keeps the button
// structurally absent while hidden.
type editorRemoveSource struct {
	shown   bool
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *editorRemoveSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the single remove row (or none) and invokes done
// synchronously, so a bound host stamps during layout with no pump.
func (s *editorRemoveSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	rows := make([]data.Row, 0, 1)
	if s.shown {
		rows = append(rows, data.Row{Key: "remove", Label: "Remove"})
	}
	total := len(rows)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: rows[offset:end], Total: total}, nil)
}

// SetShown stamps (true) or unstamps (false) the Remove row.
func (s *editorRemoveSource) SetShown(shown bool) {
	if s.shown == shown {
		return
	}
	s.shown = shown
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}
