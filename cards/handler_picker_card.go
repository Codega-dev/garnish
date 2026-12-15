package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// HandlerPickerCard is the Connect panel's add-handler popover body: one
// Autocomplete combo over the unwired candidates of a signal. The combo is
// the filter; the single group heading and each row's doc line come from
// configureHandlerPicker, so the popover reads exactly like the picker the
// panel used to inline.
type HandlerPickerCard struct {
	*core.BaseWidget
	// combo is the Build-declared picker combo, found by id.
	combo *inputs.ComboBox
	// flat is the candidate list in option order; a pick maps back through it.
	flat []targetCandidate
	// onPick receives the chosen candidate; nil ignores picks.
	onPick func(targetCandidate)
}

// NewHandlerPickerCard builds the card and finds its declared combo.
func NewHandlerPickerCard(id string) *HandlerPickerCard {
	c := &HandlerPickerCard{BaseWidget: core.NewBaseWidget(id)}
	c.SetSelf(c)
	c.Build()
	c.combo, _ = core.FindByID(c, id+"-combo").(*inputs.ComboBox)
	return c
}

// SetCandidates replaces the combo's options with cands, grouped under the
// page heading for rootType.
func (c *HandlerPickerCard) SetCandidates(cands []targetCandidate, rootType string) {
	if c.combo == nil {
		return
	}
	c.flat = configureHandlerPicker(c.combo, cands, rootType)
}

// OnPicked handles the combo's Changed signal: an in-range pick hands its
// candidate to onPick.
func (c *HandlerPickerCard) OnPicked(ev inputs.ComboChangeEvent) {
	if ev.Index < 0 || ev.Index >= len(c.flat) || c.onPick == nil {
		return
	}
	c.onPick(c.flat[ev.Index])
}
