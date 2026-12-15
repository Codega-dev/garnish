package pages

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/workflowgraph"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestConfigureBindingGlimmerRoundTrips asserts the hand-authored wizard file is
// a real designed .glimmer.go: goread parses its Build() into a document
// carrying the IDs the plumbing resolves by FindByID. If the designer ever
// rewrites Build() and drops one of these, the plumbing would silently get
// nil handles — this catches that at test time.
func TestConfigureBindingGlimmerRoundTrips(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	src, err := os.ReadFile("configure_binding.glimmer.go")
	if err != nil {
		t.Fatalf("os.ReadFile: %v", err)
	}
	doc, err := goread.ParseSource("configure_binding.glimmer.go", src, reg)
	if err != nil {
		t.Fatalf("goread.ParseSource: %v", err)
	}
	for _, id := range []string{
		"Stepper",
		"SourceNext", "SourceDone",
		// Step 2 (Bind) is the redesigned columns-config layout; only its
		// nav is runtime-resolved. The available list / preview tree that the
		// old design resolved were removed — the binding wiring is reworked in a
		// follow-up (see configure_data.go wire()).
		"ColumnsBack", "ColumnsNext", "ColumnsDone",
		"FilterBack", "FilterNext", "FilterDone",
		"BehaviorBack", "BehaviorDone",
	} {
		if doc.FindByID(id) == nil {
			t.Errorf("designed wizard missing widget id %q that the plumbing resolves", id)
		}
	}
	// The Source and Filter step bodies are the shared binding panels, each a
	// designed card mounted ahead of its step's nav row: their controls live
	// in the panels' own documents.
	for file, ids := range map[string][]string{
		"../cards/bind_source_panel.glimmer.go": {"SourcePickerHost", "AggSection", "AggFunc", "AggColumn", "LockedTable", "LockedHint"},
		"../cards/bind_filter_panel.glimmer.go": {"FilterPrompt", "ClausesHost", "AddCond", "FilterCount"},
	} {
		pdoc, err := goread.Parse(file, reg)
		if err != nil {
			t.Fatalf("goread.Parse %s: %v", file, err)
		}
		for _, id := range ids {
			if pdoc.FindByID(id) == nil {
				t.Errorf("designed panel %s missing widget id %q that the plumbing resolves", file, id)
			}
		}
	}
	// The Source step is the shared picker, embedded as one node — its inner
	// controls live in the picker's own document, parsed from its own file.
	pdoc, err := goread.Parse("data_source_picker.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread.Parse data_source_picker: %v", err)
	}
	for _, id := range []string{
		"SourceKind", "SourceTable", "FunctionCallDropdown", "SourceHint", "SourcePrompt",
	} {
		if pdoc.FindByID(id) == nil {
			t.Errorf("designed picker missing widget id %q that the plumbing resolves", id)
		}
	}
	// The table picker is embedded in the Server-table card, per the mock —
	// it must round-trip as a CHILD of the radio, not a sibling.
	if kindNode := pdoc.FindByID("SourceKind"); kindNode != nil {
		found := false
		for i := range kindNode.Children {
			if kindNode.Children[i].ID == "SourceTable" {
				found = true
			}
		}
		if !found {
			t.Error("SourceTable must round-trip as a child of SourceKind (embedded in the card)")
		}
	}
}

// TestColumnDropdownKind covers which columns can be edited via an in-cell
// dropdown, and which dropdown kind each gets: an enum or plain FK column offers
// its full value list ("options"); a workflow-state FK (→ workflowStates) offers
// only its legal transitions ("transitions"); a free-text column offers none.
func TestColumnDropdownKind(t *testing.T) {
	ds := &models.Dataset{Columns: []models.ColumnBinding{
		{Field: "title"}, // plain → no dropdown
		{Field: "severity", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"low", "high"}}},
		{Field: "assignee.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "persons", FKField: "assigneeId"}},
		{Field: "state.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "workflowStates", FKField: "stateId"}},
	}}
	cases := []struct {
		col  int
		want string
	}{{0, ""}, {1, "options"}, {2, "options"}, {3, "transitions"}}
	for _, c := range cases {
		if got := columnDropdownKind(ds, c.col); got != c.want {
			t.Errorf("columnDropdownKind(col %d) = %q, want %q", c.col, got, c.want)
		}
	}
	// The "Dropdown" cell type is offered only for editable columns.
	ct := NewConfigureBinding()
	ct.cx = bindingContext{doc: func() *models.Document { return models.New() }}
	if types := ct.cellTypesForColumn(ds, 0); contains(types, dropdownCellType) {
		t.Error("plain column should not offer the Dropdown cell type")
	}
	if types := ct.cellTypesForColumn(ds, 3); !contains(types, dropdownCellType) {
		t.Error("state column should offer the Dropdown cell type")
	}
}

// TestCellTypeCandidates_TrackTheCatalog: the Cell Type vocabulary is derived
// from the catalog's DisplayTypes, so it offers exactly the widgets that can
// render a given value — and never one that isn't a cell widget at all.
func TestCellTypeCandidates_TrackTheCatalog(t *testing.T) {
	str := cellTypeCandidates("string")
	for _, want := range []string{"Label", "Chip", "TextInput"} {
		if !contains(str, want) {
			t.Errorf("string cell types = %v, want it to include %q", str, want)
		}
	}
	// Not cell widgets — none of these declare DisplayTypes.
	for _, unwanted := range []string{"Button", "ProgressBar", "Avatar", "Icon", "Image"} {
		if contains(str, unwanted) {
			t.Errorf("%q is not a cell widget but is offered: %v", unwanted, str)
		}
	}
	// A bare ComboBox cell has no options — Dropdown is the one that carries
	// the field's values, and offering both reads as two names for one thing.
	if contains(str, comboBoxCellType) {
		t.Errorf("ComboBox is the unpopulated twin of %s and must not be offered: %v", dropdownCellType, str)
	}
	// A bool field can't be rendered by a text-only cell.
	b := cellTypeCandidates("bool")
	if !contains(b, "Checkbox") || !contains(b, "ButtonGroup") {
		t.Errorf("bool cell types = %v, want Checkbox and ButtonGroup", b)
	}
	if contains(b, "Chip") || contains(b, "ComboBox") {
		t.Errorf("bool cell types = %v, want no string-only widgets", b)
	}
	// Label renders every scalar and is the default, so it leads.
	if len(str) == 0 || str[0] != "Label" {
		t.Errorf("cell types = %v, want Label first", str)
	}
}

// TestCellTypesForColumn_NarrowedToFieldType: the popover offers only the
// widgets compatible with the bound field, and offers the in-cell Dropdown for
// an enum even when the column carries no stored FilterSource (the state a
// design parsed back from generated source is in).
func TestCellTypesForColumn_NarrowedToFieldType(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "severity"}, {Field: "flagged"}, {Field: "title"}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{
			{Name: "severity", Base: "enum", EnumValues: []string{"low", "high"}},
			{Name: "flagged", Base: "bool"},
			{Name: "title", Base: "text"},
		}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)
	ds := datasetForTarget(doc, "grid")

	// An enum's value must be one of a known set, so the only cell offered is
	// the picker over that set — plus the per-value Icon. A free-text cell
	// could hold a value the field cannot take, and a plain label is what an
	// unset cell type already gives.
	enum := ct.cellTypesForColumn(ds, 0)
	if !equalStrs(enum, []string{dropdownCellType, richTextCellType, iconCellType, statusChipCellType}) {
		t.Errorf("enum column cell types = %v, want exactly [%s %s %s %s]", enum, dropdownCellType, richTextCellType, iconCellType, statusChipCellType)
	}
	for _, unwanted := range []string{"Label", "TextInput", "FontPicker", comboBoxCellType, "Checkbox", chipCellType} {
		if contains(enum, unwanted) {
			t.Errorf("enum column must not offer %q: %v", unwanted, enum)
		}
	}

	b := ct.cellTypesForColumn(ds, 1)
	if !contains(b, "Checkbox") {
		t.Errorf("bool column cell types = %v, want Checkbox", b)
	}
	if contains(b, dropdownCellType) {
		t.Errorf("bool column has no fixed value set but offers a dropdown: %v", b)
	}
	if !contains(b, iconCellType) {
		t.Errorf("bool column cell types = %v, want Icon (yes/no values are known)", b)
	}

	text := ct.cellTypesForColumn(ds, 2)
	// A plain text column can learn its values from the data, so it offers
	// both value cell types (a list is suggested, then confirmed).
	if !contains(text, iconCellType) || !contains(text, statusChipCellType) {
		t.Errorf("text column cell types = %v, want Icon and Status chip", text)
	}
}

// TestColumnIconValues covers the known-value helper behind the Icon cell
// type: enum values, true/false for bools, nothing for free text or relation
// paths (which schemaColumnFor does not resolve).
func TestColumnIconValues(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{
		{Field: "severity"}, {Field: "flagged"}, {Field: "title"}, {Field: "state.name"},
	}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{
			{Name: "severity", Base: "enum", EnumValues: []string{"low", "high"}},
			{Name: "flagged", Base: "bool"},
			{Name: "title", Base: "text"},
			{Name: "state", Base: "uuid", IsFK: true, FKTable: "states"},
		}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)
	ds := datasetForTarget(doc, "grid")

	if got := ct.columnIconValues(ds, 0); !equalStrs(got, []string{"low", "high"}) {
		t.Errorf("enum icon values = %v, want [low high]", got)
	}
	if got := ct.columnIconValues(ds, 1); !equalStrs(got, []string{"true", "false"}) {
		t.Errorf("bool icon values = %v, want [true false]", got)
	}
	if got := ct.columnIconValues(ds, 2); len(got) != 0 {
		t.Errorf("text icon values = %v, want none", got)
	}
	if got := ct.columnIconValues(ds, 3); len(got) != 0 {
		t.Errorf("relation-path icon values = %v, want none", got)
	}
}

// TestSetColumnCellType_DropdownBackfillsValueSource: picking Dropdown on a
// column whose FilterSource was lost in a source round-trip re-derives it, so
// the generated in-cell dropdown has values to show.
func TestSetColumnCellType_DropdownBackfillsValueSource(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "severity"}} // no FilterSource
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{{Name: "severity", Base: "enum", EnumValues: []string{"low", "high"}}}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)

	ct.setColumnCellType(0, dropdownCellType)

	ds := datasetForTarget(doc, "grid")
	if ds.Columns[0].Dropdown != "options" {
		t.Errorf("Dropdown = %q, want options", ds.Columns[0].Dropdown)
	}
	fs := ds.Columns[0].FilterSource
	if fs == nil || fs.Kind != "enum" || len(fs.EnumValues) != 2 {
		t.Errorf("FilterSource not re-derived from the schema: %+v", fs)
	}
}

// TestConfigureBindingColumnIcon_PersistsValueIcons: picking Icon seeds one
// entry per known value with no CellType, an icon pick persists in the
// document and reaches the preview, picking Dropdown afterwards removes the
// list, and reopening the popover shows Icon selected.
func TestConfigureBindingColumnIcon_PersistsValueIcons(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "severity"}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{{Name: "severity", Base: "enum", EnumValues: []string{"low", "high"}}}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)

	// Picking Icon seeds one entry per known value with an empty icon, clears
	// the CellType key (icons draw from ValueIcons alone) and the Dropdown.
	ct.setColumnCellType(0, iconCellType)
	maps := colMaps(doc.FindByID("grid"))
	m, _ := maps[0].(map[string]interface{})
	if _, wrote := m["CellType"]; wrote {
		t.Errorf("Icon must clear the CellType key, got %q", m["CellType"])
	}
	ds := datasetForTarget(doc, "grid")
	if ds.Columns[0].Dropdown != "" {
		t.Errorf("Icon must clear the dataset Dropdown, got %q", ds.Columns[0].Dropdown)
	}
	icons, _ := m["ValueIcons"].([]interface{})
	if len(icons) != 2 {
		t.Fatalf("ValueIcons = %v, want one entry per known value", m["ValueIcons"])
	}
	for i, want := range []string{"low", "high"} {
		em, _ := icons[i].(map[string]interface{})
		if em["Value"] != want || em["Icon"] != "" {
			t.Errorf("entry %d = %v, want Value %q with empty Icon", i, em, want)
		}
	}

	// An icon pick (the form's ValueIcons change) persists in the document and
	// reaches the preview.
	ct.setColumnDisplayVal(0, "ValueIcons", valueIconsToMaps([]cards.ColumnValueIcon{
		{Value: "low", Icon: "arrow_up"}, {Value: "high", Icon: ""},
	}))
	got := valueIconsForForm(colMaps(doc.FindByID("grid")), 0)
	if len(got) != 2 || got[0].Icon != "arrow_up" || got[1].Icon != "" {
		t.Errorf("stored entries = %v, want low→arrow_up, high→none", got)
	}
	cols := ct.displayColumns(ct.dataset())
	if len(cols) != 1 || len(cols[0].ValueIcons) != 2 || cols[0].ValueIcons[0].Icon != "arrow_up" {
		t.Errorf("preview column did not carry the icon pick: %+v", cols)
	}

	// Picking another cell type removes the list.
	ct.setColumnCellType(0, dropdownCellType)
	if hasValueIcons(colMaps(doc.FindByID("grid")), 0) {
		t.Error("picking Dropdown must remove the ValueIcons list")
	}

	// Reopening the popover for a column with entries shows Icon selected.
	ct.setColumnCellType(0, iconCellType)
	anchor := core.NewBaseWidget("icon-test-anchor")
	ct.openColumnDisplay(0, "", anchor)
	if ct.displayPopover == nil {
		t.Fatal("popover did not open")
	}
	combo, _ := core.FindByID(ct.displayPopover, "CellTypeCombo").(*inputs.ComboBox)
	if combo == nil {
		t.Fatal("CellTypeCombo absent from the popover")
	}
	if got := combo.Options()[combo.Selected]; got != iconCellType {
		t.Errorf("reopened popover selects %q, want Icon", got)
	}
	ct.displayPopover.Dismiss()
}

// TestConfigureBindingWiresHandles: NewConfigureBinding resolves every widget
// handle from Build() — the FindByID plumbing actually connects, including
// the picker embedded in the RadioCard tile.
func TestConfigureBindingWiresHandles(t *testing.T) {
	ct := NewConfigureBinding()
	checks := map[string]bool{
		"stepper":     ct.stepper == nil,
		"picker":      ct.picker == nil,
		"columnsStep": ct.columnsStep == nil,
		"filterStep":  ct.filterStep == nil,
		"clausesHost": ct.clausesHost == nil,
		"filterCount": ct.filterCount == nil,
		"sourceNext":  ct.sourceNext == nil,
		"sourceDone":  ct.sourceDone == nil,
		"filterNext":  ct.filterNext == nil,
		"filterDone":  ct.filterDone == nil,
		"columnsNext": ct.columnsNext == nil,
		"columnsDone": ct.columnsDone == nil,
	}
	for name, missing := range checks {
		if missing {
			t.Errorf("%s handle not resolved", name)
		}
	}
	// The picker's inner controls resolve through it by their authored IDs.
	for _, id := range []string{"SourceKind", "SourceTable", "FunctionCallDropdown", "SourceHint", "Container3"} {
		if core.FindByID(ct, id) == nil {
			t.Errorf("picker inner control %q not resolved", id)
		}
	}
}

// containerBindingDoc builds a doc with a bound container: a "cards" Container
// whose template child holds a bindable Label, plus its dataset.
func containerBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Container", ID: "card", Children: []models.NodeJSON{
			{Type: "Label", ID: "card-title"},
		}},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "tickets"},
	}}
	return doc
}

// tableBindingDoc builds a doc with a bound Table widget.
func tableBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:   "grid",
		Target: "grid",
		Op:     ops.TableQuery{Field: "tickets"},
	}}
	return doc
}

// testBindingContext wires a ConfigureBinding to a doc with the same closures
// the Designer supplies, minus the canvas/dialog side effects.
func testBindingContext(doc *models.Document, nodeID string, kind bindKind, committed *int) bindingContext {
	reg := catalog.New()
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "users"} },
		columnsFor: func(string) []string { return []string{"title", "state", "createdAt"} },
		template: func() (ids, labels []string) {
			return bindableTemplateWidgets(reg, doc, nodeID)
		},
		kind:   kind,
		commit: func() { *committed++ },
	}
}

