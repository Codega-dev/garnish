package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// RuleActionSpec names one icon button in a rule action cluster: the id
// suffix (the button's id is cluster id + "-" + suffix), its glyph, the
// hover text naming the action, and the click handler. Specs render in
// order — callers pass movers first because order IS semantics (first match
// wins / later wins).
type RuleActionSpec struct {
	Suffix  string
	Icon    string
	Tooltip string
	OnClick func()
}

// RuleActionCell is the card for a rule's move/delete IconButtons: the
// per-rule template the Variants tab stamps beside every condition rule
// and descendant rule. Order is application order, so movers are
// first-class buttons, not a dialog. The buttons stamp through
// Container.SetSource over the specs — one icon button per spec, in
// spec order with cluster-scoped ids — so the card owns no hand-built
// composition: Build declares the host, the binding stamps the buttons.
//
// This lives in cards (not beside its callers) so the row template is
// declared once: widgets/ must not own row composition (the hand-compose
// gate), and a card keeps the cluster's buttons visible to the designer
// without a per-rule exemption comment.
type RuleActionCell struct {
	*inputs.Container
}

// NewRuleActionCell builds the cluster and stamps one button per spec.
// The id scopes the button ids (cluster id + "-" + suffix).
func NewRuleActionCell(id string, specs []RuleActionSpec) *RuleActionCell {
	c := &RuleActionCell{Container: inputs.NewContainer(id)}
	c.Build()
	c.SetSpecs(specs)
	return c
}

// SetSpecs stamps one icon button per spec, in spec order. The template
// closes over the specs in order — the source rows drive count and
// order while the specs supply the button ids, glyphs and handlers —
// so a 3-button rule stamps exactly its three buttons and a 4-button
// rule stamps all four.
func (c *RuleActionCell) SetSpecs(specs []RuleActionSpec) {
	suffixes := make([]string, 0, len(specs))
	for _, s := range specs {
		suffixes = append(suffixes, s.Suffix)
	}
	idx := 0
	c.SetSource(data.NewStringsRows(data.NewStrings(suffixes...)), func() (core.Widget, func(data.Row)) {
		if idx >= len(specs) {
			return nil, nil
		}
		spec := specs[idx]
		idx++
		b := inputs.NewButton(c.ID()+"-"+spec.Suffix, "")
		b.SetVariant(theme.ButtonIcon)
		b.SetStartIcon(spec.Icon)
		b.SetTooltip(spec.Tooltip)
		if spec.OnClick != nil {
			b.SubscribeClicked(spec.OnClick)
		}
		return b, nil
	})
}

// RuleActionCluster clusters a rule's move/delete IconButtons into one
// action cell. It delegates to the RuleActionCell card so existing
// callers keep their signature; new code prefers NewRuleActionCell.
func RuleActionCluster(id string, specs []RuleActionSpec) core.Widget {
	return NewRuleActionCell(id, specs)
}
