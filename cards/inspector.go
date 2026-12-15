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

	fieldsSrc      *rowFuncSource // Tree1 ← FieldsSource: one row per surfaced data field
	featuresSrc    *rowFuncSource // Tree8 ← FeaturesSource: one row per surfaced feature
	styleSrc       *rowFuncSource // Tree7 ← StyleSource: one row per style slot
	descendantsSrc *rowFuncSource // Tree9 ← DescendantsSource: one row per descendant-addressed field

	// onFieldBound asks the host whether the bound node's property is
	// record-bound, returning the display text (column name or ƒ label).
	// Nil means no host reader — every row renders its static editor.
	onFieldBound func(nodeID, field string) (label string, bound bool)
	// onFieldScope reports the enclosing record scope for a bound
	// property — the scope container's id and table — so bound cells can
	// point at where the binding is configured. Nil without a host
	// reader; the tooltip then stays generic.
	onFieldScope func(nodeID string) (target, table string)
	// editingBind marks bound cells the user opened for editing: clicking
	// a readonly provenance row swaps it for its bind combo (pick another
	// column/ƒ, or clear the field to unbind). Keyed nodeID+"\x00"+field;
	// cleared on every SetSelection and on commit.
	editingBind map[string]bool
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

// reloadSources re-pages the four field tables after a structural edit.
func (in *Inspector) reloadSources() {
	in.fieldsSrc.Reload()
	in.featuresSrc.Reload()
	in.styleSrc.Reload()
	in.descendantsSrc.Reload()
}

// tightenConditionIndent gives the four field tables a compact nesting
// step: a field's conditions are one level deep, and the inspector column is
// narrow, so the default indent would cost every row its name.
func (in *Inspector) tightenConditionIndent() {
	for _, id := range []string{"Tree1", "Tree8", "Tree7", "Tree9"} {
		if tt, ok := core.FindByID(in, id).(*inputs.Tree); ok {
			tt.Indent = 3
			tt.HideRoot = true
		}
	}
}

// expandRow opens a field row by key in whichever table shows it.
func (in *Inspector) expandRow(key data.Key) {
	for _, id := range []string{"Tree1", "Tree8", "Tree7", "Tree9"} {
		if tt, ok := core.FindByID(in, id).(*inputs.Tree); ok && tt.ExpandKey(key) {
			return
		}
	}
}

// fieldRow is one field's table row: name (with the ⊕ when the field can take
// conditions) and value editor — or, once the field has conditions, the count,
// with the conditions and otherwise as its children (conditionKids).
func (in *Inspector) fieldRow(prefix string, f InspectorField, sf widgetschema.Field, valueCell core.Widget, record map[string]any) data.Row {
	key := data.Key(prefix + ":" + f.Name)
	label := nameLabel("ip-"+prefix+"-name-"+f.Name, f.Label)
	row := data.Row{Key: key, Label: f.Label, Record: record}
	fc := in.fieldConds()
	spec, specOK := catalog.FieldSpecFor(in.node.Type, f.Name)
	if fc == nil || !specOK || !conditionable(spec) {
		row.Cells = []core.Widget{label, valueCell}
		return row
	}
	seed := encodeConditionValue(spec, sf, in.fieldCurrent(f))
	add := fc.addButton("ip-"+prefix+"-add-"+f.Name, f.Name, key, seed)
	n := len(fc.get(f.Name))
	if n == 0 {
		row.Cells = []core.Widget{fc.nameCell("ip-"+prefix+"-nc-"+f.Name, label, add), valueCell}
		return row
	}
	row.HasKids = true
	row.Cells = []core.Widget{
		fc.nameCell("ip-"+prefix+"-nc-"+f.Name, label, add),
		valueLabel("ip-"+prefix+"-count-"+f.Name, conditionCountText(n)),
	}
	return row
}

// conditionKids serves a conditional field row's children: its conditions,
// each beside the field's own editor for the value it chooses, then otherwise.
func (in *Inspector) conditionKids(parent data.Key) []data.Row {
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
	spec, ok := catalog.FieldSpecFor(in.node.Type, name)
	if !ok {
		return nil
	}
	sf := widgetschemaFieldsFor(in.node.Type)[name]
	valueCell := func(id, value string, commit func(string)) core.Widget {
		return in.valueEditorCell(id, f, sf, decodeConditionValue(spec, value), func(v any) {
			commit(encodeConditionValue(spec, sf, v))
		})
	}
	return fc.childRows(name, parent, valueCell, in.fieldValueCell("ip-"+prefix+"-ow-"+name, f, sf))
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
	w.fieldsSrc = newHierRowFuncSource(w.FieldsSourceColumns(), w.fieldsRows, w.conditionKids)
	w.featuresSrc = newHierRowFuncSource(w.FeaturesSourceColumns(), w.featuresRows, w.conditionKids)
	w.styleSrc = newHierRowFuncSource(w.StyleSourceColumns(), w.styleRows, w.conditionKids)
	w.descendantsSrc = newHierRowFuncSource(w.DescendantsSourceColumns(), w.descendantsRows, w.conditionKids)
	w.Build() // bindData() (once bound in the designer) pages the sources here
	w.OverflowY = inputs.OverflowAuto
	w.wire()
	w.tightenConditionIndent()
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

// FieldsSource is the row source for the Fields table (Tree1): one row per field
// the selected node'selectAWidget variant surfaces — [field name | value editor]. It returns
// inputs.DataSource so the configure-data dialog discovers it by the func()
// inputs.DataSource signature and can bind a Tree to it.
func (in *Inspector) FieldsSource() inputs.DataSource { return in.fieldsSrc }

// StyleSource is the row source for the Style table (Tree7): one row per style
// slot the selected node's variant sets — [slot name | value].
func (in *Inspector) StyleSource() inputs.DataSource { return in.styleSrc }

// DescendantsSource is the row source for the Descendants table (Tree9):
// one row per descendant-addressed field the selected node's variant
// styles — [name | value editor]. Field names are plain (resolving
// through FieldSpecFor's kind fallback); row keys prefix "d:" so the
// tables never share row identities.
func (in *Inspector) DescendantsSource() inputs.DataSource { return in.descendantsSrc }

// DescendantsSourceColumns mirrors StyleSourceColumns: keep the body a plain
// `return []inputs.TreeColumn{ … }` literal so the AST scan
// (projectmethods.ScanRowSourceColumns) can extract Title / Field without
// running the code; Field names the data.Row.Record key each column reads.
func (in *Inspector) DescendantsSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Descendant", Field: "Descendant", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 90},
		{Title: "Value", Field: "Value", ValueKind: "string", Width: valueColW},
	}
}

