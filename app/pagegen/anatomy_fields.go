package pagegen

import (
	"regexp"
	"strconv"
	"strings"

	"example.com/garnish/app/widgetschema"
)

// Layout-hint keys ParseFields emits for size requests. They are not catalog
// fields: a size is a BaseWidget hint (SetFixedSize / SetMaxSize / SetStretch),
// so they ride under these reserved names and a reader maps them to the
// setter that honours them (see FieldSetters).
const (
	FieldFixedW  = "fixedW"
	FieldFixedH  = "fixedH"
	FieldMaxW    = "maxW"
	FieldStretch = "stretch"
)

// ParseFields reads an anatomy row's free-form `fields` string into props.
// The vocabulary is the one design rounds actually emit (collected from every
// design-rounds/*/anatomy.json); it is deterministic and closed:
//
//   - `height N`, `width N`, `Npx` (a bar's height), `N px measure` / `max Npx`
//     (a cap on width) → fixedH / fixedW / maxW
//   - `elevated` (one step) or `Elevation N` → Elevation
//   - `Soft` / `Sharp` / `Pill`, optionally `Shape X` → Shape
//   - `full width`, `StretchH N`, `StretchV N` → stretch (horizontal, vertical, both)
//   - `CollapseToMenu` → CollapseToMenu; `single row` on a button rail → Vertical false
//   - `icon <name>` → IconName; `tooltip <text>` → Tooltip
//   - `Title style`, `Caption style`, … and the bare style names on a
//     typography-bearing widget, `Button weight` → Typography (enum const)
//   - `value X`, `min N`, `max N` → Value / Min / Max
//   - `dense` / `Small` → Size (the widget's small enum const)
//   - `multiline`, `multiline A–B lines` → Multiline (+ MinRows / MaxRows)
//   - `read-only` → ReadOnly; `Fit contain` → Fit
//   - `<Field> true|false|<number>` for any CamelCase field name (StickyHeader
//     true, RailWidthMult 60) → that field
//   - on a Splitter: `70/30`, `70/30 horizontal` or `ratio 0.7` → Ratio (the
//     first pane's share), and `horizontal` / `vertical` → Orientation, by
//     constant name. The words describe where the panes sit — `horizontal` is
//     side by side — which is glimmer's SplitterVertical (a vertical handle,
//     left | right); `vertical` is stacked, SplitterHorizontal. A ratio
//     outside (0, 1) is unknown, never clamped.
//
// Segments split on `;`, `,`, `·` and an em dash; a `head: prose` segment
// parses its head and reports the prose. Anything the vocabulary does not
// cover comes back verbatim in unknown — never silently dropped — so the
// caller can surface it as a gap for a person.
func ParseFields(widget, fields string) (props map[string]any, unknown []string) {
	props = map[string]any{}
	base := baseWidgetName(strings.TrimSpace(widget))
	for _, seg := range splitFieldSegments(fields) {
		head, tail, hasColon := strings.Cut(seg, ":")
		if hasColon && strings.TrimSpace(head) != "" && !strings.Contains(strings.TrimSpace(head), " ") {
			// "CollapseToMenu: tools collapse right-to-left" names the
			// token in the head; the tail explains it.
			if parseFieldSegment(base, strings.TrimSpace(head), props) {
				if t := strings.TrimSpace(tail); t != "" {
					unknown = append(unknown, t)
				}
				continue
			}
		}
		if !parseFieldSegment(base, seg, props) {
			unknown = append(unknown, seg)
		}
	}
	if len(props) == 0 {
		props = nil
	}
	return props, unknown
}

