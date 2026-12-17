package sourcetrip

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/widgetschema"

	"github.com/ricochet2200/glimmer/theme"
)

// InvalidValue is one present prop value the emitter cannot write: an unknown
// colour token, an enum spelling no option names, an unresolvable colour ref.
// WidgetID and Field locate it (Field is the Go field the statement would
// set, dotted for a nested slot: "Columns[0].ValueIcons[1].Color",
// "NormalStyle.BackgroundColorToken"), Value is the value as stored, and Want
// lists the names that would have been valid.
type InvalidValue struct {
	WidgetID, Field, Value, Want string
	// Kind names what Value was meant to be ("colour token", "enum value",
	// "colour"), for the save error's wording.
	Kind string
}

// InvalidValues is the save path's single check for values the emitter would
// otherwise lose: it walks the same fields [EmitInPackage] emits for typeName
// and reports, without emitting, every present value that has no Go spelling.
//
// **invariant:** every save path (gowrite.Save, EmitFile,
// EmitBuildFuncInPackage) calls InvalidValues first and refuses the document
// when it reports anything, so the emitter never decides to drop a value. A
// value the emitter still skips is one this function failed to report: add the
// case here, never a second check in the emitter.
//
// Reported, per slot:
//   - a theme.ColorValue string theme.ParseColorValue rejects (an unknown
//     token such as "token:Theme/Tertiary", or a malformed literal);
//   - a theme.GradientValue string theme.ParseGradientValue refuses (a
//     malformed angle, stop, colour or number);
//   - an enum value enumNameFromAny cannot name (Want = the option names);
//   - a color.RGBA / *color.RGBA string that is a ref theme.ResolveColorRef
//     rejects, or neither a ref nor a hex literal;
//   - a render-style colour string (style / per-state style background,
//     textColor, borderColor) that is a ref and does not resolve;
//   - a TreeColumn ValueIcon colour theme.ParseColorValue rejects.
//
// Absent, nil and empty-string values are never reported: they are unset, not
// invalid. Project widgets emit a single constructor call and carry no field
// values, so they report nothing.
func InvalidValues(typeName, id string, props map[string]any) []InvalidValue {
	if pw, ok := lookupProjectWidget(typeName); ok && pw.EmitGoCall != nil {
		return nil
	}
	var out []InvalidValue
	add := func(field, kind string, raw any, want string) {
		out = append(out, InvalidValue{WidgetID: id, Field: field, Value: fmt.Sprint(raw), Want: want, Kind: kind})
	}
	variantName, _ := props["VariantName"].(string)
	if schema, ok := widgetschema.WidgetRegistry[typeName]; ok {
		for _, f := range schema.ConfigFields {
			// The same skips as EmitInPackage's field loop: these fields are
			// written elsewhere or not at all, never as a field line.
			if f.Name == "LayoutKind" || f.Name == "VariantName" {
				continue
			}
			if f.Name == "Variant" && variantName != "" {
				continue
			}
			if typeName == "*inputs.ButtonGroup" && (f.Name == "SwitchOn" || f.Name == "Active" || f.Name == "CheckedIndices") {
				continue
			}
			raw, present := props[f.Name]
			if !present || unset(raw) {
				continue
			}
			switch {
			case f.Element != nil:
				items, _ := raw.([]interface{})
				for i, it := range items {
					m, _ := it.(map[string]interface{})
					for _, ef := range f.Element {
						v, ok := m[ef.Name]
						if !ok || unset(v) {
							continue
						}
						if kind, want, bad := badColorScalar(ef.GoType, v); bad {
							add(fmt.Sprintf("%s[%d].%s", f.Name, i, ef.Name), kind, v, want)
						}
					}
				}
			case len(f.EnumOptions) > 0:
				if enumNameFromAny(f, raw) == "" {
					add(f.Name, "enum value", raw, enumOptionNames(f))
				}
			default:
				if kind, want, bad := badColorScalar(f.GoType, raw); bad {
					add(f.Name, kind, raw, want)
				}
			}
		}
	}
	styleSlots := func(prefix string, sm map[string]interface{}) {
		for _, slot := range []struct{ key, field string }{
			{"background", "BackgroundColorToken"},
			{"textColor", "TextColorToken"},
			{"borderColor", "BorderColorToken"},
		} {
			s, _ := sm[slot.key].(string)
			if theme.IsColorRef(s) {
				if _, ok := theme.ResolveColorRef(s); !ok {
					add(prefix+slot.field, "colour token", s, validColorNames())
				}
			}
		}
	}
	if sm, ok := props[StyleKey].(map[string]interface{}); ok {
		styleSlots("", sm)
	}
	if typeName == "*inputs.Button" {
		for _, sp := range buttonStateStyleProps {
			if sm, ok := props[sp.key].(map[string]interface{}); ok {
				styleSlots(sp.field+".", sm)
			}
		}
	}
	switch typeName {
	case "*inputs.Tree", "*inputs.Table", "*inputs.List":
		for i, rc := range asIfaceSlice(props["Columns"]) {
			m, _ := rc.(map[string]interface{})
			for j, ri := range asIfaceSlice(m["ValueIcons"]) {
				em, _ := ri.(map[string]interface{})
				if cs, _ := em["Color"].(string); cs != "" {
					if _, ok := theme.ParseColorValue(cs); !ok {
						add(fmt.Sprintf("Columns[%d].ValueIcons[%d].Color", i, j), "colour token", cs, validColorNames())
					}
				}
			}
		}
	}
	return out
}

