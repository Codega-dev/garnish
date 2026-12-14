package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/projectstructs"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// Variants is the root widget defined by variants.glimmer.go: a variant editor
// whose Fields and Style tables are populated by binding a container to the
// FieldsSource / StyleSource methods — the "Function Call" source the binding
// dialog discovers by signature and offers in scope. The panel binds its own
// two containers to those sources in NewVariants; a designer can bind any other
// container to them the same way through the gear.
//
// **invariant:** base names a registered catalog widget; FieldsSource and
// StyleSource always reflect the variant last selected via SetVariant.
type Variants struct {
	*core.BaseWidget

	base        string // catalog widget Name whose variants are edited
	variantName string // the selected variant's Name

	fieldsSrc *propertyFuncSource
	styleSrc  *propertyFuncSource
	matrixSrc *rowFuncSource
	rulesSrc  *propertyFuncSource
	// childStylesSrc serves the Child styles list: the variant's tagged
	// palette entries (named reusable looks hosts read by tag), below the
	// Rules list. Same rows, locked display.
	childStylesSrc *propertyFuncSource
	// descSrc serves the Descendants list: the variant's descendant-style
	// rules (role → child base → overrides), below Child styles.
	descSrc *propertyFuncSource

	// Resolved from Build() in wire(): the variant picker and the Delete button
	// (hidden for a built-in variant — no dead control).
	picker *inputs.ComboBox
	delBtn *inputs.Button

	// fieldsGrid and styleGrid are the Fields and Style PropertyGrids declared
	// by Build(); resolved in wire() so a handler can expand a row by key.
	fieldsGrid *inputs.PropertyGrid
	styleGrid  *inputs.PropertyGrid
	descGrid   *inputs.PropertyGrid

	// shownNow and contentFields are the Show state and content field names the
	// last fieldsRows call rendered; every Fields-grid toggle edits this one map
	// (an edit does not reload, so re-deriving it per toggle would revert the
	// previous toggle).
	shownNow      map[string]bool
	contentFields []string

	// Rules chrome: the add-rule button (hidden when the current variant is
	// not rules-editable) and the empty-state labels for the Rules and
	// Child styles lists. Resolved in wire().
	ruleAddBtn       *inputs.Button
	rulesEmpty       *inputs.Label
	childStylesEmpty *inputs.Label
	// Descendants chrome: the add-rule button and empty label for the
	// Descendants list. Same visibility rule as the Rules chrome.
	descAddBtn *inputs.Button
	descEmpty  *inputs.Label

	// OnChange fires after a variant mutation (create/copy/delete/edit). A host
	// uses it to persist the project's variants (the live catalog registry is
	// the source of truth; this is the "mark dirty / save" seam). Optional.
	OnChange func()

	// Designer integration. projectRoot scans a project's custom-widget structs
	// for read-only field rows when the base isn't a registered catalog widget;
	// panel/stub toggle the "select a widget" empty state (SetBase).
	projectRoot func() string
	panel       core.Widget
	stub        *inputs.Label

	// effValues caches the current variant's effective field values (a fresh
	// instance after ApplyVariant), recomputed once per selection in SetBase /
	// SetVariant — NEVER from fieldsRows, which the Page/render path calls: building
	// a probe widget there would re-enter the live layout loop and blank the table.
	effValues map[string]any

	// conds is the per-row field-condition row model over the selected
	// variant (variants_conditions.go). RowSchema, when set, is the ref
	// provider those conditions pick from — the designer supplies the
	// selected table's columns; nil accepts any ref.
	conds     *fieldConditions
	RowSchema func() predicate.Schema
}

// SetProjectRoot supplies the open project's directory, so a selected custom
// (project-defined) widget's fields can be scanned from source. Optional — a
// registered catalog widget doesn't need it.
func (v *Variants) SetProjectRoot(fn func() string) { v.projectRoot = fn }

// SetBase points the editor at a widget type (the designer's selected node's
// Type), lists that type's variants, and shows the tables. "" — or a type with
// no variants — shows the empty-state stub instead. This is the selection-scoped
// entry point the designer drives; the standalone shot leaves base at its
// constructor default.
func (v *Variants) SetBase(base string) {
	if base == "" {
		v.showStub("Select a widget to edit its variants.")
		return
	}
	infos := catalog.VariantsInfo(base)
	if len(infos) == 0 {
		v.showStub(base + " has no variants.")
		return
	}
	v.base = base
	// Keep the current variant if it still exists for this base, else the first.
	valid := false
	for _, vi := range infos {
		if vi.Name == v.variantName {
			valid = true
			break
		}
	}
	if !valid {
		v.variantName = infos[0].Name
	}
	v.effValues = effectiveVariantValues(v.base, v.variantName)
	v.showPanel()
	v.fieldsSrc.Reload()
	v.styleSrc.Reload()
	v.matrixSrc.Reload()
	v.refreshPicker()
}

