//go:build shots

package pages

import (
	appcatalog "example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// ConfigureDataShot builds the configure-data wizard populated the way
// the widget-shots harness needs it: a table target with picked columns and
// a filter clause, fed by a canned offline schema — no server, no designer.
// Also used to eyeball the wizard against the configure-table-v2 design
// study without launching garnish.
func ConfigureDataShot() core.Widget {
	doc := models.New()
	// The target's authored Columns carry each column's header (Title) and cell
	// renderer (CellType), index-aligned with the dataset's field bindings — the
	// Columns step edits both.
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "grid", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Title": "Title", "CellType": "Label"},
			map[string]interface{}{"Title": "Status", "CellType": "Chip"},
			map[string]interface{}{"Title": "Owner", "CellType": "Label"},
			map[string]interface{}{"Title": "Delete"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "grid",
		Target: "grid",
		Op:     ops.TableQuery{Field: "tickets"},
		// The third column is a relation path: it displays a name off the joined
		// row while the foreign key stays the machine value.
		Columns: []models.ColumnBinding{
			{Field: "title"}, {Field: "state"},
			{Field: "owner.name", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name", FKField: "ownerId",
			}},
			{Field: "", Action: &models.ColumnAction{Label: "Delete", Icon: theme.IconDelete}},
		},
		Filter: map[string]models.Ref{
			"template": models.RefConstant("Requirement"),
		},
	}}
	// The action button's behaviour, as addActionColumn seeds it: a RowAction
	// wire scoped to the button's column. The Behaviour step fans it
	// out as its own "Delete button" heading.
	doc.Wires = []models.Wire{{
		SenderID: "grid", SenderType: "Tree",
		SignalName: "RowAction", SignalParamType: "RowActionEvent",
		ReceiverID: "grid", ReceiverType: "Tree", Method: "DeleteRow",
		Args: []models.Arg{{Type: "RowActivated", FromSignal: true}},
		Case: "3",
	}}

	ct := NewConfigureData()
	ct.Configure("grid", bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"tickets", "users", "groups", "workflowStates"} },
		columnsFor:  func(table string) []string { return columnNames(shotSchemaMeta(table)) },
		columnsMeta: shotSchemaMeta,
		template:    func() (ids, labels []string) { return nil, nil },
		kind:        bindRows,
		commit:      func() {},
		// The Behaviour step's connector, provisioned the way the shell does it
		// (minus the disk scans a canned shot has no directory for).
		rowBehavior: func(targetID string) *cards.SignalConnector {
			sc := cards.NewSignalConnector("configure-row-behavior", appcatalog.New(), doc)
			sc.SetSignalFilter([]string{"RowClicked", "Activated", "RowAction"})
			sc.SetSource(targetID, "Tree")
			return sc
		},
	})
	return ct
}

