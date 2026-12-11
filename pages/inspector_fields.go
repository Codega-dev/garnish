package pages

import (
	"image/color"
	"reflect"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// effectiveFieldValue returns field fieldName's value read through the CATALOG
// FieldSpec's Get on live, rather than the widgetschema Get. For a style field
// the two differ: widgetschema reads the raw struct field (zero while the slot
// is unset), whereas the catalog Get reports the EFFECTIVE value — the derived
// theme token the widget would paint. Seeding a style editor from this shows the
// real current colour instead of a blank when the field hasn't been overridden.
// Returns nil (caller falls back) when unavailable.
func effectiveFieldValue(nodeType, fieldName string, live core.Widget) any {
	if live == nil {
		return nil
	}
	w, ok := catalog.Get(nodeType)
	if !ok {
		return nil
	}
	for _, fs := range w.Fields {
		if fs.Name == fieldName && fs.Get != nil {
			return fs.Get(live)
		}
	}
	return nil
}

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

// renderField is the single entry point for turning a widgetschema.Field
// into an inspector row. It dispatches on the field's shape:
//
//   - Element != nil        → tree-shape editor (renderTreeShape)
//   - catalog.FieldIcon     → icon-name picker (buildIconPicker)
//   - len(EnumOptions) > 0  → combobox (renderEnumRow)
//   - otherwise             → editor chosen by GoType (renderFlatField)
//
// Edits write back to node.Props under the field's Go name (CamelCase) so
// sourcetrip.ApplyProps can reapply them on widget rebuild; onChange fires
// after each edit. The live widget supplies the pre-fill value when the
// prop is absent (so a freshly-dropped widget shows its real defaults).
func renderField(f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func(), paletteTypes []string) core.Widget {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	switch {
	case f.Element != nil:
		return renderTreeShape(f, node, live, onChange, paletteTypes)
	case catalogFieldType(node.Type, f.Name) == catalog.FieldIcon:
		return buildIconPicker(f.Name, humanizeFieldName(f.Name), node, onChange)
	case f.GoType == "[]string":
		return renderStringList(f, node, live, onChange)
	case len(f.EnumOptions) > 0:
		return renderEnumRow(f, node, live, onChange)
	default:
		return renderFlatField(f, node, live, onChange)
	}
}

// catalogFieldType returns the semantic editor type glimmer's catalog declares
// for field fieldName on nodeType, or FieldString when the widget or field is
// unknown. The generated widgetschema carries only the Go type, which cannot
// tell an icon name from any other string — the catalog FieldSpec is where that
// distinction lives.
func catalogFieldType(nodeType, fieldName string) catalog.FieldType {
	w, ok := catalog.Get(nodeType)
	if !ok {
		return catalog.FieldString
	}
	for _, fs := range w.Fields {
		if fs.Name == fieldName {
			return fs.Type
		}
	}
	return catalog.FieldString
}

// renderEnumRow renders a combobox over an enum field's option names. The
// chosen name is stored in node.Props[f.Name]; the combobox pre-selects
// the entry matching the live widget's current value (matched by the
// enum's integer value, so it's robust to non-zero-based enums).
func renderEnumRow(f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func()) core.Widget {
	names := make([]string, len(f.EnumOptions))
	for i, opt := range f.EnumOptions {
		names[i] = opt.Name
	}
	cmb := labelledComboBox("ed_fld_"+f.Name, names, humanizeFieldName(f.Name))
	cmb.SetStretch(1, 0)
	cmb.Selected = enumSelectedIndex(f, node, live)
	cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		node.Props[f.Name] = ev.Value
		if onChange != nil {
			onChange()
		}
	})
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

// spaceNonRoleTip is the hover text on the spacing-role picker when the
// stored value names no spacing role — a bare multiple or raw pixel value.
// It tells the user what picking a role would do.
const spaceNonRoleTip = "Not a spacing role: pick one to name what this spacing is for"

// spaceRoleLabel renders a spacing-role constant name as the picker's option
// label: the Unit/Units word is dropped and CamelCase is split ("InsetUnitMd"
// → "Inset Md", "ScreenMarginUnits" → "Screen Margin"), then the pixel value
// at the active theme is appended ("Inset Md (12)").
func spaceRoleLabel(name string, px int) string {
	s := strings.ReplaceAll(name, "Units", "")
	s = strings.ReplaceAll(s, "Unit", "")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i > 0 && c >= 'A' && c <= 'Z' && s[i-1] >= 'a' && s[i-1] <= 'z' {
			b.WriteByte(' ')
		}
		b.WriteByte(c)
	}
	return b.String() + " (" + strconv.Itoa(px) + ")"
}

