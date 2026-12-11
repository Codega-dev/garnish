package cards

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// PrintSection is the inspector's Print section: the Tier-1 pagination
// hints the print pipeline reads (glimmer/print DefaultHint) — a sheet
// break before and/or after the selected widget. The static structure
// (the section header over the before/after checkboxes) is declared in
// print_section.glimmer.go Build(); per-selection binding (which node's
// Props the boxes read and write) rides Bind, not rebuilt structure.
//
// The box is a bare BaseWidget with no layout, exactly like the
// hand-built version it replaces: the custom-fields slot stacks its
// sections, and the section adds no chrome of its own.
//
// **invariant:** no child-list mutation lives outside Build(). Reseeding
// for another selection calls Bind, which only flips checked state and
// swaps the two change subscriptions — ids and order never move.
type PrintSection struct {
	*core.BaseWidget

	header *inputs.Label
	before *inputs.Checkbox
	after  *inputs.Checkbox

	unbindBefore func()
	unbindAfter  func()
}

// NewPrintSection constructs the Print section bound to one inspector
// selection: declares the header plus the two break checkboxes through
// Build, then seeds and subscribes them from the node's Tier-1 props.
// Takes the node (not just its props) because edits write back to
// node.Props under the Tier-1 field names so sourcetrip round-trips
// them into .glimmer.go like any other Tier-1 bool; onChange fires
// after each edit to rebuild the live widget.
func NewPrintSection(node *models.NodeJSON, onChange func()) *PrintSection {
	s := &PrintSection{BaseWidget: core.NewBaseWidget("ed_printSection")}
	s.Build()
	s.header, _ = core.FindByID(s, "ed_print_hdr").(*inputs.Label)
	s.before, _ = core.FindByID(s, "ed_print_PrintBreakBefore").(*inputs.Checkbox)
	s.after, _ = core.FindByID(s, "ed_print_PrintBreakAfter").(*inputs.Checkbox)
	s.applyHeaderStyle()
	s.Bind(node, onChange)
	return s
}

// Bind re-points the section at another selection without touching
// structure: the checkboxes keep their ids and order, only their
// checked state and their write-back subscriptions move to the new
// node. Previous subscriptions are dropped so edits never write to a
// stale selection.
func (s *PrintSection) Bind(node *models.NodeJSON, onChange func()) {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	if s.unbindBefore != nil {
		s.unbindBefore()
		s.unbindBefore = nil
	}
	if s.unbindAfter != nil {
		s.unbindAfter()
		s.unbindAfter = nil
	}
	bindPrintBreak(s.before, node, "PrintBreakBefore", onChange, &s.unbindBefore)
	bindPrintBreak(s.after, node, "PrintBreakAfter", onChange, &s.unbindAfter)
}

// bindPrintBreak seeds one pagination-hint checkbox from the stored
// Tier-1 bool prop and subscribes its write-back. A stored true
// pre-checks the box; anything else leaves it clear. Nil-tolerated so
// a designer edit that renamed a control degrades instead of panicking.
func bindPrintBreak(cb *inputs.Checkbox, node *models.NodeJSON, key string, onChange func(), unbind *func()) {
	if cb == nil {
		return
	}
	if v, ok := node.Props[key].(bool); ok && v {
		cb.SetChecked(true)
	} else {
		cb.SetChecked(false)
	}
	*unbind = cb.SubscribeChanged(func(sel []int) {
		node.Props[key] = len(sel) > 0
		if onChange != nil {
			onChange()
		}
	})
}

// applyHeaderStyle gives the section header the inspector's Material 3
// "title-small" treatment from pages.sectionHeader (muted primary tone,
// top separation): the .glimmer.go declares the label, the token style
// rides wiring so Build stays constructor-only. Nil-tolerated for a
// renamed control.
func (s *PrintSection) applyHeaderStyle() {
	if s.header == nil {
		return
	}
	tok := theme.Active().Tokens
	fg := tok.Primary
	s.header.SetStyle(&render.Style{
		TextColor: &fg,
		Padding:   render.Box{Top: tok.Space(2), Bottom: tok.Space(1)},
	})
}

var _ core.Widget = (*PrintSection)(nil)
