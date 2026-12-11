package pages

import (
	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// GroupsFoldBody is the per-open body of the fold dialog: a target picker,
// a blast-radius line and a status line.
//
// **invariant:** the picker's options are targets, in order, by id and name.
type GroupsFoldBody struct {
	*core.BaseWidget

	targets []accessrequests.Role
	picker  *inputs.ComboBox
	blast   *inputs.Label
	status  *inputs.Label
}

// NewGroupsFoldBody builds the body: Build installs the declared tree, then
// the parts are resolved and the picker is populated.
func NewGroupsFoldBody(id string, targets []accessrequests.Role) *GroupsFoldBody {
	b := &GroupsFoldBody{BaseWidget: core.NewBaseWidget(id), targets: targets}
	b.Build()
	b.picker, _ = core.FindByID(b, "groups-fold-target").(*inputs.ComboBox)
	b.blast, _ = core.FindByID(b, "groups-fold-blast").(*inputs.Label)
	b.status, _ = core.FindByID(b, "groups-fold-status").(*inputs.Label)
	opts := make([]inputs.ComboOption, 0, len(targets))
	for _, r := range targets {
		opts = append(opts, inputs.ComboOption{Value: r.ID, Label: r.Name})
	}
	if b.picker != nil {
		b.picker.SetOptionPairs(opts)
	}
	return b
}

// Picker returns the target picker.
func (b *GroupsFoldBody) Picker() *inputs.ComboBox { return b.picker }

// Blast returns the blast-radius label.
func (b *GroupsFoldBody) Blast() *inputs.Label { return b.blast }

// Status returns the status label.
func (b *GroupsFoldBody) Status() *inputs.Label { return b.status }

// Target resolves the currently selected target role, if any.
func (b *GroupsFoldBody) Target() (accessrequests.Role, bool) {
	if b.picker == nil {
		return accessrequests.Role{}, false
	}
	sel := b.picker.Selection()
	if len(sel) == 0 || sel[0] < 0 || sel[0] >= len(b.targets) {
		return accessrequests.Role{}, false
	}
	return b.targets[sel[0]], true
}
