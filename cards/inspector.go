package cards

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"example.com/garnish/app/enumcodec"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/windowconfig"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/widgetschema"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// nodeStyleKey is the node.Props sub-map holding per-instance style overrides —
// the same "style" bucket sourcetrip.applyStyleProps reads back onto the live
// widget (background / textColor / borderColor / borderWidth / borderRadius /
// elevation). Kept in sync with sourcetrip.StyleKey.
const nodeStyleKey = "style"

// nodeHintsKey is the node.Props sub-map holding per-instance size overrides —
// the "hints" bucket sourcetrip.applyHintsProps mirrors onto the live widget and
// emitHintsProps round-trips as SetFixedSize / SetStretch calls. Kept in sync
// with sourcetrip.HintsKey. Only fixedW / fixedH / stretchH / stretchV live here;
// intrinsic min/preferred/max stay the widget'selectAWidget own concern (see CLAUDE.md §4).
const nodeHintsKey = "hints"

// Inspector is the root of widgets/inspector.glimmer.go: the per-selection
// property panel. It embeds a Container (not a bare BaseWidget) because the root
// is itself the scroll viewport — it carries OverflowY=Auto and clips/scrolls
// its body directly, so no separate scroll-wrapper is needed.
//
// Its Fields and Style tables are populated the same way the Variants panel'selectAWidget
// are: by binding a Tree to a "Function Call" source (FieldsSource / StyleSource)
// through the designer'selectAWidget configure-data dialog. Each source is a reactive
// rowFuncSource whose rows enumerate the SELECTED node'selectAWidget variant — its fields
// (filtered by the variant'selectAWidget InspectorFields) and its style slots (see
// VariantFields / VariantStyle) — and Reload()selectAWidget whenever the selection or its
// variant changes. The variant combo and header stay wired imperatively here (a
// ComboBox is not a data source); the trees are bound in the generated
// bindData().
//
// **invariant:** FieldsSource, FeaturesSource, and StyleSource always reflect
// the bound node's selected variant (its Props["VariantName"]); a nil node
// yields empty sources.
type Inspector struct {
	*inputs.Container

	node            *models.NodeJSON  // the bound selection; nil clears the panel
	isRoot          bool              // the selection is the document root, a layout host whatever its type
	onChange        func()            // host commit hook, run after every edit
	onLayoutVariant func(kind string) // host hook: re-skin the MainWidget root chrome for a picked layout variant
	// shellPagesFor resolves a MainWidget shell's page list for the gear
	// editor: the MainWidget root or a StackedWidget host inside one maps
	// to its host/nav/wires (live-document pointers). Nil when the
	// selection owns no shell pages — plain hosts keep their own adapter.
	shellPagesFor func(nodeID string) *ShellPages
	// WindowDir is the open project's directory, feeding the MainWidget
	// root's Window rows (configs/window.json). Empty hides them. Set it
	// before SetSelection so the row sources page with it.
	WindowDir       string
	onConfigureData func(nodeID string)                         // host hook: open the configure-data wizard for a data-bound selection
	newChildNode    func(typ string) models.NodeJSON            // host node allocator for child-node option adds
	sharedListFor   func(nodeID string) *models.Dataset         // host hook: the shared static list a widget is a target of, or nil
	onShareList     func(nodeID string)                         // host hook: promote a widget's literal option list to a shared static list
	queryBound      func(nodeID string) bool                    // host hook: is this widget already the target of a query dataset
	liveFor         func(nodeID string) core.Widget             // host hook: the live widget built for a node, or nil
	gridParentFor   func(nodeID string) (*models.NodeJSON, int) // host hook: a node's parent and the parent's live grid column count

	fieldsSrc      *propertyFuncSource         // ip-fields ← FieldsSource: one row per surfaced data field
	layoutSrc      *propertyFuncSource         // ip-layout ← LayoutSource: the Grid / Size / Window rows
	featuresSrc    *propertyFuncSource         // ip-features ← FeaturesSource: one row per surfaced feature
	styleSrc       *propertyFuncSource         // ip-style ← StyleSource: one row per style slot
	descendantsSrc *propertyFuncSource         // ip-descendants ← DescendantsSource: one row per descendant-addressed field
	synthSrc       *propertyFuncSource         // ip-synthetic ← SyntheticSource: one row per per-widget property without a struct field
	synthRows      []inputs.PropertyRow        // the rows the host last handed SetSyntheticProps
	synthEdit      func(inputs.PropertyEdited) // the host handler the last SetSyntheticProps installed

	// onFieldBound asks the host whether the bound node's property is
	// record-bound, returning the display text (column name or ƒ label).
	// Nil means no host reader — every row renders its static editor.
	onFieldBound func(nodeID, field string) (label string, bound bool)
	// onFieldScope reports the enclosing record scope for a bound
	// property — the scope container's id and table — so bound cells can
	// point at where the binding is configured. Nil without a host
	// reader; the tooltip then stays generic.
	onFieldScope func(nodeID string) (target, table string)
	// bindPopover is the open bind editor (nil when closed): a bound row's
	// click or an unbound row's bind action opens it under the row.
	bindPopover *inputs.Popover
	// onBindOptions asks the host which record columns and ƒ functions a
	// string/icon property can bind to. Empty (or nil hook) means the
	// property is not bindable here — the row keeps its static editor.
	onBindOptions func(nodeID, field string) []string
	// onCommitField applies a free-solo commit from a bind cell: a column
	// or ƒ option binds the property, any other text sets the static
	// value (unbinding first), and "" unbinds. Nil means bind cells
	// never render (onBindOptions is ignored without it).
	onCommitField func(nodeID, field, value string)
	// onTabRailEdit observes a tab host's rail edits from the options
	// editor (insert/delete/move at rail indices) so the host can retarget
	// rail-indexed bindings (TabBadgeCount TabIndex) that live outside the
	// node. Nil leaves binding retargeting to the editing call's own path.
	onTabRailEdit func(nodeID, op string, from, to int)

	// effValues caches the selected node'selectAWidget variant'selectAWidget effective field values,
	// recomputed once per selection/variant change (SetSelection, changeVariant) —
	// NOT from fieldsRows, which the Page/render path calls: building a probe
	// widget there would re-enter the live layout loop and blank the table.
	effValues map[string]any

	// Resolved from Build() in wire(): the imperatively-driven chrome.
	variantCombo *inputs.ComboBox
	typeLabel    *inputs.Label
	idInput      *inputs.TextInput

	// optionsGear is the header's Icon Button (declared in inspector.glimmer.go as
	// Button2) that opens the option editor; optionsPopover is the open editor (nil
	// when closed). refreshHeader gates the gear's visibility on collectionAdapterFor.
	optionsGear    *inputs.Button
	optionsPopover *inputs.Popover

	// Field conditions (see fieldConditions): the host supplies the store —
	// the document's instance conditions — and the ref provider per field.
	// Without a host no ⊕ shows (no dead controls).
	condGet    func(nodeID, field string) []catalog.Conditional
	condSet    func(nodeID, field string, rows []catalog.Conditional)
	condSchema func(nodeID, field string, perRow bool) predicate.Schema
	conds      *fieldConditions
}

// SetConditionHost wires instance field conditions: get/set read and write the
// selected node's condition list for a field, and schema answers what a
// field's conditions may compare (page widgets and the enclosing record for a
// widget-level field; the row's columns for a per-row field).
func (in *Inspector) SetConditionHost(
	get func(nodeID, field string) []catalog.Conditional,
	set func(nodeID, field string, rows []catalog.Conditional),
	schema func(nodeID, field string, perRow bool) predicate.Schema,
) {
	in.condGet, in.condSet, in.condSchema = get, set, schema
}

// fieldConds is the row model over the selected node's instance conditions,
// or nil when no host is wired.
func (in *Inspector) fieldConds() *fieldConditions {
	if in.condGet == nil || in.condSet == nil || in.node == nil {
		return nil
	}
	if in.conds == nil {
		in.conds = &fieldConditions{prefix: "ip-cond"}
	}
	fc := in.conds
	node := in.node
	fc.get = func(field string) []catalog.Conditional { return in.condGet(node.ID, field) }
	fc.set = func(field string, rows []catalog.Conditional) {
		in.condSet(node.ID, field, rows)
		in.fireChange()
	}
	fc.schema = func(field string) predicate.Schema {
		if in.condSchema == nil {
			return nil
		}
		spec, _ := catalog.FieldSpecFor(node.Type, field)
		return in.condSchema(node.ID, field, spec.PerRow)
	}
	fc.reload = in.reloadSources
	fc.expand = in.expandRow
	return fc
}

// reloadSources re-pages the field and layout grids after a structural edit.
func (in *Inspector) reloadSources() {
	in.fieldsSrc.Reload()
	in.layoutSrc.Reload()
	in.featuresSrc.Reload()
	in.styleSrc.Reload()
	in.descendantsSrc.Reload()
}

// expandRow opens a field row by key in whichever grid shows it.
func (in *Inspector) expandRow(key data.Key) {
	for _, id := range inspectorGridIDs {
		if g, ok := core.FindByID(in, id).(*inputs.PropertyGrid); ok && g.ExpandKey(key) {
			return
		}
	}
}

// conditionKids serves a conditional field row's children: its conditions,
// each beside the field's own editor for the value it chooses, then otherwise.
func (in *Inspector) conditionKids(parent data.Key) []inputs.PropertyRow {
	fc := in.fieldConds()
	if fc == nil {
		return nil
	}
	prefix, name, ok := strings.Cut(string(parent), ":")
	if !ok || strings.Contains(name, "/") {
		return nil
	}
	var f InspectorField
	found := false
	for _, cand := range in.inspectorFields() {
		if cand.Name == name {
			f, found = cand, true
			break
		}
	}
	if !found {
		return nil
	}
	cs, ok := catalog.FieldSpecFor(in.node.Type, name)
	if !ok {
		return nil
	}
	spec := in.rowSpec(f)
	sf := widgetschemaFieldsFor(in.node.Type)[name]
	return fc.kidRows(name, parent, spec, func(s string) any {
		return gridValue(spec, sf, decodeConditionValue(cs, s))
	}, in.fieldProperty(prefix, f, sf))
}

// inspectorFields is every field the three tables show for the selection,
// Visible included.
func (in *Inspector) inspectorFields() []InspectorField {
	if in.node == nil {
		return nil
	}
	fields := VariantFields(in.node.Type, in.currentVariantName(), in.effValues)
	if vf, ok := in.visibleField(); ok {
		fields = append(fields, vf)
	}
	return fields
}

// visibleField is the common Visible field (catalog.CommonFields) every widget
// carries, offered in the Features table — except on the document root, which
// is the page itself.
func (in *Inspector) visibleField() (InspectorField, bool) {
	if in.node == nil || in.isRoot {
		return InspectorField{}, false
	}
	for _, cf := range catalog.CommonFields() {
		if cf.Name == "Visible" {
			return InspectorField{Name: cf.Name, Label: cf.Label, Type: cf.Type, Default: cf.Default,
				Value: cf.Default, Doc: cf.Doc, Group: "Features"}, true
		}
	}
	return InspectorField{}, false
}

