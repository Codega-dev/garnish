package pages

import (
	"reflect"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// inspectorTextInput builds the bare, label-less TextInput used for the
// rows of a repeating-list editor (menu items, string-slice values) where a
// section header already names the field, so a per-row floating label would
// just repeat it. The Bare variant — no outline at idle, a focus border only
// — keeps those dense list rows quiet. A single labelled field should use
// labelledTextInput instead (its name rides in the border as a floating
// label, so it needs no separate label row).
func inspectorTextInput(id string) *inputs.TextInput {
	ti := inputs.NewTextInput(id)
	ti.SetVariant(theme.TextInputBare)
	ti.SetSize(theme.TextInputSizeSmall)
	return ti
}

// labelledTextInput builds the standard inspector string editor: a Standard
// (underline-only) field whose property name rides above it as a floating
// label, so the inspector needs no separate label row above each input.
// label should already be human-readable.
func labelledTextInput(id, label string) *inputs.TextInput {
	ti := inputs.NewTextInput(id)
	ti.SetSize(theme.TextInputSizeSmall)
	ti.SetLabel(label)
	return ti
}

// labelledComboBox builds a ComboBox whose property name rides in its
// trigger's border as a floating label — the same M3 outlined-with-label
// treatment as labelledTextInput, so a choice/enum row needs no separate
// label above it.
func labelledComboBox(id string, options []string, label string) *inputs.ComboBox {
	cmb := inputs.NewComboBox(id, options)
	cmb.Trigger().SetSize(theme.TextInputSizeSmall)
	cmb.Trigger().SetLabel(label)
	return cmb
}

// labelledAutocomplete builds a filter-as-you-type picker (a ComboBox in its
// ComboAutocomplete variant) with the same floating border label as
// labelledComboBox / labelledTextInput.
func labelledAutocomplete(id string, options []string, label string) *inputs.ComboBox {
	cmb := inputs.NewComboBox(id, options)
	cmb.SetComboVariant(inputs.ComboAutocomplete)
	cmb.Trigger().SetSize(theme.TextInputSizeSmall)
	cmb.Trigger().SetLabel(label)
	return cmb
}

// enumSelectedIndex returns the index into f.EnumOptions to pre-select:
// the option whose Name matches a stored prop, else the option whose
// Value matches the live widget's current field value, else 0.
func enumSelectedIndex(f widgetschema.Field, node *models.NodeJSON, live core.Widget) int {
	if name, ok := node.Props[f.Name].(string); ok {
		for i, opt := range f.EnumOptions {
			if opt.Name == name {
				return i
			}
		}
	}
	if live != nil {
		if cur, ok := asInt64(reflectIntValue(f.Get(live))); ok {
			for i, opt := range f.EnumOptions {
				if opt.Value == cur {
					return i
				}
			}
		}
	}
	return 0
}

// asInt64 coerces the numeric shapes a value can take into an int64.
func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	}
	return 0, false
}

// reflectIntValue returns v as an int64 when v's dynamic type is an
// integer kind (covering named enum types whose underlying type is int).
// Returns (0, false) otherwise — callers treat that as "unknown".
func reflectIntValue(v any) any {
	rv := reflect.ValueOf(v)
	if rv.IsValid() && rv.Kind() >= reflect.Int && rv.Kind() <= reflect.Int64 {
		return rv.Int()
	}
	return nil
}

// --- prop / live-value accessors -------------------------------------------

func readStringProp(node *models.NodeJSON, key, fallback string) string {
	if v, ok := node.Props[key].(string); ok {
		return v
	}
	return fallback
}

func readNumberProp(node *models.NodeJSON, key string, fallback float64) float64 {
	switch v := node.Props[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return fallback
}

// Default digit capacities for inspector number fields. Picking these per
// column instead of pixel widths keeps every same-purpose field in the
// inspector at exactly the same width.
const (
	inspectorIntDigits   = 4 // widget int props (Spacing, Columns, …)
	inspectorFloatDigits = 6 // widget float props (extra room for a decimal point)
)

// labelledNumberField builds a NumberInput with a floating border label
// — the M3 outlined-with-label treatment ("the label writes into the
// border when the field has a value") the inspector uses for every
// scalar int / float row. Width is the max of DigitsWidth and the label
// width so the floated label has room to land in the notch; without
// the recalculation the cap from numberField would clip long labels
// over the +/- adornment column.
func labelledNumberField(id string, digits int, label string) *inputs.NumberInput {
	n := inputs.NewNumberInput(id)
	n.SetSize(theme.TextInputSizeSmall)
	n.Digits = digits
	n.SetLabel(label)
	natural := n.Measure(render.Constraints{}).W
	n.SetMaxSize(natural, 0)
	return n
}
