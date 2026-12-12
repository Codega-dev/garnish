package pages

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/widgetschema"
	"example.com/garnish/cards"
	"example.com/garnish/pkg/icons"
	"example.com/garnish/pkg/icons/material"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// activeProjectIcons holds the current project's local icon set (loaded from
// {project_dir}/icons/*.svg). Updated by the shell when a project is opened or
// when the project's icons directory changes. nil means no project icons are
// available.
var activeProjectIcons icons.IconSet

// iconDivider separates the project icons from the stock icons in the icon
// pickers: three em dashes, which the bundled UI font draws (unlike the box
// character it replaced). It is one shared constant so the list builder and
// both pickers compare equal values.
const iconDivider = "———"

// allIconNames returns the combined list of icon names: project icons (if any)
// followed by the iconDivider separator, then material icons. When no project
// icons exist the separator is omitted and only material names are returned.
func allIconNames() []string {
	proj := []string(nil)
	if activeProjectIcons != nil {
		proj = activeProjectIcons.Names()
	}
	mat := material.Names()
	if len(proj) == 0 {
		return mat
	}
	out := make([]string, 0, len(proj)+1+len(mat))
	out = append(out, proj...)
	out = append(out, iconDivider)
	out = append(out, mat...)
	return out
}

// styleKey is the reserved key under node.Props that holds Style overrides.
// hintsKey is the reserved key for SizeHints overrides. Both are nested
// under Props rather than mingled with catalog keys so we can blanket-strip
// them without confusing widget-type-specific properties.
const (
	styleKey = "style"
	hintsKey = "hints"
)

// customFieldsFor builds the per-selection "dynamic middle" of the inspector —
// everything that is neither the common chrome (type / ID / Variant) nor the
// Sizing / Style accordions: the tab-header section, the widget-specific curated
// fields (Variant excluded — it's a common field), ButtonGroup members, and
// synthetic props. Called from the persistent scaffold path
// (Designer.fillInspectorScaffold). The layout-engine kind is now a first-class
// LayoutKind variant field surfaced by the composite inspector's field path, so
// it no longer appears here.
func customFieldsFor(reg *catalog.Registry, node, parent *models.NodeJSON, live, liveParent core.Widget, onChange func(), paletteTypes, clickFuncs []string) (fields []core.Widget) {
	return customFieldsForCtx(nil, nil, reg, node, parent, live, liveParent, onChange, paletteTypes, clickFuncs)
}

// customFieldsForCtx is customFieldsFor with the document and schema
// column resolver the tab header's Badge count row needs to offer record
// bindings (a nil doc renders the static row only). The designer wiring
// passes both; other callers keep the binding-free shape.
func customFieldsForCtx(doc *models.Document, columnsFor func(table string) []schemaColumn, reg *catalog.Registry, node, parent *models.NodeJSON, live, liveParent core.Widget, onChange func(), paletteTypes, clickFuncs []string) (fields []core.Widget) {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	if hdr := buildTabHeaderSectionCtx(doc, columnsFor, node, parent, liveParent, onChange); hdr != nil {
		fields = append(fields, hdr)
	}
	if hdr := buildStepHeaderSection(node, parent, liveParent, onChange); hdr != nil {
		fields = append(fields, hdr)
	}
	fields = append(fields, buildPrintSection(node, onChange))

	entry := reg.Get(node.Type)
	regKey := ""
	if entry != nil {
		regKey = entry.ConstructKey()
	}

	// Widget-specific schema fields render in the scaffold's Fields tree
	// (Inspector.FieldsSource), not here — this slot carries only the sections
	// the tree can't express (headers, member lists, synthetic props, and the
	// data/record sections the Designer appends in fillInspectorScaffold).
	_ = regKey
	fields = append(fields, renderSyntheticProps(node.Type, node, live, onChange, clickFuncs)...)
	return fields
}

// variantField returns the curated "Variant" enum field for a widget type, or
// ok=false when the type has none (Image, Spacer, …) — the signal to hide the
// scaffold's persistent Variant combo and to skip the assembler's Variant row.
func variantField(reg *catalog.Registry, nodeType string) (widgetschema.Field, bool) {
	entry := reg.Get(nodeType)
	if entry == nil {
		return widgetschema.Field{}, false
	}
	schema, ok := widgetschema.WidgetRegistry[entry.ConstructKey()]
	if !ok {
		return widgetschema.Field{}, false
	}
	for _, f := range filterByCuratedFields(schema.ConfigFields, entry) {
		if f.Name == "Variant" {
			return f, true
		}
	}
	return widgetschema.Field{}, false
}

// bindCommonChrome binds the persistent scaffold's common chrome to node: the
// type header (a Label vs the convert ComboBox), the ID field, and the Variant
// combo. It sets values and re-subscribes handlers; because these widgets
// persist across selections, the returned unsubscribe handles MUST be called
// before the next bind, or stale closures (each capturing the previous node)
// accumulate on the widgets' Publishers (core.Publisher never compacts) and all
// fire on the next edit.
func bindCommonChrome(root core.Widget, reg *catalog.Registry, node *models.NodeJSON, live core.Widget, onRename func(oldID, newID string) bool, onConvert func(id, newType string), onChange func()) (unsub []func()) {
	targets := widgets.ConvertTargets()
	convertible := onConvert != nil && slices.Contains(targets, node.Type)

	// Type header: a plain Label always naming the type, plus — for a
	// convertible container type — the convert ComboBox beside it. Both
	// stay visible so the selection keeps its title while offering the
	// conversion.
	if lbl, ok := core.FindByID(root, "ip-header").(*inputs.Label); ok {
		lbl.Text = sourcetrip.DisplayType(node.Type, node.Props)
		lbl.Typography = theme.UITextStyleTitle // the widget name reads as a heading
		lbl.SetVisible(true)
	}
	if cmb, ok := core.FindByID(root, "ip-header-convert").(*inputs.ComboBox); ok {
		cmb.SetVisible(convertible)
		if convertible {
			cmb.SetOptions(targets)
			cmb.Selected = slices.Index(targets, node.Type)
			id, typ := node.ID, node.Type
			unsub = append(unsub, cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
				if ev.Value != typ {
					onConvert(id, ev.Value)
				}
			}))
		}
	}

	// ID field — wires onRename (not onChange, to keep focus mid-rename).
	// The rename owner (Canvas.RenameNode via designer_wiring) performs the
	// mutation so it can reject a duplicate id. A rejected rename reverts
	// the field instead of leaving two widgets sharing one id, which would
	// emit a duplicate Go variable on the next save.
	if ti, ok := core.FindByID(root, "ip-id-input").(*inputs.TextInput); ok {
		ti.SetVisible(true)
		ti.SetText(node.ID)
		unsub = append(unsub, ti.SubscribeChanged(func(v string) {
			if v == "" || v == node.ID {
				return
			}
			oldID := node.ID
			if onRename != nil {
				if !onRename(oldID, v) {
					ti.SetText(oldID)
				}
				return
			}
			node.ID = v
		}))
	}

	// Variant combo — the unified picker over this widget's variants (theme
	// built-ins + this project's own), writing the selection to VariantName.
	// Hidden for types that have no variants (no dead control).
	if cmb, ok := core.FindByID(root, "ed_fld_Variant").(*inputs.ComboBox); ok {
		if infos := catalog.VariantsInfo(node.Type); len(infos) > 0 {
			// Widgets whose variants are catalog data (Button, Container) get the
			// unified name picker — built-ins + this project's own variants —
			// writing VariantName.
			cmb.SetVisible(true)
			unsub = append(unsub, bindVariantCombo(cmb, infos, node, onChange))
		} else if f, has := variantField(reg, node.Type); has {
			// Widgets whose variants are still a typed enum (TextInput, Chip,
			// RadioButton, ComboBox, …) keep the enum picker until converged.
			cmb.SetVisible(true)
			unsub = append(unsub, bindEnumCombo(cmb, f, node, live, onChange))
		} else {
			// No catalog variants — and the MainWidget root's layouts are
			// owned by the Inspector widget's own combo (refreshVariantCombo),
			// which runs after this bind through SetSelection. Hide here so
			// a stale prior selection never lingers.
			cmb.SetVisible(false)
		}
	}
	return unsub
}