// showStub hides the editing chrome and shows msg; showPanel does the inverse.
func (v *Variants) showStub(msg string) {
	if v.stub != nil {
		v.stub.SetText(msg)
		v.stub.SetVisible(true)
	}
	if v.panel != nil {
		v.panel.Base().SetVisible(false)
	}
}

func (v *Variants) showPanel() {
	if v.stub != nil {
		v.stub.SetVisible(false)
	}
	if v.panel != nil {
		v.panel.Base().SetVisible(true)
	}
}

// NewVariants constructs a Variants seeded on the Button/Filled variant, runs
// Build(), installs the row sources, and binds the Fields/Style/Rules/Child
// styles/Descendants containers to them (and the picker to SetVariant).
func NewVariants() *Variants {
	v := &Variants{
		BaseWidget:  core.NewBaseWidget("variants"),
		base:        "Button",
		variantName: "Filled",
	}
	v.fieldsSrc = newPropertyFuncSource(v.fieldsRows, v.conditionKids)
	v.styleSrc = newPropertyFuncSource(v.styleRows, v.conditionKids)
	// The matrix source advertises NO columns (nil) so a bound Tree keeps the
	// columns the designer authors — each binds a Field read from the row's
	// Record. See VariantMatrixSource.
	v.matrixSrc = newRowFuncSource(nil, v.matrixRows)
	v.rulesSrc = newPropertyFuncSource(v.rulesRows, v.ruleKids)
	v.childStylesSrc = newPropertyFuncSource(v.childStyleRows, v.ruleKids)
	v.descSrc = newPropertyFuncSource(v.descRows, v.descKids)
	v.Build()
	v.wire()
	v.effValues = effectiveVariantValues(v.base, v.variantName)
	v.refreshRulesChrome()
	v.refreshDescendantsChrome()
	return v
}

// SetVariant points the editor at variant name on base and reloads all sources
// so any bound Fields/Style/Rules/Child-styles container re-pages.
func (v *Variants) SetVariant(base, name string) {
	v.base, v.variantName = base, name
	v.effValues = effectiveVariantValues(v.base, v.variantName)
	v.fieldsSrc.Reload()
	v.styleSrc.Reload()
	v.matrixSrc.Reload()
	v.rulesSrc.Reload()
	v.childStylesSrc.Reload()
	v.descSrc.Reload()
	v.refreshRulesChrome()
	v.refreshDescendantsChrome()
	// The picker is the selection's own control: a programmatic SetVariant
	// must move it too, or it names a variant the tables below no longer
	// show. User-driven picks already display their choice; repopulating
	// keeps it without disturbing focus.
	v.refreshPicker()
}

// FieldsSource is the row source for the Fields grid: one PropertyRow per
// content field on the selected variant's base widget (Show toggle, name, and
// the value editor picked from the field's type). It returns
// inputs.PropertySource, so a PropertyGrid renders it; the binding dialog
// discovers it by signature (projectmethods.ScanPropertySources) and offers it
// for a PropertyGrid target.
func (v *Variants) FieldsSource() inputs.PropertySource { return v.fieldsSrc }

// StyleSource is the row source for the Style grid: one PropertyRow per style
// field the variant's base widget declares (Show toggle, name, value editor
// picked from the field's type). A PropertyGrid renders it; the binding dialog
// offers it for a PropertyGrid target by signature.
func (v *Variants) StyleSource() inputs.PropertySource { return v.styleSrc }

// OnFieldsGridEdited commits a Fields grid value edit (the FieldsGrid wires it
// in Build()).
func (v *Variants) OnFieldsGridEdited(ev inputs.PropertyEdited) { v.onFieldEdited(ev) }

// OnStyleGridEdited commits a Style grid value edit (the StyleGrid wires it in
// Build()).
func (v *Variants) OnStyleGridEdited(ev inputs.PropertyEdited) { v.onFieldEdited(ev) }

// OnFieldsGridAction routes a Fields grid row action, the ⊕ that adds a
// condition (the FieldsGrid wires it in Build()).
func (v *Variants) OnFieldsGridAction(ev inputs.PropertyActionEvent) {
	v.variantConds().handleAction(ev, v.conditionSeed)
}

// OnStyleGridAction routes a Style grid row action, the ⊕ that adds a
// condition (the StyleGrid wires it in Build()).
func (v *Variants) OnStyleGridAction(ev inputs.PropertyActionEvent) {
	v.variantConds().handleAction(ev, v.conditionSeed)
}

// OnFieldsGridActivated opens the condition editor behind a Fields grid row
// (the FieldsGrid wires it in Build()).
func (v *Variants) OnFieldsGridActivated(ev inputs.PropertyActivated) {
	v.variantConds().handleActivated(ev)
}