// unset reports whether a present prop value means "not set": nil or "".
func unset(raw any) bool {
	if raw == nil {
		return true
	}
	s, ok := raw.(string)
	return ok && s == ""
}

// gradientFormWant names the GradientValue storage form a save refusal's Want
// list shows: "<angle>deg" followed by, per stop, ";<colour> <offset>" with an
// optional " <opacity>" (theme.GradientValue.String).
const gradientFormWant = "<angle>deg;<colour> <offset>[ <opacity>];…"

// badColorScalar reports whether raw, stored in a colour or gradient slot of
// goType, has no Go spelling scalarToGoLit can write, what it was meant to be,
// and what would have been valid. A goType it does not model is never
// reported.
func badColorScalar(goType string, raw any) (kind string, want string, bad bool) {
	switch goType {
	case "theme.ColorValue":
		s, ok := raw.(string)
		if !ok {
			return "colour", validColorNames(), true
		}
		if _, ok := theme.ParseColorValue(s); ok {
			return "", "", false
		}
		if theme.IsColorRef(s) {
			return "colour token", validColorNames(), true
		}
		return "colour", validColorNames(), true
	case "*color.RGBA", "color.RGBA":
		s, ok := raw.(string)
		if !ok {
			return "colour", validColorNames(), true
		}
		if theme.IsColorRef(s) {
			if _, ok := theme.ResolveColorRef(s); ok {
				return "", "", false
			}
			return "colour token", validColorNames(), true
		}
		if _, ok := parseHexColor(s); ok {
			return "", "", false
		}
		return "colour", validColorNames(), true
	case "theme.GradientValue":
		s, ok := raw.(string)
		if !ok {
			return "gradient", gradientFormWant, true
		}
		if _, ok := theme.ParseGradientValue(s); ok {
			return "", "", false
		}
		return "gradient", gradientFormWant, true
	}
	return "", "", false
}

// enumOptionNames lists f's option names, in schema order.
func enumOptionNames(f widgetschema.Field) string {
	names := make([]string, 0, len(f.EnumOptions))
	for _, o := range f.EnumOptions {
		names = append(names, o.Name)
	}
	return strings.Join(names, ", ")
}

// ValidColorNames lists the names a colour token ref may carry: every
// theme.AllColorTokens name plus the built-in Theme palette's swatch display
// names ("Surface Dim"), sorted. Built at call time so it cannot drift
// from the theme.
func ValidColorNames() []string {
	seen := map[string]bool{}
	var names []string
	addName := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			names = append(names, s)
		}
	}
	for _, t := range theme.AllColorTokens() {
		addName(string(t))
	}
	if p, ok := theme.PaletteByName(theme.ThemePaletteName); ok {
		for _, sw := range p.Swatches {
			addName(sw.Name)
		}
	}
	sort.Strings(names)
	return names
}

func validColorNames() string { return strings.Join(ValidColorNames(), ", ") }