// NewInspector builds the Inspector composite widget. The row sources are
// installed before Build() so a generated bindData() (added once the trees are
// bound in the designer) can wire FieldsSource / StyleSource onto them. OverflowY
// is set here (not in Build) because garnish regenerates Build in place and
// does not round-trip the root's own Overflow. The inspector scrolls because its
// property list is taller than its slot.
func NewInspector() *Inspector {
	w := &Inspector{Container: inputs.NewContainer("inspector")}
	// A design-time placeholder selection so the canvas preview of this file —
	// which has no host to drive it — shows representative rows instead of empty
	// tables, mirroring how NewVariants seeds Button/Filled. The live designer
	// overrides it on the first SetSelection.
	w.node = sampleInspectorNode()
	w.fieldsSrc = newPropertyFuncSource(w.fieldsRows, w.conditionKids)
	w.layoutSrc = newPropertyFuncSource(w.layoutRows, nil)
	w.featuresSrc = newPropertyFuncSource(w.featuresRows, w.conditionKids)
	w.styleSrc = newPropertyFuncSource(w.styleRows, w.conditionKids)
	w.descendantsSrc = newPropertyFuncSource(w.descendantsRows, w.conditionKids)
	w.synthSrc = newPropertyFuncSource(func() []inputs.PropertyRow { return w.synthRows }, nil)
	w.Build() // bindData() (once bound in the designer) pages the sources here
	w.OverflowY = inputs.OverflowAuto
	w.wire()
	w.refreshHeader()
	w.refreshVariantCombo()
	return w
}

// sampleInspectorNode is the placeholder the design-time preview shows: a Button
// on its Filled variant, so the Fields / Style trees enumerate real rows while
// this file is edited. Replaced by the real selection at runtime via SetSelection.
func sampleInspectorNode() *models.NodeJSON {
	return &models.NodeJSON{
		Type:  "Button",
		ID:    "Button1",
		Props: map[string]interface{}{"VariantName": "Filled"},
	}
}

// FieldsSource is the property source for the Fields grid (ip-fields): one
// row per field the selected node's variant surfaces. It returns
// inputs.PropertySource so projectmethods.ScanPropertySources discovers it
// and the designer can bind a PropertyGrid to it.
func (in *Inspector) FieldsSource() inputs.PropertySource { return in.fieldsSrc }

// LayoutSource is the property source for the Layout grid (ip-layout): the
// Grid, Size and Window rows of the selection. Discovered by
// projectmethods.ScanPropertySources.
func (in *Inspector) LayoutSource() inputs.PropertySource { return in.layoutSrc }

// StyleSource is the property source for the Style grid (ip-style): one row
// per style slot the selected node's variant opts in. Discovered by
// projectmethods.ScanPropertySources.
func (in *Inspector) StyleSource() inputs.PropertySource { return in.styleSrc }

// DescendantsSource is the property source for the Descendants grid
// (ip-descendants): one row per descendant-addressed field the selected
// node's variant styles. Field names are plain (resolving through
// FieldSpecFor's kind fallback); row keys prefix "d:" so the grids never
// share row identities. Discovered by projectmethods.ScanPropertySources.
func (in *Inspector) DescendantsSource() inputs.PropertySource { return in.descendantsSrc }

// descendantsRows enumerates the selected node's descendant-addressed
// fields (VariantFields filtered to the Descendants group) as rows,
// grouped under one overline section per role. Row keys are "d:"+name —
// the conditionKids prefix split tolerates them, and names match
// inspectorFields so expansion resolves.
func (in *Inspector) descendantsRows() []inputs.PropertyRow {
	if in.node == nil || in.node.Type == sourcetrip.OpaqueType {
		return nil
	}
	base := in.node.Type
	variant := in.currentVariantName()
	fields := VariantFields(base, variant, in.effValues)
	schema := widgetschemaFieldsFor(base) // enum option vocabulary, by field name
	var rows []inputs.PropertyRow
	var role string
	for _, f := range fields {
		f := f
		if f.Group != "Descendants" {
			continue // data, features and style render in their own trees
		}
		if in.fieldInertHere(f) {
			continue
		}
		if f.Role != role {
			role = f.Role
			rows = append(rows, inputs.PropertyRow{Key: data.Key("dsec-" + role), Kind: inputs.PropertySection, Label: role})
		}
		rows = append(rows, in.fieldProperty("d", f, schema[f.Name]))
	}
	return rows
}

// SetOnFieldBound registers the host reader reporting whether the bound
// node's property carries a record binding, and the display text for it.
// Optional — without it every row renders its static editor.
func (in *Inspector) SetOnFieldBound(fn func(nodeID, field string) (string, bool)) {
	in.onFieldBound = fn
}

// SetOnFieldScope registers the host reader reporting the enclosing
// record scope for a bound property (scope container id and table), used
// for the bound cell's tooltip. Optional — without it the tooltip stays
// generic.
func (in *Inspector) SetOnFieldScope(fn func(nodeID string) (target, table string)) {
	in.onFieldScope = fn
}

// SetOnBindOptions registers the host reader listing the record columns
// and ƒ functions a string/icon property can bind to. Optional — without
// it (or without SetOnCommitField) every row renders its static editor.
func (in *Inspector) SetOnBindOptions(fn func(nodeID, field string) []string) {
	in.onBindOptions = fn
}

// SetOnCommitField registers the host hook applying a free-solo commit
// from a bind cell (column/ƒ binds, other text sets the static value,
// "" unbinds). Optional — without it bind cells never render.
func (in *Inspector) SetOnCommitField(fn func(nodeID, field, value string)) {
	in.onCommitField = fn
}

// SetOnTabRailEdit registers the host hook observing tab rail edits from
// the options editor (op "insert"/"delete"/"move" at rail indices from/to),
// so rail-indexed bindings can follow their tabs. Optional.
func (in *Inspector) SetOnTabRailEdit(fn func(nodeID, op string, from, to int)) {
	in.onTabRailEdit = fn
}

// FeaturesSource is the property source for the Features grid
// (ip-features): one row per capability toggle the selected node's variant
// surfaces. Discovered by projectmethods.ScanPropertySources.
func (in *Inspector) FeaturesSource() inputs.PropertySource { return in.featuresSrc }

// SetOnChange registers the host commit hook run after every edit (variant
// switch or field change). The host uses it to re-apply the variant to the live
// canvas widget and mark the document dirty — the same seam configure_data'selectAWidget
// bindingContext.commit fills. Optional.
func (in *Inspector) SetOnChange(fn func()) { in.onChange = fn }

// SetOnConfigureData registers the host hook the header gear calls for a
// data-bound selection (Tree/Table/List/ComboBox/Container): it opens the
// configure-data wizard for that node, the same entry point as the canvas
// right-click "Configure data…" item. Optional — with no hook the gear stays
// hidden for those types.
func (in *Inspector) SetOnConfigureData(fn func(nodeID string)) { in.onConfigureData = fn }

// SetNewChildNode registers the host's child-node allocator (Canvas.NewChildNode),
// used when the option editor adds a child-node item (a Stepper step, a
// StackedWidget page). The host builds the whole node — unique ID plus the
// type's default props — so an item added here is the same node a drop would
// have created. Optional: without it those adds are no-ops (the popover still
// renames / reorders / removes existing items).
func (in *Inspector) SetNewChildNode(fn func(typ string) models.NodeJSON) { in.newChildNode = fn }

// SetSharedListFor registers the host hook that reports the shared static list
// (a models.Dataset) a widget is a target of, or nil when it owns its own
// options. When it returns a dataset, the header gear edits that shared list —
// so every widget subscribed to it updates together. Optional.
func (in *Inspector) SetSharedListFor(fn func(nodeID string) *models.Dataset) { in.sharedListFor = fn }

// SetOnShareList registers the host hook the option editor's "Share this list…"
// footer calls: it promotes the widget's literal option list to a named shared
// static list (extract-to-source), so other widgets can display the same list.
// The host commits + rebuilds + reopens the editor over the now-shared list.
// Optional — without it the footer button is not shown.
func (in *Inspector) SetOnShareList(fn func(nodeID string)) { in.onShareList = fn }

// SetQueryBound registers the host hook reporting whether a widget's options are
// already bound to a query (a non-static dataset). When true, the header gear
// routes straight to the configure-data wizard (like ComboBox) instead of the
// static options popover — the widget's labels come from the query, so there is
// no literal list to hand-edit. Optional.
func (in *Inspector) SetQueryBound(fn func(nodeID string) bool) { in.queryBound = fn }

// SetLiveWidgetFor registers the host hook returning the live widget built for
// a node, so a row can show what an unset prop does on that widget (the
// Container Overflow rows' "Default (Auto)").
func (in *Inspector) SetLiveWidgetFor(fn func(nodeID string) core.Widget) { in.liveFor = fn }

// SetGridParentFor registers the host hook that reports a node's parent node
// and, when the parent's live layout is a grid, its resolved column count. The
// Size section reads it to offer a Span control for a child of an auto-fit
// grid. Optional — without it no node reads as a grid child.
func (in *Inspector) SetGridParentFor(fn func(nodeID string) (parent *models.NodeJSON, liveCols int)) {
	in.gridParentFor = fn
}

// SetSelection binds the inspector to node (nil clears it), refreshes the header
// and variant combo, reloads both row sources so any bound Fields / Style tree
// re-pages, and shows/hides the body sections so no selection reads as a clean
// empty state (a hint) rather than orphaned empty tables. This is the entry point
// the host drives on selection change.
func (in *Inspector) SetSelection(node *models.NodeJSON) {
	in.node = node
	in.isRoot = false
	in.dismissBindPopover() // a new selection rebuilds every row; drop the bind editor
	in.recomputeEffective()
	in.setBodyVisible(node != nil)
	in.setAlertVisible(node == nil)
	in.refreshStyleVisibility()
	in.refreshFeaturesVisibility()
	in.refreshDescendantsVisibility()
	in.refreshHeader()
	in.refreshVariantCombo()
	in.reloadSources()
}

// SetRootSelected marks whether the bound selection is the document root. The
// root is a layout host whatever its type (a project widget like MainPage has
// no catalog entry of its own), so the Fields tree surfaces the Container
// LayoutKind row for it — the same layout section every other container has.
// Call after SetSelection; it re-pages the sources so the row appears without
// a reselect.
func (in *Inspector) SetRootSelected(isRoot bool) {
	if in.isRoot == isRoot {
		return
	}
	in.isRoot = isRoot
	in.refreshVariantCombo()
	in.reloadSources()
}

// refreshStyleVisibility hides the Style section (its tree + filter bar) when the
// selected widget has nothing to show there: a themeable widget (Button/…/Container)
// always resolves a style, and a non-themeable widget shows the section only when
// its variant opts a style field (theme.ColorValue/DimValue) into the inspector.
// Everything else would be a dead, all-blank Style table.
func (in *Inspector) refreshStyleVisibility() {
	show := false
	if in.node != nil {
		// Every widget's style is now ColorValue/DimValue FIELDS: the Style section
		// shows only when the variant opts a style field into the inspector.
		show = len(in.optedInStyleFields()) > 0
	}
	if w := core.FindByID(in, "ip-style"); w != nil {
		w.Base().SetVisible(show)
	}
}

// refreshFeaturesVisibility hides the Features section (its tree) when the
// selected widget has nothing to show there — a data-only widget with no
// capability toggles. Everything else would be a dead, all-blank table.
func (in *Inspector) refreshFeaturesVisibility() {
	show := false
	if in.node != nil {
		show = len(in.featuresRows()) > 0
	}
	if w := core.FindByID(in, "ip-features"); w != nil {
		w.Base().SetVisible(show)
	}
}

