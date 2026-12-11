// Edit this file visually:
//
//	GARNISH_OPEN=cards/workflow_state_panel.glimmer.go go run ./cmd/garnish
package cards

import (
	"fmt"

	"example.com/garnish/app/workflowgraph"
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
}

// routeItem is the routes-host item template: one stamped instance per
// routing draft. It stays hand-built: a stamped route row needs a RuleEditor
// predicate, schema and Changed signal that the catalog does not carry.
func (p *WorkflowStatePanel) routeItem() (core.Widget, func(data.Row)) {
	p.routeSeq++
	tag := fmt.Sprintf("panel-route-%d", p.routeSeq)
	box := core.NewBaseWidget(tag + "-box")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	box.SetStretch(1, 0)
	var bound bool
	update := func(r data.Row) {
		if bound {
			return
		}
		bound = true
		d := p.draftByKey(r.Key)
		if d == nil {
			return
		}
		if d.box != nil && d.box != box {
			// A moved row keeps its live editors: steal the detached
			// row's children into the new instance.
			for _, ch := range append([]core.Widget(nil), d.box.Children()...) {
				d.box.RemoveChild(ch)
				box.AddChild(ch)
			}
		} else if d.box == nil {
			p.buildRouteRowInto(d, box, tag)
		}
		d.box = box
	}
	return box, update
}

// buildRouteRowInto builds one routing row into box: the when-editor plus a
// controls line. It stays hand-built: a stamped route row needs a RuleEditor
// predicate, schema and Changed signal that the catalog does not carry.
func (p *WorkflowStatePanel) buildRouteRowInto(r *routeDraft, box *core.BaseWidget, tag string) {
	r.box = box
	r.ed = inputs.NewRuleEditor(tag+"-ed", workflowgraph.RouteSchema(), r.when)
	box.AddChild(r.ed)
	line := core.NewBaseWidget(tag + "-line")
	line.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	arrow := inputs.NewLabel(tag+"-arrow", "→")
	line.AddChild(arrow)
	r.dest = inputs.NewComboBox(tag+"-dest", nil)
	r.dest.SetComboVariant(inputs.ComboAutocomplete)
	r.dest.SetPlaceholder("destination")
	p.seedDestCombo(r.dest, r.to)
	r.dest.SetStretch(1, 0)
	line.AddChild(r.dest)
	up := inputs.NewButton(tag+"-up", "")
	catalog.ApplyVariant(up, "Button", "Icon")
	up.SetStartIcon(theme.IconArrowUp)
	up.Tooltip = "Move up"
	up.SetSize(theme.ButtonSizeSmall)
	up.SubscribeClicked(func() { p.moveRoute(r, -1) })
	line.AddChild(up)
	down := inputs.NewButton(tag+"-down", "")
	catalog.ApplyVariant(down, "Button", "Icon")
	down.SetStartIcon(theme.IconArrowDown)
	down.Tooltip = "Move down"
	down.SetSize(theme.ButtonSizeSmall)
	down.SubscribeClicked(func() { p.moveRoute(r, 1) })
	line.AddChild(down)
	del := inputs.NewButton(tag+"-del", "")
	catalog.ApplyVariant(del, "Button", "Close")
	del.SetStartIcon(theme.IconClose)
	del.Tooltip = "Remove"
	del.SetSize(theme.ButtonSizeSmall)
	del.SubscribeClicked(func() { p.deleteRoute(r) })
	line.AddChild(del)
	box.AddChild(line)
}
