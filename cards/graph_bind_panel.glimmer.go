package cards

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (graphBindPanel *GraphBindPanel) Build() {
	graphBindPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	BindPrompt := inputs.NewLabel("BindPrompt", "What becomes nodes, and what connects them?")
	BindPrompt.Typography = theme.UITextStyleTitle
	graphBindPanel.AddChild(BindPrompt)
	NodesPrompt := inputs.NewLabel("NodesPrompt", "Which widget shows each node?")
	NodesPrompt.Typography = theme.UITextStyleTitle
	graphBindPanel.AddChild(NodesPrompt)
	GraphWidgetCombo := inputs.NewComboBox("GraphWidgetCombo", []string{})
	GraphWidgetCombo.SetComboVariant(inputs.ComboAutocomplete)
	GraphWidgetCombo.SetLabel("Node widget")
	GraphWidgetCombo.SetPlaceholder("Select a widget")
	graphBindPanel.AddChild(GraphWidgetCombo)
	GraphWidgetHelp := inputs.NewLabel("GraphWidgetHelp", "")
	GraphWidgetHelp.Typography = theme.UITextStyleCaption
	GraphWidgetHelp.Wrap = true
	graphBindPanel.AddChild(GraphWidgetHelp)
	PinsPrompt := inputs.NewLabel("PinsPrompt", "Where do positions persist?")
	PinsPrompt.Typography = theme.UITextStyleTitle
	graphBindPanel.AddChild(PinsPrompt)
	PinX := inputs.NewComboBox("PinX", []string{})
	PinX.SetComboVariant(inputs.ComboAutocomplete)
	PinX.SetLabel("Pin X")
	PinX.SetPlaceholder("None")
	graphBindPanel.AddChild(PinX)
	PinXRow := NewBindRow("PinXRow")
	PinXRow.SetVisible(false)
	graphBindPanel.AddChild(PinXRow)
	PinY := inputs.NewComboBox("PinY", []string{})
	PinY.SetComboVariant(inputs.ComboAutocomplete)
	PinY.SetLabel("Pin Y")
	PinY.SetPlaceholder("None")
	graphBindPanel.AddChild(PinY)
	PinYRow := NewBindRow("PinYRow")
	PinYRow.SetVisible(false)
	graphBindPanel.AddChild(PinYRow)
	PinsNote := inputs.NewLabel("PinsNote", "")
	PinsNote.Typography = theme.UITextStyleCaption
	PinsNote.Wrap = true
	graphBindPanel.AddChild(PinsNote)
	PinsClear := inputs.NewButton("PinsClear", "Clear")
	catalog.ApplyVariant(PinsClear, "Button", "Text")
	graphBindPanel.AddChild(PinsClear)
	EdgesPrompt := inputs.NewLabel("EdgesPrompt", "What connects the nodes?")
	EdgesPrompt.Typography = theme.UITextStyleTitle
	graphBindPanel.AddChild(EdgesPrompt)
	EdgesTable := inputs.NewComboBox("EdgesTable", []string{})
	EdgesTable.SetComboVariant(inputs.ComboAutocomplete)
	EdgesTable.SetLabel("Edges table")
	EdgesTable.SetPlaceholder("Same table")
	graphBindPanel.AddChild(EdgesTable)
	EdgeFrom := inputs.NewComboBox("EdgeFrom", []string{})
	EdgeFrom.SetComboVariant(inputs.ComboAutocomplete)
	EdgeFrom.SetLabel("From field")
	EdgeFrom.SetPlaceholder("Select a field")
	graphBindPanel.AddChild(EdgeFrom)
	EdgeFromRow := NewBindRow("EdgeFromRow")
	EdgeFromRow.SetVisible(false)
	graphBindPanel.AddChild(EdgeFromRow)
	EdgeTo := inputs.NewComboBox("EdgeTo", []string{})
	EdgeTo.SetComboVariant(inputs.ComboAutocomplete)
	EdgeTo.SetLabel("To field")
	EdgeTo.SetPlaceholder("Select a field")
	graphBindPanel.AddChild(EdgeTo)
	EdgeToRow := NewBindRow("EdgeToRow")
	EdgeToRow.SetVisible(false)
	graphBindPanel.AddChild(EdgeToRow)
	EdgeLabel := inputs.NewComboBox("EdgeLabel", []string{})
	EdgeLabel.SetComboVariant(inputs.ComboAutocomplete)
	EdgeLabel.SetLabel("Edge label")
	EdgeLabel.SetPlaceholder("None")
	graphBindPanel.AddChild(EdgeLabel)
	EdgeLabelRow := NewBindRow("EdgeLabelRow")
	EdgeLabelRow.SetVisible(false)
	graphBindPanel.AddChild(EdgeLabelRow)
	EdgesHint := inputs.NewLabel("EdgesHint", "")
	EdgesHint.Typography = theme.UITextStyleCaption
	EdgesHint.Wrap = true
	graphBindPanel.AddChild(EdgesHint)
	EdgeClausesHost := inputs.NewContainer("EdgeClausesHost")
	EdgeClausesHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	EdgeClauseRow := inputs.NewContainer("EdgeClauseRow")
	EdgeClauseRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	EdgeClauseField := inputs.NewComboBox("EdgeClauseField", []string{})
	EdgeClauseRow.AddChild(EdgeClauseField)
	EdgeClauseValue := inputs.NewTextInput("EdgeClauseValue")
	EdgeClauseRow.AddChild(EdgeClauseValue)
	EdgeClauseRemove := inputs.NewButton("EdgeClauseRemove", "")
	catalog.ApplyVariant(EdgeClauseRemove, "Button", "Close")
	EdgeClauseRemove.SetIconName("close")
	EdgeClauseRemove.SetTooltip("Remove")
	EdgeClauseRow.AddChild(EdgeClauseRemove)
	EdgeClausesHost.AddChild(EdgeClauseRow)
	graphBindPanel.AddChild(EdgeClausesHost)
	EdgeAddCond := inputs.NewButton("EdgeAddCond", "Add condition")
	catalog.ApplyVariant(EdgeAddCond, "Button", "Text")
	graphBindPanel.AddChild(EdgeAddCond)

	// Data
	graphBindPanel.bindData()
}

