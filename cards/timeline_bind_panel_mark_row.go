package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TimelineMarkRow is one stamped per-value row of the timeline panel's mark
// list: the value, its Icon picker and its Tone combo — no colour field,
// since a mark's colour is its tone. The layout and the row's wires are
// declared in timeline_bind_panel_mark_row.glimmer.go; Bind loads the row
// from the dataset's mark entry.
//
// **invariant:** no signal reaches the panel before Bind has returned (the
// writes Bind makes are not edits)
// **invariant:** a card is bound once; the panel re-stamps every row on each
// structural edit
type TimelineMarkRow struct {
	*inputs.Container
	panel     *TimelineBindPanel
	value     string
	bound     bool
	nameLabel *inputs.Label
	picker    *inputs.ComboBox
	tone      *inputs.ComboBox
}

// NewTimelineMarkRow builds the row over id and resolves its widgets. The
// picker's icon names and the Tone combo's chip options ride the
// constructor: both lists come from the active theme and the tone table, not
// from the designer's declaration.
func NewTimelineMarkRow(id string) *TimelineMarkRow {
	r := &TimelineMarkRow{Container: inputs.NewContainer(id)}
	r.Build()
	r.nameLabel, _ = core.FindByID(r, id+"-value").(*inputs.Label)
	r.picker, _ = core.FindByID(r, id+"-picker").(*inputs.ComboBox)
	r.tone, _ = core.FindByID(r, id+"-tone").(*inputs.ComboBox)
	r.picker.SetOptions(iconNameOptions())
	r.tone.SetOptionPairs(toneOptions())
	return r
}

// Bind loads the row for value: the value's name and its entry's icon and
// tone. An entry the value has none of reads as no icon and the neutral
// tone. The writes are not edits; they precede the row's binding.
func (r *TimelineMarkRow) Bind(panel *TimelineBindPanel, value string) {
	e := panel.markEntry(value)
	r.nameLabel.SetText(value)
	r.picker.SetValue(e.Icon)
	r.tone.Selected = int(e.Tone)
	r.panel, r.value, r.bound = panel, value, true
}

// The handlers below are connected as wires in Build(); each is inert until
// Bind has returned.

func (r *TimelineMarkRow) onIconPicked(ev inputs.ComboChangeEvent) {
	if !r.bound {
		return
	}
	name := ev.Value
	if name == iconNone {
		name = ""
	}
	r.panel.onMarkIcon(r.value, name)
}

func (r *TimelineMarkRow) onTonePicked(ev inputs.ComboChangeEvent) {
	if !r.bound {
		return
	}
	if ev.Index >= 0 && ev.Index < len(inputs.Tones()) {
		r.panel.onMarkTone(r.value, inputs.Tones()[ev.Index])
	}
}