// spaceRoleUse returns the "typically used for" text of the spacing role the
// stored value names, or false when the value names no role.
func spaceRoleUse(value string) (string, bool) {
	if sv, ok := theme.ParseSpaceValue(value); ok && sv.Name != "" {
		for _, r := range theme.SpaceRoles() {
			if r.Name == sv.Name {
				return r.Use, true
			}
		}
	}
	return "", false
}

// spaceCustomLabel renders a stored non-role spacing value as the picker's
// leading option label: "<n> units (<px>)" for a bare multiple, "<px>px" for
// a raw pixel value.
func spaceCustomLabel(sv theme.SpaceValue) string {
	if sv.Raw {
		return strconv.Itoa(sv.Px) + "px"
	}
	return strconv.FormatFloat(sv.Units, 'g', -1, 64) + " units (" +
		strconv.Itoa(theme.Active().Tokens.Space(sv.Units)) + ")"
}

// spaceRolePicker builds the select ComboBox for a theme.SpaceValue style
// slot. Options are glimmer's spacing roles in table order, each carrying the
// role's canonical value ("space:<Name>") with its Use text as the second
// line. current is the stored string (or the live value's canonical string):
// when it names a role that option is selected; when it is a bare multiple
// or raw pixel value it is kept verbatim as a leading option, selected, so
// the field shows what is stored without rewriting it. Anything else selects
// nothing. Option order is meaningful (the stored value first), so sorting
// stays off.
func spaceRolePicker(id, label, current string) *inputs.ComboBox {
	roles := theme.SpaceRoles()
	pairs := make([]inputs.ComboOption, 0, len(roles)+1)
	selected := -1
	if sv, ok := theme.ParseSpaceValue(current); ok {
		isRole := sv.Name != ""
		if isRole {
			isRole = false
			for _, r := range roles {
				if r.Name == sv.Name {
					isRole = true
					break
				}
			}
		}
		if !isRole {
			pairs = append(pairs, inputs.ComboOption{Value: current, Label: spaceCustomLabel(sv)})
			selected = 0
		}
	}
	for _, r := range roles {
		px := theme.Active().Tokens.Space(r.Units)
		pairs = append(pairs, inputs.ComboOption{
			Value:  "space:" + r.Name,
			Label:  spaceRoleLabel(r.Name, px),
			Detail: r.Use,
		})
	}
	if selected == -1 {
		if sv, ok := theme.ParseSpaceValue(current); ok && sv.Name != "" {
			for i, p := range pairs {
				if p.Value == "space:"+sv.Name {
					selected = i
					break
				}
			}
		}
	}
	cmb := labelledComboBox(id, nil, label)
	cmb.SortOptions = false
	cmb.SetOptionPairs(pairs)
	cmb.Selected = selected
	cmb.SetStretch(1, 0)
	return cmb
}

// spaceRoleRow is the theme.SpaceValue inspector row: the role picker plus
// the hover tooltip naming what the selected role is typically used for.
//
// The tooltip rides as a field, not a child: inspector rows are composed
// programmatically and the hand-compose gate forbids hand-added children
// outside a .glimmer.go, so the row forwards its per-frame Update to the
// tooltip instead of hosting it in the tree. The tooltip still paints
// through the overlay layer and anchors to the trigger, exactly as if it
// were hosted there.
type spaceRoleRow struct {
	*inputs.ComboBox
	tip *inputs.ToolTip
}

// Update ticks the picker and the hover tooltip. The row sits in the
// inspector tree, so this runs every frame while the tooltip counts its
// hover delay, even though the tooltip itself is not a tree child.
func (r *spaceRoleRow) Update() {
	r.ComboBox.Update()
	if r.tip != nil {
		r.tip.Update()
	}
}