// OnStyleGridActivated opens the condition editor behind a Style grid row (the
// StyleGrid wires it in Build()).
func (v *Variants) OnStyleGridActivated(ev inputs.PropertyActivated) {
	v.variantConds().handleActivated(ev)
}

// onFieldEdited commits one grid value edit: a condition's use value when the
// row is one, else the field's plain override. Neither reloads the source (the
// grid never reloads on an edit either).
func (v *Variants) onFieldEdited(ev inputs.PropertyEdited) {
	spec, ok := catalog.FieldSpecFor(v.base, ev.Field)
	if ok {
		sf := widgetschemaFieldsFor(v.base)[ev.Field]
		if v.variantConds().handleEdit(ev, func(val any) string { return encodeConditionValue(spec, sf, val) }) {
			return
		}
	}
	v.editVariant(func(vr *catalog.Variant) { setVariantFieldOverride(vr, ev.Field, ev.Value) })
}

// OnFieldsGridToggled commits a Fields grid Show toggle (the FieldsGrid wires
// it in Build()). The toggle edits the one shownNow map the last fieldsRows
// call rendered, so two toggles with no reload between both stick.
func (v *Variants) OnFieldsGridToggled(ev inputs.PropertyToggled) {
	if v.shownNow == nil || !strings.HasPrefix(string(ev.Key), "f:") {
		return
	}
	field := strings.TrimPrefix(string(ev.Key), "f:")
	v.shownNow[field] = ev.On
	v.editVariant(func(vr *catalog.Variant) { toggleVariantShow(vr, field, ev.On, v.contentFields, v.shownNow) })
}

// OnStyleGridToggled commits a Style grid Show toggle (the StyleGrid wires it
// in Build()).
func (v *Variants) OnStyleGridToggled(ev inputs.PropertyToggled) {
	if !strings.HasPrefix(string(ev.Key), "sf:") {
		return
	}
	field := strings.TrimPrefix(string(ev.Key), "sf:")
	v.editVariant(func(vr *catalog.Variant) { toggleVariantStyleShow(vr, field, ev.On) })
}

// conditionSeed is the field's current value in the stored encoding, the seed
// of a new condition: the effective value when known, else the variant's
// declared override, else the default (the order fieldsRows uses).
func (v *Variants) conditionSeed(field string) string {
	spec, _ := catalog.FieldSpecFor(v.base, field)
	cur := spec.Default
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	for _, fo := range vr.FieldOverrides {
		if fo.Field == field {
			cur = fo.Value
		}
	}
	if e, ok := v.effValues[field]; ok {
		cur = e
	}
	return encodeConditionValue(spec, widgetschemaFieldsFor(v.base)[field], cur)
}

// VariantMatrixSource is the row source for a variant-comparison Tree: one row
// per variant of the selected base widget, each row's Record carrying every
// FieldSpec's value for that variant ({field name → override or default}, plus
// "Variant" → the variant's name). It returns Columns() == nil, so a Tree bound
// to it renders the columns the designer AUTHORS in the Configure-data wizard —
// each column binds a Field (a base-widget field name) and reads its cell from
// Record[Field] via glimmer's field-keyed cell path. That's the schema-vs-rows
// split: the same rows drive whatever subset / ordering of fields the designer
// drags in, the cell widget chosen per column by CellType. The design-time field
// menu the wizard offers comes from VariantMatrixSourceColumns (read statically,
// since this can't run at design time). Contrast FieldsSource, which is the
// panel's fixed field editor (rows = fields).
func (v *Variants) VariantMatrixSource() inputs.DataSource { return v.matrixSrc }

// VariantMatrixSourceColumns is the design-time field menu the binding wizard
// offers for VariantMatrixSource — read statically from this literal (the source
// can't run at design time). Each entry is a pickable field: Title is its label,
// Field is the Record key a picked column binds to, CellType is the default cell
// widget. Oriented to the default base (Button); matrixRows carries every field
// the live base actually exposes, so a picked column resolves whatever the base
// has and unknown keys render empty. Keep the body a plain composite literal so
// projectmethods.ScanRowSourceColumns can read it.
func (v *Variants) VariantMatrixSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Variant", Field: "Variant", Sizing: inputs.ColumnContent, MinWidth: 90},
		{Title: "Text", Field: "Text", CellType: "TextInput"},
		{Title: "Start icon", Field: "IconName", CellType: "TextInput"},
		{Title: "Full width", Field: "FullWidth", CellType: "Checkbox"},
		{Title: "Icon above", Field: "IconAbove", CellType: "Checkbox"},
	}
}