// refreshDescendantsVisibility hides the Descendants section (its tree)
// when the selected node's variant styles no descendant fields — the
// common case. A variant carrying DescendantRules always shows it.
func (in *Inspector) refreshDescendantsVisibility() {
	show := false
	if in.node != nil {
		for _, f := range VariantFields(in.node.Type, in.currentVariantName(), in.effValues) {
			if f.Group == "Descendants" {
				show = true
				break
			}
		}
	}
	if w := core.FindByID(in, "ip-descendants"); w != nil {
		w.Base().SetVisible(show)
	}
}

// recomputeEffective refreshes the cached effective field values for the current
// node'selectAWidget (base, variant). Run it from selection/variant-change handlers only,
// never the render path — effectiveVariantValues builds a throwaway widget.
func (in *Inspector) recomputeEffective() {
	if in.node == nil {
		in.effValues = nil
		return
	}
	base := in.node.Type
	variant := in.currentVariantName()
	in.effValues = effectiveVariantValues(base, variant)
}

// bodySectionIDs are the Fields / Layout / Features / Style / Descendants
// section widgets shown only when a widget is selected. With no selection they
// collapse (hidden children are dropped from layout) so the panel shows just
// the empty-state hint, not orphaned grids. A PropertyGrid never builds a
// filter bar, so there is none to list.
var bodySectionIDs = []string{
	"Separator4", "Label3", "ip-fields", "ip-layout",
	"ip-features",
	"Separator5", "Label6", "ip-style",
	"ip-descendants",
}

func (in *Inspector) setBodyVisible(v bool) {
	for _, id := range bodySectionIDs {
		if w := core.FindByID(in, id); w != nil {
			w.Base().SetVisible(v)
		}
	}
}

// setAlertVisible controls whether the empty-state alert is shown. It's displayed
// when no widget is selected, and hidden when one is.
func (in *Inspector) setAlertVisible(v bool) {
	if w := core.FindByID(in, "selectAWidget"); w != nil {
		w.Base().SetVisible(v)
	}
}

func (in *Inspector) fireChange() {
	if in.onChange != nil {
		in.onChange()
	}
}

// wire resolves the imperatively-driven chrome (the variant combo + header) by
// the IDs authored in inspector.glimmer.go and subscribes them. The Fields /
// Style trees are NOT touched here — they are bound to FieldsSource / StyleSource
// by the generated bindData().
func (in *Inspector) wire() {
	in.variantCombo, _ = core.FindByID(in, "ed_fld_Variant").(*inputs.ComboBox)
	in.typeLabel, _ = core.FindByID(in, "ip-header").(*inputs.Label)
	in.idInput, _ = core.FindByID(in, "ip-id-input").(*inputs.TextInput)
	// The header's Icon Button (Button2 in inspector.glimmer.go) is the option-
	// editor gear: give it the settings glyph, make it a toggle so it reads
	// "active" while the editor is open, and open the editor on click.
	if gear, ok := core.FindByID(in, "Button2").(*inputs.Button); ok {
		in.optionsGear = gear
		gear.SetStartIcon(theme.IconSettings)
		gear.SetText("")
		gear.Checkable = true
		gear.SubscribeClicked(func() { in.openOptionsEditor() })
	}

	// The field grids offer the ⊕ (add condition) and bind actions; a row
	// opts into each through its Actions.
	for _, id := range []string{"ip-fields", "ip-features", "ip-style", "ip-descendants"} {
		if g, ok := core.FindByID(in, id).(*inputs.PropertyGrid); ok {
			g.SetActions(inspectorGridActions)
		}
	}

	if in.variantCombo != nil {
		in.variantCombo.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			// A MainWidget or MainPage root's layouts are app-level shells,
			// not catalog variants: they re-skin the root chrome through
			// the host hook rather than selecting a catalog variant.
			if in.node != nil && in.isRoot && (in.node.Type == "MainWidget" || in.node.Type == "MainPage") {
				in.selectLayoutVariant(ev.Value)
				return
			}
			in.selectVariant(ev.Value)
		})
	}
	// The ID field'selectAWidget rename is owned by the designer'selectAWidget bindCommonChrome (which also
	// syncs the companion .go file); we only display the ID in refreshHeader, so we
	// don't subscribe it here — a second handler would double-rename.
}

func (in *Inspector) refreshHeader() {
	if in.node == nil {
		// Empty state: the type label carries a hint; the ID field and the
		// container-type combo have nothing to show, so hide them.
		if in.typeLabel != nil {
			in.typeLabel.SetText("Select a widget on the canvas to edit its properties.")
			in.typeLabel.Base().SetVisible(true)
		}
		if w := core.FindByID(in, "ip-header-convert"); w != nil {
			w.Base().SetVisible(false)
		}
		if in.idInput != nil {
			in.idInput.Base().SetVisible(false)
		}
		if in.optionsGear != nil {
			in.optionsGear.Base().SetVisible(false)
		}
		return
	}
	// Populated state: the designer'selectAWidget bindCommonChrome owns header visibility (it
	// swaps the type label for the container-type combo on a convertible type), so
	// re-show the ID field (a prior empty state hid it) and set the text only.
	if in.typeLabel != nil {
		in.typeLabel.SetText(sourcetrip.DisplayType(in.node.Type, in.node.Props))
	}
	if in.idInput != nil {
		in.idInput.Base().SetVisible(true)
		in.idInput.SetText(in.node.ID)
	}
	// The header gear shows only when the selection actually has an editable
	// option collection (no dead controls); reset it to the un-checked (inactive)
	// state — openOptionsEditor checks it while the editor is open.
	if in.optionsGear != nil {
		_, hasCollection := collectionAdapterFor(in.node)
		_, hasShell := in.shellCollection()
		show := hasCollection || hasShell || configureDataTarget(in.node) || in.sharedListCollection() != nil
		in.optionsGear.Base().SetVisible(show)
		in.optionsGear.SetChecked(false)
	}
}

// openOptionsEditor opens (or replaces) the header-gear option editor for the
// current selection, anchored to the gear. The rows editor drives the node'selectAWidget
// collection adapter; each edit persists through fireChange (one undo step per
// session) and re-sizes the popover via the reflow callback.
func (in *Inspector) openOptionsEditor() {
	if in.optionsPopover != nil {
		in.optionsPopover.Dismiss()
		in.optionsPopover = nil
	}
	if in.node == nil || in.optionsGear == nil {
		return
	}
	// A ButtonGroup rail targeted by a shared static list edits that list —
	// every subscribed widget follows — rather than its own members. Any
	// other rail opens the button-group wizard (its Source step owns the only
	// member list). Checked before the generic data-bound branch below, which
	// would otherwise route even a shared-list rail to the wizard.
	if in.node.Type == "ButtonGroup" {
		if coll := in.sharedListCollection(); coll != nil {
			in.openOptionsPopover(coll)
		} else if in.onConfigureData != nil {
			in.onConfigureData(in.node.ID)
		}
		return
	}
	// Data-bound collections (Tree/Table/List/ComboBox) edit their columns /
	// options in the configure-data wizard, not this inline popover. Route there
	// and leave the gear un-checked — the wizard is a modal dialog, not a popover
	// anchored to the gear.
	if configureDataTarget(in.node) || in.isQueryBound() {
		if in.onConfigureData != nil {
			in.onConfigureData(in.node.ID)
		}
		return
	}
	// A ButtonGroup rail targeted by a shared static list edits that list —
	// every subscribed widget follows — rather than its own members. Any
	// other rail opens the button-group wizard (configureDataTarget above).
	if in.node.Type == "ButtonGroup" {
		if coll := in.sharedListCollection(); coll != nil {
			in.openOptionsPopover(coll)
		} else if in.onConfigureData != nil {
			in.onConfigureData(in.node.ID)
		}
		return
	}
	// A widget bound to a shared static list edits that list — every subscribed
	// widget follows — rather than its own literal option array.
	if coll := in.sharedListCollection(); coll != nil {
		in.openOptionsPopover(coll)
		return
	}
	// A MainWidget shell's page list edits through its host/nav/wires
	// adapter (tab hosts reuse the tab adapter; stack hosts keep nav
	// buttons and Select wires in lockstep). Checked before the generic
	// per-host branch — a stack host inside a shell must not fall back
	// to the index-only rows.
	if coll, ok := in.shellCollection(); ok {
		if m, ok := coll.(Mintable); ok {
			m.SetMint(in.newChildNode)
		}
		if re, ok := coll.(TabRailEditable); ok && in.onTabRailEdit != nil {
			re.SetTabRailEditHook(in.onTabRailEdit)
		}
		in.openOptionsPopover(coll)
		return
	}
	coll, ok := collectionAdapterFor(in.node)
	if !ok {
		return
	}
	// A child-node host (Stepper page, StackedWidget page) mints child IDs on
	// Add; hand it the host allocator so those adds aren't silent no-ops.
	if m, ok := coll.(Mintable); ok {
		m.SetMint(in.newChildNode)
	}
	if re, ok := coll.(TabRailEditable); ok && in.onTabRailEdit != nil {
		re.SetTabRailEditHook(in.onTabRailEdit)
	}
	in.openOptionsPopover(coll)
}

// sharedList returns the shared static list the selection is a target of (via
// the host hook), or nil.
func (in *Inspector) sharedList() *models.Dataset {
	if in.sharedListFor == nil || in.node == nil {
		return nil
	}
	return in.sharedListFor(in.node.ID)
}

// sharedListCollection returns a dataset-backed adapter when the selection is a
// target of a shared static list, else nil.
func (in *Inspector) sharedListCollection() OptionCollection {
	if ds := in.sharedList(); ds != nil {
		return datasetOptionCollection{ds: ds}
	}
	return nil
}

// isQueryBound reports whether the selection's options already come from a query
// dataset (via the host hook), so the gear routes to the wizard, not the popover.
func (in *Inspector) isQueryBound() bool {
	return in.queryBound != nil && in.node != nil && in.queryBound(in.node.ID)
}

// shareFooter is the popover footer for the current selection: a caption naming
// the shared list when the widget already belongs to one, or — for an un-shared
// promotable list — the "Share this list…" (→ static shared list) and "Bind to
// data…" (→ query wizard) actions. nil when neither applies.
//
// The two-button row is the InspectorShareFooter card (declared in
// inspector_sharefooter.glimmer.go, toggled with SetVisible); the caption
// carries no composition, so it stays a plain label here.
func (in *Inspector) shareFooter() core.Widget {
	if in.node == nil {
		return nil
	}
	if ds := in.sharedList(); ds != nil {
		return inputs.NewLabel("ip-shared-cap", "Shared list · "+ds.Name)
	}
	if !nodeops.PromotableToSharedList(in.node.Type) {
		return nil
	}
	if in.onShareList == nil && in.onConfigureData == nil {
		return nil
	}
	nodeID := in.node.ID
	footer := NewInspectorShareFooter()
	if in.onShareList != nil {
		footer.SetShareVisible(true)
		footer.SetOnShare(func() { in.onShareList(nodeID) })
	}
	if in.onConfigureData != nil {
		footer.SetBindVisible(true)
		footer.SetOnBind(func() { in.onConfigureData(nodeID) })
	}
	return footer
}