// testSourceKind resolves the shared picker's kind radio inside a configured
// wizard, for tests that assert or drive the source step's visible state.
func testSourceKind(ct *ConfigureBinding) *inputs.RadioButton {
	b, _ := core.FindByID(ct, "SourceKind").(*inputs.RadioButton)
	return b
}

// testSourceFunc resolves the shared picker's Function Call combo inside a
// configured wizard.
func testSourceFunc(ct *ConfigureBinding) *inputs.ComboBox {
	b, _ := core.FindByID(ct, "FunctionCallDropdown").(*inputs.ComboBox)
	return b
}

// editColumnCell commits a cell edit the way the Tree does: it finds the
// declared column whose Field is field and publishes the DesignerCellEdited
// event the in-cell editor commits with.
func editColumnCell(t *testing.T, ct *ConfigureData, node *inputs.TreeNode, field, text string) {
	t.Helper()
	for col, c := range ct.colsTree.Columns() {
		if c.Field == field {
			ct.onColumnCellEdited(inputs.DesignerCellEditedEvent{Node: node, Col: col, Text: text})
			return
		}
	}
	t.Fatalf("the Columns list declares no field %q", field)
}

// TestConfigureBindingColumnStyling_PersistsCellType: a used field's row carries
// the styling gear, and a display edit writes into the target's authored
// Columns prop and re-styles the preview columns — without touching the field
// binding. Styling lives on the Columns row; there is no separate step.
func TestConfigureBindingColumnStyling_PersistsCellType(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}, {Field: "state"}}
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	used := ct.colsTree.Root().Children[0]
	if got := len(ct.colsTree.Columns()); got != 5 {
		t.Fatalf("columns should be [tick, field, type, header, gear], got %d", got)
	}
	if used.Record["hasGear"] != true {
		t.Errorf("used row should carry the styling gear, got hasGear=%v", used.Record["hasGear"])
	}
	// An unused field has no column to style, so it carries neither control.
	unused := ct.colsTree.Root().Children[len(ct.colsTree.Root().Children)-1]
	if unused.Record["hasGear"] != false {
		t.Error("unused row should carry no gear")
	}
	if _, hasTitle := unused.Record["title"]; hasTitle {
		t.Error("unused row should carry no header value")
	}

	ct.setColumnDisplayVal(0, "CellType", "Chip")
	ct.setColumnDisplayVal(0, "Align", "Center")
	ct.setColumnDisplayVal(0, "Width", 120)
	ct.setColumnDisplayVal(0, "Sortable", true)

	m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if m["CellType"] != "Chip" {
		t.Errorf("CellType = %v, want Chip", m["CellType"])
	}
	if m["Align"] != "Center" {
		t.Errorf("Align = %v, want Center", m["Align"])
	}
	if m["Width"] != 120 {
		t.Errorf("Width = %v, want 120", m["Width"])
	}
	if m["Sortable"] != true {
		t.Errorf("Sortable = %v, want true", m["Sortable"])
	}
	// The field binding (Bind-data's job) is untouched by a display edit.
	if _, wrote := m["Field"]; wrote {
		t.Errorf("display edit must not write the Field binding, got %v", m["Field"])
	}
	if committed == 0 {
		t.Error("display edits should commit to the host")
	}

	cols := ct.displayColumns(ct.dataset())
	if len(cols) < 1 {
		t.Fatal("displayColumns returned no columns")
	}
	if cols[0].CellType != "Chip" || cols[0].Align != inputs.ColumnAlignCenter || cols[0].Width != 120 || !cols[0].Sortable {
		t.Errorf("preview column 0 did not reflect the display edits: %+v", cols[0])
	}
}

// TestConfigureData_ColumnRowsFollowTheFields: the Columns rows are records
// read by the declared column forms — the tick is the "used" field, the gear
// the "hasGear" record key behind the CellTemplate — and a gear click arrives
// as the Tree's RowAction, not a per-row Button's own subscription.
func TestConfigureData_ColumnRowsFollowTheFields(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	for _, f := range []string{"title", "state", "createdAt"} {
		ct.toggleField(f, true)
	}
	vis := ct.colsTree.VisibleNodes()
	if len(vis) != 3 {
		t.Fatalf("rows = %d, want 3", len(vis))
	}
	for i, n := range vis {
		if got := ct.colsTree.CellRawValue(n, 0); got != true {
			t.Errorf("row %d (%q) used = %v, want true", i, n.Label, got)
		}
	}

	ct.toggleField("createdAt", false)
	vis = ct.colsTree.VisibleNodes()
	if len(vis) < 2 {
		t.Fatalf("rows = %d after one untick, want at least 2", len(vis))
	}
	for i, n := range vis[:2] {
		if got := ct.colsTree.CellRawValue(n, 0); got != true {
			t.Errorf("row %d (%q) used = %v, want true after one untick", i, n.Label, got)
		}
	}

	for _, f := range []string{"title", "state"} {
		ct.toggleField(f, false)
	}
	for _, n := range ct.colsTree.VisibleNodes() {
		if got := ct.colsTree.CellRawValue(n, 0); got == true {
			t.Errorf("row %q still reads used after every field was unticked", n.Label)
		}
		if n.Record["hasGear"] != false {
			t.Errorf("row %q shows a gear with no column to configure", n.Label)
		}
	}

	// One used field back: a RowAction without a Cell anchors nothing, while
	// the wired RowAction path opens the display popover on the clicked gear.
	ct.toggleField("title", true)
	node := ct.colsTree.VisibleNodes()[0]
	ct.colsTree.FireRowAction(ct.colGearCol, node)
	if ct.displayPopover != nil {
		t.Fatal("a RowAction without a Cell should not open the gear popover")
	}
	someButton := core.NewBaseWidget("gear-anchor")
	ct.onColumnRowAction(inputs.RowActionEvent{Col: ct.colGearCol, Row: inputs.RowActivated{Node: node}, Cell: someButton})
	if ct.displayPopover == nil {
		t.Fatal("the gear's RowAction should open the display popover")
	}
	ct.displayPopover.Dismiss()
}

// TestConfigureBindingSourceKind: the source kind is read from the dataset on
// open (bound → Server table) and switching to Standalone removes the
// dataset — manual rows, not a blank query.
func TestConfigureBindingSourceKind(t *testing.T) {
	doc := containerBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("cards", testBindingContext(doc, "cards", bindItems, &committed))

	if ct.picker == nil || ct.picker.KindIndex() != int(DataSourceTable) {
		t.Fatalf("kind for a tickets-bound container = %v, want DataSourceTable (%d)", ct.picker, srcKindTable)
	}
	ct.applySourceKind(srcKindStandalone)
	if ds := datasetForTarget(doc, "cards"); ds != nil {
		t.Errorf("Standalone should remove the dataset, still have %+v", ds)
	}
}

// TestConfigureBindingPopulatesFunctionSources: the Function Call source combo is
// filled from the host's in-scope row-source discovery (the ancestor-scope walk
// + package scan the Designer supplies via functionSources).
func TestConfigureBindingPopulatesFunctionSources(t *testing.T) {
	doc := containerBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	cx := testBindingContext(doc, "cards", bindItems, &committed)
	cx.functionSources = func() []models.FuncSource {
		return []models.FuncSource{{Recv: "Variants", Name: "FieldsSource"}, {Recv: "Variants", Name: "StyleSource"}}
	}
	ct.Configure("cards", cx)

	combo, _ := core.FindByID(ct, "FunctionCallDropdown").(*inputs.ComboBox)
	if combo == nil {
		t.Fatal("function-source combo (FunctionCallDropdown) missing from the designed wizard")
	}
	if got := combo.Options(); len(got) != 2 || got[0] != "FieldsSource" || got[1] != "StyleSource" {
		t.Fatalf("function-source combo options = %v, want [FieldsSource StyleSource]", got)
	}
}

// TestConfigureBindingFunctionSourceStoresPick: picking a function (select + apply
// the Function Call kind) creates a function-source dataset carrying the chosen
// receiver + name and no query Op.
func TestConfigureBindingFunctionSourceStoresPick(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "fields"})
	committed := 0
	ct := NewConfigureBinding()
	cx := testBindingContext(doc, "fields", bindItems, &committed)
	cx.functionSources = func() []models.FuncSource {
		return []models.FuncSource{{Recv: "Variants", Name: "FieldsSource"}}
	}
	ct.Configure("fields", cx)

	combo, _ := core.FindByID(ct, "FunctionCallDropdown").(*inputs.ComboBox)
	if combo == nil {
		t.Fatal("function-source combo missing")
	}
	combo.Selected = 0
	ct.applySourceKind(srcKindFunction)

	ds := datasetForTarget(doc, "fields")
	if ds == nil || ds.SourceFunc == nil {
		t.Fatalf("picking a function should create a function-source dataset, got %+v", ds)
	}
	if ds.SourceFunc.Recv != "Variants" || ds.SourceFunc.Name != "FieldsSource" {
		t.Fatalf("SourceFunc = %+v, want {Variants FieldsSource}", *ds.SourceFunc)
	}
	if ds.Op != nil {
		t.Errorf("a function source must not carry a query Op")
	}
}

// funcSourceCx builds a ConfigureBinding wired to a Tree bound to a Function Call
// source that declares a three-field menu (Variant / Text / FullWidth) via
// funcColumns. Shared by the function-source column-editor tests.
func funcSourceCx(t *testing.T) (*ConfigureBinding, *models.Document) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "VariantMatrixSource"},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.funcColumns = func(recv, name string) []funcColumn {
		return []funcColumn{
			{Name: "Variant", Field: "Variant"},
			{Name: "Text", Field: "Text"},
			{Name: "Full width", Field: "FullWidth"},
		}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)
	return ct, doc
}

// TestConfigureBindingFunctionSourceAvailable: a Tree bound to a function source
// lists the source's declared fields on the Columns list (keyed by Field), all
// unused to begin with.
func TestConfigureBindingFunctionSourceAvailable(t *testing.T) {
	ct, _ := funcSourceCx(t)

	root := ct.colsTree.Root()
	if root == nil || len(root.Children) != 3 {
		t.Fatalf("columns list should offer the 3 declared fields, got %+v", root)
	}
	// Each row resolves to its Field, not just the display label.
	if got := ct.rowField(root.Children[2], root.Children[2].Label); got != "FullWidth" {
		t.Errorf("rowField for row 2 = %q, want FullWidth", got)
	}
	for _, n := range root.Children {
		if ct.fieldIncluded(ct.rowField(n, n.Label)) {
			t.Errorf("no columns authored yet, but %q reads as used", n.Label)
		}
	}
	// Nothing to reorder until two fields are used.
	if ct.colsTree.RowDragAlways {
		t.Error("reorder affordance shown with no used fields")
	}
}

// TestConfigureBindingFunctionSourceAddEditRemove: ticking a field authors a
// column (no cell-type pick — the cell derives from the value type) on the
// target's Columns prop with its Field binding; editing the header writes
// through; unticking removes it.
func TestConfigureBindingFunctionSourceAddEditRemove(t *testing.T) {
	ct, doc := funcSourceCx(t)

	ct.toggleField("Text", true)
	node := doc.FindByID("grid")
	maps := colMaps(node)
	if len(maps) != 1 || entryString(maps, 0, "Field") != "Text" {
		t.Fatalf("including Text should author one column bound to it, got %+v", maps)
	}
	// Seeded from the schema: header from Name. No CellType is authored — the
	// cell renders from the value's type at runtime.
	if got := entryString(maps, 0, "Title"); got != "Text" {
		t.Errorf("seeded Title = %q, want Text", got)
	}
	if got := entryString(maps, 0, "CellType"); got != "" {
		t.Errorf("no CellType should be authored, got %q", got)
	}

	// A used field sorts to the top and carries the header editor.
	crow := ct.colsTree.Root().Children[0]
	if crow.Label != "Text" {
		t.Fatalf("used field should sort first, got %q", crow.Label)
	}
	// A function source's fields carry no schema type, so the row is
	// [tick, field, header, gear] — no type column.
	editColumnCell(t, ct, crow, "title", "Label text")
	maps = colMaps(doc.FindByID("grid"))
	if entryString(maps, 0, "Title") != "Label text" {
		t.Errorf("header edit did not persist: %+v", maps[0])
	}

	// The field stays on the list — it is used, not removed from the vocabulary.
	if !ct.fieldIncluded("Text") {
		t.Error("Text should read as used once ticked")
	}
	if len(ct.colsTree.Root().Children) != 3 {
		t.Errorf("using a field removed it from the list: %d rows, want 3", len(ct.colsTree.Root().Children))
	}

	ct.toggleField("Text", false)
	if got := colMaps(doc.FindByID("grid")); len(got) != 0 {
		t.Errorf("unticking should remove the column, got %+v", got)
	}
}

// TestConfigureBindingFunctionSourceDropAndReorder: used fields sort to the top in
// column order, and a reorder drag permutes them.
func TestConfigureBindingFunctionSourceDropAndReorder(t *testing.T) {
	ct, doc := funcSourceCx(t)

	ct.toggleField("Variant", true)
	ct.toggleField("Text", true)
	if got := columnFields(doc, "grid"); !equalStrs(got, []string{"Variant", "Text"}) {
		t.Fatalf("including in order should give [Variant Text], got %v", got)
	}
	if got := rowLabels(ct.colsTree)[:2]; !equalStrs(got, []string{"Variant", "Text"}) {
		t.Fatalf("used fields should head the list in column order, got %v", got)
	}

	// Reorder: drag the Text row (column 1) onto the first slot.
	ct.onColumnRowMoved(ct.colsTree.Root().Children[1], nil, 0)
	if got := columnFields(doc, "grid"); !equalStrs(got, []string{"Text", "Variant"}) {
		t.Fatalf("reorder should give [Text Variant], got %v", got)
	}
}

// columnFields returns the Field key of each authored column on node, in order.
func columnFields(doc *models.Document, id string) []string {
	maps := colMaps(doc.FindByID(id))
	out := make([]string, len(maps))
	for i := range maps {
		out[i] = entryString(maps, i, "Field")
	}
	return out
}

func equalStrs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestConfigureBindingStepperNavigable: the Continue/Back buttons advance and
// rewind the stepper, and the headers are clickable too (NonLinear).
func TestConfigureBindingStepperNavigable(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	if !ct.stepper.NonLinear {
		t.Error("stepper must be NonLinear so every step header is clickable")
	}
	if got := ct.stepper.Count(); got != 3 {
		t.Fatalf("step count = %d, want 3 (Source/Filter/Bind)", got)
	}
	if got := ct.stepper.ActiveStep(); got != 0 {
		t.Fatalf("initial step = %d, want 0 (Source)", got)
	}
	next, _ := core.FindByID(ct, "SourceNext").(*inputs.Button)
	next.TriggerClick()
	if got := ct.stepper.ActiveStep(); got != 1 {
		t.Fatalf("after Continue, step = %d, want 1 (Filter)", got)
	}
	// Filter → Bind (terminal: its Continue hides, every step keeps Done).
	filterNext, _ := core.FindByID(ct, "FilterNext").(*inputs.Button)
	filterNext.TriggerClick()
	if got := ct.stepper.ActiveStep(); got != 2 {
		t.Fatalf("after Continue, step = %d, want 2 (Bind)", got)
	}
	if ct.columnsNext.IsVisible() {
		t.Error("Bind Continue must hide on the terminal step")
	}
	for _, id := range []string{"SourceDone", "FilterDone", "ColumnsDone"} {
		done, _ := core.FindByID(ct, id).(*inputs.Button)
		if done == nil || !done.IsVisible() {
			t.Errorf("Done button %q missing or hidden", id)
		}
	}
	bindBack, _ := core.FindByID(ct, "ColumnsBack").(*inputs.Button)
	bindBack.TriggerClick()
	if got := ct.stepper.ActiveStep(); got != 1 {
		t.Fatalf("after Bind Back, step = %d, want 1 (Filter)", got)
	}
	filterBack, _ := core.FindByID(ct, "FilterBack").(*inputs.Button)
	filterBack.TriggerClick()
	if got := ct.stepper.ActiveStep(); got != 0 {
		t.Fatalf("after Filter Back, step = %d, want 0 (Source)", got)
	}
}