// Data bindings: one row per authored edge clause. The row template is the
// first child of EdgeClausesHost, declared in Build.
var GraphBindPanelEdgeClausesDataset = models.Dataset{
	Name:       "edgeClauses",
	Target:     "EdgeClausesHost",
	SourceFunc: &models.FuncSource{Recv: "GraphBindPanel", Name: "EdgeClausesSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "EdgeClauseField", Column: "fields", Field: "Options"},
		{Target: "EdgeClauseField", Column: "field", Field: "Value"},
		{Target: "EdgeClauseValue", Column: "value", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "EdgeClauseField", Signal: "Changed", Method: "pickEdgeClauseField", PassKey: true, PassPayload: true},
		{Sender: "EdgeClauseValue", Signal: "Changed", Method: "setEdgeClauseValue", PassKey: true, PassPayload: true},
		{Sender: "EdgeClauseRemove", Signal: "Clicked", Method: "removeEdgeClause", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (graphBindPanel *GraphBindPanel) bindData() {
	EdgeClausesHost, _ := core.FindByID(graphBindPanel, "EdgeClausesHost").(*inputs.Container)

	// EdgeClausesHost ← GraphBindPanelEdgeClausesDataset
	EdgeClausesHost.SetSource(graphBindPanel.EdgeClausesSource(), func() (core.Widget, func(data.Row)) {
		EdgeClauseRow := inputs.NewContainer("EdgeClauseRow")
		EdgeClauseRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		EdgeClauseField := inputs.NewComboBox("EdgeClauseField", []string{})
		EdgeClauseRow.AddChild(EdgeClauseField)
		EdgeClauseValue := inputs.NewTextInput("EdgeClauseValue")
		EdgeClauseRow.AddChild(EdgeClauseValue)
		EdgeClauseRemove := inputs.NewButton("EdgeClauseRemove", "")
		catalog.ApplyVariant(EdgeClauseRemove, "Button", "Close")
		EdgeClauseRemove.SetIconName("close")
		EdgeClauseRemove.SetTooltip("Remove")
		EdgeClauseRow.AddChild(EdgeClauseRemove)
		var rowData data.Row
		EdgeClauseField.SubscribeChanged(func(v0 inputs.ComboChangeEvent) { graphBindPanel.pickEdgeClauseField(string(rowData.Key), v0) })
		EdgeClauseValue.SubscribeChanged(func(v0 string) { graphBindPanel.setEdgeClauseValue(string(rowData.Key), v0) })
		EdgeClauseRemove.SubscribeClicked(func() { graphBindPanel.removeEdgeClause(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(EdgeClauseField, "ComboBox", "Options", databinding.AsStrings(gqlsource.RecordValue(r.Record, "fields")))
			databinding.SetWidgetField(EdgeClauseField, "ComboBox", "Value", databinding.AsString(gqlsource.RecordValue(r.Record, "field")))
			databinding.SetWidgetField(EdgeClauseValue, "TextInput", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
		return EdgeClauseRow, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