// bindVariantCombo points the persistent scaffold combo at a widget's unified
// variant list (built-ins + project variants), storing the chosen name in
// Props["VariantName"] — the single selector both the inspector and the
// Variants tab use. Selecting a variant drives catalog.ApplyVariant on the live
// canvas via onChange → rebuild → sourcetrip.applyVariant. Retires the legacy
// Props["Variant"] enum key on change.
func bindVariantCombo(cmb *inputs.ComboBox, infos []catalog.VariantInfo, node *models.NodeJSON, onChange func()) func() {
	opts := make([]inputs.ComboOption, len(infos))
	for i, vi := range infos {
		label := vi.Name
		if !vi.BuiltIn {
			label += "  (custom)"
		}
		opts[i] = inputs.ComboOption{Value: vi.Name, Label: label}
	}
	cmb.SetOptionPairs(opts)
	setComboValue(cmb, currentVariantName(node, infos))
	return cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		node.Props["VariantName"] = ev.Value
		delete(node.Props, "Variant") // retire the legacy enum authoring key
		if onChange != nil {
			onChange()
		}
	})
}

// currentVariantName resolves the node's selected variant name for pre-selection:
// its VariantName, else a legacy Props["Variant"] enum const mapped to a variant
// name (e.g. "ButtonOutlined" → "Outlined"), else "".
func currentVariantName(node *models.NodeJSON, infos []catalog.VariantInfo) string {
	if n := readStringProp(node, "VariantName", ""); n != "" {
		return n
	}
	if enumConst := readStringProp(node, "Variant", ""); enumConst != "" {
		for _, vi := range infos {
			if enumConst == node.Type+vi.Name {
				return vi.Name
			}
		}
	}
	return ""
}

// bindEnumCombo points an existing ComboBox at an enum field: sets its options,
// pre-selects the current value, and wires the change handler, returning the
// unsubscribe handle. Used to bind the scaffold's persistent Variant combo in
// place rather than recreating it (cf. renderEnumRow, which builds a fresh one).
// Callers drain the handle before re-binding (see bindCommonChrome).
func bindEnumCombo(cmb *inputs.ComboBox, f widgetschema.Field, node *models.NodeJSON, live core.Widget, onChange func()) func() {
	names := make([]string, len(f.EnumOptions))
	for i, opt := range f.EnumOptions {
		names[i] = opt.Name
	}
	cmb.SetOptions(names)
	cmb.Selected = enumSelectedIndex(f, node, live)
	return cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		node.Props[f.Name] = ev.Value
		if onChange != nil {
			onChange()
		}
	})
}

// setVisibleByID toggles a widget's visibility by id within root, when present.
func setVisibleByID(root core.Widget, id string, v bool) {
	if w, ok := core.FindByID(root, id).(interface{ SetVisible(bool) }); ok {
		w.SetVisible(v)
	}
}