// TestConfigureBindingToggleField_Table: checking a field in the Available
// pane binds it as a Dataset column; unchecking removes it.
func TestConfigureBindingToggleField_Table(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	ct.toggleField("title", true)
	ct.toggleField("state", true)
	ds := datasetForTarget(doc, "grid")
	if got := ds.Fields(); len(got) != 2 || got[0] != "title" || got[1] != "state" {
		t.Fatalf("columns after picks = %v, want [title state]", got)
	}
	ct.toggleField("title", false)
	ds = datasetForTarget(doc, "grid")
	if got := ds.Fields(); len(got) != 1 || got[0] != "state" {
		t.Fatalf("columns after unpick = %v, want [state]", got)
	}
	if committed == 0 {
		t.Error("toggleField did not fire the host commit hook")
	}
}

// TestConfigureBindingToggleField_Container: for a container target the same
// gesture binds the field to a template widget (ItemBindings).
func TestConfigureBindingToggleField_Container(t *testing.T) {
	doc := containerBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("cards", testBindingContext(doc, "cards", bindItems, &committed))

	ct.toggleField("title", true)
	ds := datasetForTarget(doc, "cards")
	if len(ds.ItemBindings) != 1 || ds.ItemBindings[0].Column != "title" || ds.ItemBindings[0].Target != "card-title" {
		t.Fatalf("ItemBindings = %+v, want title → card-title", ds.ItemBindings)
	}
}

// TestBindableTemplateWidgetsCoversFullSet is the item-4 regression: step 2's
// widget picker offers every template descendant that declares a bind input,
// not just Label/Badge. After the glimmer bind-input expansion, Image / Chip /
// Avatar (and ProgressBar / Checkbox / Alert / Button) are bindable too, so a
// card template built from them is no longer a dead end.
func TestBindableTemplateWidgetsCoversFullSet(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Container", ID: "card", Children: []models.NodeJSON{
			{Type: "Label", ID: "t"},
			{Type: "Image", ID: "img"},
			{Type: "Chip", ID: "tag"},
			{Type: "Avatar", ID: "av"},
		}},
	}})
	ids, labels := bindableTemplateWidgets(reg, doc, "cards")
	want := map[string]bool{"t": false, "img": false, "tag": false, "av": false}
	for _, id := range ids {
		if _, ok := want[id]; ok {
			want[id] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Errorf("bindable widget %q not offered by step 2 (got ids=%v labels=%v)", id, ids, labels)
		}
	}
}

// comboBindingDoc builds a doc with a ComboBox whose options bind to a query.
func comboBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner"})
	doc.Datasets = []models.Dataset{{
		Name:   "owner",
		Target: "owner",
		Op:     ops.TableQuery{Field: "users"},
	}}
	return doc
}

// TestConfigureBindingToggleField_Options: item 3 — a ComboBox target picks a
// single option-label field; picking a second field replaces the first (one
// label only), and unpicking clears it.
func TestConfigureBindingToggleField_Options(t *testing.T) {
	doc := comboBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))

	ct.toggleField("title", true)
	ds := datasetForTarget(doc, "owner")
	if got := ds.Fields(); len(got) != 1 || got[0] != "title" {
		t.Fatalf("options label after first pick = %v, want [title]", got)
	}
	// A second pick replaces — a combo has exactly one label field.
	ct.toggleField("state", true)
	ds = datasetForTarget(doc, "owner")
	if got := ds.Fields(); len(got) != 1 || got[0] != "state" {
		t.Fatalf("options label after second pick = %v, want [state] (single, replaced)", got)
	}
	ct.toggleField("state", false)
	ds = datasetForTarget(doc, "owner")
	if got := ds.Fields(); len(got) != 0 {
		t.Fatalf("options label after unpick = %v, want empty", got)
	}
}

// stepLabels returns the wizard's current step labels in order — for tests
// asserting prune/restore behaviour.
func stepLabels(ct *ConfigureBinding) []string {
	var out []string
	for i := 0; i < ct.stepper.Count(); i++ {
		out = append(out, ct.stepper.StepLabel(i))
	}
	return out
}

// TestConfigureBindingColumnsChrome_Options: a query-bound ComboBox gets the
// label-picker chrome, not the table chrome — and no computed-column button,
// since a computed column carries no label field.
func TestConfigureBindingColumnsChrome_Options(t *testing.T) {
	seedDataFuncs()
	doc := comboBindingDoc()
	committed := 0
	cx := testBindingContext(doc, "owner", bindOptions, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{{Name: "title", Base: "text"}}
	}
	ct := NewConfigureBinding()
	ct.Configure("owner", cx)

	if lbl, _ := core.FindByID(ct, "ColumnsPrompt").(*inputs.Label); lbl == nil || lbl.Text != columnsTitleOptions {
		t.Errorf("Columns title = %v, want %q", lbl, columnsTitleOptions)
	}
	if lbl, _ := core.FindByID(ct, "ColsHint").(*inputs.Label); lbl == nil || lbl.Text != colsHintOptions {
		t.Errorf("Columns hint = %v, want %q", lbl, colsHintOptions)
	}
	if lbl, _ := core.FindByID(ct, "ColumnsHelp").(*inputs.Label); lbl == nil || lbl.Text != columnsHelpOptions {
		t.Errorf("Columns help = %v, want %q", lbl, columnsHelpOptions)
	}
	// Seedable string functions exist (columnsMeta feeds dcShout), yet the
	// button must stay hidden for an option target.
	if btn, _ := core.FindByID(ct, "AddComputedCol").(*inputs.Button); btn == nil || btn.Base().IsVisible() {
		t.Error("Add computed column must hide for an option target")
	}
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind"}) {
		t.Errorf("query-bound option steps = %v, want Source/Filter/Bind", got)
	}
}

// TestConfigureBindingStandaloneOptions_PruneSteps: a standalone ComboBox drops
// the Bind and Filter steps (no fields, no query) leaving Source (the manual
// editor) plus its Done; picking a table restores them.
func TestConfigureBindingStandaloneOptions_PruneSteps(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner",
		Props: map[string]interface{}{"Options": []string{"A", "B"}}})
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))

	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source"}) {
		t.Fatalf("standalone option steps = %v, want Source only", got)
	}

	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "tickets"})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind"}) {
		t.Fatalf("rebound option steps = %v, want Source/Filter/Bind", got)
	}

	// And back to Standalone prunes again.
	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source"}) {
		t.Fatalf("unbound option steps = %v, want Source only", got)
	}
}

// TestConfigureBindingStandaloneRows_HidesFilter: a standalone rows target has no
// dataset to filter, so the Filter step hides (Bind keeps its "pick a source"
// guidance); picking a table restores it.
func TestConfigureBindingStandaloneRows_HidesFilter(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind"}) {
		t.Fatalf("query-bound rows steps = %v, want Source/Filter/Bind", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Bind"}) {
		t.Fatalf("standalone rows steps = %v, want Source/Bind (Filter hidden)", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "tickets"})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind"}) {
		t.Fatalf("rebound rows steps = %v, want Source/Filter/Bind", got)
	}
}

// TestConfigureBindingStandaloneValue_HidesFilter: a standalone value sink has no
// rows to aggregate, so the Filter step hides leaving Source only; picking a
// table restores it.
func TestConfigureBindingStandaloneValue_HidesFilter(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "total"})
	doc.Datasets = []models.Dataset{{
		Name:   "total",
		Target: "total",
		Op:     ops.TableQuery{Field: "tickets"},
	}}
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("total", testBindingContext(doc, "total", bindValue, &committed))

	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter"}) {
		t.Fatalf("query-bound value steps = %v, want Source/Filter", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source"}) {
		t.Fatalf("standalone value steps = %v, want Source only (Filter hidden)", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "tickets"})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter"}) {
		t.Fatalf("rebound value steps = %v, want Source/Filter", got)
	}
}

// TestConfigureBindingStandaloneOptions_ManualList: the standalone Source step
// hosts the manual-options editor, which lists the widget's options as it
// will render them — no Preview step needed.
func TestConfigureBindingStandaloneOptions_ManualList(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner",
		Props: map[string]interface{}{"Options": []string{"A", "B"}}})
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))

	coll := ct.standaloneCollection()
	if coll == nil {
		t.Fatal("standalone target has no manual-options collection")
	}
	var got []string
	for i := 0; i < coll.Count(); i++ {
		got = append(got, coll.Label(i))
	}
	if !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Errorf("manual options = %v, want [A B]", got)
	}
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source"}) {
		t.Errorf("standalone steps = %v, want Source only", got)
	}
}

// standaloneOptionsTree resolves the Standalone card's manual-options editor
// tree inside a configured wizard, failing the test when absent.
func standaloneOptionsTree(t *testing.T, ct *ConfigureBinding) *inputs.Tree {
	t.Helper()
	tr, _ := core.FindByID(ct, "options-tree").(*inputs.Tree)
	if tr == nil {
		t.Fatal("Standalone card should host the manual-options editor, found none")
	}
	return tr
}

// TestConfigureBindingStandaloneOptionsEditor_Literal: a standalone ComboBox
// (no dataset) edits its own literal Options in the Source step — the tab
// adder equivalent the Standalone card was missing.
func TestConfigureBindingStandaloneOptionsEditor_Literal(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner",
		Props: map[string]interface{}{"Options": []string{"A", "B"}}})
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))

	if !ct.picker.HasStandaloneEditor() {
		t.Fatal("bindOptions wizard should host a Standalone options editor")
	}
	tr := standaloneOptionsTree(t, ct)
	if got := len(tr.Root().Children); got != 2 {
		t.Fatalf("editor rows = %d, want 2", got)
	}

	// Rename the first option through a real cell edit — with a long label,
	// to pin that no layer caps the length ("accuracy" is 8 chars).
	tr.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 200})
	var edit *inputs.Label
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if l, ok := w.(*inputs.Label); ok && l.Text == "A" {
			edit = l
			return
		}
		for _, ch := range w.Children() {
			walk(ch)
			if edit != nil {
				return
			}
		}
	}
	walk(tr)
	if edit == nil {
		t.Fatal("no editable cell for option A")
	}
	edit.BeginEdit()
	// A nil editor would panic and hide every later test of the package.
	if !edit.IsEditing() {
		t.Fatal("the option cell does not open for editing")
	}
	for _, r := range "accuracy" {
		edit.OnTextInput(r)
	}
	edit.CommitEdit()
	if got, _ := doc.FindByID("owner").Props["Options"].([]string); len(got) != 2 || got[0] != "accuracy" {
		t.Fatalf("Options after rename = %v, want [accuracy B]", doc.FindByID("owner").Props["Options"])
	}

	// Add appends through the form's host entry point (the same flow a
	// designer-add publish runs).
	form, _ := core.FindByID(ct, "options-form").(*cards.OptionsForm)
	if form == nil {
		t.Fatal("standalone editor form missing")
	}
	form.Add()
	if got, _ := doc.FindByID("owner").Props["Options"].([]string); len(got) != 3 {
		t.Fatalf("Options after add = %v, want 3 entries", doc.FindByID("owner").Props["Options"])
	}
	if committed == 0 {
		t.Error("editor edits should commit (canvas preview refresh)")
	}
}

// TestConfigureBindingStandaloneOptionsEditor_SharedList: a ComboBox fed by a
// shared static list edits the list itself, so every subscriber follows.
func TestConfigureBindingStandaloneOptionsEditor_SharedList(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner"})
	doc.Datasets = []models.Dataset{{
		Name:        "kinds",
		StaticItems: []string{"X"},
		Targets:     []string{"owner"},
	}}
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))

	if !ct.picker.HasStandaloneEditor() {
		t.Fatal("shared-list target should host a Standalone options editor")
	}
	standaloneOptionsTree(t, ct)
	form, _ := core.FindByID(ct, "options-form").(*cards.OptionsForm)
	if form == nil {
		t.Fatal("standalone editor form missing")
	}
	form.Add()
	if got := doc.Datasets[0].StaticItems; len(got) != 2 {
		t.Fatalf("StaticItems after add = %v, want 2 entries", got)
	}
	if _, ok := doc.FindByID("owner").Props["Options"]; ok {
		t.Error("shared-list edit must not write a literal Options prop")
	}
}

// TestConfigureBindingStandaloneOptionsEditor_CellGrowsToFit: renaming through
// the real inline cell editor to a longer label grows the cell. Cells lay out
// at natural width and renames commit data-only, so without a post-commit
// re-layout the cell keeps its pre-rename width and "accuracy" clips past
// ~7 chars with nothing to repair it.
func TestConfigureBindingStandaloneOptionsEditor_CellGrowsToFit(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "owner",
		Props: map[string]interface{}{"Options": []string{"Option 1", "Option 2"}}})
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(doc, "owner", bindOptions, &committed))

	ct.Measure(render.Constraints{MaxW: 928, MaxH: 868})
	ct.Layout(render.Rect{X: 0, Y: 0, W: 928, H: 868})

	tr, _ := core.FindByID(ct, "options-tree").(*inputs.Tree)
	if tr == nil {
		t.Fatal("Standalone card should host the manual-options editor")
	}
	// Rename through the live cell exactly as the UI does: begin edit
	// (select-all replace), type, commit.
	var cell *inputs.Label
	for _, ch := range tr.Children() {
		if lbl, ok := ch.(*inputs.Label); ok {
			cell = lbl
			break
		}
	}
	if cell == nil {
		t.Fatal("options tree should render label cells")
	}
	before := cell.Bounds().W
	cell.BeginEdit()
	// A nil editor would panic and hide every later test of the package.
	if !cell.IsEditing() {
		t.Fatal("the option cell does not open for editing")
	}
	for _, r := range "accuracy" {
		cell.OnTextInput(r)
	}
	cell.CommitEdit()

	if got, _ := doc.FindByID("owner").Props["Options"].([]string); len(got) != 2 || got[0] != "accuracy" {
		t.Fatalf("Options after rename = %v, want [accuracy ...]", doc.FindByID("owner").Props["Options"])
	}
	if got := cell.Bounds().W; got <= before {
		t.Errorf("cell width after rename = %d, want wider than pre-rename %d", got, before)
	}
	if committed == 0 {
		t.Error("rename should commit (canvas preview refresh)")
	}
}

// TestConfigureBindingStandaloneOptionsEditor_HiddenForRows: rows targets keep
// the legacy empty Standalone card — Standalone there is just "unbind".
func TestConfigureBindingStandaloneOptionsEditor_HiddenForRows(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	if ct.picker.HasStandaloneEditor() {
		t.Error("bindRows wizard must not host a Standalone options editor")
	}
}

// TestConfigureBindingClauses: Add condition seeds a constant clause; the
// clause writes through to ds.Filter.
func TestConfigureBindingClauses(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	ct.addClause()
	ds := datasetForTarget(doc, "grid")
	if len(ds.Filter) != 1 {
		t.Fatalf("filter after add = %+v, want one clause", ds.Filter)
	}
	if _, ok := ds.Filter["title"]; !ok {
		t.Fatalf("first clause should target the first unfiltered field, got %+v", ds.Filter)
	}
}

// TestConfigureBindingClauses_FunctionSource: the Filter step is source-
// agnostic — a function source offers its declared Field-keyed schema
// entries as the clause vocabulary, exactly like a table offers its
// columns: Add condition seeds a clause on the first field, and the clause
// row's field combo lists the function's fields.
func TestConfigureBindingClauses_FunctionSource(t *testing.T) {
	ct, doc := funcSourceCx(t)

	want := []string{"Variant", "Text", "FullWidth"}
	if got := ct.filterFields(ct.dataset()); !reflect.DeepEqual(got, want) {
		t.Fatalf("filterFields = %v, want %v", got, want)
	}

	ct.addClause()
	ds := datasetForTarget(doc, "grid")
	if ds == nil || len(ds.Filter) != 1 {
		t.Fatalf("filter after add = %+v, want one clause", ds)
	}
	if _, ok := ds.Filter["Variant"]; !ok {
		t.Fatalf("first clause should target the first declared field, got %+v", ds.Filter)
	}

	// The clause row's field combo carries the function's fields.
	combo, _ := core.FindByID(ct, "fl-c0-field").(*inputs.ComboBox)
	if combo == nil {
		t.Fatal("clause field combo missing after addClause")
	}
	if got := combo.Options(); !reflect.DeepEqual(got, want) {
		t.Fatalf("clause field options = %v, want %v", got, want)
	}
}