// openOptionsPopover anchors the rows editor for coll to the gear and marks it
// active. Shared by the props-, child-, and dataset-backed adapter paths.
func (in *Inspector) openOptionsPopover(coll OptionCollection) {
	var pop *inputs.Popover
	form := NewOptionsForm(coll, in.fireChange, func() {
		if pop != nil {
			pop.Layout(render.Rect{})
		}
	})
	form.SetFooter(in.shareFooter())
	pop = inputs.NewPopover("ip-options-pop", in.optionsGear, form)
	pop.MinWidth = 260
	pop.SetOnDismiss(func() {
		in.optionsPopover = nil
		if in.optionsGear != nil {
			in.optionsGear.SetChecked(false)
		}
	})
	in.optionsPopover = pop
	in.optionsGear.SetChecked(true)
	pop.Show()
	pop.Layout(render.Rect{})
}

// ── variant combo ────────────────────────────────────────────────────────────

// refreshVariantCombo lists every variant of the selected widget'selectAWidget type and
// pre-selects the one the node currently pins. A type with no variants — or no
// selection — hides the combo (no dead control). A node that pins no variant
// leaves the combo unselected: the widget renders its theme default and the
// Fields source shows the full field set.
func (in *Inspector) refreshVariantCombo() {
	if in.variantCombo == nil {
		return
	}
	if in.node == nil {
		in.variantCombo.SetVisible(false)
		return
	}
	infos := catalog.VariantsInfo(in.node.Type)
	if len(infos) == 0 && !(in.isRoot && (in.node.Type == "MainWidget" || in.node.Type == "MainPage")) {
		in.variantCombo.SetVisible(false)
		return
	}
	in.variantCombo.SetVisible(true)

	// A MainWidget or MainPage root carries the six app-level layouts
	// instead of catalog variants (a root stand-in with no catalog entry).
	if in.isRoot && (in.node.Type == "MainWidget" || in.node.Type == "MainPage") {
		in.refreshLayoutVariantCombo()
		return
	}

	current := in.currentVariantName()
	opts := make([]inputs.ComboOption, len(infos))
	selectAWidget := -1
	for i, vi := range infos {
		opts[i] = inputs.ComboOption{Value: vi.Name, Label: variantDisplayLabel(vi)}
		if vi.Name == current {
			selectAWidget = i
		}
	}
	in.variantCombo.SetOptionPairs(opts)
	if selectAWidget >= 0 {
		in.variantCombo.SetSelected(selectAWidget, true) // does not publish — no re-entrant reload
	} else {
		in.variantCombo.Selected = -1
	}
}

// currentVariantName resolves the variant the selected node is using, for
// pre-selecting the combo so it reflects what the widget renders with rather than
// reading as unset:
//
//  1. its explicit Props["VariantName"];
//  2. else a legacy Props["Variant"] enum const mapped to a variant name
//     ("TreeList" → "List"), matching the designer'selectAWidget currentVariantName;
//  3. else the widget'selectAWidget intrinsic default variant (a freshly-dropped widget pins
//     none, but it still renders with one).
//
// "" only when the base declares no named default — VariantFields treats that as
// "show the full field set".
func (in *Inspector) currentVariantName() string {
	if in.node == nil {
		return ""
	}
	if n, _ := in.node.Props["VariantName"].(string); n != "" {
		return n
	}
	base := in.node.Type
	infos := catalog.VariantsInfo(base)
	if enumConst, _ := in.node.Props["Variant"].(string); enumConst != "" {
		for _, vi := range infos {
			if enumConst == base+vi.Name {
				return vi.Name
			}
		}
	}
	return defaultVariantName(base, infos)
}

// defaultVariantName is the variant a freshly-constructed base widget renders
// with, mapped to a variant name — read from a probe instance'selectAWidget Variant /
// VariantName field so it matches the live (unpinned) widget exactly. "" when the
// widget declares no named default (it resolves a theme default internally).
func defaultVariantName(base string, infos []catalog.VariantInfo) string {
	w, ok := catalog.Get(base)
	if !ok || w.New == nil {
		return ""
	}
	probe := w.New("variant-default-probe")
	if probe == nil {
		return ""
	}
	for _, f := range w.AllFields() {
		switch f.Name {
		case "VariantName":
			if selectAWidget, ok := f.Get(probe).(string); ok && selectAWidget != "" {
				return selectAWidget
			}
		case "Variant":
			if name := variantNameForEnum(base, infos, f.Get(probe)); name != "" {
				return name
			}
		}
	}
	return ""
}

// variantNameForEnum maps a typed Variant enum value to its catalog variant name
// via the widgetschema option table (its const name, "TreeList", trimmed of the
// base prefix to "List"). "" when the value isn't a registered variant.
func variantNameForEnum(base string, infos []catalog.VariantInfo, val any) string {
	sf := widgetschemaFieldsFor(base)["Variant"]
	ord, ok := enumcodec.Ordinal(sf.GoType, val)
	if !ok {
		return ""
	}
	for _, o := range sf.EnumOptions {
		if int(o.Value) != ord {
			continue
		}
		for _, vi := range infos {
			if o.Name == base+vi.Name {
				return vi.Name
			}
		}
	}
	return ""
}

// selectVariant records the picked variant on the node (per-instance tracking)
// and reloads both sources so the Fields / Style trees re-page for it. It retires
// the legacy Props["Variant"] enum key on change, matching bindVariantCombo.
func (in *Inspector) selectVariant(name string) {
	// No unchanged-name short-circuit: when the designer also binds this combo
	// (the legacy bindVariantCombo), its handler may set Props["VariantName"]
	// first, so guarding on the current name would skip the source reload the
	// trees depend on. A pick only fires on a real change, so reloading is safe.
	if in.node == nil || name == "" {
		return
	}
	if in.node.Props == nil {
		in.node.Props = map[string]interface{}{}
	}
	in.node.Props["VariantName"] = name
	delete(in.node.Props, "Variant")
	in.recomputeEffective()
	in.refreshStyleVisibility()
	in.refreshDescendantsVisibility()
	in.fieldsSrc.Reload()
	in.featuresSrc.Reload()
	in.styleSrc.Reload()
	in.descendantsSrc.Reload()
	in.fireChange()
}

// SetOnLayoutVariant registers the host hook run when the MainWidget root's
// layout picker fires. The host (designer) re-skins the root chrome for the
// picked kind — the same clone/Reset/snapshot/mutate shape ConvertNodeType
// uses. Optional: without it the choice is still recorded on the node, but
// the chrome never changes (no dead control — the combo shows the recorded
// layout either way).
func (in *Inspector) SetOnLayoutVariant(fn func(kind string)) { in.onLayoutVariant = fn }

// SetShellPagesFor registers the host hook resolving a MainWidget shell's
// page list for the gear editor. The host (designer) maps the MainWidget
// root — or a StackedWidget host living inside one — onto its live host,
// nav container, and wires; the gear then adds/renames/reorders/removes
// pages with nav buttons and Select wires kept in lockstep. Optional:
// without it shells keep their per-host adapters (tab hosts full,
// plain StackedWidgets index-only).
func (in *Inspector) SetShellPagesFor(fn func(nodeID string) *ShellPages) { in.shellPagesFor = fn }

// shellCollection returns the shell page-list adapter for the current
// selection, or (nil,false) when the selection owns no shell pages.
func (in *Inspector) shellCollection() (OptionCollection, bool) {
	if in.shellPagesFor == nil || in.node == nil {
		return nil, false
	}
	return ShellCollectionFor(in.shellPagesFor(in.node.ID))
}

// selectLayoutVariant records a picked app-level layout on the MainWidget
// root and re-skins through the host hook. The hook owns undo and rebuild,
// so onChange must NOT also fire — that would snapshot twice. Without a
// hook the record still commits through fireChange.
func (in *Inspector) selectLayoutVariant(kind string) {
	if in.node == nil || !models.IsMainWidgetLayoutKind(kind) {
		return
	}
	if in.node.Props == nil {
		in.node.Props = map[string]interface{}{}
	}
	in.node.Props["Shell"] = kind
	if in.onLayoutVariant != nil {
		in.onLayoutVariant(kind)
		return
	}
	in.fireChange()
}

// currentLayoutKind resolves the layout the MainWidget root wears, for
// pre-selecting the picker: its recorded Shell choice, else what its
// chrome reads as.
func (in *Inspector) currentLayoutKind() string {
	if in.node != nil {
		if s, _ := in.node.Props["Shell"].(string); models.IsMainWidgetLayoutKind(s) {
			return s
		}
		return models.DetectMainWidgetLayout(in.node)
	}
	return "rail"
}

// refreshLayoutVariantCombo points the persistent combo at the six
// app-level layouts for a MainWidget root selection.
func (in *Inspector) refreshLayoutVariantCombo() {
	layouts := models.MainWidgetLayouts()
	opts := make([]inputs.ComboOption, len(layouts))
	selected := -1
	current := in.currentLayoutKind()
	for i, l := range layouts {
		opts[i] = inputs.ComboOption{Value: l.Kind, Label: l.Label}
		if l.Kind == current {
			selected = i
		}
	}
	in.variantCombo.SetOptionPairs(opts)
	if selected >= 0 {
		in.variantCombo.SetSelected(selected, true) // does not publish — no re-entrant reload
	} else {
		in.variantCombo.Selected = -1
	}
}

// ── Fields source ────────────────────────────────────────────────────────────

// fieldsRows enumerates the fields the selected variant surfaces (VariantFields)
// as grid rows. The value is the instance's — node.Props when authored, else
// the value the variant resolves it to — and editing it writes straight back
// to node.Props (the designer's node-centric model, see OnPropertyEdited); the
// variant only decides which fields show. A record-bound field is a command
// row reading its binding; an unbound bindable field carries the bind action.
func (in *Inspector) fieldsRows() []inputs.PropertyRow {
	if in.node == nil {
		return nil
	}
	if in.node.Type == sourcetrip.OpaqueType {
		return in.opaqueRows()
	}
	base := in.node.Type
	variant := in.currentVariantName()
	fields := VariantFields(base, variant, in.effValues)
	schema := in.schemaFields()
	rows := make([]inputs.PropertyRow, 0, len(fields))
	for _, f := range fields {
		f := f
		if f.Group != "Fields" {
			continue // features and style render in their own grids
		}
		if in.fieldInertHere(f) {
			continue // the field does nothing in this instance's state — no dead controls
		}
		bindable := len(in.bindOptions(f)) > 0
		if display, bound := in.boundLabel(f.Name); bindable && bound {
			// A record-bound field takes its value from the row; a condition
			// over it would fight the binding, so it keeps a plain row.
			spec := in.rowSpec(f)
			spec.Doc = in.boundTooltip(in.node.ID, display)
			rows = append(rows, inputs.PropertyRow{Key: data.Key("f:" + f.Name), Kind: inputs.PropertyCommand,
				Label: f.Label, Field: spec, Note: display})
			continue
		}
		row := in.fieldProperty("f", f, schema[f.Name])
		if bindable {
			row.Actions = append(append([]string(nil), row.Actions...), inspectorBindAction)
		}
		rows = append(rows, row)
	}
	return rows
}

// schemaFields is the selection's widget schema by field name, with the
// Container LayoutKind field filled in for a type that has none (the root's
// Layout row).
func (in *Inspector) schemaFields() map[string]widgetschema.Field {
	schema := widgetschemaFieldsFor(in.node.Type) // enum option vocabulary, by field name
	if _, ok := schema["LayoutKind"]; !ok {
		if cs := widgetschemaFieldsFor("Container"); len(cs) > 0 {
			if sf, ok := cs["LayoutKind"]; ok {
				if schema == nil {
					schema = map[string]widgetschema.Field{}
				}
				schema["LayoutKind"] = sf
			}
		}
	}
	return schema
}

