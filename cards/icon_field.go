package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// iconNone is the picker entry that clears an icon field. It is not an icon
// name — onPick reports it as "".
const iconNone = "(none)"

// iconNameOptions lists what an icon field can be set to: the clear sentinel
// followed by every name the ACTIVE THEME's IconProvider resolves. Reading the
// names from the same provider a widget draws through means the picker can
// never offer a glyph that renders blank on the canvas.
func iconNameOptions() []string {
	var names []string
	if p := theme.Active().Icons; p != nil {
		names = p.Names()
	}
	out := make([]string, 0, len(names)+1)
	out = append(out, iconNone)
	return append(out, names...)
}

// iconPickerCell is the editor for a catalog.FieldIcon field: a
// filter-as-you-type picker over the theme's icon names. onPick receives the
// chosen name, or "" for the "(none)" entry.
//
// widthPx sizes the control to the property table's value column; pass 0 to let
// the surrounding layout size it.
func iconPickerCell(id, current string, widthPx int, onPick func(string)) *inputs.ComboBox {
	cb := inputs.NewComboBox(id, iconNameOptions())
	cb.SetComboVariant(inputs.ComboAutocomplete)
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.SetValue(current)
	if widthPx > 0 {
		cb.SetFixedSize(widthPx, 0)
	}
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		name := ev.Value
		if name == iconNone {
			name = ""
		}
		onPick(name)
	})
	return cb
}