// filterByCuratedFields restricts the auto-generated schema fields to the
// ones the catalog entry's curated ConfigFields list names, preserving
// curated order. Tree-shape (Element != nil) fields always pass through —
// the curated list doesn't model slice-of-struct editors today, so this
// keeps any such editor reachable (shouldSkipInspectorField then drops
// the ones authored in-grid). When the entry is nil or its ConfigFields
// list is empty, returns fields unchanged so widgets that haven't
// declared curation keep their current behaviour.
func filterByCuratedFields(fields []widgetschema.Field, entry *catalog.Entry) []widgetschema.Field {
	if entry == nil || len(entry.ConfigFields) == 0 {
		return fields
	}
	byName := make(map[string]widgetschema.Field, len(fields))
	for _, f := range fields {
		byName[f.Name] = f
	}
	out := make([]widgetschema.Field, 0, len(entry.ConfigFields))
	seen := map[string]bool{}
	for _, fs := range entry.ConfigFields {
		if f, ok := byName[fs.Name]; ok {
			out = append(out, f)
			seen[fs.Name] = true
		}
	}
	for _, f := range fields {
		if f.Element != nil && !seen[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// shouldSkipInspectorField reports fields the registry exposes that the
// inspector should not render: opaque types (no editor), and a few that
// are covered by a dedicated section/editor instead (Splitter/Editor/
// ButtonGroup's enum-ctor-arg fields are still editable here — they're
// fine; Tree/Table/List's Columns is tree-shape and rendered normally).
func shouldSkipInspectorField(nodeType string, f widgetschema.Field) bool {
	// OverflowX / OverflowY are surfaced through the synthetic "Scroll" control
	// (None / Vertical / Horizontal / Both) that renderSyntheticProps adds for
	// Container — a friendlier view than two raw four-mode CSS-overflow enums.
	// The fields stay code-settable and round-trip exactly as before (Hidden and
	// always-on Scroll remain code-only overrides); they're just not shown as two
	// separate dropdowns. This must precede the enum early-return below.
	if f.Name == "OverflowX" || f.Name == "OverflowY" {
		return true
	}
	// Tree/Table/List columns are authored entirely in-grid — drag to
	// resize, double-click to rename, the "+" header slot to add, and the
	// per-column "⋮" menu for align / cell type / filter / delete. The
	// inspector's per-column editor only duplicated those.
	if f.Name == "Columns" {
		switch nodeType {
		case "Tree", "Table", "List":
			return true
		}
	}
	// Splitter's Ratio is surfaced as a split-position slider in the synthetic
	// Splitter section (buildSplitterControls) — a raw 0..1 float field reads as
	// a mystery knob, where the slider says "drag to size the panes."
	if nodeType == "Splitter" && f.Name == "Ratio" {
		return true
	}
	if f.Element != nil || len(f.EnumOptions) > 0 {
		return false
	}
	switch f.GoType {
	case "string", "bool", "int", "float64", "*color.RGBA", "[]string", "theme.ColorValue", "theme.DimValue", "theme.SpaceValue":
		return false
	}
	return true // opaque (interfaces, child-widget refs, style tables, maps, …)
}

// isStyleFieldType reports whether a widgetschema field is a widget STYLE slot —
// a theme.ColorValue / theme.DimValue field in the unified styling model. Such
// fields are opt-in to the inspector: surfaced only when the node's variant
// lists them in InspectorFields (see the field-visibility loop and the Variants
// editor's Style table).
func isStyleFieldType(goType string) bool {
	return goType == "theme.ColorValue" || goType == "theme.DimValue" || goType == "theme.SpaceValue"
}

// contentFilterActive reports whether a variant's inspector allow-set restricts
// CONTENT fields — true only when it names at least one non-style field (the
// classic "Tree Table hides most fields" case). A variant that lists only STYLE
// fields (the opt-in path) leaves content fields fully shown.
func contentFilterActive(fields []widgetschema.Field, variantAllow map[string]bool) bool {
	for _, f := range fields {
		if variantAllow[f.Name] && !isStyleFieldType(f.GoType) {
			return true
		}
	}
	return false
}

// fieldVisibleInInspector decides whether field f is surfaced for a node whose
// variant allow-set is variantAllow (nil when the variant declares none).
// Style fields are opt-in — shown only when explicitly listed; content fields
// follow the allow-list only when content filtering is active (else all shown).
func fieldVisibleInInspector(f widgetschema.Field, variantAllow map[string]bool, contentFiltered bool) bool {
	if isStyleFieldType(f.GoType) {
		return variantAllow[f.Name]
	}
	return !contentFiltered || variantAllow[f.Name]
}

// renderSyntheticProps returns editors for the per-widget properties that
// have no exported struct field — mirroring sourcetrip's special-prop
// hooks so an edit here round-trips through Construct/Emit.
func renderSyntheticProps(typ string, node *models.NodeJSON, live core.Widget, onChange func(), clickFuncs []string) []core.Widget {
	var out []core.Widget
	switch typ {
	case "Button":
		out = append(out, buildClickFuncEditor(node, onChange, clickFuncs))
	case "StackedWidget":
		n := labelledNumberField("ed_fld_active", inspectorIntDigits, "Active")
		n.Decimals = 0
		n.Step = 1
		n.SetValue(readNumberProp(node, "active", 0))
		n.SubscribeChanged(func(v float64) {
			node.Props["active"] = int(v)
			if onChange != nil {
				onChange()
			}
		})
		out = append(out, n)
	case "FileExplorer":
		ti := labelledTextInput("ed_fld_root", "Root")
		rootStr, _ := node.Props["root"].(string)
		ti.SetText(rootStr)
		ti.SubscribeChanged(func(v string) {
			if v == "" {
				delete(node.Props, "root")
			} else {
				node.Props["root"] = v
			}
			if onChange != nil {
				onChange()
			}
		})
		out = append(out, ti)
	case "Editor", "GoEditor":
		out = append(out, buildEditorContentEditor(node, live, onChange))
	case "Container":
		out = append(out, buildScrollControl(node, live, onChange))
	case "Splitter":
		out = append(out, buildSplitterControls(node, live, onChange)...)
	}
	return out
}

// buildEditorContentEditor renders the Editor's document-content editor:
// a multiline Content field bound to node.Props["Source"]. Source is a
// method-derived document (not a generated-schema struct field), so it
// needs this synthetic editor the way FileExplorer's root does —
// mirroring sourcetrip's SetSource special-prop hooks so an edit here
// round-trips through Construct/Emit. The live widget updates in place
// via SetSource (no rebuild), so the field keeps focus while typing.
func buildEditorContentEditor(node *models.NodeJSON, live core.Widget, onChange func()) core.Widget {
	ti := labelledTextInput("ed_fld_Source", "Content")
	ti.Multiline = true
	ti.MinRows = 4
	if s, _ := node.Props["Source"].(string); s != "" {
		ti.SetText(s)
	} else if es, ok := live.(interface{ Source() string }); ok && es != nil {
		ti.SetText(es.Source())
	}
	ti.SubscribeChanged(func(v string) {
		if v == "" {
			delete(node.Props, "Source")
		} else {
			node.Props["Source"] = v
		}
		if es, ok := live.(interface{ SetSource(string) }); ok && es != nil {
			es.SetSource(v)
		}
		if onChange != nil {
			onChange()
		}
	})
	return ti
}

// buildSplitterControls renders the Splitter's pane-sizing controls. When both
// panes are flexible it shows a split-position slider (the fraction given to
// the first pane — left for a vertical split, top for a horizontal one) with a
// live percentage readout. When a pane is pinned to a Fixed size, that fixed
// extent drives the split, so the slider would be inert — it's replaced with a
// note pointing at the pane's own Fixed-size control. The handle thickness is
// always shown. Ratio and HandleMult live in the widgetschema and round-trip
// through Emit; the fixed extent rides on the pane's own size hints.
func buildSplitterControls(node *models.NodeJSON, live core.Widget, onChange func()) []core.Widget {
	ratio, handle := 0.5, 1.5
	fixedPane := false
	if sp, ok := live.(*inputs.Splitter); ok && sp != nil {
		// Seed from the splitter's effective split so an auto (content-driven)
		// or fixed-pane splitter shows its real division, not a stale 0.
		ratio, handle = sp.CurrentRatio(), sp.HandleMult
		fixedPane = sp.HasFixedPane()
	}
	ratio = readNumberProp(node, "Ratio", ratio)
	handle = readNumberProp(node, "HandleMult", handle)

	var out []core.Widget
	if fixedPane {
		note := inputs.NewLabel("ed_splitter_fixed_note",
			"A pane is set to a Fixed size, which drives the split. Drag the handle to resize it, or clear that pane's Fixed width to split by ratio.")
		note.Wrap = true
		out = append(out, note)
	} else {
		readout := inputs.NewLabel("ed_splitter_ratio_lbl", splitterSplitLabel(ratio))
		slider := inputs.NewSlider("ed_splitter_ratio")
		slider.Min, slider.Max, slider.Step = 0, 1, 0.05
		slider.SetStretch(1, 0)
		slider.SetValue(ratio)
		slider.SubscribeChanged(func(v float64) {
			node.Props["Ratio"] = v
			readout.SetText(splitterSplitLabel(v))
			if onChange != nil {
				onChange()
			}
		})
		out = append(out, readout, slider)
	}

	handleField := labelledNumberField("ed_splitter_handle", inspectorFloatDigits, "Handle size (x grid)")
	handleField.Decimals = 2
	handleField.Step = 0.25
	handleField.SetValue(handle)
	handleField.SubscribeChanged(func(v float64) {
		node.Props["HandleMult"] = v
		if onChange != nil {
			onChange()
		}
	})

	return append(out, handleField)
}

// splitterSplitLabel formats a split ratio as the two panes' percentages, so
// the slider reads as a concrete size allocation ("First 60% · Second 40%").
func splitterSplitLabel(ratio float64) string {
	first := int(ratio*100 + 0.5)
	if first < 0 {
		first = 0
	}
	if first > 100 {
		first = 100
	}
	return fmt.Sprintf("First %d%%  ·  Second %d%%", first, 100-first)
}

// scrollOptions are the Container "Scroll" control's choices, in order. The
// index is the source of truth (None=0 … Both=3); see buildScrollControl.
var scrollOptions = []string{"None", "Vertical", "Horizontal", "Both"}

const (
	scrollNone = iota
	scrollVertical
	scrollHorizontal
	scrollBoth
)

// buildScrollControl renders the Container's single "Scroll" inspector control,
// a friendly view over the OverflowX / OverflowY fields. It reads what the box
// actually does here — the live widget's effective modes, which fold an
// author-fixed axis with no explicit choice into a derived scroll — so a fixed
// container the author never touched still reads as scrolling. Picking an axis
// sets it to OverflowAuto (a scrollbar appears only when content overflows);
// choosing None on an axis clears the prop back to the unset default (Visible),
// except on a fixed axis, where it writes OverflowHidden so the box clips
// without a bar. The raw four-mode Overflow enums stay out of the inspector.
//
// It reads/writes the same OverflowX / OverflowY props the schema round-trips,
// so there's no second representation to keep in sync: a container authored as
// `c.OverflowY = inputs.OverflowAuto` shows as "Vertical" and saves back
// identically. An axis left at Hidden/Scroll by code reads as it actually is
// (Auto or Scroll both count) and is only normalised if the user touches it.
func buildScrollControl(node *models.NodeJSON, live core.Widget, onChange func()) core.Widget {
	cmb := labelledComboBox("ed_fld_Scroll", scrollOptions, "Scroll")
	cmb.Selected = scrollChoiceFor(node, live)
	cmb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		applyScrollChoice(node, ev.Index)
		if onChange != nil {
			onChange()
		}
	})
	return cmb
}

// scrollChoiceFor maps a container to a scroll* index. It reads the live
// widget's effective modes when it has one — so a fixed axis with no explicit
// choice (which derives a scroll) reads as scrolling, matching what the box
// actually does here — and falls back to the round-tripped props otherwise.
// On an axis, OverflowAuto and the always-on OverflowScroll both count as
// "scrolling"; OverflowHidden (clip without a bar) and OverflowVisible do not.
func scrollChoiceFor(node *models.NodeJSON, live core.Widget) int {
	scrollsX, scrollsY := false, false
	if c, ok := live.(*inputs.Container); ok && c != nil {
		scrollsX = c.EffectiveOverflowX() == inputs.OverflowAuto || c.EffectiveOverflowX() == inputs.OverflowScroll
		scrollsY = c.EffectiveOverflowY() == inputs.OverflowAuto || c.EffectiveOverflowY() == inputs.OverflowScroll
	} else {
		propScrolls := func(key string) bool {
			v, _ := node.Props[key].(string)
			return v == "OverflowAuto" || v == "OverflowScroll"
		}
		scrollsX, scrollsY = propScrolls("OverflowX"), propScrolls("OverflowY")
	}
	switch {
	case scrollsX && scrollsY:
		return scrollBoth
	case scrollsY:
		return scrollVertical
	case scrollsX:
		return scrollHorizontal
	}
	return scrollNone
}

// applyScrollChoice writes the OverflowX / OverflowY props for a scroll* index:
// OverflowAuto on each scrolling axis. On a non-scrolling axis it clears the
// prop (back to the unset default, which resolves Visible) — except on an
// author-fixed axis, where the unset default would *scroll*, so it writes
// OverflowHidden to pin the box to clip without a bar instead. Normalising a
// touched axis to Auto/Hidden intentionally overwrites any prior code override.
func applyScrollChoice(node *models.NodeJSON, choice int) {
	if node.Props == nil {
		node.Props = map[string]any{}
	}
	fixedX, fixedY := axisFixedInHints(node, "fixedW"), axisFixedInHints(node, "fixedH")
	setAxis := func(key string, on, fixed bool) {
		switch {
		case on:
			node.Props[key] = "OverflowAuto"
		case fixed:
			node.Props[key] = "OverflowHidden" // a fixed box that must not scroll clips
		default:
			delete(node.Props, key) // unset — the default resolves Visible here
		}
	}
	switch choice {
	case scrollVertical:
		setAxis("OverflowX", false, fixedX)
		setAxis("OverflowY", true, false)
	case scrollHorizontal:
		setAxis("OverflowX", true, false)
		setAxis("OverflowY", false, fixedY)
	case scrollBoth:
		setAxis("OverflowX", true, false)
		setAxis("OverflowY", true, false)
	default: // scrollNone
		setAxis("OverflowX", false, fixedX)
		setAxis("OverflowY", false, fixedY)
	}
}

// axisFixedInHints reports whether the node's size hints pin an axis to a
// positive fixed size — the same "fixedW"/"fixedH" keys sourcetrip's
// emitHintsProps round-trips as SetFixedSize.
func axisFixedInHints(node *models.NodeJSON, key string) bool {
	hm, _ := node.Props[hintsKey].(map[string]interface{})
	if hm == nil {
		return false
	}
	switch v := hm[key].(type) {
	case int:
		return v > 0
	case int64:
		return v > 0
	case float64:
		return v > 0
	}
	return false
}

// buildClickFuncEditor renders the Button OnClick editor: an
// Autocomplete over the project's same-package func() names, plus a
// self-rebuilding list of the functions already chosen — each with an
// "✕" to drop it. Selecting a name appends it to node.Props["onClick"]
// (a []string); sourcetrip emits one btn.SubscribeClicked(name) line per
// entry. The list rebuilds in place on add/delete so the inspector stays
// in sync without a full rebuild (which would interrupt text inputs
// elsewhere); the rest of the panel doesn't need to know about it. With
// no project loaded (clickFuncs empty) the Autocomplete still works as a
// free-text field — useful for tests and for naming a function you're
// about to write.
func buildClickFuncEditor(node *models.NodeJSON, onChange func(), clickFuncs []string) core.Widget {
	box := plainBox("ip_onclick")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))

	get := func() []interface{} {
		return nodeops.AsInterfaceSlice(node.Props["onClick"])
	}
	set := func(v []interface{}) {
		if len(v) == 0 {
			delete(node.Props, "onClick")
		} else {
			node.Props["onClick"] = v
		}
		if onChange != nil {
			onChange()
		}
	}

	var rebuild func()
	rebuild = func() {
		box.ClearChildren()
		box.AddChild(sectionHeader("ip_onclick_hdr", "On click"))

		ac := inputs.NewComboBox("ed_fld_onClick", clickFuncs)
		ac.SetComboVariant(inputs.ComboFreeSolo)
		ac.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			name := strings.TrimSpace(ev.Value)
			if name == "" {
				return
			}
			cur := get()
			for _, v := range cur {
				if s, _ := v.(string); s == name {
					return // already chosen
				}
			}
			set(append(append([]interface{}{}, cur...), name))
			rebuild()
		})
		box.AddChild(ac)

		for i, v := range get() {
			idx := i
			name, _ := v.(string)
			row := plainBox(fmt.Sprintf("ip_onclick_row_%d", idx))
			row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
			lbl := inputs.NewLabel(fmt.Sprintf("ip_onclick_v_%d", idx), name)
			lbl.SetStretch(1, 0)
			row.AddChild(lbl)
			del := inspectorDeleteButton(fmt.Sprintf("ip_onclick_del_%d", idx), func() {
				cur := get()
				if idx < 0 || idx >= len(cur) {
					return
				}
				set(append(append([]interface{}{}, cur[:idx]...), cur[idx+1:]...))
				rebuild()
			})
			row.AddChild(del)
			box.AddChild(row)
		}
	}
	rebuild()
	return box
}