// TestConfigureBindingClauses_NoFieldsHidesAdd: a function source that declares
// no field menu has nothing to filter on — the step says so and the Add
// condition affordance hides (no dead controls).
func TestConfigureBindingClauses_NoFieldsHidesAdd(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name: "grid", Target: "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "OpaqueSource"},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.funcColumns = func(recv, name string) []funcColumn { return nil }
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)

	add, _ := core.FindByID(ct, "AddCond").(*inputs.Button)
	if add == nil {
		t.Fatal("AddCond missing")
	}
	if add.IsVisible() {
		t.Error("Add condition must hide when the source declares no filterable fields")
	}
	ct.addClause()
	if ds := datasetForTarget(doc, "grid"); len(ds.Filter) != 0 {
		t.Errorf("addClause with no fields must not author a clause, got %+v", ds.Filter)
	}
}

// TestConfigureBindingDone_FiresFinished: every step's Done button ends the flow
// via SubscribeFinished (the host dismisses the modal). The wizard commits
// live, so Done applies nothing itself — it only signals.
func TestConfigureBindingDone_FiresFinished(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	fired := 0
	ct.SubscribeFinished(func() { fired++ })

	for _, id := range []string{"SourceDone", "FilterDone", "ColumnsDone"} {
		done, _ := core.FindByID(ct, id).(*inputs.Button)
		if done == nil {
			t.Fatalf("Done button %q missing from the wizard", id)
		}
		done.TriggerClick()
	}
	if fired != 3 {
		t.Fatalf("Done should fire finished once per step, got %d", fired)
	}
}

// TestConfigureBindingBindHasNoViewKnobs: the Bind step carries no Grid/Outline
// or column-filter knobs — the Tree's own look lives in its variant (the
// inspector), not in the data wizard. They must stay absent for every target.
func TestConfigureBindingBindHasNoViewKnobs(t *testing.T) {
	for _, id := range []string{"ViewMode", "ColFilters", "OptsRow"} {
		if core.FindByID(NewConfigureBinding(), id) != nil {
			t.Errorf("wizard still carries %q — variant-owned look must not be asked in Bind", id)
		}
	}
}

// TestConfigureBindingColumnReorder: a Tree8 row-reorder drag persists into the
// authored column order — both the dataset fields and the widget's Columns prop.
func TestConfigureBindingColumnReorder(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))
	ct.toggleField("title", true)
	ct.toggleField("state", true)
	ct.toggleField("createdAt", true)

	ct.reorderColumns(0, 2) // title → last
	ds := datasetForTarget(doc, "grid")
	if got := ds.Fields(); got[0] != "state" || got[1] != "createdAt" || got[2] != "title" {
		t.Fatalf("columns after reorder = %v, want [state createdAt title]", got)
	}
	// The widget's authored Columns prop stays index-aligned with the fields.
	if got := columnTitles(doc, "grid"); len(got) != 3 || got[0] != "State" || got[2] != "Title" {
		t.Fatalf("column headers after reorder = %v, want [State Created At Title]", got)
	}
}

// columnTitles reads the target node's authored Columns prop titles, in order.
func columnTitles(doc *models.Document, id string) []string {
	node := doc.FindByID(id)
	if node == nil {
		return nil
	}
	maps := colMaps(node)
	out := make([]string, len(maps))
	for i := range maps {
		out[i] = entryString(maps, i, "Title")
	}
	return out
}

// TestConfigureBindingColumnEditor_TreeAddRemove: adding a Tree column binds the
// field AND seeds an index-aligned authored column with a humanised header;
// removing it drops both, keeping the two arrays aligned.
func TestConfigureBindingColumnEditor_TreeAddRemove(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	ct.toggleField("createdAt", true)
	ct.toggleField("title", true)
	if got := columnTitles(doc, "grid"); len(got) != 2 || got[0] != "Created At" || got[1] != "Title" {
		t.Fatalf("headers after add = %v, want [Created At Title]", got)
	}

	ct.toggleField("createdAt", false)
	ds := datasetForTarget(doc, "grid")
	if got := ds.Fields(); len(got) != 1 || got[0] != "title" {
		t.Fatalf("fields after remove = %v, want [title]", got)
	}
	if got := columnTitles(doc, "grid"); len(got) != 1 || got[0] != "Title" {
		t.Fatalf("headers after remove = %v, want [Title] (index-aligned)", got)
	}
}

// TestConfigureBindingColumnEditor_Header: editing a column's Header writes
// through to the target widget's authored Columns prop, so it round-trips as
// SetColumns Title. There is no cell-type editor on the row — the cell derives
// from the value's type, and the rest of the styling lives behind the gear —
// so the row carries [tick, Field label, type chip, Header input, gear].
func TestConfigureBindingColumnEditor_Header(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	ct.Configure("grid", cx)
	ct.toggleField("state", true)

	root := ct.colsTree.Root()
	if root == nil || len(root.Children) == 0 || len(ct.colsTree.Columns()) != 5 {
		t.Fatalf("Tree8 rows should carry [tick, field, type, header, gear], got %+v", root)
	}
	// The used field sorts first.
	if got := root.Children[0].Label; got != "state" {
		t.Fatalf("used field should head the list, got %q", got)
	}
	// Styling is behind the gear: the gear column's CellTemplate is the
	// Button, and there is no cell-type combo on the row.
	if tmpl := ct.colsTree.Columns()[4].CellTemplate; tmpl == nil || tmpl.Widget != "Button" {
		t.Error("column 4 should carry a Button CellTemplate gear — styling is behind the gear")
	}
	// The commit the Tree publishes on an edit exercises the Header wiring.
	editColumnCell(t, ct, root.Children[0], "title", "Status")

	node := doc.FindByID("grid")
	maps := colMaps(node)
	if entryString(maps, 0, "Title") != "Status" {
		t.Errorf("Header edit did not write Title, got %q", entryString(maps, 0, "Title"))
	}
	if got := entryString(maps, 0, "CellType"); got != "" {
		t.Errorf("no CellType should be authored, got %q", got)
	}
}

func seedDataFuncs() {
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "dcShout", Args: []string{"string"}, Returns: "string", GoName: "dcShout",
		Call: func(args []any) (any, error) {
			s, _ := args[0].(string)
			return "HI:" + s, nil
		},
	})
	datasetio.RegisterFunc(datasetio.FuncDef{
		Name: "dcPair", Args: []string{"string", "string"}, Returns: "string", GoName: "dcPair",
	})
}

func computedTestContext(doc *models.Document, committed *int) (*ConfigureBinding, bindingContext) {
	cx := testBindingContext(doc, "grid", bindRows, committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{
			{Name: "title", Base: "text"},
			{Name: "count", Base: "int"},
		}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)
	return ct, cx
}

// TestAddComputedColumn_SeedsFirstSeedable: adding a computed column seeds
// a registry string function the source can feed — arg-taking functions
// first — with the header prop to match. The exact function depends on
// registry contents (other packages register too), so this pins the shape.
func TestAddComputedColumn_SeedsFirstSeedable(t *testing.T) {
	seedDataFuncs()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}}
	committed := 0
	ct, _ := computedTestContext(doc, &committed)

	ct.addComputedColumn()
	ds := datasetForTarget(doc, "grid")
	if len(ds.Columns) != 2 {
		t.Fatalf("Columns = %+v, want the field plus one computed", ds.Columns)
	}
	got := ds.Columns[1].Func
	// The exact function depends on registry contents (other packages
	// register too), so this pins the shape: a named string call fed by
	// real, distinct source columns.
	if got == nil || got.Func == "" {
		t.Fatalf("computed column has no call: %+v", ds.Columns[1])
	}
	if ds.Columns[1].Field != "" {
		t.Errorf("computed column keeps field %q, want none", ds.Columns[1].Field)
	}
	def := datasetio.LookupFunc(got.Func)
	if def == nil || def.Returns != "string" {
		t.Fatalf("seeded %q is not a string function", got.Func)
	}
	if len(got.Args) != len(def.Args) {
		t.Fatalf("seeded args = %q, want %d for %s", got.Args, len(def.Args), got.Func)
	}
	known := map[string]bool{"title": true, "count": true}
	seen := map[string]bool{}
	for i, a := range got.Args {
		if !known[a] {
			t.Errorf("arg %d = %q, not a source column", i, a)
		}
		if seen[a] {
			t.Errorf("arg %d reuses column %q", i, a)
		}
		seen[a] = true
	}
	node := doc.FindByID("grid")
	if entryString(colMaps(node), 1, "Title") != funcCallLabel(*got) {
		t.Error("computed column needs a header Title entry matching the call")
	}
	if committed == 0 {
		t.Error("adding did not fire the host commit hook")
	}

	// The rows list shows it as a computed row, removable by untick.
	rows := ct.columnRows(ds)
	found := false
	for _, r := range rows {
		if r.Computed && r.ColIdx == 1 {
			found = true
			if r.Label != funcCallLabel(*got) {
				t.Errorf("computed row label = %q", r.Label)
			}
		}
	}
	if !found {
		t.Errorf("no computed row in %+v", rows)
	}
	ct.removeColumnAt(1)
	if ds := datasetForTarget(doc, "grid"); len(ds.Columns) != 1 {
		t.Errorf("after remove: Columns = %+v, want the field alone", ds.Columns)
	}
}

// TestAddComputedColumnButton_PlacedBesideAction: the Add button is
// hand-placed next to the designed action-column button and hides when
// nothing is seedable.
func TestAddComputedColumnButton_PlacedBesideAction(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	btn, _ := core.FindByID(ct, "AddComputedCol").(*inputs.Button)
	if btn == nil {
		t.Fatal("Add computed column button not placed")
	}
	step, _ := core.FindByID(ct, "ColumnsBody").(*inputs.Container)
	if step == nil {
		t.Fatal("Columns step body missing")
	}
	at, after := -1, -1
	for i, ch := range step.Children() {
		switch ch.ID() {
		case "AddComputedCol":
			at = i
		case "AddActionCol":
			after = i
		}
	}
	if at < 0 || after < 0 || at != after+1 {
		t.Error("computed button should sit right after the action button")
	}
}

// TestSetColumnFunc_RebindsAndRepoints: switching functions reseeds args;
// repointing validates columns and types, refusing both bad ones.
func TestSetColumnFunc_RebindsAndRepoints(t *testing.T) {
	seedDataFuncs()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}}
	committed := 0
	ct, _ := computedTestContext(doc, &committed)
	ct.addComputedColumn()

	ct.setColumnFunc(1, "dcShout")
	ds := datasetForTarget(doc, "grid")
	got := ds.Columns[1].Func
	if got == nil || got.Func != "dcShout" || len(got.Args) != 1 || got.Args[0] != "title" {
		t.Fatalf("rebound call = %+v, want dcShout(title)", got)
	}
	ct.setColumnFunc(1, "nope")
	if ds.Columns[1].Func.Func != "dcShout" {
		t.Errorf("unknown function should refuse, call = %+v", ds.Columns[1].Func)
	}

	ct.setColumnFuncArg(1, 0, "count")
	if ds.Columns[1].Func.Args[0] != "count" {
		t.Errorf("repointed arg = %q, want count", ds.Columns[1].Func.Args[0])
	}
	ct.setColumnFuncArg(1, 0, "missing")
	if ds.Columns[1].Func.Args[0] != "count" {
		t.Errorf("unknown column should refuse, arg = %q", ds.Columns[1].Func.Args[0])
	}
	ct.setColumnFuncArg(1, 5, "title")
	if ds.Columns[1].Func.Args[0] != "count" {
		t.Errorf("out-of-range arg should refuse, arg = %q", ds.Columns[1].Func.Args[0])
	}
}

// railOf reads the dialog's rail as "Name·Subtitle" pairs, in order.
func railOf(ct *ConfigureBinding) []string {
	var out []string
	for i := 0; i < ct.stepper.Count(); i++ {
		label := ct.stepper.StepLabel(i)
		out = append(out, label+"·"+ct.stepSubtitle(label))
	}
	return out
}

// TestConfigureBinding_SetTargetRebuildsRail: the rail is the target's row of
// the steps table — absent steps are gone, not disabled, the subtitles are
// the target's — and switching targets rebuilds it in table order, restoring
// the very same step pages.
func TestConfigureBinding_SetTargetRebuildsRail(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.rowBehavior = func(targetID string) *cards.SignalConnector {
		return cards.NewSignalConnector("rb", catalog.New(), doc)
	}
	ct := NewConfigureBinding()
	ct.SetTarget(TargetRows)
	ct.Configure("grid", cx)

	if ct.Target() != TargetRows {
		t.Fatalf("Target() = %d, want rows", ct.Target())
	}
	want := []string{"Source·Omni · function · manual", "Filter·Conditions", "Bind·Columns", "Actions·Row actions"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows rail = %v, want %v", got, want)
	}
	bindPage := ct.stepPage(StepBind)

	ct.SetTarget(TargetValue)
	want = []string{"Source·Omni · aggregate", "Filter·Conditions"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("value rail = %v, want %v", got, want)
	}
	if ds := datasetForTarget(doc, "grid"); ds == nil || ds.Aggregate == nil {
		t.Error("switching to a value sink must show (and default) its aggregate")
	}

	ct.SetTarget(TargetRows)
	want = []string{"Source·Omni · function · manual", "Filter·Conditions", "Bind·Columns", "Actions·Row actions"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows rail after a round trip = %v, want %v", got, want)
	}
	if ct.stepPage(StepBind) != bindPage || core.FindByID(ct, "Tree8") == nil {
		t.Error("the restored Bind step must be the same page, field list included")
	}
}

// TestConfigureBinding_TargetDerivedFromKind: a host that names no target gets
// the bind kind's own — the rail of an option list is the options row.
func TestConfigureBinding_TargetDerivedFromKind(t *testing.T) {
	committed := 0
	ct := NewConfigureBinding()
	ct.Configure("owner", testBindingContext(comboBindingDoc(), "owner", bindOptions, &committed))
	if ct.Target() != TargetOptions {
		t.Fatalf("Target() = %d, want options", ct.Target())
	}
	want := []string{"Source·Omni · function · manual", "Filter·Conditions", "Bind·Option label"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("options rail = %v, want %v", got, want)
	}
}

// ---- Board target -----------------------------------------------------------

// boardBindingDoc builds a doc with a table-bound Kanban plus its dataset.
func boardBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board"})
	doc.Datasets = []models.Dataset{{
		Name:   "board",
		Target: "board",
		Op:     ops.TableQuery{Field: "tickets"},
	}}
	return doc
}

// testBoardContext wires the dialog to a board doc with the same closures the
// Designer supplies, minus the canvas/dialog side effects. The tickets schema
// is typed (text / enum) so seeding and lane derivation have something to
// read.
func testBoardContext(doc *models.Document, committed *int) bindingContext {
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "users"} },
		columnsFor: func(string) []string { return []string{"title", "priority", "state"} },
		columnsMeta: func(table string) []schemaColumn {
			if table != "tickets" {
				return nil
			}
			return []schemaColumn{
				{Name: "title", Base: "text"},
				{Name: "priority", Base: "text"},
				{Name: "state", Base: "enum", EnumValues: []string{"todo", "doing", "done"}},
			}
		},
		actionMethods: func() []string { return []string{"OnCardMoved"} },
		commit:        func() { *committed++ },
	}
}

// boardDialog opens the binding dialog on doc's board with the board target.
func boardDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetBoard)
	ct.Configure("board", testBoardContext(doc, committed))
	return ct
}

