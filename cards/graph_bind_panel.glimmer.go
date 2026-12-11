package cards

import (
	"strconv"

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
	graphBindPanel.AddChild(EdgeClausesHost)
	EdgeAddCond := inputs.NewButton("EdgeAddCond", "Add condition")
	catalog.ApplyVariant(EdgeAddCond, "Button", "Text")
	graphBindPanel.AddChild(EdgeAddCond)
}

// Row template (stamped, one instance per authored edge clause).
//
// Build declares the stamped host (EdgeClausesHost); the per-clause
// template below stamps into it through Container.SetSource over
// data.StringsRows. The template lives here, declared once beside the
// tree — it cannot live in Build itself: one instance stamps per clause
// and ids derive from the per-instance shell (computed ids), which Build
// has no row argument to name. The plain .go keeps only behaviour.

// edgeClauseItem is the edge-clauses-host item template: one stamped row
// shell per authored clause field, bound once from the row's label (the
// field name). Reseeds rebuild wholesale, so the updater runs once per
// instance around the current filter snapshot.
func (p *GraphBindPanel) edgeClauseItem() (core.Widget, func(data.Row)) {
	p.clauseSeq++
	row := inputs.NewContainer("edge-clause-row-" + strconv.Itoa(p.clauseSeq))
	row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	done := false
	update := func(r data.Row) {
		if done {
			return
		}
		done = true
		p.buildEdgeClauseRow(row, r.Label)
	}
	return row, update
}

// buildEdgeClauseRow fills one stamped clause row: the field picker, the
// pinned value editor, and the remove button. Per-clause variability
// (which field, which value) rides the arguments.
func (p *GraphBindPanel) buildEdgeClauseRow(row *inputs.Container, field string) {
	fields := p.edgeFields()
	var source string
	if edge := graphEdge(p.dataset()); edge != nil {
		source = edge.Filter[field].Source
	}
	pick := inputs.NewComboBox(row.ID()+"-field", fields)
	pick.Selected = indexOf(fields, field)
	f := field
	pick.SubscribeChanged(func(ev inputs.ComboChangeEvent) { p.moveEdgeClause(f, ev.Value) })
	row.AddChild(pick)
	val := inputs.NewTextInput(row.ID() + "-value")
	val.SetText(source)
	val.SubscribeChanged(func(text string) { p.setEdgeClauseValue(f, text) })
	row.AddChild(val)
	rm := inputs.NewButton(row.ID()+"-remove", "")
	catalog.ApplyVariant(rm, "Button", "Close")
	rm.SetStartIcon(theme.IconClose)
	rm.Tooltip = "Remove"
	rm.SubscribeClicked(func() { p.removeEdgeClause(f) })
	row.AddChild(rm)
}
