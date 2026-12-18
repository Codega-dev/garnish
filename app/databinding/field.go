package databinding

import (
	"fmt"
	"image/color"
	"strconv"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
)

// SetWidgetField applies a property-addressed binding: it resolves the
// named catalog FieldSpec on the widget's type and invokes its Set closure
// with v. Generated record/item bindings emit this instead of a typed
// setter call when the binding names a property (RecordFieldBinding.Field).
//
// Scalar values coerce into color/dim/gradient slots: a string becomes a
// ColorValue through ParseColorValue (theme token refs and hex — the form
// value functions return for computed tones) or a GradientValue through
// ParseGradientValue (the storage form a gradient field persists), a
// color.RGBA becomes a literal, and ints/floats/strings become a DimValue
// literal. Anything else rides through untouched for the Set closure to
// accept or panic on.
//
// Unknown type or field is an error, never a panic — mirroring
// catalog.setField's recovery, since a stale saved design may name a
// property its widget no longer declares. A nil widget is an error too:
// generated code resolves targets with a blank-identifier assertion that
// yields nil for a missing widget, and a panic there would take down the
// page for a deleted control.
func SetWidgetField(w core.Widget, typeName, field string, v any) (err error) {
	if w == nil {
		return fmt.Errorf("databinding: cannot set field %q: widget %q resolved to nil", field, typeName)
	}
	e, ok := glimcat.Get(typeName)
	if !ok {
		return fmt.Errorf("databinding: cannot set field %q: unknown widget type %q", field, typeName)
	}
	spec, ok := e.LookupField(field)
	if !ok {
		// The common Visible field is not on the widget's lists.
		spec, ok = glimcat.FieldSpecFor(typeName, field)
	}
	if !ok {
		return fmt.Errorf("databinding: cannot set field %q: %s declares no such property", field, typeName)
	}
	v, err = coerceFieldValue(spec, v)
	if err != nil {
		return err
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("databinding: cannot set field %q on %s: %v", field, typeName, r)
		}
	}()
	spec.Set(w, v)
	// Catalog Set closures assign the field; many do not repaint. A record
	// binding applies from Update with no input that frame, so without a mark
	// the bound value never reaches the screen (core.MarkFrameDirty).
	w.Base().Repaint()
	return nil
}

// coerceFieldValue converts scalar binding values into color/dim/gradient
// slots. Everything else passes through for the Set closure.
func coerceFieldValue(spec glimcat.FieldSpec, v any) (any, error) {
	switch spec.Type {
	case glimcat.FieldColor:
		switch c := v.(type) {
		case string:
			cv, ok := theme.ParseColorValue(c)
			if !ok {
				return nil, fmt.Errorf("databinding: %q is not a color (theme token ref or hex)", c)
			}
			return cv, nil
		case color.RGBA:
			return theme.LiteralColor(c), nil
		default:
			return v, nil
		}
	case glimcat.FieldGradient:
		switch g := v.(type) {
		case string:
			gv, ok := theme.ParseGradientValue(g)
			if !ok {
				return nil, fmt.Errorf("databinding: %q is not a gradient (\"<angle>deg;<colour> <offset>;…\")", g)
			}
			return gv, nil
		default:
			return v, nil
		}
	case glimcat.FieldDim:
		switch n := v.(type) {
		case int:
			return theme.DimValue{Literal: n}, nil
		case float64:
			return theme.DimValue{Literal: int(n)}, nil
		case string:
			i, err := strconv.Atoi(n)
			if err != nil {
				return nil, fmt.Errorf("databinding: %q is not a dimension", n)
			}
			return theme.DimValue{Literal: i}, nil
		default:
			return v, nil
		}
	default:
		return v, nil
	}
}