// TestConfigureBinding_BoardRail: a Kanban opens the one dialog with the board's
// row of the steps table — Source · Filter · Bind · Actions with the board's
// subtitles — the board's own Bind and Actions panels in the shell's step
// pages, and every step's Done ends the flow.
func TestConfigureBinding_BoardRail(t *testing.T) {
	committed := 0
	ct := boardDialog(boardBindingDoc(), &committed)

	want := []string{"Source·Omni · function", "Filter·Conditions", "Bind·Cards & Lanes", "Actions·Moves"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("board rail = %v, want %v", got, want)
	}
	if core.FindByID(ct.stepPage(StepBind), "BoardLanes") == nil || ct.columnsBody.Base().IsVisible() {
		t.Error("the Bind step must show the board's Cards & Lanes panel, not the rows field list")
	}
	if core.FindByID(ct.stepPage(StepActions), "BoardMoves") == nil {
		t.Error("the Actions step must show the board's Moves panel")
	}
	// The panel declares each slot's BindRow; the binder shows the row and
	// hides the combo in place.
	if row, _ := core.FindByID(ct, "BoardTitleRow").(*cards.BindRow); row == nil || !row.IsVisible() {
		t.Error("the board's slot combos must be BindRows in the dialog")
	}
	if combo, _ := core.FindByID(ct, "BoardTitle").(*inputs.ComboBox); combo == nil || combo.IsVisible() {
		t.Error("the board's slot combo must stay hidden behind its BindRow")
	}
	if lbl, _ := core.FindByID(ct, "FilterPrompt").(*inputs.Label); lbl == nil || lbl.Text != "Which cards show?" {
		t.Errorf("filter prompt = %v, want the board's question", lbl)
	}
	done := 0
	ct.SubscribeFinished(func() { done++ })
	for i, label := range []string{StepSource, StepFilter, StepBind, StepActions} {
		ct.showStep(label)
		if got := ct.stepper.ActiveStep(); got != i {
			t.Errorf("showStep(%q) landed on %d, want %d", label, got, i)
		}
	}
	for _, id := range []string{"SourceDone", "FilterDone", "ColumnsDone", "BehaviorDone"} {
		btn, _ := core.FindByID(ct, id).(*inputs.Button)
		if btn == nil {
			t.Fatalf("Done button %q missing", id)
		}
		btn.TriggerClick()
	}
	if done != 4 {
		t.Errorf("Done fired %d times, want once per step", done)
	}
}

// TestConfigureBinding_BoardSourceChoice: a picker choice applies onto the
// board's dataset — table binds, standalone removes (and hides Filter),
// function binds and narrows moves to local and no moves — and fires the host commit.
func TestConfigureBinding_BoardSourceChoice(t *testing.T) {
	doc := boardBindingDoc()
	committed := 0
	ct := boardDialog(doc, &committed)

	if got := ct.picker.KindIndex(); got != int(DataSourceTable) {
		t.Fatalf("kind for a tickets-bound board = %d, want table", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if ds := datasetForTarget(doc, "board"); ds != nil {
		t.Fatalf("Standalone should remove the dataset, still have %+v", ds)
	}
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Bind", "Actions"}) {
		t.Fatalf("standalone board steps = %v, want Filter hidden", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "users"})
	if ds := datasetForTarget(doc, "board"); ds == nil || dataSourceField(doc, "board") != "users" {
		t.Fatalf("table pick should bind users, got %+v", ds)
	}
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind", "Actions"}) {
		t.Fatalf("rebound board steps = %v, want Filter restored", got)
	}
	fs := models.FuncSource{Name: "BoardRows"}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceFunction, Func: &fs})
	if ds := datasetForTarget(doc, "board"); ds == nil || ds.SourceFunc == nil || *ds.SourceFunc != fs {
		t.Fatalf("function pick should bind the source, got %+v", ds)
	}
	moves, _ := core.FindByID(ct, "BoardMoves").(*inputs.ComboBox)
	if moves == nil || !reflect.DeepEqual(moves.Options(), []string{"Local only", "No moves"}) {
		t.Errorf("function source should offer local and no moves, got %v", moves)
	}
	if committed == 0 {
		t.Error("source choices did not fire the host commit hook")
	}
}

// TestConfigureBinding_BoardSeeds: opening the dialog over a fresh table-bound
// board guesses the title and lane-key fields and derives the enum lanes; a
// board carrying authored lanes keeps them; reopening never reverts an
// authored mapping.
func TestConfigureBinding_BoardSeeds(t *testing.T) {
	doc := boardBindingDoc()
	committed := 0
	boardDialog(doc, &committed)
	ds := datasetForTarget(doc, "board")
	if ds.Board == nil || ds.Board.TitleField != "title" || ds.Board.ColumnField != "state" {
		t.Fatalf("seeded spec = %+v, want title/state", ds.Board)
	}
	if len(ds.BoardLanes) != 3 || ds.BoardLanes[0].Key != "todo" {
		t.Errorf("seeded lanes = %+v, want the derived enum lanes", ds.BoardLanes)
	}

	authored := models.New()
	authored.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board", Props: map[string]interface{}{
		"Lanes": []interface{}{
			map[string]interface{}{"Key": "backlog", "Title": "Backlog"},
			map[string]interface{}{"Key": "ship", "Title": "Ship", "WipLimit": 1},
		},
	}})
	authored.Datasets = []models.Dataset{{Name: "board", Target: "board", Op: ops.TableQuery{Field: "tickets"}}}
	boardDialog(authored, &committed)
	lanes := datasetForTarget(authored, "board").BoardLanes
	if len(lanes) != 2 || lanes[0].Key != "backlog" || lanes[1].WipLimit != 1 {
		t.Errorf("adopted lanes = %+v, want the authored backlog/ship(1)", lanes)
	}

	edited := boardBindingDoc()
	edited.Datasets[0].Board = &models.BoardSpec{TitleField: "name", ColumnField: "phase"}
	boardDialog(edited, &committed)
	if got := datasetForTarget(edited, "board").Board.TitleField; got != "name" {
		t.Errorf("reopen changed TitleField to %q, want name", got)
	}
}

// TestConfigureBinding_BoardFilter: the board's Filter step is the shared panel
// over the same clause rows the rows target uses — a clause authors
// ds.Filter and removing it clears the filter; an enum field offers its
// values.
func TestConfigureBinding_BoardFilter(t *testing.T) {
	doc := boardBindingDoc()
	committed := 0
	ct := boardDialog(doc, &committed)

	if len(ct.clauses) != 0 {
		t.Fatalf("fresh board want no clause rows, got %d", len(ct.clauses))
	}
	ct.addClause()
	if ds := datasetForTarget(doc, "board"); ds == nil || len(ds.Filter) != 1 || len(ct.clauses) != 1 {
		t.Fatalf("addClause: filter %+v with %d rows, want one clause", ds.Filter, len(ct.clauses))
	}
	ct.removeClause(ct.clauses[0])
	if ds := datasetForTarget(doc, "board"); len(ds.Filter) != 0 {
		t.Fatalf("removeClause left %+v", ds.Filter)
	}
	if kind, opts := ct.fieldFilterMeta("state"); kind != inputs.FilterKindEnum || len(opts) != 3 {
		t.Errorf("enum field = (%v, %v), want enum with the 3 lane states", kind, opts)
	}
	if kind, _ := ct.fieldFilterMeta("title"); kind != inputs.FilterKindText {
		t.Errorf("text field kind = %v, want text", kind)
	}
}

// TestConfigureBinding_BoardPanelEditsCommit: an edit inside the board's own
// panels commits through the shell (the panels never persist themselves).
func TestConfigureBinding_BoardPanelEditsCommit(t *testing.T) {
	doc := boardBindingDoc()
	committed := 0
	ct := boardDialog(doc, &committed)
	before := committed
	moves, _ := ct.bindPanelFor(BindStep{Name: StepActions}, TargetBoard).(*cards.BoardMovesPanel)
	if moves == nil {
		t.Fatal("the board's Actions step resolves no Moves panel")
	}
	moves.ApplyMoves(1)
	if got := datasetForTarget(doc, "board").Board.Move; got != models.BoardMoveSave {
		t.Fatalf("moves pick = %q, want save", got)
	}
	if committed == before {
		t.Error("a panel edit did not reach the host commit hook")
	}
}

// TestBindingDialog_FoldedTargetsOpenTheShell: opening the binding dialog from
// a folded target's widget on the canvas resolves the target from the
// widget's own declaration and opens the one dialog with that target's rail —
// Source · Filter · Bind (· Actions) under the target's subtitles — rather
// than a wizard of its own.
func TestBindingDialog_FoldedTargetsOpenTheShell(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)

	for _, c := range []struct {
		nodeType string
		target   BindTarget
	}{
		{"Kanban", TargetBoard},
		{"Graph", TargetGraph},
		{"Diagram", TargetDiagram},
		{"Chart", TargetChart},
		{"Container", TargetContainer},
		{"ButtonGroup", TargetButtonGroup},
		{"Toolbar", TargetToolbar},
		{"Stepper", TargetStepper},
		{"Condition", TargetCondition},
	} {
		d := newTestDesigner(t)
		d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})
		doc := models.New()
		doc.AddChild("root", models.NodeJSON{Type: c.nodeType, ID: "target"})
		doc.Datasets = []models.Dataset{{Name: "target", Target: "target", Op: ops.TableQuery{Field: "tickets"}}}
		d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

		target := bindTargetFor(d.registry.Get(c.nodeType), c.nodeType)
		if target != c.target || !shellServes(target) {
			t.Fatalf("%s routes to target %d (served %v), want %d in the one dialog", c.nodeType, target, shellServes(target), c.target)
		}
		ct, _ := d.bindingDialog("target", target)
		var want []string
		for _, s := range BindSteps(c.target) {
			want = append(want, s.Name+"·"+s.Subtitle)
		}
		if got := railOf(ct); !reflect.DeepEqual(got, want) {
			t.Errorf("%s rail = %v, want %v", c.nodeType, got, want)
		}
		d.openBindingWizard("target") // the routed entry point opens without a wizard of its own
	}
}

// ---- Graph target -----------------------------------------------------------

// graphBindingDoc builds a doc with a table-bound Graph whose template child
// holds a bindable Label, plus its dataset.
func graphBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "flow",
		Target: "flow",
		Op:     ops.TableQuery{Field: "states"},
	}}
	return doc
}

// testGraphContext wires the dialog to a graph doc with the same closures the
// Designer supplies, minus the canvas/dialog side effects.
func testGraphContext(doc *models.Document, committed *int) bindingContext {
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"states", "transitions"} },
		columnsFor: func(string) []string { return []string{"title", "id", "count"} },
		columnsMeta: func(table string) []schemaColumn {
			if table != "states" {
				return nil
			}
			return []schemaColumn{
				{Name: "title", Base: "text"},
				{Name: "id", Base: "text"},
				{Name: "count", Base: "int"},
			}
		},
		rowWidgets: func() []rowWidgetChoice {
			return []rowWidgetChoice{
				{Type: "TextCard", InputType: "string"},
				{Type: "CountBadge", InputType: "int"},
			}
		},
		commit: func() { *committed++ },
	}
}

// graphDialog opens the binding dialog on doc's graph with the graph target.
func graphDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetGraph)
	ct.Configure("flow", testGraphContext(doc, committed))
	return ct
}

// TestConfigureBinding_GraphRail: a Graph opens the one dialog on the graph's
// row of the steps table — Source · Filter · Bind, no Actions — with the
// graph's Nodes · Pins · Edges panel in the Bind page, the node-widget picker
// attached, and the edge struct authored.
func TestConfigureBinding_GraphRail(t *testing.T) {
	doc := graphBindingDoc()
	committed := 0
	ct := graphDialog(doc, &committed)

	want := []string{"Source·Omni · function · manual", "Filter·Constants", "Bind·Nodes · Pins · Edges"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("graph rail = %v, want %v", got, want)
	}
	if core.FindByID(ct.stepPage(StepBind), "EdgesTable") == nil {
		t.Error("the Bind step must show the graph's panel")
	}
	if ct.template.combo == nil || ct.template.help == nil {
		t.Error("the template picker must attach to the graph panel's node-widget combo")
	}
	if ds := datasetForTarget(doc, "flow"); ds == nil || ds.Edge == nil {
		t.Fatalf("opening the dialog should author the edge struct, got %+v", ds)
	}
	if lbl, _ := core.FindByID(ct, "FilterPrompt").(*inputs.Label); lbl == nil || lbl.Text != "Which nodes show?" {
		t.Errorf("filter prompt = %v, want the graph's question", lbl)
	}
}

// TestConfigureBinding_GraphSourceChoice: a picker choice applies onto the
// graph's dataset and re-authors the edge struct; standalone removes the
// dataset and hides Filter, a table restores it.
func TestConfigureBinding_GraphSourceChoice(t *testing.T) {
	doc := graphBindingDoc()
	committed := 0
	ct := graphDialog(doc, &committed)

	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if ds := datasetForTarget(doc, "flow"); ds != nil {
		t.Fatalf("Standalone should remove the dataset, still have %+v", ds)
	}
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Bind"}) {
		t.Fatalf("standalone graph steps = %v, want Filter hidden", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "states"})
	ds := datasetForTarget(doc, "flow")
	if ds == nil || ds.Edge == nil || dataSourceField(doc, "flow") != "states" {
		t.Fatalf("re-bind should bind states with an edge struct, got %+v", ds)
	}
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind"}) {
		t.Fatalf("rebound graph steps = %v, want Filter restored", got)
	}
	if committed == 0 {
		t.Error("source choices did not fire the host commit hook")
	}
}

// TestConfigureBinding_GraphWidgetPick: picking the node widget stamps the
// template child through the shared picker and seeds one field binding.
func TestConfigureBinding_GraphWidgetPick(t *testing.T) {
	doc := graphBindingDoc()
	committed := 0
	ct := graphDialog(doc, &committed)

	ct.template.ApplyWidget("CountBadge")
	node := doc.FindByID("flow")
	if len(node.Children) == 0 || node.Children[0].Type != "CountBadge" {
		t.Fatalf("template = %+v, want a CountBadge first child", node.Children)
	}
	if ds := datasetForTarget(doc, "flow"); len(ds.ItemBindings) != 1 {
		t.Fatalf("bindings = %+v, want the one seeded binding", ds.ItemBindings)
	}
}

// TestConfigureBinding_GraphFilterConstantsOnly: node clauses offer Constant
// alone — dynamic sources would fail emit, so they pass through instead of
// rendering.
func TestConfigureBinding_GraphFilterConstantsOnly(t *testing.T) {
	doc := graphBindingDoc()
	committed := 0
	ct := graphDialog(doc, &committed)

	ds := datasetForTarget(doc, "flow")
	ds.Filter = map[string]models.Ref{
		"title": {Kind: models.RefKindConstant, Source: "Open"},
		"id":    {Kind: models.RefKindWidget, Source: "picker.value"},
	}
	ct.Rebuild()
	if len(ct.clauses) != 1 || len(ct.passFilter) != 1 {
		t.Fatalf("clause rows = %d, pass-through = %d; want the constant edited and the widget operand kept", len(ct.clauses), len(ct.passFilter))
	}
}

// ---- Diagram target ---------------------------------------------------------

// umlBindingDoc builds a doc with a table-bound Diagram plus its dataset.
func umlBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Diagram", ID: "diagram"})
	doc.Datasets = []models.Dataset{{
		Name:   "diagram",
		Target: "diagram",
		Op:     ops.TableQuery{Field: "classes"},
	}}
	return doc
}

// testUmlContext wires the dialog to a diagram doc with the same closures the
// Designer supplies, minus the canvas/dialog side effects.
func testUmlContext(doc *models.Document, committed *int) bindingContext {
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"classes", "associations"} },
		columnsFor: func(string) []string { return []string{"name", "attrs", "from", "to", "kind"} },
		columnsMeta: func(table string) []schemaColumn {
			if table != "classes" {
				return nil
			}
			return []schemaColumn{
				{Name: "name", Base: "text"},
				{Name: "attrs", Base: "text"},
			}
		},
		commit: func() { *committed++ },
	}
}

// diagramDialog opens the binding dialog on doc's diagram with the diagram
// target.
func diagramDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetDiagram)
	ct.Configure("diagram", testUmlContext(doc, committed))
	return ct
}

// TestConfigureBinding_DiagramRail: a Diagram opens the one dialog on the
// diagram's row of the steps table — Source · Filter · Bind, no Actions —
// with the Classes · Associations panel in the Bind page and the class name
// seeded from a name-ish field.
func TestConfigureBinding_DiagramRail(t *testing.T) {
	doc := umlBindingDoc()
	committed := 0
	ct := diagramDialog(doc, &committed)

	want := []string{"Source·Omni · function · manual", "Filter·Constants", "Bind·Classes · Associations"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("diagram rail = %v, want %v", got, want)
	}
	if core.FindByID(ct.stepPage(StepBind), "AssocTable") == nil {
		t.Error("the Bind step must show the diagram's panel")
	}
	ds := datasetForTarget(doc, "diagram")
	if ds == nil || ds.UML == nil || ds.UML.ClassField != "name" {
		t.Fatalf("opening the dialog should seed the class name, got %+v", ds)
	}
	if lbl, _ := core.FindByID(ct, "FilterPrompt").(*inputs.Label); lbl == nil || lbl.Text != "Which classes show?" {
		t.Errorf("filter prompt = %v, want the diagram's question", lbl)
	}

	authored := umlBindingDoc()
	authored.Datasets[0].UML = &models.UMLSpec{ClassField: "title"}
	diagramDialog(authored, &committed)
	if got := datasetForTarget(authored, "diagram").UML.ClassField; got != "title" {
		t.Errorf("reopen changed ClassField to %q, want title", got)
	}
}

