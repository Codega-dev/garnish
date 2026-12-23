package widgetschema

import "github.com/ricochet2200/glimmer/command"

// coerceIntAny is the typed equivalent of sourcetrip's coerceInt: it returns
// the integer behind any numeric prop value, truncating floats the same way.
// Named integer types are resolved through the generated EnumInt.
func coerceIntAny(v any) int64 {
	if n, ok := EnumInt(v); ok {
		return n
	}
	switch n := v.(type) {
	case float32:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}

// coerceFloat mirrors sourcetrip's coerceFloat for prop-map conversion.
func coerceFloat(v any) float64 {
	switch n := v.(type) {
	case float32:
		return float64(n)
	case float64:
		return n
	}
	if n, ok := EnumInt(v); ok {
		return float64(n)
	}
	return 0
}

// coerceUintAny converts numeric prop values to an unsigned integer the way
// sourcetrip's assignReflect did: negative values leave the field at zero.
func coerceUintAny(v any) (uint64, bool) {
	if n, ok := EnumInt(v); ok {
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	}
	var f float64
	switch n := v.(type) {
	case float32:
		f = float64(n)
	case float64:
		f = n
	default:
		return 0, false
	}
	if f < 0 {
		return 0, false
	}
	return uint64(int64(f)), true
}

// ElementCodec returns the prop-map conversion pair for an element-slice GoType
// (the same pair Field.FromMaps/ToMaps carry), including the two tree slices
// SeedFromLive produces. ok is false when goType has no codec.
func ElementCodec(goType string) (fromMaps func([]any) any, toMaps func(any) []any, ok bool) {
	c, ok := schemaElementCodecs[goType]
	if !ok {
		return nil, nil, false
	}
	return c.FromMaps, c.ToMaps, true
}

// commandFromAny binds a prop-map command name through command.Cmd, matching
// the old reflective func() assignment rule.
func commandFromAny(v any) func() {
	if name, ok := v.(string); ok && name != "" {
		return command.Cmd(name)
	}
	return nil
}