// shotSchemaMeta is the canned schema the configure-data shots bind against: a
// tickets table with a foreign key to users, so the Columns step renders a
// relation group and not just flat fields.
func shotSchemaMeta(table string) []schemaColumn {
	switch table {
	case "users":
		return []schemaColumn{
			{Name: "email", Base: "text"},
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"},
			{Name: "role", Base: "enum", EnumValues: []string{"admin", "member"}},
			{Name: "teamId", Base: "uuid", IsFK: true, FKTable: "groups"},
		}
	case "tickets":
		return []schemaColumn{
			{Name: "createdAt", Base: "timestamptz"},
			{Name: "id", Base: "int"},
			{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
			{Name: "state", Base: "enum", EnumValues: []string{"open", "closed"}},
			{Name: "template", Base: "enum"},
			{Name: "title", Base: "text"},
		}
	case "states":
		return []schemaColumn{
			{Name: "id", Base: "text"},
			{Name: "title", Base: "text"},
		}
	case "transitions":
		return []schemaColumn{
			{Name: "id", Base: "text"},
			{Name: "from", Base: "text"},
			{Name: "to", Base: "text"},
			{Name: "kind", Base: "text"},
			{Name: "verb", Base: "text"},
		}
	case "classes":
		return []schemaColumn{
			{Name: "id", Base: "text"},
			{Name: "name", Base: "text"},
			{Name: "attrs", Base: "text"},
			{Name: "pkg", Base: "text"},
		}
	case "associations":
		return []schemaColumn{
			{Name: "id", Base: "text"},
			{Name: "from", Base: "text"},
			{Name: "to", Base: "text"},
			{Name: "kind", Base: "text"},
		}
	}
	return nil
}

// ConfigureDataColumnsTree returns the wizard's columns tree, the seam for
// shot overlays. The generated id (Tree8 today) is not stable, so overlays
// must not look it up by id.
func ConfigureDataColumnsTree(w core.Widget) *inputs.Tree {
	ct, ok := w.(*ConfigureData)
	if !ok {
		return nil
	}
	return ct.colsTree
}

// ConfigureDataShotColumns is ConfigureDataShot advanced to the Bind
// step, so the shot captures the single field list: used fields on top with
// their headers and styling gears, unused ones below, and the foreign key's
// relation group opened onto the joined table's fields (the state the wizard
// reaches after one click on the caret — collapsed is the default).
func ConfigureDataShotColumns() core.Widget {
	ct := ConfigureDataShot().(*ConfigureData)
	ct.showStep("Bind")
	// Open it the way a click does — on the live node — since the rebuild reads
	// the current rows back before it re-applies the remembered state.
	for n, name := range ct.relNodeName {
		if name == "owner" {
			n.Expanded = true
		}
	}
	ct.rebuildColumns(ct.dataset())
	return ct
}

// ConfigureDataShotFunctionColumns builds the wizard on a Tree bound to a
// Function Call source (Variants.VariantMatrixSource) with two columns already
// authored, and advances to the Columns step — so the shot captures the
// field-keyed list: the two authored columns on top, the source's remaining
// declared fields below them.
func ConfigureDataShotFunctionColumns() core.Widget {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Field": "Variant", "Title": "Variant"},
			map[string]interface{}{"Field": "Text", "Title": "Text", "CellType": "TextInput"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "VariantMatrixSource"},
	}}
	ct := NewConfigureData()
	ct.Configure("grid", bindingContext{
		doc:        func() *models.Document { return doc },
		tables:     func() []string { return []string{"tickets", "users"} },
		columnsFor: func(string) []string { return nil },
		template:   func() (ids, labels []string) { return nil, nil },
		functionSources: func() []models.FuncSource {
			return []models.FuncSource{{Recv: "Variants", Name: "VariantMatrixSource"}}
		},
		funcColumns: func(recv, name string) []funcColumn {
			return []funcColumn{
				{Name: "Variant", Field: "Variant"},
				{Name: "Text", Field: "Text", CellType: "TextInput"},
				{Name: "Start icon", Field: "IconName", CellType: "TextInput"},
				{Name: "Full width", Field: "FullWidth", CellType: "Checkbox"},
				{Name: "Icon above", Field: "IconAbove", CellType: "Checkbox"},
			}
		},
		kind:   bindRows,
		commit: func() {},
	})
	ct.showStep("Bind")
	return ct
}

// ConfigureDataShotFunctionColumnsDropHover is ConfigureDataShotFunctionColumns
// with a used-field row being dragged over the top of the list — captures the
// inline drop-gap preview (rows parted, tinted slot) with live cell widgets in
// the rows. Reordering is the list's only drag, so the payload is glimmer's own
// tree-rows type. The gap survives the shot harness's re-layout as a row index.
func ConfigureDataShotFunctionColumnsDropHover() core.Widget {
	ct := ConfigureDataShotFunctionColumns().(*ConfigureData)
	ct.Layout(render.Rect{X: 0, Y: 0, W: 944, H: 884})
	cols := ct.colsTree
	rows := cols.Root().Children
	if y, ok := cols.RowCenterY(0); ok && len(rows) > 1 {
		cols.OnDragOver(&core.DragEvent{
			PayloadType: inputs.TreeRowPayloadType,
			Payload:     []*inputs.TreeNode{rows[1]},
			Pos:         render.Point{X: cols.Bounds().X + 60, Y: y - 4},
		})
	}
	return ct
}