// renderFlatField renders the editor for a non-enum, non-tree-shape
// field, picking the control from f.GoType. Types the inspector doesn't
// recognise get a read-only "(unsupported)" label rather than a
// misleading editor — that's deliberate; an unhandled type means the
// schema gained something the inspector hasn't caught up with.
func renderFlatField(f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func()) core.Widget {
	switch f.GoType {
	case "string":
		ti := labelledTextInput("ed_fld_"+f.Name, humanizeFieldName(f.Name))
		ti.SetStretch(1, 0)
		ti.SetText(readStringProp(node, f.Name, liveString(f, live)))
		ti.SubscribeChanged(func(v string) {
			node.Props[f.Name] = v
			if onChange != nil {
				onChange()
			}
		})
		return ti
	case "bool":
		// The checkbox carries its own label — the field name, humanized to
		// sentence case ("ShowFilter" → "Show filter") since this is a GUI,
		// not source — so every bool field renders identically as
		// "☐ Field name" with no separate label row.
		cb := inputs.NewCheckbox("ed_fld_"+f.Name, []string{humanizeFieldName(f.Name)})
		if readBoolProp(node, f.Name, liveBool(f, live)) {
			cb.Selected[0] = true
		}
		cb.SubscribeChanged(func(sel []int) {
			node.Props[f.Name] = len(sel) > 0
			if onChange != nil {
				onChange()
			}
		})
		return cb
	case "int":
		n := labelledNumberField("ed_fld_"+f.Name, inspectorIntDigits, humanizeFieldName(f.Name))
		n.Decimals = 0
		n.Step = 1
		// SetValue (not direct assignment) so n.input.Text reflects the
		// prop — direct n.Value = X left the field painting its
		// construction-time "0" while the real value sat in n.Value.
		n.SetValue(readNumberProp(node, f.Name, liveFloat(f, live)))
		n.SubscribeChanged(func(v float64) {
			node.Props[f.Name] = int(v)
			if onChange != nil {
				onChange()
			}
		})
		return n
	case "float64":
		n := labelledNumberField("ed_fld_"+f.Name, inspectorFloatDigits, humanizeFieldName(f.Name))
		n.Decimals = 2
		n.Step = 0.1
		n.SetValue(readNumberProp(node, f.Name, liveFloat(f, live)))
		n.SubscribeChanged(func(v float64) {
			node.Props[f.Name] = v
			if onChange != nil {
				onChange()
			}
		})
		return n
	case "color.RGBA":
		// A widget's colour VALUE — a picker's current colour, a spinner tint.
		// NOT a style slot: "*color.RGBA" used to land here too, editing a
		// render.Style's BackgroundColor / TextColor in place and persisting a
		// "#RRGGBB" literal. Style is a theme.ColorValue field on the widget now
		// (the case below), so that path is gone; StyleSchema, which declared
		// those pointer slots, has no reader left but its own tests.
		swatch := inputs.NewColorField("ed_fld_" + f.Name)
		swatch.SetLabel(humanizeFieldName(f.Name))
		swatch.ShowAlpha = true
		swatch.SetStretch(1, 0)
		// Seed from the stored value — a token ref ("token:…") binds the field, a
		// "#RRGGBB" literal sets a fixed colour — else the live widget's value.
		if v := readStringProp(node, f.Name, ""); v != "" {
			if theme.IsColorRef(v) {
				swatch.SetColorRef(v)
			} else if c, ok := parseHexColor(v); ok {
				swatch.SetColor(c)
			}
		} else if live != nil {
			switch g := f.Get(live).(type) {
			case *color.RGBA:
				if g != nil {
					swatch.SetColor(*g)
				}
			case color.RGBA:
				swatch.SetColor(g)
			}
		}
		// Persist the canonical value: a token ref verbatim, else the "#RRGGBB"
		// literal (build-time binding round-trips as theme.ColorRef in source).
		swatch.SubscribeValueChanged(func(v string) {
			if theme.IsColorRef(v) {
				node.Props[f.Name] = v
			} else {
				node.Props[f.Name] = formatHexColor(swatch.Color())
			}
			if onChange != nil {
				onChange()
			}
		})
		return swatch
	case "theme.ColorValue":
		// A widget style slot (unified styling model). Stored in props as the
		// canonical ColorValue string (a token ref or "#RRGGBBAA"), applied back as
		// a theme.ColorValue by sourcetrip.coerceScalar.
		swatch := inputs.NewColorField("ed_fld_" + f.Name)
		swatch.SetLabel(humanizeFieldName(f.Name))
		swatch.ShowAlpha = true
		swatch.SetStretch(1, 0)
		seeded := false
		if v := readStringProp(node, f.Name, ""); v != "" {
			if cv, ok := theme.ParseColorValue(v); ok {
				swatch.SetColorValue(cv)
				seeded = true
			}
		}
		if !seeded {
			// Seed from the EFFECTIVE value (catalog Get resolves the derived token
			// when the slot is unset), so the swatch shows the real colour, not a
			// blank, before any per-instance override.
			if cv, ok := effectiveFieldValue(node.Type, f.Name, live).(theme.ColorValue); ok {
				swatch.SetColorValue(cv)
			}
		}
		swatch.SubscribeColorValueChanged(func(cv theme.ColorValue) {
			node.Props[f.Name] = cv.String()
			if onChange != nil {
				onChange()
			}
		})
		return swatch
	case "theme.DimValue":
		n := labelledNumberField("ed_fld_"+f.Name, inspectorIntDigits, humanizeFieldName(f.Name))
		n.Decimals = 0
		n.Step = 1
		seed := 0.0
		if dv, ok := effectiveFieldValue(node.Type, f.Name, live).(theme.DimValue); ok {
			seed = float64(dv.Literal)
		}
		n.SetValue(readNumberProp(node, f.Name, seed))
		n.SubscribeChanged(func(v float64) {
			node.Props[f.Name] = int(v)
			if onChange != nil {
				onChange()
			}
		})
		return n
	case "theme.SpaceValue":
		// A widget style slot: a NAMED spacing role (space:<Name>) or a bare
		// multiple / raw pixel value. The picker lists glimmer's spacing roles
		// ("Inset Md (12)") with each role's typical use as the option's second
		// line and as the hover tooltip; a stored non-role value keeps its exact
		// string as a leading option until the user picks a role. Nothing is
		// rewritten until the user chooses. Labels resolve px against the
		// active theme at build; the panel is rebuilt on selection, so there
		// is no theme-change subscription to refresh.
		current := readStringProp(node, f.Name, "")
		if current == "" {
			if sv, ok := effectiveFieldValue(node.Type, f.Name, live).(theme.SpaceValue); ok && !sv.IsZero() {
				current = sv.String()
			}
		}
		picker := spaceRolePicker("ed_fld_"+f.Name, humanizeFieldName(f.Name), current)
		tipText := spaceNonRoleTip
		if use, ok := spaceRoleUse(picker.Value()); ok {
			tipText = use
		}
		tip := inputs.AttachToolTip(picker.Trigger(), tipText)
		picker.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			node.Props[f.Name] = ev.Value
			if use, ok := spaceRoleUse(ev.Value); ok {
				tip.Text = use
			} else {
				tip.Text = spaceNonRoleTip
			}
			if onChange != nil {
				onChange()
			}
		})
		return &spaceRoleRow{ComboBox: picker, tip: tip}
	default:
		return inputs.NewLabel("ed_fld_unsupported_"+f.Name, f.Name+": (unsupported type "+f.GoType+")")
	}
}