// matrixRows enumerates the base widget's variants as rows, each Record-keyed by
// field name so a field-keyed column can read any field's value. Key/Label are
// the variant name; "Variant" is written into Record last so it names the
// variant (winning over any Variant FieldSpec the base may also carry).
func (v *Variants) matrixRows() []data.Row {
	w, ok := catalog.Get(v.base)
	if !ok {
		return nil
	}
	rows := make([]data.Row, 0)
	for _, name := range catalog.Variants(v.base) {
		vr, _ := catalog.LookupVariant(v.base, name)
		over := map[string]any{}
		for _, fo := range vr.FieldOverrides {
			over[fo.Field] = fo.Value
		}
		rec := map[string]any{}
		for _, f := range w.Fields {
			val := f.Default
			if ov, ok := over[f.Name]; ok {
				val = ov
			}
			rec[f.Name] = val
		}
		rec["Variant"] = name
		rows = append(rows, data.Row{
			Key:    data.Key("v:" + name),
			Label:  name,
			Record: rec,
		})
	}
	return rows
}

// wire connects the designer-authored controls to behavior. The grids are
// bound to their sources by bindData() (generated); wire() owns the parts a
// .glimmer.go can't express: the variant picker, the Copy / Delete actions,
// and the Rules section's add button plus empty-state label.
// IDs match variants.glimmer.go.
func (v *Variants) wire() {
	// FieldsGrid and StyleGrid are the declared grids a condition handler
	// expands by key. Their row actions are declared here rather than in
	// Build(): goread's shared SetActions case only accepts bare widget
	// identifiers, so a []inputs.PropertyAction literal in Build() cannot
	// round-trip through a designer save. Everything else about the grids is
	// declared in Build().
	v.fieldsGrid, _ = core.FindByID(v, "FieldsGrid").(*inputs.PropertyGrid)
	v.styleGrid, _ = core.FindByID(v, "StyleGrid").(*inputs.PropertyGrid)
	if v.fieldsGrid != nil {
		v.fieldsGrid.SetActions([]inputs.PropertyAction{condAction})
	}
	if v.styleGrid != nil {
		v.styleGrid.SetActions([]inputs.PropertyAction{condAction})
	}
	v.descGrid, _ = core.FindByID(v, "DescendantsGrid").(*inputs.PropertyGrid)
	if v.descGrid != nil {
		v.descGrid.SetActions([]inputs.PropertyAction{
			{Name: gridActionUp, Icon: theme.IconArrowUp, Tooltip: "Move up"},
			{Name: gridActionDown, Icon: theme.IconArrowDown, Tooltip: "Move down"},
			{Name: gridActionAdd, Icon: theme.IconAdd, Tooltip: "Add"},
			{Name: gridActionDelete, Icon: theme.IconDelete, Tooltip: "Delete"},
		})
	}
	if rulesGrid, ok := core.FindByID(v, "RulesGrid").(*inputs.PropertyGrid); ok {
		rulesGrid.SetActions([]inputs.PropertyAction{
			{Name: gridActionUp, Icon: theme.IconArrowUp, Tooltip: "Move up"},
			{Name: gridActionDown, Icon: theme.IconArrowDown, Tooltip: "Move down"},
			{Name: gridActionDelete, Icon: theme.IconDelete, Tooltip: "Delete"},
		})
	}
	if picker, ok := core.FindByID(v, "vm-picker").(*inputs.ComboBox); ok {
		v.picker = picker
		// Outlined labeled selector: the label notches the top border rather than
		// eating fill height, so the value stays legible even when the panel
		// squeezes the picker row (Filled clips its value in that case).
		picker.Trigger().SetVariant(theme.TextInputOutlined)
		picker.SubscribeChanged(func(ev inputs.ComboChangeEvent) { v.selectVariant(ev.Value) })
	}
	// Button1 (content_copy) duplicates the current variant; Button2 (delete)
	// removes it. Both are authored in Build(); wire() gives them their action.
	if copyBtn, ok := core.FindByID(v, "Button1").(*inputs.Button); ok {
		copyBtn.SubscribeClicked(v.duplicateCurrent)
	}
	if delBtn, ok := core.FindByID(v, "Button2").(*inputs.Button); ok {
		v.delBtn = delBtn
		delBtn.SubscribeClicked(v.deleteCurrent)
	}
	// vm-rule-add appends a default conditional rule to the current variant;
	// vm-rules-empty names the Rules table's empty state. Both refresh with
	// the selection (refreshRulesChrome), like the Delete affordance.
	if addBtn, ok := core.FindByID(v, "vm-rule-add").(*inputs.Button); ok {
		v.ruleAddBtn = addBtn
		addBtn.SubscribeClicked(v.addCondRule)
	}
	if empty, ok := core.FindByID(v, "vm-rules-empty").(*inputs.Label); ok {
		v.rulesEmpty = empty
	}
	if cempty, ok := core.FindByID(v, "vm-childstyles-empty").(*inputs.Label); ok {
		v.childStylesEmpty = cempty
	}
	// vm-desc-add appends a seeded descendant rule; vm-desc-empty names the
	// Descendants table's empty state. Same chrome discipline as Rules.
	if descAdd, ok := core.FindByID(v, "vm-desc-add").(*inputs.Button); ok {
		v.descAddBtn = descAdd
		descAdd.SubscribeClicked(v.addDescendantRule)
	}
	if dempty, ok := core.FindByID(v, "vm-desc-empty").(*inputs.Label); ok {
		v.descEmpty = dempty
	}
	// Empty-state stub for the designer's selection-scoped use (declared
	// in Build, hidden by default so the standalone widget/shot shows the
	// panel).
	v.panel = core.FindByID(v, "vm-panel")
	if stub, ok := core.FindByID(v, "vm-stub").(*inputs.Label); ok {
		v.stub = stub
		stub.SetVisible(false)
	}
	v.refreshPicker()
}