// ConfigureDataShotFunctionColumnsDialog wraps the function-source Columns
// fixture in the same modal Dialog openBindingWizard builds (title band,
// MD width cap, header close action) and Shows it — the runtime shape the
// wizard's drag gestures actually execute in. host stands in for the
// Designer page the modal is parented to before Show detaches it. Used by
// the gesture harness so a scripted drag runs the exact production stack.
func ConfigureDataShotFunctionColumnsDialog(host core.Widget, screenW, screenH int) (*ConfigureData, *dialogs.Dialog) {
	ct := ConfigureDataShotFunctionColumns().(*ConfigureData)
	return ct, configureDataModal(ct, host, screenW, screenH)
}

// ConfigureDataShotFilter is ConfigureDataShot advanced to the Filter
// step, so the shot captures the clause rows.
func ConfigureDataShotFilter() core.Widget {
	ct := ConfigureDataShot().(*ConfigureData)
	ct.showStep("Filter")
	return ct
}

// ConfigureDataShotBehavior is ConfigureDataShot advanced to the Actions
// step, so the shot captures the row-wiring stop on the rail in context: the
// embedded Connect-tab connector after "Bind".
func ConfigureDataShotBehavior() core.Widget {
	ct := ConfigureDataShot().(*ConfigureData)
	ct.showStep("Actions")
	return ct
}

// columnPopoverScene lays out and paints a Popover the way the popup layer
// does, so the shot harness (which has no dispatcher) can capture it. It
// deliberately does not implement overlay.Overlay — the harness would then
// draw it twice.
type columnPopoverScene struct {
	*core.BaseWidget
	pop *inputs.Popover
}

func (s *columnPopoverScene) Layout(r render.Rect) {
	s.SetBounds(r)
	s.pop.Layout(r)
}

func (s *columnPopoverScene) Draw(surf canvas.Surface) { s.pop.Draw(surf) }

// ColumnDisplayFormShot captures the per-column styling popover a Columns row's
// gear opens — the paper's own chrome around the form, with no second card
// inside it. The column is a relation path, whose Cell Type is the choice
// between reading the joined name and being able to re-point the row at another
// one; as a dropdown it also carries the scope narrowing which of the joined
// table's rows are worth offering.
func ColumnDisplayFormShot() core.Widget {
	f := cards.NewColumnDisplayForm()
	f.SetValues(cards.ColumnDisplayValues{
		Binding:           "owner.name",
		Header:            "Owner",
		CellType:          dropdownCellType,
		CellTypes:         []string{labelCellType, dropdownCellType},
		Sortable:          true,
		ShowHeader:        true,
		OptionScopeFields: []string{"kind"},
		OptionScopeField:  "kind",
		OptionScopeValues: []string{"human", "plugin"},
		OptionScopeValue:  "human",
	})
	anchor := core.NewBaseWidget("coldisp-shot-anchor")
	anchor.SetBounds(render.Rect{X: 24, Y: 8, W: 24, H: 24})
	pop := inputs.NewPopover("coldisp-shot", anchor, f)
	pop.Fixed = true
	pop.MinWidth = theme.Active().Tokens.Space(65)
	scene := &columnPopoverScene{BaseWidget: core.NewBaseWidget("coldisp-scene"), pop: pop}
	scene.SetSelf(scene)
	return scene
}

