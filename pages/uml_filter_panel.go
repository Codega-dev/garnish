package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// UmlFilterPanel is the floating filter card the UML page installs in the
// diagram's panel slot (see uml.Diagram.SetPanel): one checkbox per group,
// checked exactly for the visible ones. The widget tree is declared in
// uml_filter_panel.glimmer.go; this file holds the type, the constructor
// and the fill/selection plumbing.
type UmlFilterPanel struct {
	*inputs.Container

	// OnSelection receives the checkbox selection — the checked indices,
	// which the page reads as "these groups stay visible". The Build wire
	// invokes it on every change; the page sets it before the panel goes up.
	OnSelection func([]int)

	checks *inputs.Checkbox
}

// NewUmlFilterPanel builds the filter card. Zero arguments: the ids the
// .glimmer.go declares are fixed, and the page fills the options through
// SetGroups once an import derives the groups.
func NewUmlFilterPanel() *UmlFilterPanel {
	p := &UmlFilterPanel{Container: inputs.NewContainer("uml-filter-panel")}
	// The card's slots see the card, not its embedded Container, as their
	// Parent() — the same re-registration inputs.Card does.
	p.SetSelf(p)
	p.Build()
	p.checks, _ = core.FindByID(p, "uml-filter-checks").(*inputs.Checkbox)
	return p
}

// SetGroups fills the checkbox list: one option per group label, checked
// exactly for the visible groups.
func (p *UmlFilterPanel) SetGroups(labels []string, selected map[int]bool) {
	if p.checks == nil {
		return
	}
	p.checks.Options = append([]string(nil), labels...)
	p.checks.Selected = make(map[int]bool, len(selected))
	for i, on := range selected {
		if on {
			p.checks.Selected[i] = true
		}
	}
	p.checks.Repaint()
}

// selectionChanged is the Build wire's target: it hands the checkbox
// selection to the page's callback.
func (p *UmlFilterPanel) selectionChanged(s []int) {
	if p.OnSelection != nil {
		p.OnSelection(s)
	}
}