// splitFieldSegments splits a fields string into trimmed, non-empty segments.
// Exported to tests through the package: the partition property (every
// segment either yields a prop or comes back unknown) is checked against it.
func splitFieldSegments(fields string) []string {
	// Mis-decoded middots ("Â·") arrive in some rounds; normalise first.
	s := strings.ReplaceAll(fields, "Â·", "·")
	s = strings.NewReplacer("·", "\x00", ";", "\x00", ",", "\x00", "—", "\x00").Replace(s)
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var (
	reSizeKV    = regexp.MustCompile(`^(?i)(height|width)\s+(\d+)(?:\s*px)?$`)
	rePx        = regexp.MustCompile(`^(\d+)\s*px$`)
	reMeasure   = regexp.MustCompile(`^(?i)(\d+)\s*px\s+measure$`)
	reMaxPx     = regexp.MustCompile(`^(?i)max\s+(\d+)\s*px$`)
	reMinMax    = regexp.MustCompile(`^(?i)(min|max)\s+(-?\d+(?:\.\d+)?)$`)
	reValue     = regexp.MustCompile(`^(?i)value\s+(.+)$`)
	reIcon      = regexp.MustCompile(`^(?i)icon\s+([a-z0-9][a-z0-9_-]*)$`)
	reTooltip   = regexp.MustCompile(`^(?i)tooltip\s+(.+)$`)
	reShape     = regexp.MustCompile(`^(?:Shape\s+)?(Soft|Sharp|Pill)$`)
	reElevation = regexp.MustCompile(`^Elevation\s+(\d+)$`)
	reStretch   = regexp.MustCompile(`^Stretch([HV])\s+(\d+(?:\.\d+)?)$`)
	reMultiRows = regexp.MustCompile(`^(?i)multiline\s+(\d+)\s*[–-]\s*(\d+)\s+lines$`)
	reFit       = regexp.MustCompile(`^(?i)fit\s+([a-z-]+)$`)
	reTypeStyle = regexp.MustCompile(`^(Title|Subtitle|Body|Label|Caption|Overline|Button)(?:\s+(?:style|weight))?$`)
	reGeneric   = regexp.MustCompile(`^([A-Z][A-Za-z0-9]+)\s+(true|false|-?\d+(?:\.\d+)?)$`)
	reSplit     = regexp.MustCompile(`^(?i)(\d+)\s*/\s*(\d+)(?:\s+(horizontal|vertical))?$`)
	reRatio     = regexp.MustCompile(`^(?i)ratio\s+(\d*\.?\d+)$`)
	reAxis      = regexp.MustCompile(`^(?i)(horizontal|vertical)$`)
)

// typographyWidgets are the bases whose catalog registers a Typography field;
// a bare style word ("Caption") only means typography on one of them.
var typographyWidgets = map[string]bool{"Label": true, "Button": true, "Chip": true, "Link": true}

// railWidgets are the button rails whose orientation `single row` names.
var railWidgets = map[string]bool{"ButtonGroup": true}

// numericValueWidgets take a numeric Value rather than a string.
var numericValueWidgets = map[string]bool{"NumberInput": true, "Slider": true, "ProgressBar": true}

// parseFieldSegment adds the props one segment names and reports whether the
// segment was understood.
func parseFieldSegment(base, seg string, props map[string]any) bool {
	lower := strings.ToLower(seg)
	switch lower {
	case "elevated":
		props["Elevation"] = 1
		return true
	case "full width":
		mergeStretch(props, "horizontal")
		return true
	case "collapsetomenu":
		props["CollapseToMenu"] = true
		return true
	case "single row":
		if railWidgets[base] {
			props["Vertical"] = false
			return true
		}
		return false
	case "read-only", "readonly":
		props["ReadOnly"] = true
		return true
	case "multiline":
		props["Multiline"] = true
		return true
	case "dense", "small":
		if c, ok := enumConst(base, "Size", "Small"); ok {
			props["Size"] = c
			return true
		}
		return false
	}
	if base == "Splitter" {
		if parseSplitterSegment(seg, props) {
			return true
		}
	}
	if m := reSizeKV.FindStringSubmatch(seg); m != nil {
		n, _ := strconv.Atoi(m[2])
		if strings.EqualFold(m[1], "height") {
			props[FieldFixedH] = n
		} else {
			props[FieldFixedW] = n
		}
		return true
	}
	if m := reMeasure.FindStringSubmatch(seg); m != nil {
		n, _ := strconv.Atoi(m[1])
		props[FieldMaxW] = n
		return true
	}
	if m := reMaxPx.FindStringSubmatch(seg); m != nil {
		n, _ := strconv.Atoi(m[1])
		props[FieldMaxW] = n
		return true
	}
	if m := rePx.FindStringSubmatch(seg); m != nil {
		// A bare pixel size on a row-shaped region is its height: "48px"
		// on a toolbar. Widths come as "width N" or "N px measure".
		n, _ := strconv.Atoi(m[1])
		props[FieldFixedH] = n
		return true
	}
	if m := reShape.FindStringSubmatch(seg); m != nil {
		props["Shape"] = m[1]
		return true
	}
	if m := reElevation.FindStringSubmatch(seg); m != nil {
		n, _ := strconv.Atoi(m[1])
		props["Elevation"] = n
		return true
	}
	if m := reStretch.FindStringSubmatch(seg); m != nil {
		if m[2] == "0" {
			return true
		}
		if m[1] == "H" {
			mergeStretch(props, "horizontal")
		} else {
			mergeStretch(props, "vertical")
		}
		return true
	}
	if m := reMultiRows.FindStringSubmatch(seg); m != nil {
		lo, _ := strconv.Atoi(m[1])
		hi, _ := strconv.Atoi(m[2])
		props["Multiline"] = true
		props["MinRows"] = lo
		props["MaxRows"] = hi
		return true
	}
	if m := reIcon.FindStringSubmatch(seg); m != nil {
		name := strings.ToLower(m[1])
		if name == "button" || name == "buttons" || name == "trigger" {
			return false
		}
		props["IconName"] = name
		return true
	}
	if m := reTooltip.FindStringSubmatch(seg); m != nil {
		props["Tooltip"] = strings.TrimSpace(m[1])
		return true
	}
	if m := reValue.FindStringSubmatch(seg); m != nil {
		v := strings.TrimSpace(m[1])
		if numericValueWidgets[base] {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				props["Value"] = numberValue(f)
				return true
			}
		}
		props["Value"] = v
		return true
	}
	if m := reMinMax.FindStringSubmatch(seg); m != nil {
		f, _ := strconv.ParseFloat(m[2], 64)
		key := "Min"
		if strings.EqualFold(m[1], "max") {
			key = "Max"
		}
		props[key] = numberValue(f)
		return true
	}
	if m := reFit.FindStringSubmatch(seg); m != nil {
		if c, ok := enumConst(base, "Fit", m[1]); ok {
			props["Fit"] = c
			return true
		}
		return false
	}
	if m := reTypeStyle.FindStringSubmatch(seg); m != nil {
		explicit := strings.Contains(seg, " ")
		if !explicit && !typographyWidgets[base] {
			return false
		}
		props["Typography"] = "UITextStyle" + m[1]
		return true
	}
	if m := reGeneric.FindStringSubmatch(seg); m != nil {
		switch m[2] {
		case "true":
			props[m[1]] = true
		case "false":
			props[m[1]] = false
		default:
			f, _ := strconv.ParseFloat(m[2], 64)
			props[m[1]] = numberValue(f)
		}
		return true
	}
	return false
}