// variantDisplayLabel names a variant for pickers, badging its file owner so a
// plugin-owned look never reads as the project's own: owner-tagged variants
// show "  (owner)", untagged customs keep the legacy "  (custom)".
func variantDisplayLabel(vi catalog.VariantInfo) string {
	if vi.Owner != "" {
		return vi.Name + "  (" + vi.Owner + ")"
	}
	if !vi.BuiltIn {
		return vi.Name + "  (custom)"
	}
	return vi.Name
}

// canEditVariant reports whether the Variants tab may mutate vr: only what
// the project owns (legacy untagged customs and project-tagged sets). Another
// owner's file (e.g. mci) and built-ins are read-only here — deleting or
// editing them would unregister a look the tab doesn't own.
func canEditVariant(vr catalog.Variant) bool {
	return !vr.BuiltIn && (vr.Owner == "" || strings.HasPrefix(vr.Owner, "project:"))
}

// refreshPicker repopulates the variant picker from the base's variants, keeps
// the current selection, and shows Delete only for a project-deletable variant.
func (v *Variants) refreshPicker() {
	if v.picker == nil {
		return
	}
	infos := catalog.VariantsInfo(v.base)
	opts := make([]inputs.ComboOption, len(infos))
	sel := 0
	for i, vi := range infos {
		opts[i] = inputs.ComboOption{Value: vi.Name, Label: variantDisplayLabel(vi)}
		if vi.Name == v.variantName {
			sel = i
		}
	}
	v.picker.SetOptionPairs(opts)
	if len(opts) > 0 {
		v.picker.SetSelected(sel, true) // SetSelected does not publish — no loop
		v.variantName = opts[sel].Value
	}
	v.updateDeleteVisible()
}

// updateDeleteVisible hides the Delete button unless the current variant is
// project-deletable (built-ins and other owners' files can't be deleted here —
// no dead control).
func (v *Variants) updateDeleteVisible() {
	if v.delBtn == nil {
		return
	}
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	v.delBtn.Base().SetVisible(ok && canEditVariant(vr))
}

// selectVariant switches the editor to name (re-paging both tables via
// SetVariant) and updates the Delete affordance. A no-op on an unchanged pick.
func (v *Variants) selectVariant(name string) {
	if name == "" {
		return
	}
	if name != v.variantName {
		v.SetVariant(v.base, name)
	}
	v.updateDeleteVisible()
}

// duplicateCurrent creates an independent, editable copy of the current variant
// under a unique name and selects it. The style is deep-copied via a dense
// snapshot (severing the cascade), so the copy owns concrete values rather than
// inheriting them — mirroring the designer's variant-copy semantics.
func (v *Variants) duplicateCurrent() {
	src, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok {
		return
	}
	nv := src
	nv.Name = v.uniqueVariantName(v.variantName + " copy")
	nv.BuiltIn = false // a copy of a built-in becomes an editable project variant
	nv.Owner = ""      // untagged: owned by this project session, persisted by the saver
	// Deep-copy the override slices so the copy owns its style + structure (style
	// is just field overrides now); it shares no mutable state with the source.
	// Descendant rules copy one level deeper (rule + its overrides).
	nv.FieldOverrides = append([]catalog.FieldOverride(nil), src.FieldOverrides...)
	nv.InspectorFields = append([]string(nil), src.InspectorFields...)
	nv.Descendants = append([]catalog.DescendantRule(nil), src.Descendants...)
	for i, d := range src.Descendants {
		nv.Descendants[i].Overrides = append([]catalog.FieldOverride(nil), d.Overrides...)
	}
	if err := catalog.TryRegisterVariant(nv); err != nil {
		return
	}
	v.SetVariant(v.base, nv.Name)
	v.refreshPicker()
	v.fireChange()
}

