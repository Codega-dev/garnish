package cards

import (
	"image/color"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ColumnValueRow is one stamped per-value row of the column display form's
// ValueIconBox: the value, its Label box, Icon picker, Tone combo and (Icon
// cell type only) Colour swatch on the top line, and the live preview chip,
// the From marker and the row's buttons below, declared in
// column_value_row.glimmer.go. Bind replaces the design-time samples with the
// entry's own and hides each control the row does not offer.
//
// **invariant:** no signal reaches the form before Bind has returned (the
// seed writes Bind makes are not edits)
// **invariant:** a card is bound once; the form re-stamps every row on each
// structural edit
type ColumnValueRow struct {
	*inputs.Container
	form      *ColumnDisplayForm
	value     string
	mapFn     func(string)
	bound     bool
	nameLabel *inputs.Label
	labelBox  *inputs.TextInput
	picker    *inputs.ComboBox
	tone      *inputs.ComboBox
	swatch    *inputs.ColorField
	preview   *inputs.Chip
	from      *inputs.Label
	mapButton *inputs.Button
	remove    *inputs.Button
}

// NewColumnValueRow builds the row over id and resolves its widgets. The
// picker's icon names and the Tone combo's chip options ride the constructor:
// both lists come from the active theme and the tone table, not from the
// designer's declaration.
func NewColumnValueRow(id string) *ColumnValueRow {
	r := &ColumnValueRow{Container: inputs.NewContainer(id)}
	r.Build()
	r.nameLabel, _ = core.FindByID(r, id+"-value").(*inputs.Label)
	r.labelBox, _ = core.FindByID(r, id+"-label").(*inputs.TextInput)
	r.picker, _ = core.FindByID(r, id+"-picker").(*inputs.ComboBox)
	r.tone, _ = core.FindByID(r, id+"-tone").(*inputs.ComboBox)
	r.swatch, _ = core.FindByID(r, id+"-colorField").(*inputs.ColorField)
	r.preview, _ = core.FindByID(r, id+"-preview").(*inputs.Chip)
	r.from, _ = core.FindByID(r, id+"-from").(*inputs.Label)
	r.mapButton, _ = core.FindByID(r, id+"-map").(*inputs.Button)
	r.remove, _ = core.FindByID(r, id+"-remove").(*inputs.Button)
	r.picker.SetOptions(iconNameOptions())
	r.tone.SetOptionPairs(toneOptions())
	return r
}

// Preview is the row's live preview chip; the form refreshes it from the
// working entry.
func (r *ColumnValueRow) Preview() *inputs.Chip { return r.preview }

// Bind loads the row for value. A mapped row shows the Label box, the Icon
// picker and the Tone combo (and, for an Icon column, the Colour swatch
// seeded from the entry); an Unmapped row hides all four and offers only its
// Map / Add to list button. The writes are not edits; they precede the row's
// binding.
func (r *ColumnValueRow) Bind(form *ColumnDisplayForm, value string) {
	e := form.valueEntry(value)
	chip := form.chipStyle
	mapped := !e.Unmapped
	r.nameLabel.SetText(value)
	form.previews[value] = r.preview
	r.labelBox.SetVisible(mapped)
	r.picker.SetVisible(mapped)
	r.tone.SetVisible(mapped)
	if mapped {
		r.labelBox.SetPlaceholder(value)
		r.labelBox.SetText(e.Label)
		r.picker.SetValue(e.Icon)
		r.tone.Selected = int(e.Tone)
	}
	showSwatch := mapped && !chip
	r.swatch.SetVisible(showSwatch)
	if showSwatch {
		r.swatch.SetColorValue(form.valueColorFor(value))
	}
	if mapped {
		form.refreshPreview(value)
	}
	r.from.SetText(e.From)
	r.from.SetVisible(e.From != "")
	r.mapButton.SetVisible(e.Unmapped)
	if e.Unmapped {
		if strings.HasPrefix(e.From, "schema") {
			r.mapButton.Text = "Map"
			r.mapFn = form.onValueMap
		} else {
			r.mapButton.Text = "Add to list"
			r.mapFn = form.onValueAdd
		}
	}
	r.remove.SetVisible(mapped && (e.From == "not in schema" || (form.readout != nil && form.readout.Removable)))
	r.form, r.value, r.bound = form, value, true
}

// The handlers below are connected as wires in Build(); each is inert until
// Bind has returned.

func (r *ColumnValueRow) onLabelTyped(s string) {
	if !r.bound {
		return
	}
	r.form.onValueLabelTyped(r.value, s)
}

func (r *ColumnValueRow) onIconPicked(ev inputs.ComboChangeEvent) {
	if !r.bound {
		return
	}
	name := ev.Value
	if name == iconNone {
		name = ""
	}
	r.form.onValueIconPicked(r.value, name)
}

func (r *ColumnValueRow) onTonePicked(ev inputs.ComboChangeEvent) {
	if !r.bound {
		return
	}
	if ev.Index >= 0 && ev.Index < len(inputs.Tones()) {
		r.form.onValueTonePicked(r.value, inputs.Tones()[ev.Index])
	}
}

func (r *ColumnValueRow) onColorPicked(v color.RGBA) {
	if !r.bound {
		return
	}
	r.form.onValueColorPicked(r.value, r.swatch.ColorValue())
}

func (r *ColumnValueRow) onMap() {
	if !r.bound {
		return
	}
	if r.mapFn != nil {
		r.mapFn(r.value)
	}
}

func (r *ColumnValueRow) onRemove() {
	if !r.bound {
		return
	}
	r.form.onValueRemove(r.value)
}