// opaqueRows is the whole inspector for an opaque node: its callee name and
// call text, read-only. The call is the file's own source, so nothing here is
// editable and the node has no fields to offer.
func (in *Inspector) opaqueRows() []inputs.PropertyRow {
	rows := make([]inputs.PropertyRow, 0, 2)
	for _, r := range []struct{ key, label, prop string }{
		{"opaque-callee", "Callee", sourcetrip.OpaqueCalleeKey},
		{"opaque-call", "Call", sourcetrip.OpaqueCallKey},
	} {
		text, _ := in.node.Props[r.prop].(string)
		rows = append(rows, inputs.PropertyRow{
			Key:      data.Key(r.key),
			Kind:     inputs.PropertyValue,
			Label:    r.label,
			Field:    catalog.FieldSpec{Name: r.key, Type: catalog.FieldString, Default: ""},
			Value:    text,
			ReadOnly: true,
		})
	}
	return rows
}

// boundLabel asks the host whether the bound node's property carries a
// record binding, returning the chip label (column name or ƒ label).
// Empty + false without a host reader or when unbound — the inspector
// degrades to static editors.
func (in *Inspector) boundLabel(field string) (string, bool) {
	if in.onFieldBound == nil || in.node == nil {
		return "", false
	}
	return in.onFieldBound(in.node.ID, field)
}

// inspectorBindAction names the bind action on a bindable, unbound field row.
const inspectorBindAction = "bind"

// inspectorGridActions are the field grids' declared actions: the ⊕ (add
// condition) and bind.
var inspectorGridActions = []inputs.PropertyAction{condAction, {Name: inspectorBindAction, Icon: theme.IconLink, Tooltip: "Bind to a field"}}

// inspectorGridIDs are the inspector's five PropertyGrids, in panel order.
var inspectorGridIDs = []string{"ip-fields", "ip-layout", "ip-features", "ip-style", "ip-descendants"}

// fieldFor resolves a field grid row key ("<prefix>:<name>", or a condition
// kid's "<prefix>:<name>/c<i>…" / "…/otherwise") to its field, its row spec
// and its widget schema field.
func (in *Inspector) fieldFor(key data.Key) (f InspectorField, spec catalog.FieldSpec, sf widgetschema.Field, ok bool) {
	if in.node == nil {
		return f, spec, sf, false
	}
	k := strings.TrimSuffix(string(key), "/otherwise")
	if i := strings.Index(k, "/c"); i >= 0 {
		k = k[:i]
	}
	_, name, cut := strings.Cut(k, ":")
	if !cut || name == "" {
		return f, spec, sf, false
	}
	fields := in.inspectorFields()
	if in.isRoot {
		if lf, ok := rootLayoutInspectorField(); ok {
			fields = append(fields, lf)
		}
	}
	found := false
	for _, cand := range fields {
		if cand.Name == name {
			f, found = cand, true
			break
		}
	}
	if !found {
		return f, spec, sf, false
	}
	return f, in.rowSpec(f), in.schemaFields()[name], true
}

// OnPropertyEdited commits a grid edit: a Layout row through applyLayoutEdit,
// a condition's use value through the condition host, a Container Overflow
// row's Default by deleting the prop, anything else as the prop form of the
// typed value. A value edit never reloads the source.
func (in *Inspector) OnPropertyEdited(ev inputs.PropertyEdited) {
	if in.node == nil {
		return
	}
	if in.applyLayoutEdit(ev) {
		return
	}
	f, spec, sf, ok := in.fieldFor(ev.Key)
	if !ok {
		return
	}
	cs := in.condSpec(f)
	if fc := in.fieldConds(); fc != nil && fc.handleEdit(ev, func(v any) string { return encodeConditionValue(cs, sf, v) }) {
		return
	}
	if (f.Name == "OverflowX" || f.Name == "OverflowY") && in.node.Type == "Container" {
		if j := specOptionFor(spec, sf, overflowDefaultIndex(sf)); j >= 0 && spec.Options[j].Value == ev.Value {
			in.deleteProp(f.Name)
			return
		}
	}
	if pv, ok := propValue(spec, sf, ev.Value); ok {
		in.setProp(f.Name, pv)
	}
}

// OnPropertyAction routes a row action: bind opens the bind editor under the
// row; the ⊕ adds a condition seeded with the field's current value.
func (in *Inspector) OnPropertyAction(ev inputs.PropertyActionEvent) {
	if in.node == nil {
		return
	}
	if ev.Action == inspectorBindAction {
		if f, _, _, ok := in.fieldFor(ev.Key); ok {
			in.openBindPopover(ev.Anchor, f.Name)
		}
		return
	}
	if fc := in.fieldConds(); fc != nil {
		fc.handleAction(ev, func(field string) string {
			f, _, sf, _ := in.fieldFor(data.Key("f:" + field))
			return encodeConditionValue(in.condSpec(f), sf, in.fieldCurrent(f))
		})
	}
}

// OnPropertyActivated routes a command row's click: a condition's "when" row
// opens the condition editor; a bound field's row opens the bind editor.
func (in *Inspector) OnPropertyActivated(ev inputs.PropertyActivated) {
	if in.node == nil {
		return
	}
	if fc := in.fieldConds(); fc != nil && fc.handleActivated(ev) {
		return
	}
	name, ok := strings.CutPrefix(string(ev.Key), "f:")
	if !ok || strings.Contains(name, "/") {
		return
	}
	if _, bound := in.boundLabel(name); bound {
		in.openBindPopover(ev.Anchor, name)
	}
}

// bindOptions lists the record columns and ƒ functions f can bind to: empty
// unless the host offers bind hooks and f is a String, Icon, Bool or Int
// field. A field with options is bindable — its row carries the bind action,
// or, once bound, reads its binding.
func (in *Inspector) bindOptions(f InspectorField) []string {
	if in.onBindOptions == nil || in.onCommitField == nil || in.node == nil {
		return nil
	}
	if f.Type != catalog.FieldString && f.Type != catalog.FieldIcon && f.Type != catalog.FieldBool && f.Type != catalog.FieldInt {
		return nil
	}
	return in.onBindOptions(in.node.ID, f.Name)
}

// openBindPopover opens the bind editor for field under anchor: String and
// Icon properties get the free-solo bind combo (columns and ƒ functions
// grouped under Record/Function headers, typing sets the static value,
// clearing the field unbinds); Bool properties their static checkbox beside a
// column picker; whole-number properties their static number editor beside a
// column picker. Every commit dismisses the popover first.
func (in *Inspector) openBindPopover(anchor core.Widget, field string) {
	in.dismissBindPopover()
	if in.node == nil || anchor == nil {
		return
	}
	var f InspectorField
	found := false
	for _, cand := range in.inspectorFields() {
		if cand.Name == field {
			f, found = cand, true
			break
		}
	}
	if !found {
		return
	}
	opts := in.bindOptions(f)
	if len(opts) == 0 {
		return
	}
	id := "ip-f-bind-" + f.Name
	display, bound := in.boundLabel(f.Name)
	var content core.Widget
	switch f.Type {
	case catalog.FieldBool:
		content = in.bindBoolCell(id, f, opts, display, bound)
	case catalog.FieldInt:
		content = in.bindIntCell(id, f, opts, display, bound)
	default:
		current := ""
		if s, ok := in.fieldCurrent(f).(string); ok {
			current = s
		}
		if bound {
			current = display
		}
		nodeID := in.node.ID
		commit := func(value string) {
			in.dismissBindPopover()
			in.onCommitField(nodeID, field, value)
		}
		if f.Type == catalog.FieldIcon {
			content = bindIconCell(id, current, display, bound, opts, commit)
		} else {
			content = bindStringCell(id, current, display, bound, opts, commit)
		}
	}
	pop := inputs.NewPopover("ip-bind-pop", anchor, content)
	pop.MinWidth = theme.Active().Tokens.Space(65)
	pop.SetOnDismiss(func() { in.bindPopover = nil })
	in.bindPopover = pop
	pop.Show()
	pop.Layout(render.Rect{})
}

// dismissBindPopover closes the bind editor when it is open.
func (in *Inspector) dismissBindPopover() {
	if p := in.bindPopover; p != nil {
		in.bindPopover = nil
		p.Dismiss()
	}
}

// bindBoolCell renders a bool property's value cell when the host offers
// bind options for it: the static checkbox beside a column picker, so one
// row owns both the literal and the binding. The checkbox writes the
// static bool through setProp (no source reload, so it never steals focus);
// picking a bool column or ƒ binds through onCommitField; clearing the
// picker unbinds. A bound value the offered set no longer holds rides at
// the end, ungrouped — never silently dropped.
//
// The row skeleton (checkbox + picker) is the InspectorBindBoolCell card
// (declared in inspector_bind_bool_cell.glimmer.go); per-row variability rides
// the setters below. The card is a Build owner only — the row keeps its
// plain *core.BaseWidget runtime type and historical ids (existing row and
// pages tests assert both), so the inner wrap is unwrapped before returning.
func (in *Inspector) bindBoolCell(id string, f InspectorField, opts []string, display string, bound bool) core.Widget {
	current, _ := in.fieldCurrent(f).(bool)
	nodeID, field := in.node.ID, f.Name
	options := append([]string{}, opts...)
	if bound && display != "" && !slices.Contains(options, display) {
		options = append(options, display)
	}
	pickCurrent := ""
	if bound {
		pickCurrent = display
	}
	cell := NewInspectorBindBoolCell(id)
	cell.SetChecked(current)
	cell.SubscribeCheck(func(on bool) { in.setProp(field, on) })
	cell.SetOptions(options)
	cell.SetPickValue(pickCurrent)
	cell.SubscribePick(func(value string) {
		in.dismissBindPopover()
		in.onCommitField(nodeID, field, value)
	})
	return cell.Inner()
}

// bindIntCell renders a whole-number property's value cell when the host
// offers bind options for it: the static number editor beside a column
// picker, so one row owns both the literal and the binding (the
// bindBoolCell shape with a number editor in the checkbox's place). Typing
// a number writes the static int through setProp (no source reload, so it
// never steals focus); blank deletes the prop (0 is the absent default);
// picking an int column or ƒ binds through onCommitField; clearing the
// picker unbinds. A bound value the offered set no longer holds rides at
// the end, ungrouped — never silently dropped.
//
// The row skeleton (number editor + picker) is the InspectorBindIntCell
// card (declared in inspector_bind_int_cell.glimmer.go); per-row
// variability rides the setters below. The card is a Build owner only —
// the row keeps its plain *core.BaseWidget runtime type and historical ids
// (existing row and pages tests assert both), so the inner wrap is
// unwrapped before returning.
func (in *Inspector) bindIntCell(id string, f InspectorField, opts []string, display string, bound bool) core.Widget {
	nodeID, field := in.node.ID, f.Name
	options := append([]string{}, opts...)
	if bound && display != "" && !slices.Contains(options, display) {
		options = append(options, display)
	}
	pickCurrent := ""
	if bound {
		pickCurrent = display
	}
	cell := NewInspectorBindIntCell(id)
	// Seed before registering the commit: the editor's wire fires on every
	// SetText, so this order keeps the seed from firing a spurious write.
	cell.SetStaticText(numberText(in.fieldCurrent(f)))
	cell.SetOnStatic(func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			in.deleteProp(field)
			return
		}
		if n, err := strconv.Atoi(text); err == nil {
			in.setProp(field, n)
		}
	})
	cell.SetOptions(options)
	cell.SetPickValue(pickCurrent)
	cell.SetOnPick(func(value string) {
		in.dismissBindPopover()
		in.onCommitField(nodeID, field, value)
	})
	return cell.Inner()
}