// TestConfigureBinding_DiagramSourceAndFilter: standalone unbinds and hides
// Filter, a table restores it; the Filter step authors constant clauses
// through the shared panel and removing one clears the filter.
func TestConfigureBinding_DiagramSourceAndFilter(t *testing.T) {
	doc := umlBindingDoc()
	committed := 0
	ct := diagramDialog(doc, &committed)

	ct.addClause()
	if ds := datasetForTarget(doc, "diagram"); ds == nil || len(ds.Filter) != 1 || len(ct.clauses) != 1 {
		t.Fatalf("addClause: want one clause row over one filter entry")
	}
	ct.removeClause(ct.clauses[0])
	if ds := datasetForTarget(doc, "diagram"); len(ds.Filter) != 0 {
		t.Fatalf("removeClause left %+v", ds.Filter)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Bind"}) {
		t.Fatalf("standalone diagram steps = %v, want Filter hidden", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "classes"})
	if got := stepLabels(ct); !reflect.DeepEqual(got, []string{"Source", "Filter", "Bind"}) {
		t.Fatalf("rebound diagram steps = %v, want Filter restored", got)
	}
	if committed == 0 {
		t.Error("edits did not fire the host commit hook")
	}
}

// ---- Chart target -----------------------------------------------------------

// chartBindingDoc builds a doc with a table-bound Chart plus its dataset.
func chartBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Chart", ID: "chart"})
	doc.Datasets = []models.Dataset{{
		Name:   "chartData",
		Target: "chart",
		Op:     ops.TableQuery{Field: "pluginHealth"},
	}}
	return doc
}

// testChartContext wires the dialog to a chart doc with the same closures
// the Designer supplies, minus the canvas/dialog side effects: a
// timestamp, two measurements, a bounded category and an id.
func testChartContext(doc *models.Document, committed *int) bindingContext {
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"pluginHealth", "persons"} },
		columnsFor: func(string) []string { return []string{"id", "recordedAt", "rssBytes", "latencyMs", "metric"} },
		columnsMeta: func(table string) []schemaColumn {
			if table != "pluginHealth" {
				return nil
			}
			return []schemaColumn{
				{Name: "id", Base: "int"},
				{Name: "recordedAt", Base: "timestamptz"},
				{Name: "rssBytes", Base: "int"},
				{Name: "latencyMs", Base: "decimal"},
				{Name: "metric", Base: "enum", EnumValues: []string{"cpu", "rss"}},
				{Name: "plugin", Base: "text"},
			}
		},
		targetType: "Chart",
		commit:     func() { *committed++ },
	}
}

// chartDialog opens the binding dialog on doc's chart with the chart target.
func chartDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetChart)
	ct.Configure("chart", testChartContext(doc, committed))
	return ct
}

// TestConfigureBinding_ChartRail: a Chart opens the one dialog on the chart's
// row of the steps table — Source · Filter · Bind, no Actions — with the
// Window & Plot panel in the Bind page, the slice editor in the Filter
// page, and the series query seeded from the schema's own types.
func TestConfigureBinding_ChartRail(t *testing.T) {
	doc := chartBindingDoc()
	committed := 0
	ct := chartDialog(doc, &committed)

	want := []string{"Source·Omni series", "Filter·Slice", "Bind·Window & Plot"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("chart rail = %v, want %v", got, want)
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepBind}, TargetChart).(*cards.ChartBindPanel); !ok {
		t.Fatal("the Bind step must show the chart's panel")
	}
	if !shellServes(TargetChart) {
		t.Fatal("the one dialog must serve the chart target")
	}
	ds := datasetForTarget(doc, "chart")
	if ds == nil || ds.Series == nil {
		t.Fatalf("opening the dialog should seed the series query, got %+v", ds)
	}
	if ds.Series.QueryField != "pluginHealthSeries" {
		t.Errorf("query field = %q, want the table's series field", ds.Series.QueryField)
	}
	if len(ds.Series.GroupBy) != 1 || ds.Series.GroupBy[0].Column != "metric" {
		t.Errorf("groupBy = %v, want a split on the bounded category", ds.Series.GroupBy)
	}
	if !ct.filterPanel.Slicing() {
		t.Error("the Filter step must run the panel's slice mode")
	}
	if lbl, _ := core.FindByID(ct, "FilterPrompt").(*inputs.Label); lbl == nil || lbl.Text != "Which slice of the series?" {
		t.Errorf("filter prompt = %v, want the chart's question", lbl)
	}
	if got := dialogTitle(TargetChart, "chart"); got != "Configure chart — chart" {
		t.Errorf("dialog title = %q", got)
	}
	if !ct.filterPanel.Slicing() {
		t.Error("the Filter step must run the panel's slice mode")
	}
	if ed := ct.filterPanel.SliceEditor(); ed == nil {
		t.Error("configuring should build the slice editor")
	}

	// Re-entering the dialog must never revert an edit.
	ds.Series.Relative = "7d"
	chartDialog(doc, &committed)
	if got := datasetForTarget(doc, "chart").Series.Relative; got != "7d" {
		t.Errorf("relative window = %q after reopening, want the edited 7d", got)
	}
}

// TestConfigureBinding_ChartSliceFilter: the Filter step authors the series
// slice through the panel's rule editor — a tree naming no field clears it,
// a driven leaf inherits the step's empty policy, and the rebuild mirrors
// the stored filter without committing.
func TestConfigureBinding_ChartSliceFilter(t *testing.T) {
	doc := chartBindingDoc()
	committed := 0
	ct := chartDialog(doc, &committed)
	panel := ct.filterPanel

	panel.ApplySlice(predicate.Node{Op: predicate.OpEq, Ref: "metric", Val: "cpu"})
	spec := datasetForTarget(doc, "chart").Series
	want := models.SeriesFilterCanonical("metric", "cpu")
	if spec.Filter != want {
		t.Fatalf("filter = %q, want %q", spec.Filter, want)
	}
	if committed == 0 {
		t.Error("applying a slice should commit")
	}
	ct.Rebuild()
	if got := panel.SliceEditor().Node().Canonical(); got != want {
		t.Errorf("slice editor = %q, want metric is cpu", got)
	}
	if help, _ := core.FindByID(ct, "SeriesFilterHelp").(*inputs.Label); help == nil || !strings.Contains(help.Text, "Metric is cpu") {
		t.Errorf("slice help = %+v, want the slice named", help)
	}

	panel.ApplySlice(predicate.Node{Op: predicate.OpEq})
	if datasetForTarget(doc, "chart").Series.Filter != "" {
		t.Errorf("a blank tree should clear the slice, got %q", datasetForTarget(doc, "chart").Series.Filter)
	}

	driven := predicate.Node{Op: predicate.OpEq, Ref: "plugin", Val: map[string]any{"widget": "pluginPicker", "field": "value"}}
	panel.ApplySlice(driven)
	if got := models.SeriesEmptyPolicy(datasetForTarget(doc, "chart").Series.Filter); got != "drop" {
		t.Fatalf("authored policy = %q, want the drop default", got)
	}
	panel.ApplyEmptyPolicy("skip")
	if got := models.SeriesEmptyPolicy(datasetForTarget(doc, "chart").Series.Filter); got != "skip" {
		t.Fatalf("flipped policy = %q, want skip", got)
	}
	ct.Rebuild()
	empty, _ := core.FindByID(ct, "SeriesEmpty").(*inputs.ComboBox)
	if empty == nil || empty.Selected != 1 {
		t.Errorf("policy picker = %+v, want the skip row", empty)
	}
	panel.ApplySlice(predicate.Node{Op: predicate.OpEq, Ref: "metric", Val: "cpu"})
	ct.Rebuild()
	if row, _ := core.FindByID(ct, "SeriesEmptyRow").(*inputs.Container); row == nil || row.IsVisible() {
		t.Error("policy row must hide when no driven leaf exists")
	}
}

// TestConfigureBinding_ChartSliceValueRefs: only string outputs are offered as
// driven values, and row outputs expand into one entry per bound column.
func TestConfigureBinding_ChartSliceValueRefs(t *testing.T) {
	doc := chartBindingDoc()
	committed := 0
	cx := testChartContext(doc, &committed)
	cx.refable = func() []refableWidget {
		return []refableWidget{
			{ID: "pluginPicker", Fields: []string{"value"}, Types: []string{"string"}, Accessors: []string{"Value"}},
			{ID: "fleet", Fields: []string{"count"}, Types: []string{"int"}, Accessors: []string{"SelectionCount"}},
			{ID: "tree1", Fields: []string{"selectedRow"}, Types: []string{"string"}, Accessors: []string{"SelectedRowKey"}},
		}
	}
	cx.columnsForWidget = func(id string) []string {
		if id == "tree1" {
			return []string{"name", "version"}
		}
		return nil
	}
	ct := NewConfigureBinding()
	ct.SetTarget(TargetChart)
	ct.Configure("chart", cx)

	refs := ct.sliceValueRefs()
	if len(refs) != 4 {
		t.Fatalf("value refs = %+v, want picker + tree key + two columns", refs)
	}
	if refs[0].Label != "pluginPicker Value" {
		t.Errorf("picker ref = %+v, want the accessor-labeled value output", refs[0])
	}
	if refs[1].Label != "tree1 SelectedRowKey" || refs[2].Column != "name" || refs[3].Column != "version" {
		t.Errorf("tree refs = %+v, want key + per-column entries", refs[1:])
	}
	ct.Rebuild()
	refs = ct.sliceValueRefs()
	if len(refs) != 4 || refs[3].Column != "version" {
		t.Fatalf("value refs after rebuild = %+v, want the set kept", refs)
	}
}

// TestConfigureBinding_ChartUnseeded: a table with no timestamp is not time
// series — the Bind and Filter steps say why they are empty rather than
// offering controls whose writes would go nowhere.
func TestConfigureBinding_ChartUnseeded(t *testing.T) {
	doc := chartBindingDoc()
	doc.Datasets[0].Op = ops.TableQuery{Field: "persons"}
	committed := 0
	ct := chartDialog(doc, &committed)

	if datasetForTarget(doc, "chart").Series != nil {
		t.Error("a table with no time column should not be seeded with a query")
	}
	if tree, _ := core.FindByID(ct, "ChartChannels").(*inputs.Tree); tree == nil || tree.IsVisible() {
		t.Error("the channel table should be hidden when there is no query to bind")
	}
	if mark, _ := core.FindByID(ct, "ChartMark").(*inputs.ComboBox); mark == nil || mark.IsVisible() {
		t.Error("the mark picker should be hidden when there is no layer to draw")
	}
	if ct.filterPanel.SliceEditor() != nil {
		t.Error("no slice editor without a query to slice")
	}
	if help, _ := core.FindByID(ct, "SeriesFilterHelp").(*inputs.Label); help == nil || help.Text == "" {
		t.Error("the Filter step should say why it is empty")
	}
}

// ---- Container target (Plan 9 step 1) --------------------------------------

// containerBindingDoc builds a doc with a table-bound Container whose
// template child holds a bindable Label, plus its dataset.
func containerShellBindingDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Label", ID: "card-title"},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "tickets"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "card-title", Column: "title"},
		},
	}}
	return doc
}

// testContainerShellContext wires the dialog to a container doc with the same
// closures the Designer supplies, minus the canvas side effects.
func testContainerShellContext(doc *models.Document, committed *int) bindingContext {
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "users"} },
		columnsFor: func(string) []string { return []string{"title", "state", "count"} },
		columnsMeta: func(table string) []schemaColumn {
			if table != "tickets" {
				return nil
			}
			return []schemaColumn{
				{Name: "title", Base: "text"},
				{Name: "state", Base: "enum"},
				{Name: "count", Base: "int"},
			}
		},
		rowWidgets: func() []rowWidgetChoice {
			return []rowWidgetChoice{
				{Type: "TextCard", InputType: "string"},
				{Type: "CountBadge", InputType: "int"},
			}
		},
		rowBehavior: func(targetID string) *cards.SignalConnector {
			return cards.NewSignalConnector("rb", catalog.New(), doc)
		},
		kind:   bindItems,
		commit: func() { *committed++ },
	}
}

// containerDialog opens the binding dialog on doc's container.
func containerDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetContainer)
	ct.Configure("cards", testContainerShellContext(doc, committed))
	return ct
}

// TestConfigureBinding_ContainerRail: a Container opens the one dialog with the
// container's row of the steps table — Source · Filter · Bind · Actions with
// the container's subtitles — the Template panel in Bind, the shared
// row-behaviour body in Actions.
func TestConfigureBinding_ContainerRail(t *testing.T) {
	committed := 0
	ct := containerDialog(containerShellBindingDoc(), &committed)

	want := []string{"Source·Omni · function · manual", "Filter·Conditions", "Bind·Template", "Actions·Row actions"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("container rail = %v, want %v", got, want)
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepBind}, TargetContainer).(*cards.ContainerBindPanel); !ok {
		t.Fatal("the Bind step must show the container's Template panel")
	}
	if ct.bindPanelFor(BindStep{Name: StepActions}, TargetContainer) != ct.behaviorBody {
		t.Error("the Actions step must reuse the shell's shared behaviour body")
	}
	if core.FindByID(ct.stepPage(StepBind), "ContainerWidgetCombo") == nil {
		t.Error("the Bind step must show the template picker")
	}
	if ct.columnsBody.Base().IsVisible() {
		t.Error("the Bind step must not show the rows field list")
	}
	if !shellServes(TargetContainer) {
		t.Fatal("the one dialog must serve the container target")
	}
	if got := actionSignalsFor(TargetContainer); !reflect.DeepEqual(got, []string{"RowClicked", "Activated", "RowAction"}) {
		t.Errorf("container action signals = %v", got)
	}
}

// ---- ButtonGroup target (Plan 9 step 1) ------------------------------------

// buttonGroupShellDoc builds a doc with a query-bound ButtonGroup rail.
func buttonGroupShellDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save"},
			map[string]interface{}{"Label": "Cancel"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:    "rail",
		Target:  "rail",
		Op:      ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}},
	}}
	return doc
}

// buttonGroupShellDialog opens the binding dialog on doc's rail.
func buttonGroupShellDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetButtonGroup)
	cx := testBindingContext(doc, "rail", bindRows, committed)
	cx.columnsFor = func(string) []string { return []string{"title", "severity"} }
	cx.rowBehavior = func(targetID string) *cards.SignalConnector {
		return cards.NewSignalConnector("rb", catalog.New(), doc)
	}
	ct.Configure("rail", cx)
	return ct
}

// TestConfigureBinding_ButtonGroupRail: a ButtonGroup opens the one dialog with
// the rail's row — Source · Filter · Bind · Actions — the Button-label panel
// in Bind and the shared behaviour body (button signals) in Actions.
func TestConfigureBinding_ButtonGroupRail(t *testing.T) {
	committed := 0
	ct := buttonGroupShellDialog(buttonGroupShellDoc(), &committed)

	want := []string{"Source·Omni · function · manual", "Filter·Conditions", "Bind·Button label", "Actions·Button actions"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("buttongroup rail = %v, want %v", got, want)
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepBind}, TargetButtonGroup).(*cards.ButtonGroupBindPanel); !ok {
		t.Fatal("the Bind step must show the rail's Button-label panel")
	}
	if ct.bindPanelFor(BindStep{Name: StepActions}, TargetButtonGroup) != ct.behaviorBody {
		t.Error("the Actions step must reuse the shell's shared behaviour body")
	}
	if got := actionSignalsFor(TargetButtonGroup); !reflect.DeepEqual(got, []string{"Clicked", "Changed", "ActionPressed"}) {
		t.Errorf("buttongroup action signals = %v", got)
	}
	if !shellServes(TargetButtonGroup) {
		t.Fatal("the one dialog must serve the buttongroup target")
	}
	ds := datasetForTarget(buttonGroupShellDoc(), "rail")
	_ = ds
}