// descendantsRows enumerates the selected node's descendant-addressed
// fields (VariantFields filtered to the Descendants group) as rows,
// grouped under one overline section per role. Row keys are "d:"+name —
// the conditionKids prefix split tolerates them, and names match
// inspectorFields so expansion resolves.
func (in *Inspector) descendantsRows() []data.Row {
	if in.node == nil || in.node.Type == sourcetrip.OpaqueType {
		return nil
	}
	base := in.node.Type
	variant := in.currentVariantName()
	fields := VariantFields(base, variant, in.effValues)
	schema := widgetschemaFieldsFor(base) // enum option vocabulary, by field name
	var rows []data.Row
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
			rows = append(rows, sectionRow("dsec-"+role, role))
		}
		record := map[string]any{"Descendant": f.Label, "Value": in.fieldCurrent(f)}
		rows = append(rows, in.fieldRow("d", f, schema[f.Name], in.fieldValueCell("ip-d-val-"+f.Name, f, schema[f.Name]), record))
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

// FieldsSourceColumns / StyleSourceColumns are the column layouts the two sources
// advertise via Columns() (a bound Tree adopts them) and, by naming convention,
// the *design-time* schema the binding wizard reads for its Columns step. Keep
// each body a plain `return []inputs.TreeColumn{ … }` literal so the AST scan
// (projectmethods.ScanRowSourceColumns) can extract Title / Field / CellType
// without running the code; Field names the data.Row.Record key each column reads.
func (in *Inspector) FieldsSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Field", Field: "Field", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 90},
		{Title: "Value", Field: "Value", Width: valueColW},
	}
}

func (in *Inspector) StyleSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Style", Field: "Style", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 90},
		{Title: "Value", Field: "Value", ValueKind: "string", Width: valueColW},
	}
}

// FeaturesSource is the row source for the Features table (Tree8): one row
// per capability toggle the selected node's variant surfaces —
// [feature name | value editor].
func (in *Inspector) FeaturesSource() inputs.DataSource { return in.featuresSrc }

// FeaturesSourceColumns mirrors FieldsSourceColumns: keep the body a plain
// `return []inputs.TreeColumn{ … }` literal so the AST scan
// (projectmethods.ScanRowSourceColumns) can extract it without running the
// code; Field names the data.Row.Record key each column reads.
func (in *Inspector) FeaturesSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Feature", Field: "Field", ValueKind: "string", Sizing: inputs.ColumnContent, MinWidth: 90},
		{Title: "Value", Field: "Value", Width: valueColW},
	}
}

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
	in.editingBind = nil // a new selection rebuilds every row; drop edit-mode
	in.recomputeEffective()
	in.setBodyVisible(node != nil)
	in.setAlertVisible(node == nil)
	in.refreshStyleVisibility()
	in.refreshFeaturesVisibility()
	in.refreshDescendantsVisibility()
	in.refreshHeader()
	in.refreshVariantCombo()
	in.fieldsSrc.Reload()
	in.featuresSrc.Reload()
	in.styleSrc.Reload()
	in.descendantsSrc.Reload()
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
	in.fieldsSrc.Reload()
	in.featuresSrc.Reload()
	in.styleSrc.Reload()
	in.descendantsSrc.Reload()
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
	if w := core.FindByID(in, "Tree7"); w != nil {
		w.Base().SetVisible(show)
	}
	// No filter-bar handling here: a Tree builds its bar lazily (ensureFilterBar)
	// and these trees never enable ShowFilter, so "<id>-filterbar" does not exist
	// to find. The branch that used to look for it was unreachable.
}

