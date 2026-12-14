package databinding

import (
	"fmt"
	"strconv"
)

// The As* helpers coerce a JSON-decoded record column value (any — typically
// string, float64, bool, or nil) into the concrete type a field widget's
// setter takes. The generated record Apply picks one by the widget's catalog
// BindInput type, so the wiring stays reflection-free. A nil value (a null
// column, or the cleared record) coerces to the type's zero.

// AsString renders v for a text field. Numbers use FormatScalar (no trailing
// zeros); nil is the empty string.
func AsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return FormatScalar(x)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

// AsInt coerces v to an int (JSON numbers decode as float64; numeric strings
// are parsed). Non-numeric values yield 0.
func AsInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	default:
		return 0
	}
}

// AsFloat coerces v to a float64.
func AsFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	default:
		return 0
	}
}

// AsBool coerces v to a bool ("true"/"false" strings included).
func AsBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		b, _ := strconv.ParseBool(x)
		return b
	case float64:
		return x != 0
	default:
		return false
	}
}

// AsStrings coerces v to a list of strings for a list-valued field (a
// ComboBox's or RadioButton's Options): a []string is copied, a JSON-decoded
// []any renders each element with AsString, a lone string is a one-item
// list, and nil (or anything else) is the empty list.
func AsStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, len(x))
		for i, e := range x {
			out[i] = AsString(e)
		}
		return out
	case string:
		return []string{x}
	default:
		return nil
	}
}