// boundTooltip explains a bound cell: what feeds it and which scope owns
// the binding, so a child points at where it is configured.
func (in *Inspector) boundTooltip(nodeID, display string) string {
	what := fmt.Sprintf("record column %q", display)
	if strings.HasPrefix(display, "ƒ ") {
		what = fmt.Sprintf("function %q", strings.TrimPrefix(display, "ƒ "))
	}
	if in.onFieldScope != nil {
		if target, table := in.onFieldScope(nodeID); target != "" {
			where := fmt.Sprintf("record scope %s", target)
			if table != "" {
				where = fmt.Sprintf("record scope %s (%s)", target, table)
			}
			return fmt.Sprintf("Bound to %s by %s — click to change it, or clear the field to unbind.", what, where)
		}
	}
	return fmt.Sprintf("Bound to %s by the enclosing record scope — click to change it, or clear the field to unbind.", what)
}

// bindStringCell is the free-solo combo for a bindable string property:
// the host's columns and ƒ functions as options grouped under Record and
// Function headers, the bound display (or the static text) as the value.
// Typing a literal sets the static value; picking an option binds (an
// exact match with a column name binds — there is no other way to read
// it). A binding the offered set no longer holds rides at the end,
// ungrouped — never silently dropped. Clearing fires Changed with "".
//
// Provenance in the list rides on the group headers: option strings
// cannot carry per-span faces, so there is no per-option mark to match
// the field's italic r. The ƒ prefix on function labels is the values
// themselves, unchanged.
func bindStringCell(id, current, stale string, bound bool, opts []string, commit func(string)) *inputs.ComboBox {
	options := append([]string{}, opts...)
	if bound && stale != "" && !slices.Contains(options, stale) {
		options = append(options, stale)
	}
	cb := inputs.NewComboBox(id, options)
	cb.SetComboVariant(inputs.ComboFreeSolo)
	cb.GroupBy = bindOptionGroup
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.SetValue(current)
	cb.SetFixedSize(valueColW, 0)
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) { commit(ev.Value) })
	return cb
}

// bindOptionGroup files a bind-combo option under its provenance header:
// ƒ functions under Function, columns under Record. Stale values
// classify by the same rule, so a dropped function never reads as a
// column.
func bindOptionGroup(_ int, value string) string {
	if strings.HasPrefix(value, "ƒ ") {
		return "Function"
	}
	if value != "" {
		return "Record"
	}
	return ""
}

// bindIconCell is the bind combo for a bindable icon property: the icon
// picker's own vocabulary (static icons stay settable) plus the host's
// columns/ƒ under a "Record" subheader. Committing a column/ƒ binds; an
// icon name sets the static icon; "(none)" commits "" (unbinds when bound,
// clears the static icon otherwise).
func bindIconCell(id, current, stale string, bound bool, opts []string, commit func(string)) *inputs.ComboBox {
	options := append([]string{iconNone}, opts...)
	if bound && stale != "" && !slices.Contains(options, stale) {
		options = append(options, stale)
	}
	inOpts := make(map[string]bool, len(options))
	for _, o := range options {
		inOpts[o] = true
	}
	options = append(options, iconNameOptions()[1:]...)
	cb := inputs.NewComboBox(id, options)
	cb.SetComboVariant(inputs.ComboAutocomplete)
	cb.GroupBy = func(_ int, value string) string {
		if inOpts[value] && value != iconNone {
			return "Record"
		}
		if value != iconNone {
			return "Icons"
		}
		return ""
	}
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.SetValue(current)
	cb.SetFixedSize(valueColW, 0)
	cb.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		name := ev.Value
		if name == iconNone {
			name = ""
		}
		commit(name)
	})
	return cb
}