// ColumnDisplayFormIconShot captures the per-column styling popover with the
// Icon cell type picked: one searchable icon picker and colour field per known value, plus the
// "a value with no icon shows as text" caption. The column is a yes/no field,
// whose values the wizard knows.
func ColumnDisplayFormIconShot() core.Widget {
	f := cards.NewColumnDisplayForm()
	f.SetValues(cards.ColumnDisplayValues{
		Binding:    "connected",
		Header:     "Connected",
		CellType:   "Icon",
		CellTypes:  []string{"Label", "Icon"},
		IconValues: []string{"true", "false"},
		ValueIcons: []cards.ColumnValueIcon{
			{Value: "true", Icon: "check_circle", Color: theme.TokenColor(theme.ColorSuccess)},
			{Value: "false", Icon: ""},
		},
		Sortable:   true,
		ShowHeader: true,
	})
	anchor := core.NewBaseWidget("coldisp-icon-shot-anchor")
	anchor.SetBounds(render.Rect{X: 24, Y: 8, W: 24, H: 24})
	pop := inputs.NewPopover("coldisp-icon-shot", anchor, f)
	pop.Fixed = true
	pop.MinWidth = theme.Active().Tokens.Space(65)
	scene := &columnPopoverScene{BaseWidget: core.NewBaseWidget("coldisp-icon-scene"), pop: pop}
	scene.SetSelf(scene)
	return scene
}

// columnValuesShot wraps a values form in the popover scene the other
// column-display shots use.
func columnValuesShot(id string, f *cards.ColumnDisplayForm) core.Widget {
	anchor := core.NewBaseWidget(id + "-anchor")
	anchor.SetBounds(render.Rect{X: 24, Y: 8, W: 24, H: 24})
	pop := inputs.NewPopover(id, anchor, f)
	pop.Fixed = true
	pop.MinWidth = theme.Active().Tokens.Space(65)
	scene := &columnPopoverScene{BaseWidget: core.NewBaseWidget(id + "-scene"), pop: pop}
	scene.SetSelf(scene)
	return scene
}

// ColumnDisplayFormStatusChipShot captures the popover for an enum Status
// column in chip style: the schema read-out, one row per value with Label,
// Icon, Tone, a From marker and a live chip preview, and one Unmapped row (a
// schema value the file lacks) with its Map button.
func ColumnDisplayFormStatusChipShot() core.Widget {
	f := cards.NewColumnDisplayForm()
	f.SetValues(cards.ColumnDisplayValues{
		Binding:    "status",
		Header:     "Status",
		CellType:   "Status chip",
		CellTypes:  []string{"Dropdown", "Rich text", "Icon", "Status chip"},
		IconValues: []string{"open", "in_review", "blocked", "done", "escalated"},
		ValueIcons: []cards.ColumnValueIcon{
			{Value: "open", Icon: "circle", Label: "Open", Tone: inputs.ToneInfo, From: "schema"},
			{Value: "in_review", Icon: "visibility", Label: "In review", Tone: inputs.ToneWarning, From: "schema"},
			{Value: "blocked", Label: "Blocked", Tone: inputs.ToneError, From: "schema"},
			{Value: "done", Icon: "check", Label: "Done", Tone: inputs.ToneSuccess, From: "schema"},
			{Value: "escalated", Unmapped: true, From: "schema, new"},
		},
		Readout: &cards.ColumnValuesReadout{
			Visible: true,
			Line:    "Schema enum · tickets.status · 5 values · list follows the schema",
		},
		Sortable:   true,
		ShowHeader: true,
	})
	return columnValuesShot("coldisp-chip-shot", f)
}