// TestConfigureBinding_ButtonGroupManualKeepsBind: a manual rail (no dataset)
// keeps Bind (the member list) and Actions, pruning only Filter.
func TestConfigureBinding_ButtonGroupManualKeepsBind(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{map[string]interface{}{"Label": "Save"}},
	}})
	committed := 0
	ct := buttonGroupShellDialog(doc, &committed)
	if ct.stepPresent("Filter") {
		t.Error("manual rail should prune Filter")
	}
	if !ct.stepPresent("Bind") {
		t.Error("manual rail must keep Bind (the member list)")
	}
	if !ct.stepPresent("Actions") {
		t.Error("manual rail must keep Actions (the group signals)")
	}
}

// ---- Notifications target (Plan 79 step 2) ----------------------------------

// notificationsShellDoc builds a doc with an unbound NotificationList feed.
func notificationsShellDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "NotificationList", ID: "feed"})
	return doc
}

// notificationsShellDialog opens the binding dialog on doc's feed.
func notificationsShellDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetNotifications)
	cx := testBindingContext(doc, "feed", bindRows, committed)
	cx.tables = func() []string { return []string{"tickets", "Notifications"} }
	cx.rowBehavior = func(targetID string) *cards.SignalConnector {
		return cards.NewSignalConnector("rb", catalog.New(), doc)
	}
	ct.Configure("feed", cx)
	return ct
}

// TestConfigureBinding_NotificationsSourceLock: a feed locks the Source step
// to its one known table — the locked card names it with the reason — and a
// fresh table binding defaults to a live refresh so the feed stays current.
func TestConfigureBinding_NotificationsSourceLock(t *testing.T) {
	doc := notificationsShellDoc()
	committed := 0
	ct := notificationsShellDialog(doc, &committed)
	if !ct.sourcePanel.LockedTableVisible() {
		t.Fatal("the feed must show the locked Notifications table card")
	}
	if got := ct.picker.TableValue(); got != "" && got != "Notifications" {
		t.Errorf("locked picker value = %q, want empty or Notifications", got)
	}
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "Notifications"})
	ds := datasetForTarget(doc, "feed")
	if ds == nil {
		t.Fatal("binding the Notifications table must create the dataset")
	}
	if ds.Refresh != models.RefreshOnEvent(notificationsRefreshEvent) {
		t.Errorf("feed refresh = %+v, want live on %q", ds.Refresh, notificationsRefreshEvent)
	}
	// A fresh feed opens hiding dismissed rows.
	if ref := ds.Filter[cards.NotificationsDismissedField]; !cards.IsNotificationsNullClause(ref) {
		t.Errorf("fresh feed dismissed clause = %+v, want the seeded is-null clause", ref)
	}
	// An authored policy survives reopen — the default never overwrites.
	ds.Refresh = models.RefreshManual
	ct.defaultNotificationsRefresh()
	if ds.Refresh != models.RefreshManual {
		t.Errorf("reopen overwrote the authored refresh: %+v", ds.Refresh)
	}
}

// TestConfigureBinding_NotificationsAudienceRoundTrip: authoring the audience
// card writes ordinary dataset clauses; the clause rows beneath never list
// the card's fields (no duplicate rows); a row edit persists without
// dropping the card's clauses; reopening re-checks the cards unchanged.
func TestConfigureBinding_NotificationsAudienceRoundTrip(t *testing.T) {
	doc := notificationsShellDoc()
	committed := 0
	ct := notificationsShellDialog(doc, &committed)
	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "Notifications"})

	ct.filterPanel.ApplyAudience(3) // addressed to me
	ct.filterPanel.ApplyUnreadOnly(true)
	ds := datasetForTarget(doc, "feed")
	if ds == nil {
		t.Fatal("feed dataset missing after bind")
	}
	if ref := ds.Filter["scope"]; !ref.Equal(models.RefConstant("user")) {
		t.Errorf("scope clause = %+v, want the user constant", ref)
	}
	// The card's fields never render as clause rows.
	for _, r := range ct.clauses {
		if cards.IsNotificationsAudienceField(r.fieldName) {
			t.Errorf("audience field %q rendered as a clause row", r.fieldName)
		}
	}
	if _, ok := ct.passFilter["scope"]; !ok {
		t.Error("scope clause must ride pass-through, not rows")
	}
	if _, ok := ct.passFilter[cards.NotificationsDismissedField]; !ok {
		t.Error("seeded dismissed clause must ride pass-through, not rows")
	}
	if _, ok := ct.passFilter[cards.NotificationsReadField]; !ok {
		t.Error("unread clause must ride pass-through, not rows")
	}

	// A row edit (or any persist) keeps the card's clauses.
	ct.persistFilters()
	if ds2 := datasetForTarget(doc, "feed"); len(ds2.Filter) != 3 {
		t.Fatalf("persist dropped audience clauses: %+v", ds2.Filter)
	}

	// Reopen: a fresh dialog over the same doc re-checks the cards, and the
	// filter is byte-identical — no duplicates, no rewrites.
	before := datasetForTarget(doc, "feed").Filter
	committed2 := 0
	ct2 := notificationsShellDialog(doc, &committed2)
	after := datasetForTarget(doc, "feed").Filter
	if len(before) != len(after) {
		t.Fatalf("reopen changed the filter: %+v -> %+v", before, after)
	}
	for k, want := range before {
		if got, ok := after[k]; !ok || !got.Equal(want) {
			t.Fatalf("reopen changed clause %q: %+v -> %+v", k, want, after[k])
		}
	}
	if ct2.filterPanel.AudienceVisible() == false {
		t.Error("reopened dialog must show the audience card")
	}
}

// TestConfigureBinding_NotificationsRail: a feed opens the one dialog with
// the feed's row — Source · Filter · Bind · Actions with the feed's
// subtitles — the notice-fields panel in Bind and the shared behaviour body
// (notice signals) in Actions. Done stays disabled until Title maps.
func TestConfigureBinding_NotificationsRail(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "NotificationList", ID: "feed"})
	doc.Datasets = []models.Dataset{{Name: "feed", Target: "feed", Op: ops.TableQuery{Field: "Notifications"}}}
	committed := 0
	ct := NewConfigureBinding()
	ct.SetTarget(TargetNotifications)
	cx := testBindingContext(doc, "feed", bindRows, &committed)
	// No exact "title" column: the seed maps nothing, so Done must wait.
	cx.columnsFor = func(string) []string { return []string{"headline", "body"} }
	cx.rowBehavior = func(targetID string) *cards.SignalConnector {
		return cards.NewSignalConnector("rb", catalog.New(), doc)
	}
	ct.Configure("feed", cx)

	want := []string{
		"Source·Notifications table",
		"Filter·Audience & conditions",
		"Bind·Notice fields",
		"Actions·Notice actions",
	}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("notifications rail = %v, want %v", got, want)
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepBind}, TargetNotifications).(*cards.NotificationsBindPanel); !ok {
		t.Fatal("the Bind step must show the feed's notice-fields panel")
	}
	if ct.bindPanelFor(BindStep{Name: StepActions}, TargetNotifications) != ct.behaviorBody {
		t.Error("the Actions step must reuse the shell's shared behaviour body")
	}
	if got := actionSignalsFor(TargetNotifications); !reflect.DeepEqual(got, []string{"ActionTapped", "Dismissed", "MarkedRead", "RowClicked"}) {
		t.Errorf("notifications action signals = %v", got)
	}
	if !shellServes(TargetNotifications) {
		t.Fatal("the one dialog must serve the notifications target")
	}
	for _, btn := range []*inputs.Button{ct.sourceDone, ct.filterDone, ct.columnsDone, ct.behaviorDone} {
		if btn != nil && btn.Enabled {
			t.Error("Done must stay disabled until Title maps")
		}
	}
	// Mapping Title frees Done.
	node := doc.FindByID("feed")
	if node.Props == nil {
		node.Props = map[string]interface{}{}
	}
	node.Props["TitleField"] = "headline"
	ct.Rebuild()
	for _, btn := range []*inputs.Button{ct.sourceDone, ct.filterDone, ct.columnsDone, ct.behaviorDone} {
		if btn != nil && !btn.Enabled {
			t.Error("Done must enable once Title maps")
		}
	}
}

// ---- Toolbar target (Plan 9 step 2) ---------------------------------------

// toolbarShellDoc builds a doc with a bar carrying a group and a divider.
func toolbarShellDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Toolbar", ID: "bar", Children: []models.NodeJSON{
		{Type: "ButtonGroup", ID: "bar-rail-1", Props: map[string]interface{}{
			"members": []interface{}{map[string]interface{}{"Label": "Save"}},
		}},
		{Type: "Separator", ID: "bar-sep-1"},
	}})
	return doc
}

// toolbarShellDialog opens the binding dialog on doc's bar.
func toolbarShellDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetToolbar)
	cx := testBindingContext(doc, "bar", bindRows, committed)
	ct.Configure("bar", cx)
	return ct
}

// TestConfigureBinding_ToolbarRail: a Toolbar opens the one dialog with the
// bar's row — Sections · Content · Actions, no Source — the sections and
// content panels in their steps and the shared behaviour body in Actions.
func TestConfigureBinding_ToolbarRail(t *testing.T) {
	committed := 0
	ct := toolbarShellDialog(toolbarShellDoc(), &committed)

	want := []string{"Sections·Bar sections", "Content·Section content", "Actions·Section actions"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("toolbar rail = %v, want %v", got, want)
	}
	if ct.stepPresent("Source") || ct.stepPresent("Filter") || ct.stepPresent("Bind") {
		t.Error("a bar binds no dataset — Source, Filter and Bind must be absent")
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepSections}, TargetToolbar).(*cards.ToolbarSectionsPanel); !ok {
		t.Fatal("the Sections step must show the bar's sections panel")
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepContent}, TargetToolbar).(*cards.ToolbarContentPanel); !ok {
		t.Fatal("the Content step must show the section content panel")
	}
	if ct.bindPanelFor(BindStep{Name: StepActions}, TargetToolbar) != ct.behaviorBody {
		t.Error("the Actions step must reuse the shell's shared behaviour body")
	}
	if !shellServes(TargetToolbar) {
		t.Fatal("the one dialog must serve the toolbar target")
	}
}

// TestConfigureBinding_ToolbarSelection: picking a section in Sections points
// Content at it.
func TestConfigureBinding_ToolbarSelection(t *testing.T) {
	committed := 0
	ct := toolbarShellDialog(toolbarShellDoc(), &committed)
	sp := ct.toolbarSectionsPanel()
	cp := ct.toolbarContentPanel()
	if sp == nil || cp == nil {
		t.Fatal("toolbar panels missing")
	}
	sp.Select("bar-rail-1")
	if ct.toolbarSelected != "bar-rail-1" || cp.Selected() != "bar-rail-1" {
		t.Fatalf("selection = %q/%q, want bar-rail-1", ct.toolbarSelected, cp.Selected())
	}
}

// ---- Stepper target (Plan 9 step 3) ----------------------------------------

// stepperShellDoc builds a doc with an unbound Stepper node.
func stepperShellDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Stepper", ID: "steps"})
	return doc
}

// stepperShellStates is the stub workflow: two states in rail order.
func stepperShellStates(table string) []WorkflowState {
	if table != "tickets" {
		return nil
	}
	return []WorkflowState{{ID: "todo", Name: "todo"}, {ID: "done", Name: "done"}}
}

// testStepperShellContext wires the dialog to a stepper doc with stub
// workflow providers.
func testStepperShellContext(doc *models.Document, committed *int) bindingContext {
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "users"} },
		columnsFor: func(string) []string { return []string{"title", "state"} },
		columnsMeta: func(table string) []schemaColumn {
			if table != "tickets" {
				return nil
			}
			return []schemaColumn{{Name: "title", Base: "text"}, {Name: "state", Base: "text"}}
		},
		reg:       catalog.New(),
		statesFor: stepperShellStates,
		workflows: func() ([]workflowgraph.WorkflowID, map[string]string) { return nil, nil },
		commit:    func() { *committed++ },
	}
}

// stepperShellDialog opens the binding dialog on doc's stepper.
func stepperShellDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetStepper)
	ct.Configure("steps", testStepperShellContext(doc, committed))
	return ct
}

// TestConfigureBinding_StepperRail: a Stepper opens the one dialog with the
// stepper's row — Source · Steps — the Steps panel in Steps and the
// workflow subset on Source.
func TestConfigureBinding_StepperRail(t *testing.T) {
	committed := 0
	ct := stepperShellDialog(stepperShellDoc(), &committed)

	want := []string{"Source·Ticket workflow", "Steps·Rail & record"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("stepper rail = %v, want %v", got, want)
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepSteps}, TargetStepper).(*cards.StepperStepsPanel); !ok {
		t.Fatal("the Steps step must show the stepper's panel")
	}
	if !shellServes(TargetStepper) {
		t.Fatal("the one dialog must serve the stepper target")
	}
	modes := SourceModesFor(TargetStepper)
	if !modes.Workflow || modes.Function {
		t.Errorf("stepper source modes = %+v, want workflow without function", modes)
	}
}

// TestConfigureBinding_StepperWorkflowSeedsSteps: a workflow pick points the
// record scope at the table and syncs the rail to its states; a record-only
// table pick follows the scope and keeps hand-built steps.
func TestConfigureBinding_StepperWorkflowSeedsSteps(t *testing.T) {
	doc := stepperShellDoc()
	committed := 0
	ct := stepperShellDialog(doc, &committed)

	ct.applyChoice(DataSourceChoice{Kind: DataSourceWorkflow, Workflow: "tickets"})
	if got := recordSourceField(doc, "steps"); got != "tickets" {
		t.Fatalf("record scope = %q, want tickets", got)
	}
	node := doc.FindByID("steps")
	if node == nil || len(node.Children) != 2 {
		t.Fatalf("steps = %+v, want the 2 seeded states", node)
	}
	if committed == 0 {
		t.Error("a workflow pick must commit")
	}

	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "users"})
	if got := recordSourceField(doc, "steps"); got != "users" {
		t.Errorf("record scope = %q, want users", got)
	}
	if n := len(doc.FindByID("steps").Children); n != 2 {
		t.Errorf("record-only bind kept %d steps, want 2", n)
	}
}

// ---- Condition target (Plan 9 step 3) --------------------------------------

// conditionShellDoc builds a doc with an unbound Condition node.
func conditionShellDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Condition", ID: "cond"})
	return doc
}

// conditionShellCols is one column per kind, plus the row id and a foreign
// key, which the field list must leave out.
func conditionShellCols() []schemaColumn {
	return []schemaColumn{
		{Name: "id", Base: "uuid"},
		{Name: "title", Base: "text"},
		{Name: "status", Base: "enum", EnumValues: []string{"open", "closed"}},
		{Name: "points", Base: "int"},
		{Name: "dueAt", Base: "timestamptz"},
		{Name: "urgent", Base: "bool"},
		{Name: "ownerId", Base: "uuid", IsFK: true},
	}
}

// testConditionShellContext wires the dialog to a condition doc.
func testConditionShellContext(doc *models.Document, committed *int) bindingContext {
	cols := conditionShellCols()
	return bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"bugs"} },
		columnsFor: func(string) []string { return columnNames(cols) },
		columnsMeta: func(table string) []schemaColumn {
			if table != "bugs" {
				return nil
			}
			return cols
		},
		commit: func() { *committed++ },
	}
}

// conditionShellDialog opens the binding dialog on doc's condition.
func conditionShellDialog(doc *models.Document, committed *int) *ConfigureBinding {
	ct := NewConfigureBinding()
	ct.SetTarget(TargetCondition)
	ct.Configure("cond", testConditionShellContext(doc, committed))
	return ct
}