// buildTabHeaderSection returns a "Tab header" editor when node is a tab
// of a TabView/SidebarTabs parent: the tab's label text (parent.Props
// ["tabLabels"][idx]) and its leading icon (parent.Props["tabIcons"]
// [idx], a semantic icon name). Edits update the parent's prop (so saves
// persist) and call SetTabLabel / SetTabIconByName on the live parent
// (so the canvas updates in place, no rebuild). Returns nil when node
// isn't a tab. Per-keystroke onChange on the label is intentional (it
// matches the rest of the inspector's text editors) — it records undo
// bookkeeping; the editor isn't itself rebuilt, so focus is kept.
func buildTabHeaderSection(node, parent *models.NodeJSON, liveParent core.Widget, onChange func()) core.Widget {
	return buildTabHeaderSectionCtx(nil, nil, node, parent, liveParent, onChange)
}

// buildTabHeaderSectionCtx is buildTabHeaderSection with the document and
// schema resolver the Badge count row needs to bind inside a record scope
// (a nil doc renders the static badge row only).
func buildTabHeaderSectionCtx(doc *models.Document, columnsFor func(table string) []schemaColumn, node, parent *models.NodeJSON, liveParent core.Widget, onChange func()) core.Widget {
	if parent == nil || node == nil {
		return nil
	}
	if parent.Type != "TabView" {
		return nil
	}
	childIdx := -1
	for i := range parent.Children {
		if parent.Children[i].ID == node.ID {
			childIdx = i
			break
		}
	}
	if childIdx < 0 {
		return nil
	}
	// parent.Children is dense (destinations + action menu hosts) while the
	// rail is sparse (spacers own a slot but no child). tabLabels / tabIcons
	// and SetTabLabel / SetTabIconByName are all rail-indexed, so a raw child
	// position would edit the wrong entry (the trailing menu action, or a
	// spacer) once the rail carries a spacer/action. Convert to the rail index.
	idx := railIndexForChild(nodeops.GetTabKinds(parent), childIdx)
	tc, _ := liveParent.(nodeops.TabContainer)

	box := plainBox("ip-tabhdr")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	box.AddChild(sectionHeader("ip-tabhdr-hdr", "Tab header"))

	// Label.
	labels := tabLabelStrings(parent)
	ti := labelledTextInput("ed_tabhdr_label", "Label")
	if idx < len(labels) {
		ti.SetText(labels[idx])
	}
	ti.SubscribeChanged(func(v string) {
		cur := tabLabelStrings(parent)
		for len(cur) <= idx {
			cur = append(cur, "")
		}
		cur[idx] = v
		parent.Props["tabLabels"] = toIfaceStrings(cur)
		if tc != nil {
			tc.SetTabLabel(idx, v)
		}
		if onChange != nil {
			onChange()
		}
	})
	box.AddChild(ti)

	// Icon.
	box.AddChild(buildTabIconRow(parent, idx, tc, onChange))

	// Badge count (tab rail entries only — a spacer or action has no
	// badge, so no row).
	if tabKindAt(parent, idx) == nodeops.TabKindTab {
		box.AddChild(buildTabBadgeRowCtx(doc, columnsFor, parent, idx, tc, onChange))
	}
	return box
}

