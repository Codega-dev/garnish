package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// slot_bind upgrades fixed slot combos to BindRows: one role bound to one
// field, with a type chip, provenance dot, and kept-but-marked unresolvable
// picks. The panel declares both the combo and its <combo>Row BindRow in
// the .glimmer.go (the row starts hidden, which keeps the step layout
// editable and the round-trip tests honest); wire-time the binder shows the
// row and hides the combo.
//
// Provenance is honest without extra wizard state: each slot snapshots its
// value at Configure time (before any seeding), so reopening a configured
// target shows solid explicit picks, fresh seeds show hollow, and an author
// pick flips its slot solid. Clearing a slot shows no dot.

// slotBinder drives one BindRow for one dataset slot.
type slotBinder struct {
	row      *cards.BindRow
	required bool
	touched  bool
	snap     string
	onPick   func(string)
	types    func() map[string]string
}

// newSlotBinder shows the BindRow comboIDRow a panel declares for the combo
// comboID — labelled role — and hides the combo. Nil when the combo or its
// declared row is absent (a test or a host that never built them; a panel
// that did not declare the row keeps its plain combo) — callers must
// nil-check before rebuilding.
func newSlotBinder(host core.Widget, comboID, role string, required bool) *slotBinder {
	combo := core.FindByID(host, comboID)
	if combo == nil {
		return nil
	}
	row, _ := core.FindByID(host, comboID+"Row").(*cards.BindRow)
	if row == nil {
		return nil
	}
	row.SetRole(role)
	if required {
		row.SetVariant(cards.BindRowOutlined)
		row.SetRequired(true)
	} else {
		row.SetVariant(cards.BindRowBare)
	}
	if c, ok := combo.(interface{ SetVisible(bool) }); ok {
		c.SetVisible(false)
	}
	row.SetVisible(true)
	s := &slotBinder{row: row, required: required}
	row.SubscribeChanged(func(v string) {
		s.touched = true
		if s.onPick != nil {
			s.onPick(v)
		}
	})
	return s
}

// Snap records the pre-seed value so rebuild can tell an authored pick
// (solid) from a fresh seed (hollow). Call at Configure time, before any
// seeding runs.
func (s *slotBinder) Snap(value string) {
	if s == nil {
		return
	}
	s.snap = value
	s.touched = false
}

// setRowVisible shows or hides a binder's row. Nil-safe: an absent slot
// stays absent.
func setRowVisible(s *slotBinder, visible bool) {
	if s == nil || s.row == nil {
		return
	}
	s.row.SetVisible(visible)
}

// Rebuild refills the row from fields: every offered field with its type
// chip, the current pick kept (marked when it no longer resolves), and the
// honest provenance dot.
func (s *slotBinder) Rebuild(ds *models.Dataset, get func(*models.Dataset) string, fields []string) {
	if s == nil || s.row == nil {
		return
	}
	cur := ""
	if ds != nil && get != nil {
		cur = get(ds)
	}
	types := map[string]string{}
	if s.types != nil {
		types = s.types()
	}
	seen := map[string]bool{}
	opts := make([]cards.BindOption, 0, len(fields)+1)
	for _, f := range fields {
		opts = append(opts, cards.BindOption{Value: f, Label: f, TypeChip: types[f]})
		seen[f] = true
	}
	if cur != "" && !seen[cur] {
		opts = append(opts, cards.BindOption{Value: cur, Label: cur, Unresolvable: true})
	}
	s.row.SetOptions(opts)
	s.row.SetSelected(cur)
	switch {
	case cur == "":
		s.row.SetProvenance(cards.BindProvNone)
	case s.touched || cur == s.snap:
		s.row.SetProvenance(cards.BindProvExplicit)
	default:
		s.row.SetProvenance(cards.BindProvSeeded)
	}
}