// TestConfigureBinding_ConditionRail: a Condition opens the one dialog with the
// condition's row — Source · Fields — the fields panel in Fields and the
// table-only subset on Source.
func TestConfigureBinding_ConditionRail(t *testing.T) {
	committed := 0
	ct := conditionShellDialog(conditionShellDoc(), &committed)

	want := []string{"Source·Omni table", "Fields·Fields"}
	if got := railOf(ct); !reflect.DeepEqual(got, want) {
		t.Fatalf("condition rail = %v, want %v", got, want)
	}
	if _, ok := ct.bindPanelFor(BindStep{Name: StepFields}, TargetCondition).(*cards.ConditionFieldsPanel); !ok {
		t.Fatal("the Fields step must show the condition's panel")
	}
	if !shellServes(TargetCondition) {
		t.Fatal("the one dialog must serve the condition target")
	}
	modes := SourceModesFor(TargetCondition)
	if !modes.Table || modes.Function || modes.Workflow {
		t.Errorf("condition source modes = %+v, want tables only", modes)
	}
}

// TestConfigureBinding_ConditionSeedsTypedFields: picking a table seeds every
// offered column with its kind and leaves out the row id and foreign keys;
// Standalone removes the dataset, handing the list back to code.
func TestConfigureBinding_ConditionSeedsTypedFields(t *testing.T) {
	doc := conditionShellDoc()
	committed := 0
	ct := conditionShellDialog(doc, &committed)
	if ct.dataset() != nil {
		t.Fatal("opening the dialog must not bind anything")
	}

	ct.applyChoice(DataSourceChoice{Kind: DataSourceTable, Table: "bugs"})
	ds := ct.dataset()
	if ds == nil || ds.Schema == nil {
		t.Fatalf("picking a table must seed a field list; dataset = %+v", ds)
	}
	want := []models.SchemaField{
		{Field: "title", Label: "Title", Kind: models.SchemaKindText},
		{Field: "status", Label: "Status", Kind: models.SchemaKindChoice, Options: []string{"open", "closed"}},
		{Field: "points", Label: "Points", Kind: models.SchemaKindNumber},
		{Field: "dueAt", Label: humanizeField("dueAt"), Kind: models.SchemaKindDate},
		{Field: "urgent", Label: "Urgent", Kind: models.SchemaKindFlag},
	}
	if !reflect.DeepEqual(ds.Schema.Fields, want) {
		t.Errorf("seeded fields =\n%#v\nwant\n%#v", ds.Schema.Fields, want)
	}

	ct.applyChoice(DataSourceChoice{Kind: DataSourceStandalone})
	if ct.dataset() != nil {
		t.Error("Standalone must remove the field-list dataset")
	}
}

// TestBindPanelFor_AllThirteen walks AllBindTargets() × BindSteps(target):
// every (step, target) pair of a target the one dialog serves resolves to a
// panel — an unresolved pair would be a step the rail promises and cannot
// fill. All thirteen targets get a verdict here: twelve resolve through the
// shell, and Tabs keeps its per-tab flow outside it.
func TestBindPanelFor_AllThirteen(t *testing.T) {
	ct := NewConfigureBinding()
	served := 0
	for _, target := range AllBindTargets() {
		if target == TargetTabs {
			// Tabs binds per tab through its own flow, not the one dialog:
			// the exception the matrix names rather than hides.
			if shellServes(target) {
				t.Error("the tab target must keep its per-tab flow outside the one dialog")
			}
			continue
		}
		if !shellServes(target) {
			t.Errorf("target %d must be served by the one dialog", target)
			continue
		}
		served++
		for _, step := range BindSteps(target) {
			if ct.bindPanelFor(step, target) == nil {
				t.Errorf("target %d step %s (%s) resolves to no panel", target, step.Name, step.Subtitle)
			}
		}
	}
	if served != len(AllBindTargets())-1 {
		t.Fatalf("the matrix walked %d served targets, want %d (all but Tabs)", served, len(AllBindTargets())-1)
	}
}

// TestBindMatrix_MatchesKB regenerates the knowledge-base target matrix from
// bindStepTable and fails when the page differs, so the page cannot drift
// from the table it documents.
func TestBindMatrix_MatchesKB(t *testing.T) {
	src, err := os.ReadFile("../docs/kb/pages/configure-data.md")
	if err != nil {
		t.Fatalf("os.ReadFile: %v", err)
	}
	const begin = "<!-- bind-matrix:begin -->\n"
	const end = "<!-- bind-matrix:end -->"
	text := string(src)
	i := strings.Index(text, begin)
	j := strings.Index(text, end)
	if i < 0 || j < 0 || j < i {
		t.Fatal("the kb page must carry the matrix between bind-matrix markers")
	}
	if got, want := text[i+len(begin):j], BindMatrixMarkdown(); got != want {
		t.Errorf("the kb matrix drifted from bindStepTable:\npage has:\n%s\nwant:\n%s", got, want)
	}
}

// TestBindMatrix_CoversAllTargets: the generated matrix names every target,
// one row each, every step carrying its subtitle.
func TestBindMatrix_CoversAllTargets(t *testing.T) {
	out := BindMatrixMarkdown()
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != 2+len(AllBindTargets()) {
		t.Fatalf("the matrix has %d rows, want header + separator + %d targets", len(rows), len(AllBindTargets()))
	}
	for _, target := range AllBindTargets() {
		doc := bindTargetDocs[target]
		if doc.kind == "" || doc.examples == "" {
			t.Errorf("target %d has no documented kind/examples", target)
		}
		if !strings.Contains(out, "| "+doc.kind+" |") {
			t.Errorf("the matrix names no %q row", doc.kind)
		}
		for _, s := range BindSteps(target) {
			if !strings.Contains(out, s.Name+" ("+s.Subtitle+")") {
				t.Errorf("the matrix shows no %q (%q) step", s.Name, s.Subtitle)
			}
		}
	}
}

// TestSourceModesFor_Matrix: each target offers its subset — series and
// field lists need omni tables, record scopes add the workflow card, feeds
// lock to the Notifications table, the rest offer everything but the
// workflow card.
func TestSourceModesFor_Matrix(t *testing.T) {
	if got := SourceModesFor(TargetChart); got != (SourceModes{Table: true}) {
		t.Errorf("chart modes = %+v", got)
	}
	if got := SourceModesFor(TargetCondition); got != (SourceModes{Table: true, Standalone: true}) {
		t.Errorf("condition modes = %+v", got)
	}
	if got := SourceModesFor(TargetStepper); got != (SourceModes{Table: true, Standalone: true, Workflow: true}) {
		t.Errorf("stepper modes = %+v", got)
	}
	if got := SourceModesFor(TargetRows); got != (SourceModes{Table: true, Standalone: true, Function: true}) {
		t.Errorf("rows modes = %+v", got)
	}
	if got := SourceModesFor(TargetNotifications); got != (SourceModes{Table: true, Standalone: true, Notifications: true}) {
		t.Errorf("notifications modes = %+v", got)
	}
}

// openIconColumnPopover opens the gear popover of a one-column Icon table.
func openIconColumnPopover(t *testing.T) (*ConfigureBinding, *models.Document) {
	t.Helper()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "severity"}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{{Name: "severity", Base: "enum", EnumValues: []string{"low", "high"}}}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)
	ct.setColumnCellType(0, iconCellType)
	ct.openColumnDisplay(0, "", core.NewBaseWidget("hdr-test-anchor"))
	if ct.displayPopover == nil {
		t.Fatal("popover did not open")
	}
	return ct, doc
}

// TestConfigureBindingShowHeader_WritesHideTitle: turning Show header off
// writes HideTitle on the column and the preview Tree's column carries it;
// turning it on removes the key so a default column writes nothing.
func TestConfigureBindingShowHeader_WritesHideTitle(t *testing.T) {
	ct, doc := openIconColumnPopover(t)
	sw, _ := core.FindByID(ct.displayPopover, "ShowHeaderSwitch").(*inputs.ButtonGroup)
	if sw == nil || sw.Active() != 1 {
		t.Fatalf("Show header switch missing or not On for a plain column: %v", sw)
	}
	sw.SetSwitchOn(false)
	m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if m["HideTitle"] != true {
		t.Errorf("HideTitle = %v after switching off, want true", m["HideTitle"])
	}
	if cols := ct.displayColumns(ct.dataset()); len(cols) != 1 || !cols[0].HideTitle {
		t.Errorf("preview column HideTitle not set: %+v", cols)
	}
	sw.SetSwitchOn(true)
	m, _ = colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if _, has := m["HideTitle"]; has {
		t.Errorf("HideTitle key still present after switching on: %v", m)
	}
	if cols := ct.displayColumns(ct.dataset()); cols[0].HideTitle {
		t.Error("preview column still hides its title")
	}

	// Reopening a hidden column shows the switch Off.
	ct.setColumnDisplayVal(0, "HideTitle", true)
	ct.openColumnDisplay(0, "", core.NewBaseWidget("hdr-test-anchor2"))
	sw, _ = core.FindByID(ct.displayPopover, "ShowHeaderSwitch").(*inputs.ButtonGroup)
	if sw == nil || sw.Active() != 0 {
		t.Error("hidden column did not reopen with Show header Off")
	}
}

// clickRowIcon toggles the Row icon checkbox with a real click, the way a
// user would.
func clickRowIcon(t *testing.T, cb *inputs.Checkbox) {
	t.Helper()
	cb.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 40})
	r, ok := cb.OptionRect(0)
	if !ok {
		t.Fatal("Row icon checkbox has no laid-out option")
	}
	cb.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}})
}

// TestColumnRowIcon_DisplayStepWrites: checking Row icon writes RowIcon on
// the column map and the preview Tree's column carries it; unchecking removes
// the key, and a column authored with RowIcon reopens checked.
func TestColumnRowIcon_DisplayStepWrites(t *testing.T) {
	ct, doc := openIconColumnPopover(t)
	cb, _ := core.FindByID(ct.displayPopover, "RowIconCheck").(*inputs.Checkbox)
	if cb == nil {
		t.Fatal("no Row icon checkbox for an Icon column with values")
	}
	clickRowIcon(t, cb)
	m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if m["RowIcon"] != true {
		t.Errorf("RowIcon = %v after checking, want true", m["RowIcon"])
	}
	if cols := ct.displayColumns(ct.dataset()); len(cols) != 1 || !cols[0].RowIcon {
		t.Errorf("preview column RowIcon not set: %+v", cols)
	}
	clickRowIcon(t, cb)
	m, _ = colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if _, has := m["RowIcon"]; has {
		t.Errorf("RowIcon key still present after unchecking: %v", m)
	}
	if cols := ct.displayColumns(ct.dataset()); len(cols) != 1 || cols[0].RowIcon {
		t.Errorf("preview column still carries RowIcon: %+v", cols)
	}

	// Reopening an authored column shows the checkbox On.
	ct.setColumnDisplayVal(0, "RowIcon", true)
	ct.openColumnDisplay(0, "", core.NewBaseWidget("rowicon-test-anchor2"))
	cb, _ = core.FindByID(ct.displayPopover, "RowIconCheck").(*inputs.Checkbox)
	if cb == nil || !cb.Checked() {
		t.Error("authored RowIcon column did not reopen with Row icon On")
	}
}

// TestConfigureBindingValueColor_WritesEntryColor: a colour picked for a value
// lands in the column's ValueIcons as the canonical string, reaches the
// preview Tree's icon cell, and an uncoloured entry writes no colour.
func TestConfigureBindingValueColor_WritesEntryColor(t *testing.T) {
	ct, doc := openIconColumnPopover(t)
	field, _ := core.FindByID(ct.displayPopover, "ValueIconRow0-colorField").(*inputs.ColorField)
	if field == nil {
		t.Fatal("ValueIconRow0-colorField absent")
	}
	primary := theme.TokenColor(theme.ColorPrimary)
	field.SetColorValue(primary)
	icons, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})["ValueIcons"].([]interface{})
	if len(icons) != 2 {
		t.Fatalf("ValueIcons = %v", icons)
	}
	first, _ := icons[0].(map[string]interface{})
	second, _ := icons[1].(map[string]interface{})
	if first["Color"] != primary.String() {
		t.Errorf("entry 0 Color = %v, want %q", first["Color"], primary.String())
	}
	if _, has := second["Color"]; has {
		t.Errorf("uncoloured entry wrote a Color: %v", second)
	}
	cols := ct.displayColumns(ct.dataset())
	if len(cols) != 1 || cols[0].ValueIcons[0].Color != primary || !cols[0].ValueIcons[1].Color.IsZero() {
		t.Errorf("preview icons = %+v", cols[0].ValueIcons)
	}
}

// richTextBinding is a one-column table binding over a text field.
func richTextBinding(t *testing.T) (*ConfigureBinding, *models.Document) {
	t.Helper()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "subject"}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{{Name: "subject", Base: "text"}, {Name: "snippet", Base: "text"}}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)
	return ct, doc
}

// TestConfigureBindingRichText_PersistsTextParts: picking Rich text clears the
// CellType and ValueIcons and writes one Body part for the bound field; a
// TextParts change writes the maps; reopening selects Rich text.
func TestConfigureBindingRichText_PersistsTextParts(t *testing.T) {
	ct, doc := richTextBinding(t)
	maps := colMaps(doc.FindByID("grid"))
	m, _ := maps[0].(map[string]interface{})
	m["CellType"] = "Chip"
	m["ValueIcons"] = []interface{}{map[string]interface{}{"Value": "a", "Icon": "b"}}

	ct.setColumnCellType(0, richTextCellType)
	maps = colMaps(doc.FindByID("grid"))
	m, _ = maps[0].(map[string]interface{})
	if _, ok := m["CellType"]; ok {
		t.Error("CellType not cleared")
	}
	if _, ok := m["ValueIcons"]; ok {
		t.Error("ValueIcons not cleared")
	}
	parts := textPartsForForm(maps, 0)
	if len(parts) != 1 || parts[0].Field != "subject" || parts[0].Style != "Body" {
		t.Fatalf("seeded parts = %+v", parts)
	}

	ct.setColumnTextParts(0, []cards.ColumnTextPart{{Field: "subject", Style: "Strong"}, {Field: "snippet", Style: "Muted", Separator: " - "}})
	maps = colMaps(doc.FindByID("grid"))
	m, _ = maps[0].(map[string]interface{})
	raw, _ := m["TextParts"].([]interface{})
	if len(raw) != 2 {
		t.Fatalf("TextParts = %v", m["TextParts"])
	}
	if first, _ := raw[0].(map[string]interface{}); first["Separator"] != nil || first["Style"] != "Strong" {
		t.Errorf("first = %v", first)
	}
	if m["Field"] != "subject" {
		t.Errorf("Field = %v, want subject", m["Field"])
	}
	cols := ct.displayColumns(ct.dataset())
	if len(cols[0].TextParts) != 2 || cols[0].TextParts[1].Style != inputs.TextPartMuted || cols[0].TextParts[1].Separator != " - " {
		t.Errorf("preview parts = %+v", cols[0].TextParts)
	}

	ct.openColumnDisplay(0, "", core.NewBaseWidget("rich-anchor"))
	if ct.displayPopover == nil {
		t.Fatal("popover did not open")
	}
	combo, _ := core.FindByID(ct.displayPopover, "CellTypeCombo").(*inputs.ComboBox)
	if combo == nil || combo.Options()[combo.Selected] != richTextCellType {
		t.Errorf("reopened popover does not select Rich text")
	}
	ct.displayPopover.Dismiss()
}

// TestConfigureBindingRichText_OtherTypeClearsParts: any other cell type drops
// the parts.
func TestConfigureBindingRichText_OtherTypeClearsParts(t *testing.T) {
	ct, doc := richTextBinding(t)
	ct.setColumnCellType(0, richTextCellType)
	ct.setColumnCellType(0, labelCellType)
	m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if _, ok := m["TextParts"]; ok {
		t.Errorf("TextParts survived: %v", m["TextParts"])
	}
}

// TestConfigureBindingTotal_PersistsAggregate: a Total pick writes the column
// map's "Aggregate" key, None deletes it, and the preview column carries it.
func TestConfigureBindingTotal_PersistsAggregate(t *testing.T) {
	ct, doc := richTextBinding(t)
	key := func() any {
		m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
		return m["Aggregate"]
	}
	ct.setColumnAggregate(0, "Sum")
	if key() != "Sum" {
		t.Fatalf("Aggregate = %v, want Sum", key())
	}
	if cols := ct.displayColumns(ct.dataset()); cols[0].Aggregate != inputs.AggregateSum {
		t.Errorf("preview Aggregate = %v", cols[0].Aggregate)
	}
	ct.setColumnAggregate(0, "None")
	if key() != nil {
		t.Errorf("None left Aggregate = %v", key())
	}
}