// buildStepHeaderSection returns a "Step" editor when node is a step of a
// Stepper parent: the step's label. Unlike a tab (whose label lives in the
// parent's tabLabels array), a step's label rides on its OWN child node
// (node.Props["stepLabel"]), so the editor writes the child's prop directly and
// calls SetStepLabel on the live parent for an in-place canvas update. Returns
// nil when node isn't a Stepper child.
func buildStepHeaderSection(node, parent *models.NodeJSON, liveParent core.Widget, onChange func()) core.Widget {
	if parent == nil || node == nil {
		return nil
	}
	if parent.Type != "Stepper" {
		return nil
	}
	childIdx := -1
	for i := range parent.Children {
		if parent.Children[i].ID == node.ID {
			childIdx = i
			break
		}
	}
	if childIdx < 0 {
		return nil
	}
	sc, _ := liveParent.(nodeops.StepContainer)

	box := plainBox("ip-stephdr")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	box.AddChild(sectionHeader("ip-stephdr-hdr", "Step"))

	ti := labelledTextInput("ed_stephdr_label", "Label")
	if s, ok := node.Props["stepLabel"].(string); ok {
		ti.SetText(s)
	}
	ti.SubscribeChanged(func(v string) {
		if node.Props == nil {
			node.Props = map[string]interface{}{}
		}
		node.Props["stepLabel"] = v
		if sc != nil {
			sc.SetStepLabel(childIdx, v)
		}
		if onChange != nil {
			onChange()
		}
	})
	box.AddChild(ti)
	return box
}

// buildTabIconRow renders the tab-icon picker for tab idx of a
// TabView/SidebarTabs parent: an autocomplete over "(none)" + every
// available icon name. Selecting writes the name into
// parent.Props["tabIcons"][idx] (sized to fit, gaps as "") and calls
// SetTabIconByName on the live host; "(none)" clears it.
func buildTabIconRow(parent *models.NodeJSON, idx int, tc nodeops.TabContainer, onChange func()) core.Widget {
	const iconNone = "(none)"
	options := append([]string{iconNone}, allIconNames()...)

	tabIcons := tabIconStrings(parent)
	current := ""
	if idx < len(tabIcons) {
		current = tabIcons[idx]
	}
	ac := labelledAutocomplete("ed_tabhdr_icon", options, "Icon")
	ac.SetValue(current)
	ac.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		name := ev.Value
		if name == iconNone || name == iconDivider {
			name = ""
		}
		cur := tabIconStrings(parent)
		for len(cur) <= idx {
			cur = append(cur, "")
		}
		cur[idx] = name
		// Drop a trailing run of empties so the prop stays tidy.
		for len(cur) > 0 && cur[len(cur)-1] == "" {
			cur = cur[:len(cur)-1]
		}
		if len(cur) == 0 {
			delete(parent.Props, "tabIcons")
		} else {
			parent.Props["tabIcons"] = toIfaceStrings(cur)
		}
		if tc != nil {
			tc.SetTabIconByName(idx, name)
		}
		if onChange != nil {
			onChange()
		}
	})

	return ac
}

// tabKindAt returns rail entry idx's kind, defaulting to tab past the
// recorded kinds (the trailing-default-tab rule the rail helpers share).
func tabKindAt(parent *models.NodeJSON, idx int) string {
	if kinds := nodeops.GetTabKinds(parent); idx >= 0 && idx < len(kinds) {
		return kinds[idx]
	}
	return nodeops.TabKindTab
}

