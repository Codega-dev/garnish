// This file maps between the designer's prop form (what node.Props stores:
// an enum option's name, a ColorValue string, a literal dimension int) and a
// PropertyGrid row's typed value (what the grid's editor for Field.Type shows
// and publishes), and builds the inspector's field rows from them.

package cards

import (
	"reflect"

	"example.com/garnish/app/enumcodec"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// rowSpec is the FieldSpec a field's grid row edits through: the catalog's
// spec for the selection's type (the Container LayoutKind spec for a root
// that has none, else the common field of that name), else one synthesized
// from f. Its Label is always f's, its Doc f's when set, Get/Set are nil (the
// grid never calls them) and Options is the row's own copy. A FieldEnum the
// catalog gives no options takes the widget schema's, as string values (the
// prop form itself).
func (in *Inspector) rowSpec(f InspectorField) catalog.FieldSpec {
	typ := ""
	if in.node != nil {
		typ = in.node.Type
	}
	spec, ok := catalog.FieldSpecFor(typ, f.Name)
	if !ok && f.Name == "LayoutKind" {
		spec, ok = catalog.FieldSpecFor("Container", "LayoutKind")
	}
	if !ok {
		for _, cf := range catalog.CommonFields() {
			if cf.Name == f.Name {
				spec, ok = cf, true
				break
			}
		}
	}
	if !ok {
		spec = catalog.FieldSpec{Name: f.Name, Label: f.Label, Type: f.Type, Default: f.Default, Doc: f.Doc}
	}
	spec.Label = f.Label
	if f.Doc != "" {
		spec.Doc = f.Doc
	}
	spec.Get, spec.Set = nil, nil
	spec.Options = append([]catalog.FieldOption(nil), spec.Options...)
	if spec.Type == catalog.FieldEnum && len(spec.Options) == 0 && in.node != nil {
		sf := in.schemaFields()[f.Name]
		for _, o := range sf.EnumOptions {
			spec.Options = append(spec.Options, catalog.FieldOption{Label: enumOptionShort(sf.GoType, o.Name), Value: o.Name})
		}
	}
	if spec.Type == catalog.FieldGradient {
		// A gradient row never reads Options; carrying the row's Inspector there
		// lets propValue remove the prop when an edit publishes the zero
		// gradient (OnPropertyEdited ignores a refused value).
		spec.Options = []catalog.FieldOption{{Value: gradientRowOwner{in: in}}}
	}
	return spec
}

// stringOptions reports whether an enum spec's options carry string values
// (the prop form) rather than the typed Go enum values.
func stringOptions(spec catalog.FieldSpec) bool {
	if len(spec.Options) == 0 {
		return false
	}
	_, ok := spec.Options[0].Value.(string)
	return ok
}

// ordinalOf is enumcodec.Ordinal that refuses, rather than panics on, a value
// of the wrong type.
func ordinalOf(goType string, v any) (n int, ok bool) {
	defer func() {
		if recover() != nil {
			n, ok = 0, false
		}
	}()
	return enumcodec.Ordinal(goType, v)
}

// specOptionFor is the index in spec.Options of the option meaning the schema
// option k, or -1.
func specOptionFor(spec catalog.FieldSpec, sf widgetschema.Field, k int) int {
	if k < 0 || k >= len(sf.EnumOptions) {
		return -1
	}
	if stringOptions(spec) {
		for j, o := range spec.Options {
			if o.Value == sf.EnumOptions[k].Name {
				return j
			}
		}
		return -1
	}
	for j, o := range spec.Options {
		if ord, ok := ordinalOf(sf.GoType, o.Value); ok && ord == int(sf.EnumOptions[k].Value) {
			return j
		}
	}
	return -1
}

// gridValue maps a prop-form value to the typed Value of spec's row.
func gridValue(spec catalog.FieldSpec, sf widgetschema.Field, cur any) any {
	switch spec.Type {
	case catalog.FieldEnum:
		if len(sf.EnumOptions) == 0 {
			return cur
		}
		k := enumIndexOf(sf, cur)
		if stringOptions(spec) {
			return sf.EnumOptions[k].Name
		}
		if j := specOptionFor(spec, sf, k); j >= 0 {
			return spec.Options[j].Value
		}
		return cur
	case catalog.FieldColor:
		return colorValueOf(cur)
	case catalog.FieldGradient:
		return gradientValueOf(cur)
	case catalog.FieldDim:
		if d, ok := cur.(theme.DimValue); ok {
			return d
		}
		return theme.DimValue{Literal: dimValueOf(cur)}
	case catalog.FieldInt:
		switch t := cur.(type) {
		case int:
			return t
		case float64:
			return int(t)
		default:
			return dimValueOf(cur)
		}
	case catalog.FieldFloat:
		switch t := cur.(type) {
		case float64:
			return t
		case int:
			return float64(t)
		case float32:
			return float64(t)
		}
		return 0.0
	}
	return cur
}

// gradientRowOwner is the Inspector behind a gradient row's FieldSpec (carried
// in Options, which FieldGradient rows never read).
type gradientRowOwner struct{ in *Inspector }

// gradientValueOf coerces a gradient field's value (a stored GradientValue
// string, or the typed theme.GradientValue) for a GradientEditor. A string
// that does not parse reads as the zero gradient.
func gradientValueOf(v any) theme.GradientValue {
	switch t := v.(type) {
	case theme.GradientValue:
		return t
	case string:
		if g, ok := theme.ParseGradientValue(t); ok {
			return g
		}
	}
	return theme.GradientValue{}
}

// propValue maps an edit's typed value back to the prop form; false refuses
// the edit.
func propValue(spec catalog.FieldSpec, sf widgetschema.Field, v any) (any, bool) {
	switch spec.Type {
	case catalog.FieldEnum:
		if stringOptions(spec) {
			return v, true
		}
		// A row whose options were relabeled with the prop form (ValidateOn)
		// publishes the schema option's name itself.
		if name, ok := v.(string); ok {
			for _, o := range sf.EnumOptions {
				if o.Name == name {
					return name, true
				}
			}
		}
		ord, ok := ordinalOf(sf.GoType, v)
		if !ok {
			return nil, false
		}
		for _, o := range sf.EnumOptions {
			if int(o.Value) == ord {
				return o.Name, true
			}
		}
		return nil, false
	case catalog.FieldColor:
		cv, ok := v.(theme.ColorValue)
		if !ok {
			return nil, false
		}
		return cv.String(), true
	case catalog.FieldGradient:
		g, ok := v.(theme.GradientValue)
		if !ok {
			return nil, false
		}
		if g.IsZero() {
			for _, o := range spec.Options {
				if owner, ok := o.Value.(gradientRowOwner); ok && owner.in != nil {
					owner.in.deleteProp(spec.Name)
					break
				}
			}
			return nil, false // an unset gradient removes the prop, like an unset colour
		}
		return g.String(), true
	case catalog.FieldDim:
		d, ok := v.(theme.DimValue)
		if !ok || d.Token != "" {
			return nil, false // sourcetrip persists only literal dimensions
		}
		return d.Literal, true
	}
	return v, true
}

// syntheticSpec is the FieldSpec of a hand-chosen layout row (no catalog
// field behind it): Get/Set nil, string options valued by their labels.
func syntheticSpec(name, label string, t catalog.FieldType, doc string, opts ...string) catalog.FieldSpec {
	spec := catalog.FieldSpec{Name: name, Label: label, Type: t, Doc: doc}
	switch t {
	case catalog.FieldInt:
		spec.Default = 0
	case catalog.FieldFloat:
		spec.Default = 0.0
	case catalog.FieldBool:
		spec.Default = false
	default:
		spec.Default = ""
	}
	for _, o := range opts {
		spec.Options = append(spec.Options, catalog.FieldOption{Label: o, Value: o})
	}
	if len(opts) > 0 {
		spec.Default = opts[0]
	}
	return spec
}

// spaceUnits is a Space value in spacing units (a raw pixel value divided by
// the active theme's unit).
func spaceUnits(v theme.SpaceValue) float64 {
	if !v.Raw {
		return v.Units
	}
	return float64(v.Px) / float64(theme.Active().Tokens.Space(1))
}

// fieldProperty is field f's grid row under prefix: a PropertyValue row whose
// Field is rowSpec(f) and whose Value is the instance's current value. A
// Container Overflow row with no authored prop reads its Default option as the
// effective mode; a conditionable field is dressed for conditions.
func (in *Inspector) fieldProperty(prefix string, f InspectorField, sf widgetschema.Field) inputs.PropertyRow {
	spec := in.rowSpec(f)
	row := inputs.PropertyRow{
		Key:   data.Key(prefix + ":" + f.Name),
		Kind:  inputs.PropertyValue,
		Label: f.Label,
		Field: spec,
		Value: gridValue(spec, sf, in.fieldCurrent(f)),
	}
	// A field whose Default is not the Go type its FieldType's editor writes
	// shows its value read-only: the editor would hand the field's Set a value
	// of another type. So does an enum the schema knows under another type (a
	// name collision, e.g. Chart.Shape): no edit of it could be encoded.
	if !defaultMatchesEditorType(f.Type, f.Default) || !enumMatchesSchema(f, sf) {
		row.Value, row.ReadOnly = in.fieldCurrent(f), true
	}
	if label, ok := in.overflowDefaultLabel(f); ok {
		if j := specOptionFor(spec, sf, overflowDefaultIndex(sf)); j >= 0 {
			row.Field.Options[j].Label = label
			row.Value = row.Field.Options[j].Value
		}
	}
	// Conditionability reads the catalog's own spec: the row's spec drops
	// Get/Set, which catalog.Conditionable requires.
	if fc := in.fieldConds(); fc != nil {
		if cs := in.condSpec(f); conditionable(cs) {
			return fc.decorate(row, f.Name, cs)
		}
	}
	return row
}

// enumMatchesSchema reports whether an enum field's typed Default is the enum
// the schema names. A Default in prop form (a string) or none has nothing to
// compare.
func enumMatchesSchema(f InspectorField, sf widgetschema.Field) bool {
	if f.Type != catalog.FieldEnum || f.Default == nil || sf.GoType == "" {
		return true
	}
	if _, ok := f.Default.(string); ok {
		return true
	}
	return reflect.TypeOf(f.Default).String() == sf.GoType
}

// condSpec is the spec a field's conditions encode their values with: the
// catalog's spec for the selection's type, else rowSpec(f).
func (in *Inspector) condSpec(f InspectorField) catalog.FieldSpec {
	if in.node != nil {
		if cs, ok := catalog.FieldSpecFor(in.node.Type, f.Name); ok {
			return cs
		}
	}
	return in.rowSpec(f)
}

// overflowDefaultIndex is the schema index of the OverflowDefault option, or -1.
func overflowDefaultIndex(sf widgetschema.Field) int {
	for i, o := range sf.EnumOptions {
		if o.Name == "OverflowDefault" {
			return i
		}
	}
	return -1
}

// overflowDefaultLabel reports whether f is a Container Overflow row editing
// the selection's own prop with none set, and the label its Default option
// reads: "Default (Auto)" / "Default (Visible)" / … from the live widget's
// effective mode, or "Default" without a live widget.
func (in *Inspector) overflowDefaultLabel(f InspectorField) (string, bool) {
	if (f.Name != "OverflowX" && f.Name != "OverflowY") || in.node == nil || in.node.Type != "Container" {
		return "", false
	}
	if _, set := in.node.Props[f.Name]; set {
		return "", false
	}
	if in.liveFor != nil {
		if c, ok := in.liveFor(in.node.ID).(*inputs.Container); ok {
			m := c.EffectiveOverflowX()
			if f.Name == "OverflowY" {
				m = c.EffectiveOverflowY()
			}
			name := "Visible"
			switch m {
			case inputs.OverflowAuto:
				name = "Auto"
			case inputs.OverflowHidden:
				name = "Hidden"
			case inputs.OverflowScroll:
				name = "Scroll"
			}
			return "Default (" + name + ")", true
		}
	}
	return "Default", true
}