// deleteCurrent removes the current variant (project-deletable only) and falls
// back to the first remaining variant.
func (v *Variants) deleteCurrent() {
	vr, ok := catalog.LookupVariant(v.base, v.variantName)
	if !ok || !canEditVariant(vr) {
		return
	}
	catalog.UnregisterVariant(v.base, v.variantName)
	next := ""
	if names := catalog.Variants(v.base); len(names) > 0 {
		next = names[0]
	}
	v.SetVariant(v.base, next)
	v.refreshPicker()
	v.fireChange()
}

// uniqueVariantName suffixes proposed until it collides with no existing
// variant name for the current base.
func (v *Variants) uniqueVariantName(proposed string) string {
	taken := map[string]bool{}
	for _, n := range catalog.Variants(v.base) {
		taken[n] = true
	}
	name := proposed
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s %d", proposed, i)
	}
	return name
}

func (v *Variants) fireChange() {
	if v.OnChange != nil {
		v.OnChange()
	}
}

// ── the reactive row source ─────────────────────────────────────────────────

// rowFuncSource is a synchronous, reloadable inputs.DataSource (a
// data.PagedSource[data.Row] plus Columns()) backed by a rows func. Reload()
// broadcasts a ChangeReload so a bound container/tree re-pages — the seam the
// variant editor uses to refresh on selection change. It serves one hierarchy
// level per Page call (flat when kids is nil): parents advertise HasKids and
// the Tree pages each parent's children on expand.
type rowFuncSource struct {
	changes core.Publisher[data.Change[data.Row]]
	cols    []inputs.TreeColumn
	rows    func() []data.Row
	kids    func(parent data.Key) []data.Row
}

func newRowFuncSource(cols []inputs.TreeColumn, rows func() []data.Row) *rowFuncSource {
	return &rowFuncSource{cols: cols, rows: rows}
}

// newHierRowFuncSource adds a children func: Page(parent) serves
// kids(parent) for non-root parents, so a bound Tree renders nesting.
func newHierRowFuncSource(cols []inputs.TreeColumn, rows func() []data.Row, kids func(parent data.Key) []data.Row) *rowFuncSource {
	return &rowFuncSource{cols: cols, rows: rows, kids: kids}
}

// Columns advertises the row layout to a Tree; a Container ignores it.
func (s *rowFuncSource) Columns() []inputs.TreeColumn { return s.cols }

func (s *rowFuncSource) Changes() *core.Publisher[data.Change[data.Row]] { return &s.changes }

func (s *rowFuncSource) Page(parent data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	all := s.rows()
	if parent != "" {
		all = nil
		if s.kids != nil {
			all = s.kids(parent)
		}
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(all) {
		offset = len(all)
	}
	end := len(all)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: all[offset:end], Total: len(all)}, nil)
}