// setTabBadgeCount writes parent's tabBadges[idx] = n (negative clamps to
// 0), trimmed/deleted by nodeops.SetTabBadges.
func setTabBadgeCount(parent *models.NodeJSON, idx, n int) {
	if n < 0 {
		n = 0
	}
	badges := nodeops.GetTabBadges(parent)
	for len(badges) <= idx {
		badges = append(badges, 0)
	}
	badges[idx] = n
	nodeops.SetTabBadges(parent, badges)
}

// buildTabBadgeRowCtx renders the "Badge count" row for tab rail idx: a
// number editor (blank or 0 shows blank and means no badge) writing
// parent.Props["tabBadges"][idx] and calling SetTabBadgeCount on the live
// TabView. When the TabView sits inside a record scope (doc given) the row
// is the number bind cell — the static editor beside a column picker of
// int columns and int ƒ functions — and picking binds the slot's
// TabBadgeCount binding.
func buildTabBadgeRowCtx(doc *models.Document, columnsFor func(table string) []schemaColumn, parent *models.NodeJSON, idx int, tc nodeops.TabContainer, onChange func()) core.Widget {
	writeStatic := func(n int) {
		setTabBadgeCount(parent, idx, n)
		if tc != nil {
			tc.SetTabBadgeCount(idx, n)
		}
		if onChange != nil {
			onChange()
		}
	}
	if doc != nil {
		if scope := enclosingRecordScope(doc, parent.ID); scope != nil {
			var cols []schemaColumn
			if columnsFor != nil {
				cols = columnsFor(scope.QueryField())
			}
			options, _ := propertyBindOptionsFor("int", cols, columnsFor)
			if len(options) > 0 {
				col, fn, bound := tabBadgeBindingFor(scope, parent.ID, idx)
				display := col
				if fn != nil {
					display = funcCallLabel(*fn)
				}
				opts := append([]string{}, options...)
				if bound && display != "" && !slices.Contains(opts, display) {
					opts = append(opts, display)
				}
				box := plainBox("ed_tabhdr_badge")
				box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
				box.AddChild(inputs.NewLabel("ed_tabhdr_badge-label", "Badge count"))
				cell := cards.NewInspectorBindIntCell("ed_tabhdr_badge-cell")
				staticText := ""
				if n := nodeops.TabBadgeAt(parent, idx); n != 0 {
					staticText = strconv.Itoa(n)
				}
				cell.SetStaticText(staticText)
				cell.SubscribeStatic(func(text string) {
					text = strings.TrimSpace(text)
					if text == "" {
						writeStatic(0)
						return
					}
					if n, err := strconv.Atoi(text); err == nil {
						writeStatic(n)
					}
				})
				cell.SetOptions(opts)
				if bound {
					cell.SetPickValue(display)
				}
				cell.SubscribePick(func(value string) {
					if commitTabBadgeValue(doc, scope, parent.ID, idx, value, cols, columnsFor) && onChange != nil {
						onChange()
					}
				})
				box.AddChild(cell.Inner())
				return box
			}
		}
	}
	ti := labelledTextInput("ed_tabhdr_badge", "Badge count")
	ti.Align = inputs.TextAlignRight
	if n := nodeops.TabBadgeAt(parent, idx); n != 0 {
		ti.SetText(strconv.Itoa(n))
	}
	ti.SubscribeChanged(func(v string) {
		text := strings.TrimSpace(v)
		if text == "" {
			writeStatic(0)
			return
		}
		if n, err := strconv.Atoi(text); err == nil {
			writeStatic(n)
		}
	})
	return ti
}

