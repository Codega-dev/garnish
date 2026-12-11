// Edit this file visually:
//
//	GARNISH_OPEN=cards/signal_binder.glimmer.go go run ./cmd/garnish
package cards

import (
	"strconv"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (signalBinder *SignalBinder) Build() {
	signalBinder.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	signalBinder.SetStretch(1, 0)
	section := inputs.NewContainer(signalBinder.ID() + "-section")
	catalog.ApplyVariant(section, "Container", "Outlined")
	section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	section.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(1), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(1)}})
	section.SetStretch(1, 0)
	hdr := inputs.NewLabel(signalBinder.ID()+"-hdr", "")
	hdr.Typography = theme.UITextStyleCaption
	section.AddChild(hdr)
	rows := inputs.NewContainer(signalBinder.ID() + "-rows")
	rows.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	rows.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	rows.SetStretch(1, 0)
	add := inputs.NewComboBox(signalBinder.ID()+"-add", []string{})
	add.SetComboVariant(inputs.ComboAutocomplete)
	add.SetPlaceholder("Add handler…")
	rows.AddChild(add)
	section.AddChild(rows)
	signalBinder.AddChild(section)
}

// binderRowItem is the rows-host item template: one stamped instance per
// attached handler. The shell carries a per-instance row id so N binders
// sharing a widget id never collide; the updater fills it once from the
// binding at its stamped index.
func (b *SignalBinder) binderRowItem() (core.Widget, func(data.Row)) {
	b.binderTemplateSeq++
	shell := core.NewBaseWidget(b.prefix + "-row-" + strconv.Itoa(b.binderTemplateSeq))
	shell.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	done := false
	update := func(r data.Row) {
		if done {
			return
		}
		done = true
		idx, _ := r.Record["index"].(int)
		b.buildRowInto(shell, idx)
	}
	return shell, update
}

// buildRowInto fills one stamped handler row: the call signature with arg
// editors spliced in, plus the remove button. Per-slot variability (signal
// source select vs constant editor, constant pairing) rides the arguments.
func (b *SignalBinder) buildRowInto(shell *core.BaseWidget, idx int) {
	if idx < 0 || idx >= len(b.bindings) {
		return
	}
	bd := &b.bindings[idx]
	rowID := shell.ID()
	hl := layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight))
	hl.CrossAlign = core.AlignStart
	shell.SetLayout(hl)

	if bd.passThrough || len(bd.args) == 0 {
		lbl := inputs.NewLabel(rowID+"-lbl", bd.cand.Label)
		lbl.Typography = theme.UITextStyleCaption
		shell.AddChild(lbl)
	} else {
		shell.AddChild(binderRigid(rowID+"-open", bd.cand.Method.Name+"("))
		for i, t := range bd.cand.Method.ParamTypes {
			if i >= len(bd.args) {
				break
			}
			if i > 0 {
				shell.AddChild(binderRigid(rowID+"-sep-"+strconv.Itoa(i), ","))
			}
			if srcs := b.sources(t); len(srcs) > 0 {
				shell.AddChild(b.makeBinderArgSelect(rowID, idx, i, t, srcs))
			} else if in := b.makeArgInput(rowID, idx, i, t); in != nil {
				shell.AddChild(in)
			}
		}
		shell.AddChild(binderRigid(rowID+"-close", ")"))
	}
	rm := inputs.NewButton(rowID+"-rm", "")
	// Close variant: the dense tab-close dismiss affordance (variant-owned
	// 12dp/16dp geometry). Row top-aligns so it reads as a corner affordance.
	catalog.ApplyVariant(rm, "Button", "Close")
	rm.SetStartIcon(theme.IconClose)
	rm.Tooltip = "Remove"
	rm.SubscribeClicked(func() {
		b.bindings = append(b.bindings[:idx], b.bindings[idx+1:]...)
		b.refresh()
		if b.OnChanged != nil {
			b.OnChanged()
		}
	})
	shell.AddChild(rm)
}

// makeBinderArgSelect builds the per-slot select: signal sources plus the
// trailing Other… that reverts to a constant. Constant slots pair the select
// with the typed editor so the value stays editable in place.
func (b *SignalBinder) makeBinderArgSelect(rowID string, bindIdx, argIdx int, t string, srcs []BinderSource) core.Widget {
	inID := rowID + "-arg-" + strconv.Itoa(argIdx)
	opts := make([]string, 0, len(srcs)+1)
	for _, s := range srcs {
		opts = append(opts, s.Label)
	}
	opts = append(opts, binderOther)

	cb := inputs.NewComboBox(inID+"-sel", opts)
	cb.Trigger().SetVariant(theme.TextInputOutlined)
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.MinWidth = 0

	cur := b.bindings[bindIdx].args[argIdx]
	cb.Selected = len(opts) - 1
	for j, s := range srcs {
		if binderMatches(s.Arg, cur) {
			cb.Selected = j
			break
		}
	}
	slotType := t
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if ev.Index >= 0 && ev.Index < len(srcs) {
			b.bindings[bindIdx].args[argIdx] = srcs[ev.Index].Arg
		} else {
			b.bindings[bindIdx].args[argIdx] = zeroArg(slotType)
		}
		b.refresh()
		if b.OnChanged != nil {
			b.OnChanged()
		}
	})
	if cur.FromSignal {
		return cb
	}
	wrap := core.NewBaseWidget(inID + "-wrap")
	hl := layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight))
	hl.CrossAlign = core.AlignCenter
	wrap.SetLayout(hl)
	wrap.AddChild(cb)
	if in := b.makeArgInput(rowID, bindIdx, argIdx, t); in != nil {
		wrap.AddChild(in)
	}
	return wrap
}