// refreshFeaturesVisibility hides the Features section (its tree) when the
// selected widget has nothing to show there — a data-only widget with no
// capability toggles. Everything else would be a dead, all-blank table.
func (in *Inspector) refreshFeaturesVisibility() {
	show := false
	if in.node != nil {
		show = len(in.featuresRows()) > 0
	}
	if w := core.FindByID(in, "Tree8"); w != nil {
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
	if w := core.FindByID(in, "Tree9"); w != nil {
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

// bodySectionIDs are the Fields / Features / Style / Descendants section
// widgets shown only when a widget is selected. With no selection they collapse (hidden children
// are dropped from layout) so the panel shows just the empty-state hint, not
// orphaned tables.
// The trees' filter bars are absent by construction — a Tree only builds one
// when ShowFilter is set, and these do not — so they are not listed.
var bodySectionIDs = []string{
	"Separator4", "Label3", "Tree1",
	"Tree8",
	"Separator5", "Label6", "Tree7",
	"Tree9",
}

func (in *Inspector) setBodyVisible(v bool) {
	for _, id := range bodySectionIDs {
		if w := core.FindByID(in, id); w != nil {
			w.Base().SetVisible(v)
		}
	}
	// The Fields/Style filter bars are conditional chrome: a bar shows only when
	// its tree'selectAWidget ShowFilter is on, and the inspector'selectAWidget field lists aren't
	// filterable. The loop above (they're in bodySectionIDs so they hide with the
	// section) would otherwise force them visible when showing — re-derive each
	// bar'selectAWidget own visibility instead so a non-filterable list keeps its bar hidden.
	if v {
		for _, id := range []string{"Tree1-filterbar", "Tree8-filterbar", "Tree7-filterbar"} {
			if fb, ok := core.FindByID(in, id).(*inputs.FilterBar); ok {
				fb.SyncVisibility()
			}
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

	// Compact the property tables: dense rows (a compact RowPadV) so the Small
	// row editors don't sit in a wide dead band. Leave CellPad at its default —
	// it resolves to Space(RowPadV), the same per-side value as the vertical
	// padding, so a field label's horizontal margin matches its vertical one
	// (uniform cell padding on all four sides). Set here, not in Build, because
	// garnish regenerates Build in place and wouldn't round-trip a per-instance
	// setting.
	for _, id := range []string{"Tree1", "Tree7", "Tree9"} {
		if tr, ok := core.FindByID(in, id).(*inputs.Tree); ok {
			tr.SetDense(true)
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
// as rows: [field name | value editor]. The value is the instance'selectAWidget — node.Props
// when authored, else the value the variant resolves it to — and editing it
// writes straight back to node.Props (the designer'selectAWidget node-centric model); the
// variant only decides which fields show. Record carries the field-keyed
// Field/Value the bound Tree'selectAWidget columns read.
func (in *Inspector) fieldsRows() []data.Row {
	if in.node == nil {
		return nil
	}
	if in.node.Type == sourcetrip.OpaqueType {
		return in.opaqueRows()
	}
	base := in.node.Type
	variant := in.currentVariantName()
	fields := VariantFields(base, variant, in.effValues)
	schema := widgetschemaFieldsFor(base) // enum option vocabulary, by field name
	if _, ok := schema["LayoutKind"]; !ok {
		if cs := widgetschemaFieldsFor("Container"); len(cs) > 0 {
			if sf, ok := cs["LayoutKind"]; ok {
				schema["LayoutKind"] = sf
			}
		}
	}
	rows := make([]data.Row, 0, len(fields))
	for _, f := range fields {
		f := f
		if f.Group != "Fields" {
			continue // features and style render in their own trees
		}
		if in.fieldInertHere(f) {
			continue // the field does nothing in this instance's state — no dead controls
		}
		record := map[string]any{"Field": f.Name, "Value": in.fieldCurrent(f)}
		if cell, ok := in.bindCell("ip-f-bind-"+f.Name, f); ok {
			if _, bound := in.boundLabel(f.Name); !bound {
				// Bindable but unbound: the bind combo doubles as the
				// static editor inside the normal conditional row, so
				// the field keeps its ⊕ — picking a column binds (and
				// hides conditions again) while picking a literal or a
				// condition value stays static. Only a bound field
				// keeps the plain row below: a condition over a live
				// binding would fight it row by row.
				rows = append(rows, in.fieldRow("f", f, schema[f.Name], cell, record))
				continue
			}
			// A record-bound field takes its value from the row; a condition
			// over it would fight the binding, so it keeps the plain row.
			rows = append(rows, data.Row{Key: data.Key("f:" + f.Name), Label: f.Name,
				Cells: []core.Widget{nameLabel("ip-f-name-"+f.Name, f.Label), cell}, Record: record})
			continue
		}
		rows = append(rows, in.fieldRow("f", f, schema[f.Name], in.fieldValueCell("ip-f-val-"+f.Name, f, schema[f.Name]), record))
	}
	// A Grid container's own rows sit right after its Layout row.
	if gr := in.gridRows(); len(gr) > 0 {
		at := len(rows)
		for i, r := range rows {
			if r.Key == data.Key("f:LayoutKind") {
				at = i + 1
				break
			}
		}
		rows = slices.Insert(rows, at, gr...)
	}
	// Per-instance size overrides apply to every widget (they live on the shared
	// BaseWidget), so append them after the variant's own fields.
	rows = append(rows, in.sizingRows()...)
	// The MainWidget root's window choice is project configuration
	// (configs/window.json), not a widget prop — but it surfaces here, in
	// the same Fields table as every other field, rather than in a bespoke
	// inspector section.
	rows = append(rows, in.windowRows()...)
	return rows
}

// opaqueRows is the whole inspector for an opaque node: its callee name and
// call text, read-only. The call is the file's own source, so nothing here is
// editable and the node has no fields to offer.
func (in *Inspector) opaqueRows() []data.Row {
	rows := make([]data.Row, 0, 2)
	for _, r := range []struct{ key, label, prop string }{
		{"opaque-callee", "Callee", sourcetrip.OpaqueCalleeKey},
		{"opaque-call", "Call", sourcetrip.OpaqueCallKey},
	} {
		text, _ := in.node.Props[r.prop].(string)
		rows = append(rows, data.Row{
			Key:   data.Key(r.key),
			Label: r.label,
			Cells: []core.Widget{nameLabel("ip-"+r.key+"-name", r.label), nameLabel("ip-"+r.key+"-val", text)},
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

// bindCell renders a string/icon/bool/int property's value cell when the
// host offers bind options for it. String/icon properties keep the
// free-solo bind combo: columns and ƒ functions grouped under
// Record/Function headers, typing sets the static value, clearing the
// field unbinds. Bool properties (a Checkbox's Checked) keep their static
// checkbox beside a column picker; whole-number properties (a Stepper's
// CompletedThrough) keep their static number editor beside a column
// picker: the static editor writes the literal, picking a column binds
// (and hides conditions), clearing unbinds. Otherwise a bound property
// renders a readonly provenance row — a word chip plus the value, with a
// tooltip pointing at the owning scope — so a child never reads as holding
// a literal it doesn't. Clicking the row swaps it for the combo.
func (in *Inspector) bindCell(id string, f InspectorField) (core.Widget, bool) {
	if in.onBindOptions == nil || in.onCommitField == nil || in.node == nil {
		return nil, false
	}
	if f.Type != catalog.FieldString && f.Type != catalog.FieldIcon && f.Type != catalog.FieldBool && f.Type != catalog.FieldInt {
		return nil, false
	}
	opts := in.onBindOptions(in.node.ID, f.Name)
	if len(opts) == 0 {
		return nil, false
	}
	display, bound := in.boundLabel(f.Name)
	if bound && !in.bindEditing(in.node.ID, f.Name) {
		return in.boundValueCell(id, f.Name, display), true
	}
	if f.Type == catalog.FieldBool {
		return in.bindBoolCell(id, f, opts, display, bound), true
	}
	if f.Type == catalog.FieldInt {
		return in.bindIntCell(id, f, opts, display, bound), true
	}
	current := ""
	if s, ok := in.fieldCurrent(f).(string); ok {
		current = s
	}
	if bound {
		current = display
	}
	nodeID, field := in.node.ID, f.Name
	commit := func(value string) {
		in.setBindEditing(nodeID, field, false)
		in.onCommitField(nodeID, field, value)
	}
	if f.Type == catalog.FieldIcon {
		return bindIconCell(id, current, display, bound, opts, commit), true
	}
	return bindStringCell(id, current, display, bound, opts, commit), true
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
		in.setBindEditing(nodeID, field, false)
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
		in.setBindEditing(nodeID, field, false)
		in.onCommitField(nodeID, field, value)
	})
	return cell.Inner()
}

// bindEditing reports whether a bound cell is opened for editing.
func (in *Inspector) bindEditing(nodeID, field string) bool {
	return in.editingBind[nodeID+"\x00"+field]
}

// setBindEditing opens (or closes) a bound cell's editor, rebuilding the
// Fields rows so the swap shows.
func (in *Inspector) setBindEditing(nodeID, field string, editing bool) {
	if in.editingBind == nil {
		in.editingBind = map[string]bool{}
	}
	key := nodeID + "\x00" + field
	if editing {
		in.editingBind[key] = true
	} else {
		delete(in.editingBind, key)
	}
	if in.fieldsSrc != nil {
		in.fieldsSrc.Reload()
	}
}

// boundValueCell renders a record-bound property as a readonly row with
// a tooltip naming the scope that owns the binding. Scope columns read
// as an italic r marker plus the value; functions keep their ƒ label,
// which already marks them. The row fills the value column; clicking it
// swaps in the bind combo (pick another column/ƒ, or clear the field to
// unbind).
//
// The marker is styling, not a codepoint: option strings cannot carry
// per-span faces, and the shipped font is subsetted (ƒ is in, ɾ/ℝ and
// the IPA r-forms are tofu), so an ASCII r in an italic run is the only
// mark that renders everywhere. See TestInspector_SymbolsInUIFont.
//
// The row skeleton is the InspectorBoundCell / InspectorBoundFuncCell cards
// (declared in inspector_boundcell.glimmer.go / inspector_bound_func_cell.glimmer.go);
// per-row variability rides the setters below. The cards are Build owners
// only — each row keeps its plain *core.BaseWidget runtime type and
// historical ids (existing row and pages tests assert both), so the inner
// wrap is unwrapped before returning.
func (in *Inspector) boundValueCell(id, field, display string) core.Widget {
	nodeID := in.node.ID
	if strings.HasPrefix(display, "ƒ ") {
		return in.boundFuncCell(id, nodeID, field, display)
	}
	cell := NewInspectorBoundCell(id)
	cell.SetValue(display)
	cell.SetTooltip(in.boundTooltip(nodeID, display))
	// The row owns the click: val stays a pure display label (a Label
	// with its own click handler is a hand-rolled button), and clicks on
	// it bubble to the row, which swaps in the bind combo.
	cell.SetOnEdit(func() { in.setBindEditing(nodeID, field, true) })
	return cell.Inner()
}

// boundFuncCell renders a ƒ-bound property: the ƒ label already marks
// it, so it needs only the tooltip and the click-to-edit. The click
// lives on the row wrapper (as in boundValueCell) so the label stays a
// pure display label rather than a hand-rolled button.
func (in *Inspector) boundFuncCell(id, nodeID, field, display string) core.Widget {
	cell := NewInspectorBoundFuncCell(id)
	cell.SetValue(display)
	cell.SetTooltip(in.boundTooltip(nodeID, display))
	cell.SetOnEdit(func() { in.setBindEditing(nodeID, field, true) })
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
func (in *Inspector) featuresRows() []data.Row {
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
	schema := widgetschemaFieldsFor(base) // enum option vocabulary, by field name
	rows := make([]data.Row, 0, len(fields))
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
		rows = append(rows, in.fieldRow("fe", f, schema[f.Name], in.fieldValueCell("ip-fe-val-"+f.Name, f, schema[f.Name]),
			map[string]any{"Field": f.Name, "Value": in.fieldCurrent(f)}))
	}
	if len(validationFields) > 0 {
		rows = append(rows, sectionRow("ip-validation-hdr", "Validation"))
		for _, f := range validationFields {
			cell := in.fieldValueCell("ip-fe-val-"+f.Name, f, schema[f.Name])
			switch f.Name {
			case "ValidationMessage":
				cell = in.validationMessageCell("ip-fe-val-"+f.Name, f)
			case "ValidateOn":
				cell = in.validateOnCell("ip-fe-val-"+f.Name, f, schema[f.Name])
			}
			rows = append(rows, in.fieldRow("fe", f, schema[f.Name], cell,
				map[string]any{"Field": f.Name, "Value": in.fieldCurrent(f)}))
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

// validationMessageCell is the Error message editor; its placeholder is the
// default message the field shows when this is blank.
func (in *Inspector) validationMessageCell(id string, f InspectorField) core.Widget {
	label, _ := in.node.Props["Label"].(string)
	def := "Required"
	if strings.TrimSpace(label) != "" {
		def = label + " is required"
	}
	cur, _ := in.fieldCurrent(f).(string)
	return scalarEditor(id, ScalarField{Name: f.Name, Kind: ScalarString, Placeholder: def}, cur, valueColW, func(v any) { in.setProp(f.Name, v) })
}

// validateOnLabels are the Validate on segments, in ValidateTrigger order.
var validateOnLabels = []string{"Save", "Blur and save"}

// validateOnCell is the Validate on picker: a segmented Save / Blur and save.
// It writes the enum option's name, the prop form the generic path stores.
func (in *Inspector) validateOnCell(id string, f InspectorField, sf widgetschema.Field) core.Widget {
	if len(sf.EnumOptions) != len(validateOnLabels) {
		return in.fieldValueCell(id, f, sf)
	}
	bg := segmentedGroup(id, validateOnLabels, max(enumIndexOf(sf, in.fieldCurrent(f)), 0))
	// conformance:ignore hand-wiring row editor built per selection; no designer wire can target it
	bg.SubscribeChanged(func(i int) {
		if i >= 0 && i < len(sf.EnumOptions) {
			in.setProp(f.Name, sf.EnumOptions[i].Name)
		}
	})
	return bg
}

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
func (in *Inspector) sizingRows() []data.Row {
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
	rows := make([]data.Row, 0, len(specs)+2)
	rows = append(rows, sectionRow("ip-size-hdr", "Size"))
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
	for _, selectAWidget := range specs {
		selectAWidget := selectAWidget
		rows = append(rows, data.Row{
			Key:   data.Key("size:" + selectAWidget.key),
			Label: selectAWidget.label,
			Cells: []core.Widget{
				nameLabel("ip-size-name-"+selectAWidget.key, selectAWidget.label),
				in.sizeHintCell("ip-size-val-"+selectAWidget.key, selectAWidget.key),
			},
			Record: map[string]any{"Field": selectAWidget.label, "Value": in.hintCurrent(selectAWidget.key)},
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

// sizeHintCell builds a small right-aligned number field bound to one hints key,
// seeded from the node'selectAWidget override (blank when unset). Editing writes straight
// back to node.Props["hints"] and commits — no source reload, so the field keeps
// focus mid-edit (the same reason setProp / styleDimCell don't reload).
func (in *Inspector) sizeHintCell(id, key string) core.Widget {
	ti := inputs.NewTextInput(id)
	ti.SetSize(theme.TextInputSizeSmall)
	ti.Align = inputs.TextAlignRight
	if v := in.hintCurrent(key); v > 0 {
		ti.SetText(strconv.Itoa(v))
	}
	ti.SetFixedSize(valueColW, 0)
	ti.SubscribeChanged(func(text string) { in.setHint(key, strings.TrimSpace(text)) })
	return ti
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

// windowRows are the MainWidget root's Window rows in the Fields table:
// the app-window width, height, and fullscreen choice from the open
// project's configs/window.json. They render only for a MainWidget root
// with a project directory to save to — anywhere else they would be dead
// controls. Commits save the file immediately (like sizeHintCell's commit);
// the doc itself is untouched, so no source reload steals focus.
func (in *Inspector) windowRows() []data.Row {
	if in.node == nil || !in.isRoot || in.node.Type != "MainWidget" || in.WindowDir == "" {
		return nil
	}
	cfg := windowconfig.Load(in.WindowDir)
	save := func() {
		_ = windowconfig.Save(in.WindowDir, cfg)
		in.fireChange()
	}
	widthRow := func() data.Row {
		return data.Row{
			Key:   data.Key("window:width"),
			Label: "Window Width",
			Cells: []core.Widget{
				nameLabel("ip-window-name-width", "Window Width"),
				scalarEditor("ip-window-val-width", ScalarField{Name: "WindowWidth", Kind: ScalarInt}, cfg.Width, valueColW, func(v any) {
					if n, ok := v.(int); ok && n > 0 {
						cfg.Width = n
						save()
					}
				}),
			},
			Record: map[string]any{"Field": "Window Width", "Value": cfg.Width},
		}
	}
	heightRow := func() data.Row {
		return data.Row{
			Key:   data.Key("window:height"),
			Label: "Window Height",
			Cells: []core.Widget{
				nameLabel("ip-window-name-height", "Window Height"),
				scalarEditor("ip-window-val-height", ScalarField{Name: "WindowHeight", Kind: ScalarInt}, cfg.Height, valueColW, func(v any) {
					if n, ok := v.(int); ok && n > 0 {
						cfg.Height = n
						save()
					}
				}),
			},
			Record: map[string]any{"Field": "Window Height", "Value": cfg.Height},
		}
	}
	return []data.Row{
		sectionRow("ip-window-hdr", "Window"),
		widthRow(),
		heightRow(),
		{
			Key:   data.Key("window:fullscreen"),
			Label: "Fullscreen",
			Cells: []core.Widget{
				nameLabel("ip-window-name-fullscreen", "Fullscreen"),
				scalarEditor("ip-window-val-fullscreen", ScalarField{Name: "WindowFullscreen", Kind: ScalarBool}, cfg.Fullscreen, valueColW, func(v any) {
					if on, ok := v.(bool); ok {
						cfg.Fullscreen = on
						save()
					}
				}),
			},
			Record: map[string]any{"Field": "Fullscreen", "Value": cfg.Fullscreen},
		},
	}
}

// sectionRow is a read-only label row separating groups within a property table
// (mirrors styleRows' leading "Style base" context row). Its name cell carries an
// overline heading; the value cell is blank.
func sectionRow(id, text string) data.Row {
	l := inputs.NewLabel(id, text)
	l.Typography = theme.UITextStyleOverline
	l.SetStretch(1, 0)
	return data.Row{
		Key:    data.Key(id),
		Label:  text,
		Cells:  []core.Widget{l, valueLabel(id+"-v", "")},
		Record: map[string]any{"Field": text, "Value": ""},
	}
}

// fieldValueCell builds the value editor for one field, dispatching on its type
// and writing edits to node.Props via setProp. Scalar kinds (bool, string,
// int, float) share the scalarEditor dispatch with the plugin config form;
// widget kinds (icon, enum, color, dimension) keep their own cells. Color
// fields are edited in the Style section (a read-only value here); func/struct
// fields have no inline editor (read-only). Each editor sets its value before
// subscribing, so the re-seed on reload never fires a spurious edit.
func (in *Inspector) fieldValueCell(id string, f InspectorField, sf widgetschema.Field) core.Widget {
	return in.valueEditorCell(id, f, sf, in.fieldCurrent(f), func(v any) { in.setProp(f.Name, v) })
}

// valueEditorCell is the field's inline editor over an explicit current value
// and commit hook: fieldValueCell edits the node's prop with it, and a
// condition row edits its own value with the very same editor. cur may be the
// prop form (a ColorValue string, an enum option name) or the typed value.
func (in *Inspector) valueEditorCell(id string, f InspectorField, sf widgetschema.Field, cur any, commit func(any)) core.Widget {
	// A field whose Default is not the Go type its FieldType's editor writes
	// gets no committing editor — the control would hand the field's Set a
	// value of another type — and renders its value read-only instead. An
	// enum's committed type comes from its options, which an InspectorField
	// does not carry, so the enum case below checks it against the schema.
	if !defaultMatchesEditorType(f.Type, f.Default) {
		return valueLabel(id, fmt.Sprintf("%v", cur))
	}
	switch f.Type {
	case catalog.FieldBool:
		return scalarEditor(id, ScalarField{Name: f.Name, Kind: ScalarBool}, cur, valueColW, commit)

	case catalog.FieldString:
		return scalarEditor(id, ScalarField{Name: f.Name, Kind: ScalarString}, cur, valueColW, commit)

	case catalog.FieldInt:
		return scalarEditor(id, ScalarField{Name: f.Name, Kind: ScalarInt}, cur, valueColW, commit)

	case catalog.FieldFloat:
		return scalarEditor(id, ScalarField{Name: f.Name, Kind: ScalarFloat}, cur, valueColW, commit)

	case catalog.FieldIcon:
		name, _ := cur.(string)
		return iconPickerCell(id, name, valueColW, func(n string) { commit(n) })

	case catalog.FieldEnum:
		// A catalog enum whose concrete type differs from the schema's GoType
		// (a name collision resolved to another field's schema, e.g. Chart.Shape)
		// cannot be edited through that schema's options or codec: read-only.
		if !enumTypeMatchesSchema(sf.GoType, f.Default) {
			return valueLabel(id, fmt.Sprintf("%v", cur))
		}
		return in.enumEditorCell(id, f, sf, cur, commit)

	case catalog.FieldColor:
		// A unified-model style field (theme.ColorValue). Editable inline — a
		// non-themeable widget (Alert/Badge/…) has no separate Style tree, so this
		// is the only place its per-instance colour is set. The value persists as
		// the canonical ColorValue string (token ref or hex), which sourcetrip
		// coerces back to theme.ColorValue on apply/emit.
		cf := inputs.NewColorField(id)
		cf.SetSize(theme.TextInputSizeSmall)
		cf.SetColorValue(colorValueOf(cur))
		cf.SetFixedSize(valueColW, 0)
		cf.SubscribeColorValueChanged(func(nv theme.ColorValue) { commit(nv.String()) })
		return cf

	case catalog.FieldDim:
		ti := inputs.NewTextInput(id)
		ti.SetSize(theme.TextInputSizeSmall)
		ti.Align = inputs.TextAlignRight
		ti.SetText(strconv.Itoa(dimValueOf(cur)))
		ti.SetFixedSize(valueColW, 0)
		ti.SubscribeChanged(func(text string) {
			if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil {
				commit(n)
			}
		})
		return ti

	default: // FieldFunc, structs — no inline editor
		return valueLabel(id, fmt.Sprintf("%v", cur))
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

// enumEditorCell builds a dropdown over an explicit value and commit; the
// committed value is the option Name (the designer's prop form).
func (in *Inspector) enumEditorCell(id string, f InspectorField, sf widgetschema.Field, cur any, commit func(any)) core.Widget {
	if len(sf.EnumOptions) == 0 {
		return valueLabel(id, fmt.Sprintf("%v", cur))
	}
	labels := make([]string, len(sf.EnumOptions))
	for i, o := range sf.EnumOptions {
		labels[i] = enumOptionShort(sf.GoType, o.Name)
	}
	defIdx, deflt := in.overflowDefaultRow(f, sf, labels)
	if deflt {
		cur = sf.EnumOptions[defIdx].Name
	}
	cb := inputs.NewComboBox(id, labels)
	// Compact the trigger to match the Small text-input value cells: a default
	// (Medium) combo is ~44dp tall and overflows the dense inspector row (28dp),
	// spilling its value over the rows below. Small brings it to ~22dp, within
	// the row. The Tree keys off a uniform RowH, so a cell editor must fit it.
	cb.Trigger().SetSize(theme.TextInputSizeSmall)
	cb.SetFixedSize(valueColW, 0)
	if sel := enumIndexOf(sf, cur); sel >= 0 {
		cb.SetSelected(sel, true) // does not publish
	}
	cb.SubscribeChanged(func(e inputs.ComboChangeEvent) {
		in.pickEnum(f, sf, e.Index, deflt, defIdx, commit)
	})
	return cb
}

// pickEnum applies the option the user picked: the Default option of a
// default-tracking Overflow row deletes the prop, any other commits its name.
func (in *Inspector) pickEnum(f InspectorField, sf widgetschema.Field, idx int, deflt bool, defIdx int, commit func(any)) {
	if idx < 0 || idx >= len(sf.EnumOptions) {
		return
	}
	if deflt && idx == defIdx {
		in.deleteProp(f.Name)
		return
	}
	commit(sf.EnumOptions[idx].Name)
}

// overflowDefaultRow reports whether f is a Container Overflow row that is
// editing the selection's own prop with none set, and where its Default option
// is. It rewrites that option's label in labels to "Default (Auto)" or
// "Default (Visible)" from the live widget's effective mode.
func (in *Inspector) overflowDefaultRow(f InspectorField, sf widgetschema.Field, labels []string) (int, bool) {
	if (f.Name != "OverflowX" && f.Name != "OverflowY") || in.node == nil || in.node.Type != "Container" {
		return 0, false
	}
	if _, set := in.node.Props[f.Name]; set {
		return 0, false
	}
	idx := -1
	for i, o := range sf.EnumOptions {
		if o.Name == "OverflowDefault" {
			idx = i
		}
	}
	if idx < 0 {
		return 0, false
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
			labels[idx] = "Default (" + name + ")"
		}
	}
	return idx, true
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
	if ord, ok := enumOrdinalSafe(sf.GoType, v); ok {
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
			in.fieldsSrc.Reload() // the Grid rows appear or go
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
// override via the shared fieldValueCell. A widget with no style field opted in
// yields no rows (refreshStyleVisibility then hides the section — no dead control).
func (in *Inspector) styleRows() []data.Row {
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
// per-instance override to node.Props via the shared fieldValueCell, exactly as a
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

func (in *Inspector) styleFieldRows(base string) []data.Row {
	fields := in.optedInStyleFields()
	schema := widgetschemaFieldsFor(base)
	rows := make([]data.Row, 0, len(fields))
	for _, f := range fields {
		f := f
		rows = append(rows, in.fieldRow("s", f, schema[f.Name], in.fieldValueCell("ip-s-val-"+f.Name, f, schema[f.Name]),
			map[string]any{"Style": f.Label, "Value": fmt.Sprintf("%v", in.fieldCurrent(f))}))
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

// gridRows are the Grid container's rows: the Columns mode switch, then
// Min column width (fit) or Column count (fixed), then Gap.
func (in *Inspector) gridRows() []data.Row {
	if !in.isGridHost() {
		return nil
	}
	fit := in.gridFit()
	rows := []data.Row{sectionRow("ip-grid-hdr", "Grid")}
	add := func(key, label string, cell core.Widget) {
		rows = append(rows, inspectorCellRow("grid", key, label, "ip-grid-name-"+key, cell, ""))
	}
	add("mode", "Columns", in.gridModeCell(fit))
	if fit {
		add("minCol", "Min column width", in.gridMinColCell())
	} else {
		add("cols", "Column count", in.gridColsCell())
	}
	add("gap", "Gap", in.gridGapCell())
	return rows
}

func segmentedGroup(id string, labels []string, active int) *inputs.ButtonGroup {
	bg := inputs.NewButtonGroup(id, theme.ButtonOutlined)
	catalog.ApplyVariant(bg, "ButtonGroup", "Segmented")
	bg.SetSize(theme.ButtonSizeSmall)
	for i, l := range labels {
		bg.AddButton(id+"_btn_"+strconv.Itoa(i), l)
	}
	bg.SetActive(active)
	return bg
}

func (in *Inspector) gridModeCell(fit bool) core.Widget {
	active := 1
	if fit {
		active = 0
	}
	bg := segmentedGroup("ip-grid-val-mode", []string{"Fit to width", "Fixed"}, active)
	// conformance:ignore hand-wiring row editor built per selection; no designer wire can target it
	bg.SubscribeChanged(func(i int) { in.setGridMode(i == 0) })
	return bg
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
	in.fieldsSrc.Reload()
}

func (in *Inspector) gridMinColCell() core.Widget {
	sf := inputs.NewSpaceField("ip-grid-val-minCol")
	sf.SetSize(theme.TextInputSizeSmall)
	sf.SetSpaceValue(in.spaceProp(gridMinColKey, theme.UnitsSpace(55)))
	sf.SetHelperText(in.gridCaption())
	// conformance:ignore hand-wiring row editor built per selection; no designer wire can target it
	sf.SubscribeChanged(func(v theme.SpaceValue) { in.setGridSpace(gridMinColKey, v) })
	return sf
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

func (in *Inspector) gridColsCell() core.Widget {
	ni := inputs.NewNumberInput("ip-grid-val-cols")
	ni.SetSize(theme.TextInputSizeSmall)
	ni.Step = 1
	ni.SetRange(1, 12)
	ni.SetValue(float64(intPropOr(in.node.Props[gridColsKey], 2)))
	// conformance:ignore hand-wiring row editor built per selection; no designer wire can target it
	ni.SubscribeChanged(func(v float64) {
		in.node.Props[gridColsKey] = min(12, max(1, int(v)))
		in.fireChange()
	})
	return ni
}

func (in *Inspector) gridGapCell() core.Widget {
	sf := inputs.NewSpaceField("ip-grid-val-gap")
	sf.SetSize(theme.TextInputSizeSmall)
	sf.SetSpaceValue(in.spaceProp(gridGapKey, theme.UnitsSpace(2)))
	// conformance:ignore hand-wiring row editor built per selection; no designer wire can target it
	sf.SubscribeChanged(func(v theme.SpaceValue) { in.setGridSpace(gridGapKey, v) })
	return sf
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

// spanRow is the Span segmented control of a child of an auto-fit grid:
// segments 1..k then Full, k = max(2, live columns − 1, the authored span).
func (in *Inspector) spanRow(liveCols int) data.Row {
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
	bg := segmentedGroup("ip-size-val-span", labels, active)
	// conformance:ignore hand-wiring row editor built per selection; no designer wire can target it
	bg.SubscribeChanged(func(i int) {
		switch {
		case i >= k:
			in.setHintInt(gridSpanKey, -1)
		case i == 0:
			in.setHintInt(gridSpanKey, 0)
		default:
			in.setHintInt(gridSpanKey, i+1)
		}
	})
	return inspectorCellRow("size", "span", "Span", "ip-size-name-span", bg, cur)
}

// inspectorCellRow is one [name | editor] row of the Fields table keyed
// "<group>:<key>", for the rows whose editor is a plain widget (the Grid rows
// and the Span control) rather than a catalog field.
func inspectorCellRow(group, key, label, nameID string, cell core.Widget, value any) data.Row {
	return data.Row{
		Key: data.Key(group + ":" + key), Label: label,
		// conformance:ignore go-built-cells a single-widget editor beside its name, like every other Fields row
		Cells:  []core.Widget{nameLabel(nameID, label), cell},
		Record: map[string]any{"Field": label, "Value": value},
	}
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