// featuresRows enumerates the capability toggles the selected variant
// surfaces (VariantFields filtered to the Features group) as rows:
// [feature name | value editor]. Same row shape as the Fields tree under
// fe:-prefixed keys so the two trees never share row identities.
func (in *Inspector) featuresRows() []inputs.PropertyRow {
	if in.node == nil || in.node.Type == sourcetrip.OpaqueType {
		return nil
	}
	base := in.node.Type
	variant := in.currentVariantName()
	fields := VariantFields(base, variant, in.effValues)
	// The document root is a layout host whatever its type. A project root
	// like MainPage has no catalog entry, so VariantFields yields nothing —
	// surface the Container Layout row here, since LayoutKind is a feature.
	// A root that already carries LayoutKind (a Container root) keeps its
	// own row; nested project widgets are opaque atoms and must not gain one.
	if in.isRoot {
		hasLayout := false
		for _, f := range fields {
			if f.Name == "LayoutKind" {
				hasLayout = true
				break
			}
		}
		if !hasLayout {
			if lf, ok := rootLayoutInspectorField(); ok {
				fields = append([]InspectorField{lf}, fields...)
			}
		}
	}
	if vf, ok := in.visibleField(); ok {
		fields = append(fields, vf)
	}
	schema := in.schemaFields() // enum option vocabulary, by field name
	rows := make([]inputs.PropertyRow, 0, len(fields))
	validation := hasValidationFields(fields)
	var validationFields []InspectorField
	for _, f := range fields {
		f := f
		if f.Group != "Features" {
			continue // data and style render in their own trees
		}
		if in.fieldInertHere(f) {
			continue // the field does nothing in this instance's state — no dead controls
		}
		if validation && validationFieldNames[f.Name] {
			validationFields = append(validationFields, f) // grouped under their heading below
			continue
		}
		rows = append(rows, in.fieldProperty("fe", f, schema[f.Name]))
	}
	if len(validationFields) > 0 {
		rows = append(rows, inputs.PropertyRow{Key: "ip-validation-hdr", Kind: inputs.PropertySection, Label: "Validation"})
		for _, f := range validationFields {
			sf := schema[f.Name]
			row := in.fieldProperty("fe", f, sf)
			switch f.Name {
			case "ValidationMessage":
				// The grid has no placeholder: the tooltip names the default
				// message the field shows when this is blank.
				label, _ := in.node.Props["Label"].(string)
				def := "Required"
				if strings.TrimSpace(label) != "" {
					def = label + " is required"
				}
				row.Field.Doc = fmt.Sprintf("Blank shows %q.", def)
			case "ValidateOn":
				if len(sf.EnumOptions) == len(validateOnLabels) {
					opts := make([]catalog.FieldOption, len(validateOnLabels))
					for i, l := range validateOnLabels {
						opts[i] = catalog.FieldOption{Label: l, Value: sf.EnumOptions[i].Name}
					}
					row.Field.Options = opts
					row.Field.Default = sf.EnumOptions[0].Name
					row.Value = sf.EnumOptions[max(enumIndexOf(sf, in.fieldCurrent(f)), 0)].Name
				}
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// validationFieldNames are the catalog fields the Validation block groups.
var validationFieldNames = map[string]bool{"Required": true, "ValidationMessage": true, "ValidateOn": true}

// hasValidationFields reports whether fields carry the field-validation set:
// a widget whose catalog declares ValidationMessage is a form field.
func hasValidationFields(fields []InspectorField) bool {
	for _, f := range fields {
		if f.Name == "ValidationMessage" {
			return true
		}
	}
	return false
}

// validateOnLabels are the Validate on segments, in ValidateTrigger order.
var validateOnLabels = []string{"Save", "Blur and save"}

// editableIsDead reports whether the generic Editable row would do nothing for
// the selection: a table with declared columns edits per column (Editor), so
// the Tree-wide switch is not offered there. A list with no columns keeps it.
func (in *Inspector) editableIsDead() bool {
	if in.node == nil {
		return false
	}
	switch in.node.Type {
	case "Tree", "Table", "List":
		return len(nodeops.AsInterfaceSlice(in.node.Props["Columns"])) > 0
	}
	return false
}

// fieldInertHere reports whether a field does nothing for the selected node in
// its current state, and so must not be offered (CLAUDE.md §4, no dead
// controls). A variant's Show list can hide a field the variant fixes; this is
// the other axis — a field whose relevance depends on a sibling field's value on
// this very instance.
//
// TextInput's MinRows / MaxRows bound the height of a multi-line box and are
// read only when Multiline is on; on a single-line field, typing a row count
// changes nothing at all.
func (in *Inspector) fieldInertHere(f InspectorField) bool {
	if in.node == nil {
		return false
	}
	if f.Name == "Editable" && in.editableIsDead() {
		return true
	}
	if in.node.Type == "TextInput" && (f.Name == "MinRows" || f.Name == "MaxRows") {
		return !in.multilineNow()
	}
	return false
}

// multilineNow reports the selected node's effective Multiline value: the
// authored prop when set, else what the node's variant resolves it to.
func (in *Inspector) multilineNow() bool {
	if in.node != nil {
		if v, ok := in.node.Props["Multiline"].(bool); ok {
			return v
		}
	}
	v, _ := in.effValues["Multiline"].(bool)
	return v
}

// ── Sizing rows ──────────────────────────────────────────────────────────────

// sizingRows are the per-instance size-override rows appended to the Fields
// table: a Fixed Width / Fixed Height (each pins Min==Max on that axis; blank =
// auto) and a Stretch weight per axis (distributes leftover space along the
// parent layout'selectAWidget axis). They persist under node.Props["hints"], the same
// sub-map sourcetrip.emitHintsProps round-trips and applyHintsProps mirrors onto
// the live widget. The designer only ever chooses a fixed size or a stretch
// weight — intrinsic min/preferred/max stay the widget'selectAWidget own concern (CLAUDE.md
// §4 "Widgets own their size hints").
//
// A single-line field (TextInput / NumberInput) is fixed-height, so a fixed
// height or vertical stretch would be a dead control; only Width + horizontal
// stretch are offered for it.
//
// A widget that sizes its height in text rows (an Editor's Min rows / Max rows)
// drops Fixed Height for the same reason: rows and a pixel height are ONE
// control in two units — rows resolve to the same Hints.Min.H / Max.H a fixed
// height pins — and the pixel one silently wins, so offering both would let an
// author set a row policy that does nothing. Stretch V stays: it is the "fill
// the parent" instruction, which outranks the row cap by design.
//
// A node that ALREADY carries a fixed height keeps the row, so a pin saved
// before the widget grew a row policy stays visible and clearable — hiding it
// would leave the editor stuck at that height with no control that reaches it.
func (in *Inspector) sizingRows() []inputs.PropertyRow {
	if in.node == nil {
		return nil
	}
	type spec struct{ label, key string }
	specs := []spec{
		{"Fixed Width", "fixedW"},
		{"Fixed Height", "fixedH"},
		{"Stretch H", "stretchH"},
		{"Stretch V", "stretchV"},
	}
	switch {
	case in.isSingleLineField():
		specs = []spec{{"Fixed Width", "fixedW"}, {"Stretch H", "stretchH"}}
	case authorsHeightInRows(in.node.Type) && in.hintCurrent("fixedH") == 0:
		specs = []spec{{"Fixed Width", "fixedW"}, {"Stretch H", "stretchH"}, {"Stretch V", "stretchV"}}
	}
	rows := make([]inputs.PropertyRow, 0, len(specs)+2)
	rows = append(rows, inputs.PropertyRow{Key: "ip-size-hdr", Kind: inputs.PropertySection, Label: "Size"})
	if _, liveCols, ok := in.autoGridParent(); ok {
		// The track decides the width, so Fixed Width and Stretch H would be
		// dead controls; Span is the horizontal control.
		kept := specs[:0:0]
		for _, sp := range specs {
			if sp.key != "fixedW" && sp.key != "stretchH" {
				kept = append(kept, sp)
			}
		}
		specs = kept
		rows = append(rows, in.spanRow(liveCols))
	}
	for _, sp := range specs {
		rows = append(rows, inputs.PropertyRow{
			Key:   data.Key("size:" + sp.key),
			Kind:  inputs.PropertyValue,
			Label: sp.label,
			Field: syntheticSpec(sp.key, sp.label, catalog.FieldInt, "0 = automatic."),
			Value: in.hintCurrent(sp.key),
		})
	}
	return rows
}

// isSingleLineField reports whether the selected node is a single-line input.
// Such fields are fixed-height, so the sizing rows offer only the horizontal
// controls — a vertical stretch or fixed height would be a dead control.
//
// Multiline is per-instance, not per-type: a TextInput with Multiline on grows
// with its rows and is the one shape that genuinely needs a height and a
// vertical stretch, so keying this off the type alone withheld the two controls
// exactly where they were wanted.
func (in *Inspector) isSingleLineField() bool {
	if in.node == nil {
		return false
	}
	switch in.node.Type {
	case "NumberInput":
		return true
	case "TextInput":
		return !in.multilineNow()
	}
	return false
}

// authorsHeightInRows reports whether nodeType sizes its own height in text
// rows rather than pixels — it surfaces a Max rows field, so the Fields table
// already carries the height control and the Size section must not offer a
// competing one. Read from the catalog rather than a type list, so a widget
// that gains row bounds needs no edit here.
func authorsHeightInRows(nodeType string) bool {
	w, ok := catalog.Get(nodeType)
	if !ok {
		return false
	}
	for _, f := range w.AllFields() {
		if f.Name == "MaxRows" {
			return true
		}
	}
	return false
}

// hintCurrent reads one hints override as an int; 0 (auto/unset) when absent.
func (in *Inspector) hintCurrent(key string) int {
	if in.node == nil || in.node.Props == nil {
		return 0
	}
	hm, _ := in.node.Props[nodeHintsKey].(map[string]interface{})
	switch v := hm[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

// setHint writes one hints override (creating the sub-map on demand) and commits.
// A blank or non-positive value clears the key — 0 means auto in SizeHints — and
// an emptied sub-map is dropped entirely so a cleared override leaves no trace to
// round-trip.
func (in *Inspector) setHint(key, text string) {
	if in.node == nil {
		return
	}
	if in.node.Props == nil {
		in.node.Props = map[string]interface{}{}
	}
	hm, _ := in.node.Props[nodeHintsKey].(map[string]interface{})
	if hm == nil {
		hm = map[string]interface{}{}
		in.node.Props[nodeHintsKey] = hm
	}
	if n, err := strconv.Atoi(text); err == nil && n > 0 {
		hm[key] = n
	} else {
		delete(hm, key)
	}
	if len(hm) == 0 {
		delete(in.node.Props, nodeHintsKey)
	}
	in.fireChange()
}

// windowRows are the MainWidget root's Window rows in the Layout grid: the
// app-window width, height, and fullscreen choice from the open project's
// configs/window.json. They render only for a MainWidget root with a project
// directory to save to — anywhere else they would be dead controls. Edits
// (applyLayoutEdit) save the file immediately; the doc itself is untouched,
// so no source reload steals focus.
func (in *Inspector) windowRows() []inputs.PropertyRow {
	if in.node == nil || !in.isRoot || in.node.Type != "MainWidget" || in.WindowDir == "" {
		return nil
	}
	cfg := windowconfig.Load(in.WindowDir)
	return []inputs.PropertyRow{
		{Key: "ip-window-hdr", Kind: inputs.PropertySection, Label: "Window"},
		{Key: "window:width", Kind: inputs.PropertyValue, Label: "Window Width",
			Field: syntheticSpec("WindowWidth", "Window Width", catalog.FieldInt, ""), Value: cfg.Width},
		{Key: "window:height", Kind: inputs.PropertyValue, Label: "Window Height",
			Field: syntheticSpec("WindowHeight", "Window Height", catalog.FieldInt, ""), Value: cfg.Height},
		{Key: "window:fullscreen", Kind: inputs.PropertyValue, Label: "Fullscreen",
			Field: syntheticSpec("WindowFullscreen", "Fullscreen", catalog.FieldBool, ""), Value: cfg.Fullscreen},
	}
}

// colorValueOf coerces a colour field's value (a stored ColorValue string, or
// the typed theme.ColorValue) for a ColorField.
func colorValueOf(v any) theme.ColorValue {
	switch t := v.(type) {
	case theme.ColorValue:
		return t
	case string:
		if cv, ok := theme.ParseColorValue(t); ok {
			return cv
		}
	}
	return theme.ColorValue{}
}

// dimValueOf coerces a dimension field's value to the pixels the cell edits.
func dimValueOf(v any) int {
	switch t := v.(type) {
	case theme.DimValue:
		return t.Literal
	case int:
		return t
	case float64:
		return int(t)
	case string:
		if n, err := strconv.Atoi(t); err == nil {
			return n
		}
	}
	return 0
}

// deleteProp removes one authored prop on the bound node and commits.
func (in *Inspector) deleteProp(name string) {
	if in.node == nil {
		return
	}
	delete(in.node.Props, storagePropKey(name))
	in.fireChange()
}

// enumIndexOf is the option a value selects: an option Name (prop form), else
// the typed enum value matched by ordinal, else the first option.
func enumIndexOf(sf widgetschema.Field, v any) int {
	if name, ok := v.(string); ok {
		for i, o := range sf.EnumOptions {
			if o.Name == name {
				return i
			}
		}
	}
	if ord, ok := enumcodec.Ordinal(sf.GoType, v); ok {
		for i, o := range sf.EnumOptions {
			if int(o.Value) == ord {
				return i
			}
		}
	}
	return 0
}

// fieldCurrent is the field'selectAWidget value for the bound instance: the authored
// node.Props value when present, else the value the variant resolves it to
// (its override, else the field default) — the node.Props ← variant ← default
// chain the designer'selectAWidget renderField reads.
func (in *Inspector) fieldCurrent(f InspectorField) any {
	if in.node != nil {
		if v, ok := in.node.Props[storagePropKey(f.Name)]; ok {
			return v
		}
	}
	return f.Value
}

// storagePropKey maps an inspector field name to the node.Props key it
// persists under. It'selectAWidget identity for almost every field; LayoutKind is the
// exception. The layout-host round-trip (sourcetrip'selectAWidget emit/apply, the canvas'selectAWidget
// drop/convert logic) has always keyed a host'selectAWidget engine kind as the lowercase
// "layout" prop, shared across Container / Dialog / Accordion. The inspector
// field is named "LayoutKind" so it lines up with the method-backed widget-
// schema field (and its enum options), but it reads and writes that shared
// "layout" key rather than minting a parallel "LayoutKind" prop nothing else
// consumes.
func storagePropKey(fieldName string) string {
	if fieldName == "LayoutKind" {
		return "layout"
	}
	return fieldName
}

// setProp writes one authored prop on the bound node and commits. It does NOT
// reload the source — a reload would rebuild the row under the cursor and steal
// a text field'selectAWidget focus mid-edit (the same reason configure_data'selectAWidget setColumnProp
// commits data-only).
func (in *Inspector) setProp(name string, v any) {
	if in.node == nil {
		return
	}
	if in.node.Props == nil {
		in.node.Props = map[string]interface{}{}
	}
	prevGrid := in.node.Props["layout"] == "Grid"
	in.node.Props[storagePropKey(name)] = v
	if name == "LayoutKind" {
		nowGrid := v == "Grid"
		if nowGrid {
			in.seedGridProps()
		}
		in.fireChange()
		if nowGrid != prevGrid {
			in.layoutSrc.Reload() // the Grid rows appear or go
		}
		return
	}
	in.fireChange()
}

// ── Style source ─────────────────────────────────────────────────────────────

// styleRows enumerates the selected widget's style slots as editable Style-tree
// rows. Every widget's style is ordinary theme.ColorValue / theme.DimValue FIELDS
// now (the unified model), so this delegates to styleFieldRows: the tree shows the
// style fields the variant opts into the inspector, editing each as a per-instance
// override through OnPropertyEdited. A widget with no style field opted in
// yields no rows (refreshStyleVisibility then hides the section — no dead control).
func (in *Inspector) styleRows() []inputs.PropertyRow {
	if in.node == nil || in.node.Type == sourcetrip.OpaqueType {
		return nil
	}
	return in.styleFieldRows(in.node.Type)
}

// styleFieldRows renders a non-themeable widget's opted-in style fields
// (theme.ColorValue / theme.DimValue) as editable Style-tree rows — the unified
// model, where a colour is an ordinary field. Only the fields the variant's Show
// list surfaces appear (VariantFields already applied that filter, and the Fields
// tree skips these), so an Alert with no style opted-in yields an empty section
// (refreshStyleVisibility then hides it — no dead control). Editing writes the
// per-instance override to node.Props through OnPropertyEdited, exactly as a
// content field does.
// optedInStyleFields returns the selected node's style fields (theme.ColorValue /
// theme.DimValue) that its variant's Show list surfaces — the Style tree's content
// for a non-themeable widget. Empty when the widget has no style field opted in.
func (in *Inspector) optedInStyleFields() []InspectorField {
	if in.node == nil {
		return nil
	}
	fields := VariantFields(in.node.Type, in.currentVariantName(), in.effValues)
	out := fields[:0:0]
	for _, f := range fields {
		if f.Group == "Style" {
			out = append(out, f)
		}
	}
	return out
}

func (in *Inspector) styleFieldRows(base string) []inputs.PropertyRow {
	fields := in.optedInStyleFields()
	schema := widgetschemaFieldsFor(base)
	rows := make([]inputs.PropertyRow, 0, len(fields))
	for _, f := range fields {
		rows = append(rows, in.fieldProperty("s", f, schema[f.Name]))
	}
	return rows
}

// numberText renders an int/float value without a trailing ".000000" so a
// number field re-seeds cleanly.
func numberText(v any) string {
	switch n := v.(type) {
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(n), 'f', -1, 64)
	case int:
		return strconv.Itoa(n)
	case int64:
		return strconv.FormatInt(n, 10)
	}
	return fmt.Sprintf("%v", v)
}

// ── Grid layout rows ─────────────────────────────────────────────────────────

const (
	gridMinColKey  = "minCol"
	gridColsKey    = "cols"
	gridGapKey     = "spacing"
	gridSpanKey    = "span"
	gridDefaultMin = "space:55" // 220dp at base 4: the sheet's minimum column
	gridDefaultGap = "space:4"
)

// seedGridProps makes a freshly picked Grid fit its width: a node with neither
// minCol nor cols gets minCol space:55 and, when spacing is absent, space:4.
// A node that already chose a mode is left alone.
func (in *Inspector) seedGridProps() {
	p := in.node.Props
	if _, ok := p[gridMinColKey]; ok {
		return
	}
	if _, ok := p[gridColsKey]; ok {
		return
	}
	p[gridMinColKey] = gridDefaultMin
	if _, ok := p[gridGapKey]; !ok {
		p[gridGapKey] = gridDefaultGap
	}
}

// isGridHost reports whether the bound node is a layout host wearing a Grid.
func (in *Inspector) isGridHost() bool {
	if in.node == nil || in.node.Type == sourcetrip.OpaqueType {
		return false
	}
	s, _ := in.node.Props["layout"].(string)
	return s == "Grid"
}

// gridFit reports whether the bound Grid is in auto-fit mode (has minCol).
func (in *Inspector) gridFit() bool {
	_, ok := in.node.Props[gridMinColKey]
	return ok
}

// liveGrid returns the live grid layout of the bound node, or nil.
func (in *Inspector) liveGrid() (*layout.GridLayout, core.Widget) {
	if in.liveFor == nil || in.node == nil {
		return nil, nil
	}
	w := in.liveFor(in.node.ID)
	if w == nil || w.Base() == nil {
		return nil, nil
	}
	g, _ := w.Base().LayoutEngine().(*layout.GridLayout)
	return g, w
}

// spaceProp reads a SpaceValue-encoded prop (a "space:n" or bare px string, or
// a legacy int), falling back to def.
func (in *Inspector) spaceProp(key string, def theme.SpaceValue) theme.SpaceValue {
	switch v := in.node.Props[key].(type) {
	case string:
		if sv, ok := theme.ParseSpaceValue(v); ok {
			return sv
		}
	case int:
		return theme.SpaceValueForPx(v, theme.Active().Tokens)
	case float64:
		return theme.SpaceValueForPx(int(v), theme.Active().Tokens)
	}
	return def
}

// storeSpace is the persisted form of a picked spacing: a rung stays units; a
// Custom px that is a whole number of base units is stored as units so the
// file stays theme-following; any other px stays raw (the escape hatch).
func storeSpace(v theme.SpaceValue) string {
	if v.Raw {
		if unit := theme.Active().Tokens.Space(1); unit > 0 && v.Px > 0 && v.Px%unit == 0 {
			return theme.UnitsSpace(float64(v.Px / unit)).String()
		}
	}
	return v.String()
}

// gridModeLabels are the Columns mode choices: auto-fit, then fixed.
var gridModeLabels = []string{"Fit to width", "Fixed"}

// gridRows are the Grid container's rows: the Columns mode, then Min column
// width (fit, with the live fit beneath it) or Column count (fixed), then Gap.
func (in *Inspector) gridRows() []inputs.PropertyRow {
	if !in.isGridHost() {
		return nil
	}
	fit := in.gridFit()
	mode := gridModeLabels[1]
	if fit {
		mode = gridModeLabels[0]
	}
	rows := []inputs.PropertyRow{
		{Key: "ip-grid-hdr", Kind: inputs.PropertySection, Label: "Grid"},
		{Key: "grid:mode", Kind: inputs.PropertyValue, Label: "Columns",
			Field: syntheticSpec("mode", "Columns", catalog.FieldEnum, "", gridModeLabels...), Value: mode},
	}
	if fit {
		rows = append(rows, inputs.PropertyRow{Key: "grid:minCol", Kind: inputs.PropertyValue, Label: "Min column width",
			Field: syntheticSpec(gridMinColKey, "Min column width", catalog.FieldFloat, "In spacing units."),
			Value: spaceUnits(in.spaceProp(gridMinColKey, theme.UnitsSpace(55)))})
		if c := in.gridCaption(); c != "" {
			rows = append(rows, inputs.PropertyRow{Key: "grid:fit", Kind: inputs.PropertyNote, Label: "Fits", Note: c})
		}
	} else {
		rows = append(rows, inputs.PropertyRow{Key: "grid:cols", Kind: inputs.PropertyValue, Label: "Column count",
			Field: syntheticSpec(gridColsKey, "Column count", catalog.FieldInt, ""),
			Value: intPropOr(in.node.Props[gridColsKey], 2)})
	}
	rows = append(rows, inputs.PropertyRow{Key: "grid:gap", Kind: inputs.PropertyValue, Label: "Gap",
		Field: syntheticSpec(gridGapKey, "Gap", catalog.FieldFloat, "In spacing units."),
		Value: spaceUnits(in.spaceProp(gridGapKey, theme.UnitsSpace(2)))})
	return rows
}

// layoutRows are the Layout grid's rows: Grid, Size, then Window. None with
// no selection or an opaque one.
func (in *Inspector) layoutRows() []inputs.PropertyRow {
	if in.node == nil || in.node.Type == sourcetrip.OpaqueType {
		return nil
	}
	rows := in.gridRows()
	// Per-instance size overrides apply to every widget (they live on the
	// shared BaseWidget).
	rows = append(rows, in.sizingRows()...)
	// The MainWidget root's window choice is project configuration
	// (configs/window.json), not a widget prop — but it surfaces here, with
	// the rest of the layout, rather than in a bespoke inspector section.
	rows = append(rows, in.windowRows()...)
	return rows
}

// applyLayoutEdit commits an edit of a Layout grid row and reports whether
// the key was one (every size:, grid: and window: key is, refused or not).
// Out-of-range values are refused: nothing changes and no change fires.
func (in *Inspector) applyLayoutEdit(ev inputs.PropertyEdited) bool {
	group, key, ok := strings.Cut(string(ev.Key), ":")
	if !ok {
		return false
	}
	switch group {
	case "size":
		if key == "span" {
			switch l, _ := ev.Value.(string); l {
			case "Full":
				in.setHintInt(gridSpanKey, -1)
			case "1":
				in.setHintInt(gridSpanKey, 0)
			default:
				if n, err := strconv.Atoi(l); err == nil && n > 1 {
					in.setHintInt(gridSpanKey, n)
				}
			}
			return true
		}
		n, ok := ev.Value.(int)
		if !ok || n < 0 {
			return true
		}
		if n == 0 {
			in.setHint(key, "")
		} else {
			in.setHint(key, strconv.Itoa(n))
		}
		return true
	case "grid":
		switch key {
		case "mode":
			in.setGridMode(ev.Value == gridModeLabels[0])
		case gridMinColKey, "gap":
			u, ok := ev.Value.(float64)
			if !ok || (key == gridMinColKey && u <= 0) || u < 0 {
				return true
			}
			prop := gridMinColKey
			if key == "gap" {
				prop = gridGapKey
			}
			in.setGridSpace(prop, theme.UnitsSpace(u))
		case gridColsKey:
			n, ok := ev.Value.(int)
			if !ok || n < 1 || n > 12 || in.node.Props == nil {
				return true
			}
			in.node.Props[gridColsKey] = n
			in.fireChange()
		}
		return true
	case "window":
		if in.WindowDir == "" {
			return true
		}
		cfg := windowconfig.Load(in.WindowDir)
		switch key {
		case "width", "height":
			n, ok := ev.Value.(int)
			if !ok || n <= 0 {
				return true
			}
			if key == "width" {
				cfg.Width = n
			} else {
				cfg.Height = n
			}
		case "fullscreen":
			on, ok := ev.Value.(bool)
			if !ok {
				return true
			}
			cfg.Fullscreen = on
		default:
			return true
		}
		_ = windowconfig.Save(in.WindowDir, cfg)
		in.fireChange()
		return true
	}
	return false
}

// setGridMode switches the bound Grid between auto-fit and fixed columns:
// Fit writes minCol (the current one or space:55) and drops cols; Fixed writes
// cols (the live column count, at least 1) and drops minCol.
func (in *Inspector) setGridMode(fit bool) {
	if in.node == nil || in.node.Props == nil || fit == in.gridFit() {
		return
	}
	p := in.node.Props
	if fit {
		if _, ok := p[gridMinColKey]; !ok {
			p[gridMinColKey] = gridDefaultMin
		}
		delete(p, gridColsKey)
	} else {
		n := 2
		if g, _ := in.liveGrid(); g != nil {
			n = max(1, g.Columns())
		}
		p[gridColsKey] = n
		delete(p, gridMinColKey)
	}
	in.fireChange()
	in.layoutSrc.Reload() // Column count and Min column width swap rows
}

// setGridSpace stores a SpaceField pick under key (minCol or spacing). A
// Custom px of zero or less is ignored for the minimum column: a column needs
// width.
func (in *Inspector) setGridSpace(key string, v theme.SpaceValue) {
	if in.node == nil {
		return
	}
	if key == gridMinColKey && v.Raw && v.Px <= 0 {
		return
	}
	if in.node.Props == nil {
		in.node.Props = map[string]interface{}{}
	}
	in.node.Props[key] = storeSpace(v)
	in.fireChange()
}

// gridCaption is the Min column width helper text: the live column count and
// the container's inner width (after padding), "3 columns at 712 px". Empty without a live grid.
func (in *Inspector) gridCaption() string {
	g, w := in.liveGrid()
	if g == nil {
		return ""
	}
	n := g.Columns()
	noun := "columns"
	if n == 1 {
		noun = "column"
	}
	pad := render.StyleOrDefault(w.Base().EffectiveStyle()).Padding
	inner := max(0, w.Base().Bounds().W-pad.Left-pad.Right)
	return fmt.Sprintf("%d %s at %d px", n, noun, inner)
}

func intPropOr(v any, def int) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return def
}

// autoGridParent reports whether the bound node sits in an auto-fit grid, and
// that grid's live column count.
func (in *Inspector) autoGridParent() (parent *models.NodeJSON, liveCols int, ok bool) {
	if in.node == nil || in.gridParentFor == nil {
		return nil, 0, false
	}
	p, cols := in.gridParentFor(in.node.ID)
	if p == nil {
		return nil, 0, false
	}
	if l, _ := p.Props["layout"].(string); l != "Grid" {
		return nil, 0, false
	}
	if _, fit := p.Props[gridMinColKey]; !fit {
		return nil, 0, false
	}
	return p, cols, true
}

// spanRow is the Span choice of a child of an auto-fit grid: 1..k then Full,
// k = max(2, live columns − 1, the authored span).
func (in *Inspector) spanRow(liveCols int) inputs.PropertyRow {
	cur := in.hintCurrentInt(gridSpanKey)
	k := max(2, liveCols-1, cur)
	labels := make([]string, 0, k+1)
	for i := 1; i <= k; i++ {
		labels = append(labels, strconv.Itoa(i))
	}
	labels = append(labels, "Full")
	active := 0
	switch {
	case cur < 0:
		active = k
	case cur > 0:
		active = cur - 1
	}
	return inputs.PropertyRow{Key: "size:span", Kind: inputs.PropertyValue, Label: "Span",
		Field: syntheticSpec("span", "Span", catalog.FieldEnum, "", labels...), Value: labels[active]}
}

// hintCurrentInt is hintCurrent without the "positive only" reading: a span of
// -1 (Full) is a value.
func (in *Inspector) hintCurrentInt(key string) int {
	if in.node == nil || in.node.Props == nil {
		return 0
	}
	hm, _ := in.node.Props[nodeHintsKey].(map[string]interface{})
	return intPropOr(hm[key], 0)
}

// setHintInt writes one signed hints value; 0 clears the key (and an emptied
// sub-map goes with it).
func (in *Inspector) setHintInt(key string, n int) {
	if in.node == nil {
		return
	}
	if in.node.Props == nil {
		in.node.Props = map[string]interface{}{}
	}
	hm, _ := in.node.Props[nodeHintsKey].(map[string]interface{})
	if hm == nil {
		hm = map[string]interface{}{}
		in.node.Props[nodeHintsKey] = hm
	}
	if n == 0 {
		delete(hm, key)
	} else {
		hm[key] = n
	}
	if len(hm) == 0 {
		delete(in.node.Props, nodeHintsKey)
	}
	in.fireChange()
}