// tabIconStrings returns the parent's tabIcons prop as []string,
// tolerating the []interface{} shape a goread round-trip produces.
func tabIconStrings(parent *models.NodeJSON) []string {
	switch v := parent.Props["tabIcons"].(type) {
	case []string:
		return append([]string(nil), v...)
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// tabLabelStrings returns the parent's tabLabels prop as []string,
// tolerating the []interface{} shape a goread round-trip produces.
func tabLabelStrings(parent *models.NodeJSON) []string {
	switch v := parent.Props["tabLabels"].(type) {
	case []string:
		return append([]string(nil), v...)
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// toIfaceStrings converts a []string to []interface{} so it round-trips
// through the prop map the same way loaded data does.
func toIfaceStrings(in []string) []interface{} {
	out := make([]interface{}, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// buildIconPicker renders an Autocomplete over every available icon name
// plus a sentinel "(none)" entry. Selecting an entry writes the snake_case
// name into node.Props[key]; selecting "(none)" clears it. This is the editor
// for a catalog.FieldIcon field (Label.IconName, Button.EndIcon, Chip.Icon, …)
// — an icon name is an ordinary field, not a special section.
func buildIconPicker(key, label string, node *models.NodeJSON, onChange func()) core.Widget {
	const iconNone = "(none)"
	options := append([]string{iconNone}, allIconNames()...)

	current := readString(node.Props, key, "")
	ac := labelledAutocomplete("ed_fld_"+key, options, label)
	ac.SetValue(current)
	ac.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		if ev.Value == iconNone || ev.Value == iconDivider || ev.Value == "" {
			delete(node.Props, key)
		} else {
			node.Props[key] = ev.Value
		}
		if onChange != nil {
			onChange()
		}
	})

	return ac
}

// semanticIconEntries is the ordered list of glimmer theme icon constants
// shown in the theme icon override panel. Display label is the title-cased
// version of the snake_case name.
var semanticIconEntries = []struct{ name, label string }{
	{"add", "Add"},
	{"arrow_back", "Arrow Back"},
	{"arrow_downward", "Arrow Down"},
	{"arrow_forward", "Arrow Forward"},
	{"arrow_upward", "Arrow Up"},
	{"check", "Check"},
	{"check_circle", "Check Circle"},
	{"close", "Close"},
	{"code", "Code"},
	{"content_copy", "Copy"},
	{"delete", "Delete"},
	{"description", "File"},
	{"download", "Download"},
	{"edit", "Edit"},
	{"error", "Error"},
	{"folder", "Folder"},
	{"folder_open", "Folder Open"},
	{"help", "Help"},
	{"history", "History"},
	{"home", "Home"},
	{"info", "Info"},
	{"key", "Key"},
	{"link", "Link"},
	{"lock", "Lock"},
	{"lock_open", "Lock Open"},
	{"menu", "Menu"},
	{"more_vert", "More"},
	{"notifications", "Notifications"},
	{"person", "Person"},
	{"redo", "Redo"},
	{"refresh", "Refresh"},
	{"remove", "Remove"},
	{"save", "Save"},
	{"search", "Search"},
	{"security", "Security"},
	{"settings", "Settings"},
	{"share", "Share"},
	{"sort", "Sort"},
	{"star", "Star"},
	{"sync", "Sync"},
	{"terminal", "Terminal"},
	{"undo", "Undo"},
	{"upload", "Upload"},
	{"visibility", "Visibility"},
	{"warning", "Warning"},
	{"zoom_in", "Zoom In"},
	{"zoom_out", "Zoom Out"},
}

// sectionHeader renders an inspector section title in the Material 3
// "title-small" treatment: muted text color, top spacing for separation,
// no decorative dashes.
// sectionHeader renders a group title (Size, Style, …). It's deliberately
// distinct from a field's floating label: bold overline-style caps in the
// Primary tone with a top gap, so sections read as headings rather than as
// another property row.
func sectionHeader(id, text string) core.Widget {
	tok := theme.Active().Tokens
	lbl := inputs.NewLabel(id, text)
	lbl.Typography = theme.UITextStyleOverline // small, uppercase, letter-spaced
	fg := tok.Primary
	lbl.SetStyle(&render.Style{
		TextColor: &fg,
		Padding:   render.Box{Top: tok.Space(2), Bottom: tok.Space(1)},
	})
	return lbl
}

// --- Size (hints) section --------------------------------------------------

// applyHintsProps copies node.Props["hints"] into the widget's SizeHints in
// place for the live preview — present keys override; absent keys leave the
// widget's own intrinsic hints untouched. The model is a fixed size (Min ==
// Max on an axis) plus a stretch weight; intrinsic min/preferred belong to the
// widget, not the designer.
func applyHintsProps(w core.Widget, props map[string]interface{}) {
	if w == nil || props == nil {
		return
	}
	hm, _ := props[hintsKey].(map[string]interface{})
	if len(hm) == 0 {
		return
	}
	base := w.Base()
	if base == nil {
		return
	}
	if n, ok := readStyleInt(hm, "fixedW"); ok && n > 0 {
		base.Hints.Min.W, base.Hints.Max.W = n, n
	}
	if n, ok := readStyleInt(hm, "fixedH"); ok && n > 0 {
		base.Hints.Min.H, base.Hints.Max.H = n, n
	}
	if n, ok := readStyleInt(hm, "stretchH"); ok {
		base.Hints.StretchH = n
	}
	if n, ok := readStyleInt(hm, "stretchV"); ok {
		base.Hints.StretchV = n
	}
}

// --- Style section ---------------------------------------------------------

// effectiveStyleColor returns the colour the live widget actually paints for a
// style key ("background" / "textColor") — its theme-resolved value, used to
// seed an inspector swatch so it matches what's on screen rather than a blank
// transparent-black default. (false when there's no live widget or the widget
// paints no colour for that key.)
func effectiveStyleColor(live core.Widget, key string) (color.RGBA, bool) {
	if live == nil {
		return color.RGBA{}, false
	}
	st := live.Base().EffectiveStyle()
	if st == nil {
		return color.RGBA{}, false
	}
	var p *color.RGBA
	switch key {
	case "background":
		p = st.BackgroundColor
	case "textColor":
		p = st.TextColor
	}
	if p == nil {
		return color.RGBA{}, false
	}
	return *p, true
}

// widgetRendersText reports whether the widget type draws user-visible text —
// the signal is a "Text" field in its widgetschema (Label, Link, Button, Chip,
// FAB, Button, ToolTip and anything embedding them). Layout/container
// widgets, Avatar, PageIndicator, etc. have no Text field and so no Text Color
// control.
func widgetRendersText(reg *catalog.Registry, nodeType string) bool {
	if reg == nil {
		return false
	}
	entry := reg.Get(nodeType)
	if entry == nil {
		return false
	}
	schema, ok := widgetschema.WidgetRegistry[entry.ConstructKey()]
	if !ok {
		return false
	}
	for _, f := range schema.ConfigFields {
		if f.Name == "Text" {
			return true
		}
	}
	return false
}

// buildBackgroundBlock renders the Background control as the inline
// BackgroundSelector: a tabbed Color / Gradient / Image chooser. The chosen
// fill round-trips through the style sub-map — a solid writes "background", a
// gradient writes "gradStart"/"gradEnd"/"gradDir", and an image writes a
// project-relative "bgImage" path plus a "bgFit" name. The three are mutually
// exclusive; writeFillToStyleMap clears the others on every change.
func buildBackgroundBlock(sm map[string]interface{}, live core.Widget, onChange func()) core.Widget {
	sel := cards.NewBackgroundSelector()
	// Seed: a token-bound solid background must seed the Color tab AS a token
	// (render.Fill can't carry one) so the binding survives the round trip.
	// Literal solids, gradients, and images seed from the reconstructed Fill.
	b := fillFromStyleMap(sm, live)
	if v, ok := sm["background"].(string); ok && theme.IsColorRef(v) && isSolidFill(b) {
		if cv, ok := theme.ParseColorValue(v); ok {
			sel.SetColorValue(cv)
		} else {
			sel.SetFill(b)
		}
	} else {
		sel.SetFill(b)
	}
	sel.SubscribeChanged(func(f render.Fill) {
		// A solid persists the Color tab's ColorValue (which may be a theme token,
		// so it keeps following the theme); gradient/image persist as literals.
		if isSolidFill(f) {
			writeSolidColorValue(sm, sel.ColorValue())
		} else {
			writeFillToStyleMap(sm, f)
		}
		if onChange != nil {
			onChange()
		}
	})
	return sel
}

// isSolidFill reports whether f is a plain color rather than a gradient or image.
func isSolidFill(f render.Fill) bool {
	return !f.IsGradient() && !f.IsImage() && f.ImagePath == ""
}

// writeSolidColorValue persists a solid background as its canonical ColorValue
// string — a token ref when the user picked a theme color (so it keeps following
// the theme), else "#RRGGBBAA". It clears the other background representations so
// only the solid persists, mirroring writeFillToStyleMap.
func writeSolidColorValue(sm map[string]interface{}, cv theme.ColorValue) {
	for _, k := range []string{"background", "gradStart", "gradEnd", "gradDir", "bgImage", "bgFit"} {
		delete(sm, k)
	}
	sm["background"] = cv.String()
}

// fillFromStyleMap reconstructs the render.Fill a style sub-map encodes, in the
// precedence the selector uses (image, then gradient, then solid). A solid with
// no stored value falls back to what the widget currently paints so the swatch
// matches the canvas.
func fillFromStyleMap(sm map[string]interface{}, live core.Widget) render.Fill {
	if path, ok := sm["bgImage"].(string); ok && path != "" {
		fitName, _ := sm["bgFit"].(string)
		return render.Fill{ImagePath: path, ImageFit: sourcetrip.BgFitFromName(fitName)}
	}
	if _, ok := sm["gradStart"]; ok {
		g := gradientFromStyleMap(sm)
		return render.Fill{Gradient: &g}
	}
	if v, ok := sm["background"].(string); ok && v != "" {
		if c, ok := parseHexColor(v); ok {
			return render.Fill{Color: c}
		}
	}
	if c, ok := effectiveStyleColor(live, "background"); ok {
		return render.Fill{Color: c}
	}
	return render.Fill{}
}

// writeFillToStyleMap writes a chosen fill back into the style sub-map, clearing
// every other background representation so only the active kind persists.
func writeFillToStyleMap(sm map[string]interface{}, f render.Fill) {
	for _, k := range []string{"background", "gradStart", "gradEnd", "gradDir", "bgImage", "bgFit"} {
		delete(sm, k)
	}
	switch {
	case f.ImagePath != "":
		sm["bgImage"] = f.ImagePath
		sm["bgFit"] = sourcetrip.BgFitName(f.ImageFit)
	case f.IsGradient():
		sm["gradStart"] = formatHexColor(f.Gradient.Start)
		sm["gradEnd"] = formatHexColor(f.Gradient.End)
		sm["gradDir"] = f.Gradient.Direction
	default:
		sm["background"] = formatHexColor(f.Color)
	}
}

// gradientFromStyleMap reads the gradStart/gradEnd/gradDir keys into a
// render.Gradient, defaulting missing colours to the theme Primary.
func gradientFromStyleMap(sm map[string]interface{}) render.Gradient {
	col := func(key string) color.RGBA {
		if s, ok := sm[key].(string); ok {
			if c, ok := parseHexColor(s); ok {
				return c
			}
		}
		return theme.Active().Tokens.Primary
	}
	dir, _ := sm["gradDir"].(string)
	if dir == "" {
		dir = "vertical"
	}
	return render.Gradient{Start: col("gradStart"), End: col("gradEnd"), Direction: dir}
}

// getStyleMap returns the live style sub-map under node.Props, creating it
// (and the parent Props map) on demand so editors can write into it.
func getStyleMap(node *models.NodeJSON) map[string]interface{} {
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	sm, _ := node.Props[styleKey].(map[string]interface{})
	if sm == nil {
		sm = map[string]interface{}{}
		node.Props[styleKey] = sm
	}
	return sm
}

// applyStyleProps converts node.Props["style"] entries into a *render.Style
// and applies it to w. Fields not present are left nil so the theme still
// fills them in via ResolveStyle.
func applyStyleProps(w core.Widget, props map[string]interface{}) {
	if w == nil || props == nil {
		return
	}
	sm, _ := props[styleKey].(map[string]interface{})
	if len(sm) == 0 {
		return
	}
	style := &render.Style{}
	// A token ref ("token:…") binds via the *Token field (SetStyle resolves +
	// live-binds it); a "#RRGGBB" literal sets the colour directly.
	applyStyleColorField(sm, "background", func(c *color.RGBA) { style.BackgroundColor = c }, func(t string) { style.BackgroundColorToken = t })
	applyStyleColorField(sm, "textColor", func(c *color.RGBA) { style.TextColor = c }, func(t string) { style.TextColorToken = t })
	applyStyleColorField(sm, "borderColor", func(c *color.RGBA) { style.BorderColor = c }, func(t string) { style.BorderColorToken = t })
	if n, ok := readStyleInt(sm, "borderWidth"); ok {
		style.BorderWidth = n
	}
	if n, ok := readStyleInt(sm, "borderRadius"); ok {
		style.BorderRadius = n
	}
	if g, ok := readStyleGradient(sm); ok {
		style.BackgroundGradient = g
	}
	style.Padding = readStyleBox(sm, "pad")
	style.Margin = readStyleBox(sm, "mar")
	w.SetStyle(style)
}

// readStyleGradient reconstructs a *render.Gradient from the gradStart/gradEnd/
// gradDir style keys so the canvas preview reflects a gradient edited in the
// inspector. Returns (nil, false) when no gradient start colour is present.
func readStyleGradient(sm map[string]interface{}) (*render.Gradient, bool) {
	start, ok := readStyleColor(sm, "gradStart")
	if !ok {
		return nil, false
	}
	g := &render.Gradient{Start: *start, Direction: "vertical"}
	if end, ok := readStyleColor(sm, "gradEnd"); ok {
		g.End = *end
	}
	if d, _ := sm["gradDir"].(string); d != "" {
		g.Direction = d
	}
	return g, true
}

// --- Style read helpers ---------------------------------------------------

func readStyleColor(sm map[string]interface{}, key string) (*color.RGBA, bool) {
	s, ok := sm[key].(string)
	if !ok || s == "" {
		return nil, false
	}
	c, ok := parseHexColor(s)
	if !ok {
		return nil, false
	}
	return &c, true
}

// applyStyleColorField routes a style color slot to a literal setter or a token
// setter: a theme.ColorRef ("token:…") binds to a theme token (SetStyle resolves
// + live-binds it), anything else is a "#RRGGBB" literal. Absent/empty is a no-op.
func applyStyleColorField(sm map[string]interface{}, key string, setLit func(*color.RGBA), setTok func(string)) {
	s, _ := sm[key].(string)
	if s == "" {
		return
	}
	if theme.IsColorRef(s) {
		setTok(s)
		return
	}
	if c, ok := parseHexColor(s); ok {
		setLit(&c)
	}
}

func readStyleInt(sm map[string]interface{}, key string) (int, bool) {
	switch v := sm[key].(type) {
	case int:
		return v, true
	case float64:
		return int(v), true
	case string:
		// A spacing string ("space:<Name>" or "space:<mult>") on a pad/margin
		// side resolves against the active theme so the canvas follows the
		// spacing base. No other style key stores strings, so nothing else
		// changes.
		if sv, ok := theme.ParseSpaceValue(v); ok {
			return sv.Resolve(theme.Active().Tokens), true
		}
	}
	return 0, false
}

func readStyleBox(sm map[string]interface{}, prefix string) render.Box {
	var b render.Box
	if n, ok := readStyleInt(sm, prefix+"Left"); ok {
		b.Left = n
	}
	if n, ok := readStyleInt(sm, prefix+"Top"); ok {
		b.Top = n
	}
	if n, ok := readStyleInt(sm, prefix+"Right"); ok {
		b.Right = n
	}
	if n, ok := readStyleInt(sm, prefix+"Bottom"); ok {
		b.Bottom = n
	}
	return b
}

// parseHexColor decodes "#RRGGBB" into a color.RGBA. Mirrors the helper in
// the catalog package so the inspector doesn't have to import it just for a
// six-character parser.
// parseHexColor delegates to the canonical codec in theme. It used to require
// exactly "#RRGGBB", so a value a picker wrote with alpha failed to parse back.
func parseHexColor(s string) (color.RGBA, bool) { return theme.ParseHexColor(s) }

// formatHexColor is the inverse of parseHexColor — used when we write the
// chooser's RGBA back into the props map. It now delegates to the canonical
// codec, which keeps alpha: dropping it here was the write half of "a
// translucent color survives a write and dies on the next read" (the read half
// was parseHexColor rejecting the 8-digit form).
func formatHexColor(c color.RGBA) string { return theme.FormatHexColor(c) }

// --- prop accessors --------------------------------------------------------

func readString(props map[string]interface{}, key, fallback string) string {
	if v, ok := props[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return fallback
}

// setComboValue selects the option matching val in cmb (no-op if absent).
// (Relocated from the removed pages/variants_edit.go.)
func setComboValue(cmb *inputs.ComboBox, val string) {
	for i, v := range cmb.Values() {
		if v == val {
			cmb.SetSelected(i, true)
			return
		}
	}
}