// --- prop / live-value accessors -------------------------------------------

func readStringProp(node *models.NodeJSON, key, fallback string) string {
	if v, ok := node.Props[key].(string); ok {
		return v
	}
	return fallback
}

func readBoolProp(node *models.NodeJSON, key string, fallback bool) bool {
	if v, ok := node.Props[key].(bool); ok {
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

func liveString(f widgetschema.Field, live core.Widget) string {
	if live == nil {
		return ""
	}
	s, _ := f.Get(live).(string)
	return s
}

func liveBool(f widgetschema.Field, live core.Widget) bool {
	if live == nil {
		return false
	}
	b, _ := f.Get(live).(bool)
	return b
}

func liveFloat(f widgetschema.Field, live core.Widget) float64 {
	if live == nil {
		return 0
	}
	switch v := f.Get(live).(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// --- layout helpers --------------------------------------------------------

// humanizeFieldName turns a Go field name (PascalCase) into a sentence-case
// label for display in the GUI — "SuppressHierarchy" becomes "Suppress
// hierarchy". A space is inserted before each interior capital and every
// letter after the first is lower-cased. Field names are ASCII Go
// identifiers, so byte iteration is safe.
func humanizeFieldName(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if i > 0 && c >= 'A' && c <= 'Z' {
			b.WriteByte(' ')
			b.WriteByte(c + ('a' - 'A'))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Default digit capacities for inspector number fields. Picking these per
// column instead of pixel widths keeps every same-purpose field in the
// inspector at exactly the same width.
const (
	inspectorIntDigits   = 4 // widget int props (Spacing, Columns, …)
	inspectorFloatDigits = 6 // widget float props (extra room for a decimal point)
	inspectorHintDigits  = 4 // Hints.Min/Max/Preferred/Stretch entries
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