// parseSplitterSegment reads the Splitter-only vocabulary: a split ratio and
// the axis the panes sit on. The orientation is the constant's name
// (SplitterVertical / SplitterHorizontal), because the emitter writes a
// constructor argument from that name and falls back to a bare 0 without it.
func parseSplitterSegment(seg string, props map[string]any) bool {
	if m := reSplit.FindStringSubmatch(seg); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if a == 0 || b == 0 {
			return false
		}
		props["Ratio"] = numberValue(float64(a) / float64(a+b))
		if m[3] != "" {
			props["Orientation"] = splitterOrientation(m[3])
		}
		return true
	}
	if m := reRatio.FindStringSubmatch(seg); m != nil {
		f, err := strconv.ParseFloat(m[1], 64)
		if err != nil || f <= 0 || f >= 1 {
			return false
		}
		props["Ratio"] = numberValue(f)
		return true
	}
	if m := reAxis.FindStringSubmatch(seg); m != nil {
		props["Orientation"] = splitterOrientation(m[1])
		return true
	}
	return false
}

// splitterOrientation names the glimmer constant for where the design puts
// the panes: horizontally (side by side) is a vertical handle, vertically
// (stacked) a horizontal one.
func splitterOrientation(axis string) string {
	if strings.EqualFold(axis, "vertical") {
		return "SplitterHorizontal"
	}
	return "SplitterVertical"
}

// mergeStretch records a stretch axis, widening to "both" when the other
// axis is already set.
func mergeStretch(props map[string]any, axis string) {
	if prev, ok := props[FieldStretch].(string); ok && prev != axis {
		props[FieldStretch] = "both"
		return
	}
	props[FieldStretch] = axis
}

// numberValue keeps whole numbers integral so emitted code reads 11, not 11.0.
func numberValue(f float64) any {
	if f == float64(int(f)) {
		return int(f)
	}
	return f
}

// enumConst resolves a label ("Small", "contain") to the enum constant name
// the widget's catalog field takes ("ButtonSizeSmall", "FitContain"), by
// suffix over the generated schema. ok is false when the widget has no such
// field or no option ends with the label — the caller then reports the
// segment instead of guessing a constant.
func enumConst(base, field, label string) (string, bool) {
	want := foldKey(label)
	for key, schema := range widgetschema.WidgetRegistry {
		if !strings.HasSuffix(key, "."+base) {
			continue
		}
		for _, f := range schema.ConfigFields {
			if f.Name != field {
				continue
			}
			for _, o := range f.EnumOptions {
				if strings.HasSuffix(foldKey(o.Name), want) {
					return o.Name, true
				}
			}
		}
	}
	return "", false
}

// FieldSetters names the Build-body evidence that honours a parsed prop:
// the setter methods or assigned fields that would carry it. A verifier
// checking a built file against its anatomy looks for any of them on the
// row's construction.
func FieldSetters(key string) []string {
	switch key {
	case FieldFixedW, FieldFixedH:
		return []string{"SetFixedSize", "SetMinSize"}
	case FieldMaxW:
		return []string{"SetMaxSize", "SetFixedSize"}
	case FieldStretch:
		return []string{"SetStretch"}
	}
	return []string{"Set" + key, key}
}