// ColumnDisplayFormSuggestShot captures the popover for a text Priority
// column with suggestions pending: the data read-out, "suggested" rows and the
// Confirm / Discard buttons; nothing is saved until Confirm.
func ColumnDisplayFormSuggestShot() core.Widget {
	f := cards.NewColumnDisplayForm()
	f.SetValues(cards.ColumnDisplayValues{
		Binding:   "priority",
		Header:    "Priority",
		CellType:  "Status chip",
		CellTypes: []string{"Label", "TextInput", "Rich text", "Icon", "Status chip"},
		ValueIcons: []cards.ColumnValueIcon{
			{Value: "low", Label: "Low", From: "suggested"},
			{Value: "normal", Label: "Normal", Tone: inputs.ToneInfo, From: "suggested"},
			{Value: "high", Label: "High", Tone: inputs.ToneError, From: "suggested"},
		},
		Readout: &cards.ColumnValuesReadout{
			Visible:      true,
			Line:         "Data · 3 distinct values in tickets.priority (up to 50) · nothing is saved until you confirm",
			Confirm:      true,
			ConfirmLabel: "Confirm 3 values",
			Discard:      true,
		},
		Sortable:   true,
		ShowHeader: true,
	})
	return columnValuesShot("coldisp-suggest-shot", f)
}

// ColumnDisplayFormPartsShot captures the per-column styling popover with the
// Rich text cell type picked: a Strong subject part and a Muted snippet part,
// the Add part button, and the live preview over the mock's first row.
func ColumnDisplayFormPartsShot() core.Widget {
	f := cards.NewColumnDisplayForm()
	f.SetValues(cards.ColumnDisplayValues{
		Binding:   "subject",
		Header:    "Message",
		CellType:  "Rich text",
		CellTypes: []string{"Label", "Rich text"},
		TextParts: []cards.ColumnTextPart{
			{Field: "subject", Style: "Strong"},
			{Field: "snippet", Style: "Muted"},
		},
		PartFields: []string{"subject", "snippet", "sender"},
		PartSample: map[string]string{
			"subject": "Quarterly report",
			"snippet": "Hi team, attached is the summary for Q3.",
			"sender":  "Dana",
		},
		Sortable:   true,
		ShowHeader: true,
	})
	anchor := core.NewBaseWidget("coldisp-parts-shot-anchor")
	anchor.SetBounds(render.Rect{X: 24, Y: 8, W: 24, H: 24})
	pop := inputs.NewPopover("coldisp-parts-shot", anchor, f)
	pop.Fixed = true
	pop.MinWidth = theme.Active().Tokens.Space(65)
	scene := &columnPopoverScene{BaseWidget: core.NewBaseWidget("coldisp-parts-scene"), pop: pop}
	scene.SetSelf(scene)
	return scene
}

// ConfigureDataRowBehaviorShot renders the Behaviour step's connector on its
// own, seeded the way a wired-up table looks: RowClicked carrying two
// handlers (a page method taking the row, and an open-dialog action), Activated
// with one, and the action button's fanned heading with its delete wire. It
// exists to show the embedded connector IS the Connect tab — per-handler arg
// editors, several handlers per signal, an Add row under each.
func ConfigureDataRowBehaviorShot() core.Widget {
	ct := ConfigureDataShot().(*ConfigureData)
	doc := ct.cx.doc()
	doc.Wires = append(doc.Wires,
		models.Wire{
			SenderID: "grid", SenderType: "Tree",
			SignalName: "RowClicked", SignalParamType: "RowActivated",
			ReceiverID: "root", ReceiverType: "Board", Method: "OnRowPicked",
			Args: []models.Arg{{Type: "RowActivated", FromSignal: true}, {Type: "string", Value: "detail"}},
		},
		models.Wire{
			SenderID: "grid", SenderType: "Tree",
			SignalName: "RowClicked", SignalParamType: "RowActivated",
			OpenDialog: "TicketDetail",
		},
		models.Wire{
			SenderID: "grid", SenderType: "Tree",
			SignalName: "Activated", SignalParamType: "RowActivated",
			OpenDialog: "TicketDetail",
		},
	)
	if ct.rowBehavior != nil {
		ct.rowBehavior.SetPageHandlers([]appcatalog.MethodEntry{
			{Name: "OnRowPicked", ParamTypes: []string{"RowActivated", "string"}},
			{Name: "Refresh"},
		})
	}
	return ct.rowBehavior
}