// Reload broadcasts a whole-source reload so bound containers re-page.
func (s *rowFuncSource) Reload() {
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// ── enumeration: catalog metadata → rows ────────────────────────────────────

// fieldsRows enumerates the selected base widget's FieldSpecs as rows. The value
// cell shows the field's EFFECTIVE value under this variant — a fresh instance
// after ApplyVariant — so a field a variant changes indirectly (a Tree Table
// variant carries Variant=TreeTable, whose SetVariant flips SuppressHierarchy /
// HideRoot) reads its real value, not the declared-override-or-default that
// would show the stale default. Show reflects the variant's InspectorFields
// allow-list; with none declared, a field the variant does not control is shown
// and one it does (effective ≠ default) is hidden — the variant owns it, so it
// isn't offered for per-instance editing.
func (v *Variants) fieldsRows() []inputs.PropertyRow {
	w, ok := catalog.Get(v.base)
	if !ok || len(w.AllFields()) == 0 {
		// A project custom widget the catalog can't describe: scan its struct
		// fields from source and show them read-only (parity with the designer's
		// VariantsPanel). nil when there's no project root / no match.
		v.shownNow, v.contentFields = nil, nil
		return v.customFieldRows()
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	// A built-in variant is normally read-only; only a project (custom) one edits.
	// Under DevEditGlimmerVariants the framework author may edit built-ins too, and
	// the edit is written back to glimmer source (see variants_editcells.go).
	owned := !vr.BuiltIn || DevEditGlimmerVariants
	hasAllowList := len(vr.InspectorFields) > 0
	shown := map[string]bool{}
	for _, f := range vr.InspectorFields {
		shown[f] = true
	}
	over := map[string]any{}
	for _, fo := range vr.FieldOverrides {
		over[fo.Field] = fo.Value
	}
	eff := v.effValues // computed once per selection (SetBase/SetVariant), never here
	// The editable content fields: the set a Show toggle rewrites. Style fields
	// are the separate opt-in half (styleFieldRows / toggleVariantStyleShow), and
	// Variant / VariantName are the variant selection itself — neither has a row
	// here, so neither may be written into InspectorFields by a content toggle.
	// Listing "Variant" would be doubly wrong: it is a CONTENT field, so its
	// presence alone would switch the readers into content-filtering mode.
	// Data fields render Show-only (a variant cannot pin them — registration
	// refuses — but the Show list still surfaces them); features render Show
	// plus the pin editor.
	allFields := make([]string, 0, len(w.Fields)+len(w.Features))
	for _, f := range w.AllFields() {
		if w.Group(f.Name) == "Style" || f.Name == "Variant" || f.Name == "VariantName" {
			continue
		}
		allFields = append(allFields, f.Name)
	}
	// A Show-list that names only STYLE fields (Fill/TextColor) does not restrict
	// content — every content field still shows. Content filtering kicks in only
	// once the list names a content field. Kept identical to the inspector's
	// variantFieldVisible so the checkbox state predicts what the inspector shows.
	contentFiltered := false
	for _, name := range allFields {
		if shown[name] {
			contentFiltered = true
			break
		}
	}
	// Resolve every content field's Show state BEFORE building any row: a toggle
	// edits this whole set, not just its own row, so the checkbox handler needs
	// the state the user is looking at. Deriving it per-row and letting the
	// handler re-derive "all fields shown" from scratch is what let a single
	// click rewrite unrelated rows (see toggleVariantShow).
	shownNow := make(map[string]bool, len(allFields))
	curOf := make(map[string]any, len(allFields))
	for _, f := range w.AllFields() {
		if w.Group(f.Name) == "Style" || f.Name == "Variant" || f.Name == "VariantName" {
			continue
		}
		// Effective value wins; fall back to a declared override, then the default.
		cur := f.Default
		if ov, ok := over[f.Name]; ok {
			cur = ov
		}
		if e, ok := eff[f.Name]; ok {
			cur = e
		}
		curOf[f.Name] = cur
		controlled := eff != nil && !valuesEqual(cur, f.Default)
		isShown := !controlled
		if hasAllowList && contentFiltered {
			// Configured with a content allow-list: strict membership. A style-only
			// list does NOT content-filter, so content keeps the variant-controlled
			// heuristic (a field the variant fixes stays hidden — no dead control).
			isShown = shown[f.Name]
		}
		shownNow[f.Name] = isShown
	}
	v.shownNow = shownNow
	v.contentFields = allFields

	rows := make([]inputs.PropertyRow, 0, len(w.Fields)+len(w.Features)+len(w.Style))
	for _, f := range w.AllFields() {
		// The Variant / VariantName field IS the variant selection — echoing it as
		// an editable field row is circular (matches inspector_variant.VariantFields).
		if f.Name == "Variant" || f.Name == "VariantName" {
			continue
		}
		// Style-group fields are edited in the Style table (styleFieldRows),
		// not here — they read as "style" to the designer, so they belong
		// under Style.
		if w.Group(f.Name) == "Style" {
			continue
		}
		cur := curOf[f.Name]
		isShown := shownNow[f.Name]
		// Data fields render Show-only: a variant cannot pin them
		// (registration refuses), but the Show list still surfaces them.
		editable := owned && w.Group(f.Name) != "Fields"
		row := inputs.PropertyRow{
			Key:          data.Key("f:" + f.Name),
			Label:        f.Name,
			Field:        f,
			Value:        cur,
			ReadOnly:     !editable,
			Toggle:       propertyToggle(isShown),
			ToggleLocked: !owned,
		}
		rows = append(rows, v.conditionRow(row, f, owned))
	}
	return rows
}

// effectiveVariantValues returns each FieldSpec's value on a fresh base widget
// after the named variant is applied — the state an instance using this variant
// actually renders with. It surfaces field changes a variant makes indirectly
// (through an overridden Variant enum's SetVariant) that its declared
// FieldOverrides don't name. nil when the base can't be constructed, in which
// case the caller falls back to the declared-override-or-default reading.
//
// It builds and mutates a throwaway widget, so callers must invoke it from a
// selection-change handler (SetBase / SetVariant / construction) and cache the
// result — never from the Page/render path, where reconstructing a widget
// re-enters the live layout loop and blanks the table. Any panic from a widget's
// SetVariant is recovered so it degrades to the fallback instead of propagating.
func effectiveVariantValues(base, variantName string) (out map[string]any) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	bw, ok := catalog.Get(base)
	if !ok || bw.New == nil {
		return nil
	}
	w := bw.New("variant-effective-probe")
	if w == nil {
		return nil
	}
	_ = catalog.ApplyVariant(w, base, variantName)
	out = make(map[string]any, len(bw.Fields)+len(bw.Features)+len(bw.Style))
	for _, f := range bw.AllFields() {
		out[f.Name] = f.Get(w)
	}
	return out
}

// valuesEqual compares two FieldSpec values by their formatted form — cheap and
// panic-safe across the scalar / enum / slice value types a FieldSpec carries
// (a direct == panics on the slice-typed ones). Used only to decide whether a
// variant controls a field, so exactness beyond display equality isn't needed.
func valuesEqual(a, b any) bool {
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

// customFieldRows scans the project for the selected base's struct fields and
// returns them as read-only rows — the fallback for a project custom widget the
// catalog can't construct. Empty when no project root is wired or nothing
// matches. Mirrors the designer VariantsPanel's customFieldNodes.
func (v *Variants) customFieldRows() []inputs.PropertyRow {
	if v.projectRoot == nil {
		return nil
	}
	root := v.projectRoot()
	if root == "" {
		return nil
	}
	var rows []inputs.PropertyRow
	for _, ps := range projectstructs.Scan(root) {
		if ps.Name != v.base {
			continue
		}
		for _, f := range ps.Fields {
			rows = append(rows, inputs.PropertyRow{
				Key:   data.Key("cf:" + f.Name),
				Kind:  inputs.PropertyNote,
				Label: f.Name,
				Note:  f.Type,
			})
		}
		break
	}
	return rows
}

// styleRows enumerates the variant's style-typed fields (FieldColor / FieldDim)
// as Style-table rows via styleFieldRows. Every widget carries its style as
// ColorValue / DimValue fields now, so this is always the field-override editor.
func (v *Variants) styleRows() []inputs.PropertyRow {
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	// Style is editable for a custom variant always, and for a BUILT-IN only under
	// dev mode.
	owned := !vr.BuiltIn || DevEditGlimmerVariants
	// Every widget carries its style as ColorValue / DimValue FIELDS now (the
	// unified model), so the Style table always edits those field overrides
	// directly — there is no separate theme-StyleLayer path.
	return v.styleFieldRows(owned)
}

// styleFieldRows enumerates a non-theme-kind widget's FieldColor / FieldDim
// catalog fields as Style-table rows — the unified-model style editor, where a
// colour or dimension is an ordinary field. The value cell shows the field's
// EFFECTIVE value (the widget's Get reports its derived token even while the
// slot is unset, so a colour is never blank), and editing it writes an override
// on the variant — exactly the fieldsRows editing path, just filtered to the
// style-typed fields. There is no inherit toggle: the field model has no nil
// slot, so the Set column is left blank.
func (v *Variants) styleFieldRows(owned bool) []inputs.PropertyRow {
	w, ok := catalog.Get(v.base)
	if !ok {
		return nil
	}
	vr, _ := catalog.LookupVariant(v.base, v.variantName)
	// The first column is a Show checkbox governing whether the style field is
	// surfaced in an INSTANCE's inspector. Style fields are pure opt-in — hidden
	// unless the variant's InspectorFields lists them (see toggleVariantStyleShow
	// and the inspector's kind-aware filter) — so the checkbox is plain membership,
	// default unchecked. The value cell edits the variant's default regardless.
	shown := map[string]bool{}
	for _, name := range vr.InspectorFields {
		shown[name] = true
	}
	eff := v.effValues
	var rows []inputs.PropertyRow
	for _, f := range w.Style {
		cur := f.Default
		if e, ok := eff[f.Name]; ok {
			cur = e
		}
		name := f.Label
		if name == "" {
			name = f.Name
		}
		row := inputs.PropertyRow{Key: data.Key("sf:" + f.Name), Label: name, Field: f, Value: cur, ReadOnly: !owned, Toggle: propertyToggle(shown[f.Name]), ToggleLocked: !owned}
		rows = append(rows, v.conditionRow(row, f, owned))
	}
	return rows
}

// valueColW is the value column width shared by the row cells that pin a value
// editor (the Inspector, field conditions).
const valueColW = 130

// The grid action names the Rules and Descendants grids declare: a parent row
// lists the ones that apply to it.
const (
	gridActionUp     = "up"
	gridActionDown   = "down"
	gridActionAdd    = "add"
	gridActionDelete = "delete"
)

// propertyToggle maps a checkbox state onto a grid toggle cell.
func propertyToggle(on bool) inputs.PropertyToggle {
	if on {
		return inputs.ToggleOn
	}
	return inputs.ToggleOff
}

func nameLabel(id, text string) core.Widget {
	l := inputs.NewLabel(id, text)
	l.Typography = theme.UITextStyleBody
	l.SetStretch(1, 0)
	return l
}

func valueLabel(id, text string) core.Widget {
	l := inputs.NewLabel(id, text)
	l.Typography = theme.UITextStyleCaption
	l.SetFixedSize(valueColW, 0)
	return l
}
