package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ValidationTag is one stamped row of ValidationChips: it shows a deletable
// chip for a parameterless tag (required / email / url / …) or a name/value
// pill for a tag that takes a value (min=5, oneof=…), and swaps between the
// two if the tag's name changes in place. Both children are declared in
// validation_tag.glimmer.go and one is shown.
//
// **invariant:** exactly one of the chip and the pill is visible after SetTag.
//
// **invariant:** the tag never writes a source; it publishes Removed and
// ValueChanged and the host decides.
type ValidationTag struct {
	*core.BaseWidget
	name    string
	chip    *inputs.Chip
	pill    *core.BaseWidget
	label   *inputs.Label
	value   *inputs.TextInput
	del     *inputs.Button
	removed core.Publisher[struct{}]
	edited  core.Publisher[string]
}

// NewValidationTag builds one row; its children are id+"-chip", id+"-pchip",
// id+"-plbl", id+"-pval" and id+"-pdel".
func NewValidationTag(id string) *ValidationTag {
	t := &ValidationTag{BaseWidget: core.NewBaseWidget(id)}
	t.Build()
	t.chip, _ = core.FindByID(t, id+"-chip").(*inputs.Chip)
	t.pill, _ = core.FindByID(t, id+"-pchip").(*core.BaseWidget)
	t.label, _ = core.FindByID(t, id+"-plbl").(*inputs.Label)
	t.value, _ = core.FindByID(t, id+"-pval").(*inputs.TextInput)
	t.del, _ = core.FindByID(t, id+"-pdel").(*inputs.Button)
	t.wire()
	return t
}

// wire lands the setters the Build reader does not model (moved verbatim from
// the old makeChip / makePill). Signal handlers are wires declared in Build.
func (t *ValidationTag) wire() {
	tok := theme.Active().Tokens
	bg := tok.SurfaceHigh

	// The pill is a plain BaseWidget styled to read as a SurfaceHigh pill (the
	// same fill as Chip filled-variant). Container is intentionally NOT used —
	// its themed Padding and themed background would push the pill taller than
	// the standard 24dp chip height.
	h := layout.NewHorizontalLayout(tok.Space(theme.GapUnitTight))
	h.CrossAlign = core.AlignCenter
	h.InnerPadding = render.Box{
		Left: tok.Space(theme.InsetUnitSm), Right: tok.Space(1),
		Top: tok.Space(0.5), Bottom: tok.Space(0.5),
	}
	t.pill.SetLayout(h)
	t.pill.SetStyle(&render.Style{
		BackgroundColor: &bg,
		BorderRadius:    cardRadiusFull,
	})

	t.value.SetVariant(theme.TextInputBare)
	t.value.SetLabel("")
	t.value.SetHelperText("")
	t.value.Columns = 4 // ~4-glyph natural width keeps the pill compact

	t.del.SetIconName(theme.IconClose)
	t.del.SetIconSize(12) // 24x24 hit target, matches Chip's delete glyph
	t.del.SetFlat(true)   // no state-layer rect — pill background is the chrome
}

// onRemoveClicked publishes Removed (wired from the chip's delete and the
// pill's delete button in Build).
func (t *ValidationTag) onRemoveClicked() { t.removed.Publish(struct{}{}) }

// onValueEdited publishes ValueChanged (wired from the pill's editor in Build).
func (t *ValidationTag) onValueEdited(s string) { t.edited.Publish(s) }

// SetTag shows the row for a tag: a chip named name when it takes no value,
// else a pill with name= and value. SetText is a no-op for equal text, so
// a value update never stomps the caret mid-edit.
func (t *ValidationTag) SetTag(name, value string, parameterized bool) {
	t.name = name
	t.chip.SetVisible(!parameterized)
	t.pill.SetVisible(parameterized)
	if parameterized {
		t.label.SetText(name + "=")
		t.value.SetText(value)
		return
	}
	t.chip.SetText(name)
}
func (t *ValidationTag) Name() string { return t.name }
func (t *ValidationTag) SubscribeRemoved(fn func()) func() {
	return t.removed.Subscribe(func(struct{}) { fn() })
}
func (t *ValidationTag) SubscribeValueChanged(fn func(string)) func() { return t.edited.Subscribe(fn) }
