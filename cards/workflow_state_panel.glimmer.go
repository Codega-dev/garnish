// Edit this file visually:
//
//	GARNISH_OPEN=cards/workflow_state_panel.glimmer.go go run ./cmd/garnish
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
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (workflowStatePanel *WorkflowStatePanel) Build() {
	workflowStatePanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	workflowStatePanel.SetStretch(1, 0)
	panel_scroll := inputs.NewContainer("panel-scroll")
	panel_scroll.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	panel_scroll.OverflowY = inputs.OverflowAuto
	panel_scroll.SetStretch(1, 1)
	panel_title := inputs.NewLabel("panel-title", "Gates")
	panel_title.Typography = theme.UITextStyleTitle
	panel_title.Truncate = inputs.TruncateEllipsis
	panel_scroll.AddChild(panel_title)
	panel_help := inputs.NewLabel("panel-help", "Pick a gate badge on the diagram to edit that move's guard.")
	panel_help.Typography = theme.UITextStyleCaption
	panel_help.Truncate = inputs.TruncateEllipsis
	panel_scroll.AddChild(panel_help)
	panel_guards_host := inputs.NewContainer("panel-guards-host")
	catalog.ApplyVariant(panel_guards_host, "Container", "Plain")
	panel_guards_host.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_guards_host.SetVisible(false)
	panel_guards_host.SetStretch(1, 0)
	panel_guard_box := core.NewBaseWidget("panel-guard-box")
	panel_guard_box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_guard_box.SetStretch(1, 0)
	panel_guard_ed := inputs.NewRuleEditor("panel-guard-ed", nil, predicate.Node{})
	panel_guard_box.AddChild(panel_guard_ed)
	panel_guard_footer := saveCancelGroup("panel-guard", workflowStatePanel.cancelGuard, workflowStatePanel.saveGuard)
	panel_guard_box.AddChild(panel_guard_footer)
	panel_guards_host.AddChild(panel_guard_box)
	panel_scroll.AddChild(panel_guards_host)
	panel_routes_section := core.NewBaseWidget("panel-routes-section")
	panel_routes_section.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	panel_routes_section.SetVisible(false)
	panel_routes_section.SetStretch(1, 0)
	panel_routes_title := inputs.NewLabel("panel-routes-title", "Routing")
	panel_routes_title.Typography = theme.UITextStyleSubtitle
	panel_routes_title.Truncate = inputs.TruncateEllipsis
	panel_routes_section.AddChild(panel_routes_title)
	panel_routes_cap := inputs.NewLabel("panel-routes-cap", "Runs after the handler — where does it land? First match wins.")
	panel_routes_cap.Typography = theme.UITextStyleCaption
	panel_routes_cap.Wrap = true
	panel_routes_section.AddChild(panel_routes_cap)
	panel_routes_host := inputs.NewContainer("panel-routes-host")
	catalog.ApplyVariant(panel_routes_host, "Container", "Plain")
	panel_routes_host.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_routes_host.SetStretch(1, 0)
	panel_route := inputs.NewContainer("panel-route")
	catalog.ApplyVariant(panel_route, "Container", "Plain")
	panel_route.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_route.SetStretch(1, 0)
	panel_route_ed := inputs.NewRuleEditor("panel-route-ed", nil, predicate.Node{})
	panel_route_ed.SetSchemaName("workflow-route")
	panel_route.AddChild(panel_route_ed)
	panel_route_line := core.NewBaseWidget("panel-route-line")
	panel_route_line.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_route_arrow := inputs.NewLabel("panel-route-arrow", "→")
	panel_route_line.AddChild(panel_route_arrow)
	panel_route_dest := inputs.NewComboBox("panel-route-dest", []string{})
	panel_route_dest.SetComboVariant(inputs.ComboAutocomplete)
	panel_route_dest.SetPlaceholder("destination")
	panel_route_dest.SetStretch(1, 0)
	panel_route_line.AddChild(panel_route_dest)
	panel_route_up := inputs.NewButton("panel-route-up", "")
	catalog.ApplyVariant(panel_route_up, "Button", "Icon")
	panel_route_up.SetIconName("arrow_upward")
	panel_route_up.SetSize(theme.ButtonSizeSmall)
	panel_route_up.SetTooltip("Move up")
	panel_route_line.AddChild(panel_route_up)
	panel_route_down := inputs.NewButton("panel-route-down", "")
	catalog.ApplyVariant(panel_route_down, "Button", "Icon")
	panel_route_down.SetIconName("arrow_downward")
	panel_route_down.SetSize(theme.ButtonSizeSmall)
	panel_route_down.SetTooltip("Move down")
	panel_route_line.AddChild(panel_route_down)
	panel_route_del := inputs.NewButton("panel-route-del", "")
	catalog.ApplyVariant(panel_route_del, "Button", "Close")
	panel_route_del.SetIconName("close")
	panel_route_del.SetSize(theme.ButtonSizeSmall)
	panel_route_del.SetTooltip("Remove")
	panel_route_line.AddChild(panel_route_del)
	panel_route.AddChild(panel_route_line)
	panel_routes_host.AddChild(panel_route)
	panel_routes_section.AddChild(panel_routes_host)
	panel_route_add := inputs.NewButton("panel-route-add", "+ route")
	catalog.ApplyVariant(panel_route_add, "Button", "Text")
	panel_route_add.SetSize(theme.ButtonSizeSmall)
	panel_routes_section.AddChild(panel_route_add)
	panel_routes_otherwise := core.NewBaseWidget("panel-routes-otherwise")
	panel_routes_otherwise.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_routes_otherwise.SetStretch(1, 0)
	panel_routes_otherwise_row := core.NewBaseWidget("panel-routes-otherwise-row")
	panel_routes_otherwise_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	panel_routes_otherwise_lab := inputs.NewLabel("panel-routes-otherwise-lab", "otherwise")
	panel_routes_otherwise_lab.Truncate = inputs.TruncateEllipsis
	panel_routes_otherwise_row.AddChild(panel_routes_otherwise_lab)
	panel_routes_fallback := inputs.NewComboBox("panel-routes-fallback", []string{})
	panel_routes_fallback.SetComboVariant(inputs.ComboAutocomplete)
	panel_routes_fallback.SetPlaceholder("destination")
	panel_routes_fallback.SetStretch(1, 0)
	panel_routes_otherwise_row.AddChild(panel_routes_fallback)
	panel_routes_otherwise.AddChild(panel_routes_otherwise_row)
	panel_routes_otherwise_cap := inputs.NewLabel("panel-routes-otherwise-cap", "required — a move always lands somewhere.")
	panel_routes_otherwise_cap.Typography = theme.UITextStyleCaption
	panel_routes_otherwise.AddChild(panel_routes_otherwise_cap)
	panel_routes_section.AddChild(panel_routes_otherwise)
	panel_routes_btns := core.NewBaseWidget("panel-routes-btns")
	panel_routes_btns.SetLayout(layout.NewHorizontalLayout(0))
	panel_routes_btns.SetStretch(1, 0)
	panel_routes_footer := saveCancelGroup("panel-routes", workflowStatePanel.resetRoutes, workflowStatePanel.saveRoutes)
	panel_routes_btns.AddChild(panel_routes_footer)
	panel_routes_section.AddChild(panel_routes_btns)
	panel_scroll.AddChild(panel_routes_section)
	panel_status := inputs.NewLabel("panel-status", "")
	panel_status.Typography = theme.UITextStyleCaption
	panel_status.Wrap = true
	panel_scroll.AddChild(panel_status)
	workflowStatePanel.AddChild(panel_scroll)

	// Wires
	panel_route_add.SubscribeClicked(func() { workflowStatePanel.addRoute() })

	// Data
	workflowStatePanel.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var WorkflowStatePanelRoutesDataset = models.Dataset{
	Name:       "routes",
	Target:     "panel-routes-host",
	SourceFunc: &models.FuncSource{Recv: "WorkflowStatePanel", Name: "RoutesSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "panel-route-ed", Column: "when", Field: "PredicateText"},
		{Target: "panel-route-dest", Column: "destLabels", Field: "Options"},
		{Target: "panel-route-dest", Column: "destValues", Field: "OptionValues"},
		{Target: "panel-route-dest", Column: "to", Field: "Value"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "panel-route-ed", Signal: "Changed", Method: "setRouteWhen", PassKey: true, PassPayload: true},
		{Sender: "panel-route-dest", Signal: "Changed", Method: "setRouteDest", PassKey: true, PassPayload: true},
		{Sender: "panel-route-up", Signal: "Clicked", Method: "moveRouteUp", PassKey: true},
		{Sender: "panel-route-down", Signal: "Clicked", Method: "moveRouteDown", PassKey: true},
		{Sender: "panel-route-del", Signal: "Clicked", Method: "deleteRouteRow", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (workflowStatePanel *WorkflowStatePanel) bindData() {
	panel_routes_host, _ := core.FindByID(workflowStatePanel, "panel-routes-host").(*inputs.Container)

	// panel-routes-host ← WorkflowStatePanelRoutesDataset
	panel_routes_host.SetSource(workflowStatePanel.RoutesSource(), func() (core.Widget, func(data.Row)) {
		panel_route := inputs.NewContainer("panel-route")
		catalog.ApplyVariant(panel_route, "Container", "Plain")
		panel_route.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		panel_route.SetStretch(1, 0)
		panel_route_ed := inputs.NewRuleEditor("panel-route-ed", nil, predicate.Node{})
		panel_route_ed.SetSchemaName("workflow-route")
		panel_route.AddChild(panel_route_ed)
		panel_route_line := core.NewBaseWidget("panel-route-line")
		panel_route_line.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		panel_route_arrow := inputs.NewLabel("panel-route-arrow", "→")
		panel_route_line.AddChild(panel_route_arrow)
		panel_route_dest := inputs.NewComboBox("panel-route-dest", nil)
		panel_route_dest.SetComboVariant(inputs.ComboAutocomplete)
		panel_route_dest.SetPlaceholder("destination")
		panel_route_dest.SetStretch(1, 0)
		panel_route_line.AddChild(panel_route_dest)
		panel_route_up := inputs.NewButton("panel-route-up", "")
		catalog.ApplyVariant(panel_route_up, "Button", "Icon")
		panel_route_up.SetIconName("arrow_upward")
		panel_route_up.SetTooltip("Move up")
		panel_route_up.SetSize(theme.ButtonSizeSmall)
		panel_route_line.AddChild(panel_route_up)
		panel_route_down := inputs.NewButton("panel-route-down", "")
		catalog.ApplyVariant(panel_route_down, "Button", "Icon")
		panel_route_down.SetIconName("arrow_downward")
		panel_route_down.SetTooltip("Move down")
		panel_route_down.SetSize(theme.ButtonSizeSmall)
		panel_route_line.AddChild(panel_route_down)
		panel_route_del := inputs.NewButton("panel-route-del", "")
		catalog.ApplyVariant(panel_route_del, "Button", "Close")
		panel_route_del.SetIconName("close")
		panel_route_del.SetTooltip("Remove")
		panel_route_del.SetSize(theme.ButtonSizeSmall)
		panel_route_line.AddChild(panel_route_del)
		panel_route.AddChild(panel_route_line)
		var rowData data.Row
		panel_route_ed.SubscribeChanged(func(v0 predicate.Node) { workflowStatePanel.setRouteWhen(string(rowData.Key), v0) })
		panel_route_dest.SubscribeChanged(func(v0 ComboChangeEvent) { workflowStatePanel.setRouteDest(string(rowData.Key), v0) })
		panel_route_up.SubscribeClicked(func() { workflowStatePanel.moveRouteUp(string(rowData.Key)) })
		panel_route_down.SubscribeClicked(func() { workflowStatePanel.moveRouteDown(string(rowData.Key)) })
		panel_route_del.SubscribeClicked(func() { workflowStatePanel.deleteRouteRow(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(panel_route_ed, "RuleEditor", "PredicateText", databinding.AsString(gqlsource.RecordValue(r.Record, "when")))
			databinding.SetWidgetField(panel_route_dest, "ComboBox", "Options", databinding.AsStrings(gqlsource.RecordValue(r.Record, "destLabels")))
			databinding.SetWidgetField(panel_route_dest, "ComboBox", "OptionValues", databinding.AsStrings(gqlsource.RecordValue(r.Record, "destValues")))
			databinding.SetWidgetField(panel_route_dest, "ComboBox", "Value", databinding.AsString(gqlsource.RecordValue(r.Record, "to")))
		}
		return panel_route, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
