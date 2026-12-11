// Edit this file visually:
//
//	GARNISH_OPEN=pages/workflow.glimmer.go go run ./cmd/garnish
package pages

import (
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (workflow *Workflow) Build() {
	workflow.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	workflow.SetStretch(1, 1)
	workflow_toolbar := core.NewBaseWidget("workflow-toolbar")
	workflow_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	workflow_toolbar.SetLayoutCrossAlign(core.AlignCenter)
	workflow_toolbar.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitLg), Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Right: theme.Active().Tokens.Space(theme.InsetUnitLg), Bottom: theme.Active().Tokens.Space(theme.InsetUnitSm)}})
	workflow_title := inputs.NewLabel("workflow-title", "Workflow")
	workflow_title.Typography = theme.UITextStyleHeadline
	workflow_toolbar.AddChild(workflow_title)
	workflow_kind := inputs.NewComboBox("workflow-kind", []string{"bugs"})
	workflow_kind.SetLabel("Kind")
	workflow_kind.SetSize(theme.TextInputSizeSmall)
	workflow_toolbar.AddChild(workflow_kind)
	workflow_refresh := inputs.NewButton("workflow-refresh", "")
	catalog.ApplyVariant(workflow_refresh, "Button", "Icon")
	workflow_refresh.SetIconName("refresh")
	workflow_refresh.SetTooltip("Refresh")
	workflow_toolbar.AddChild(workflow_refresh)
	workflow_status := inputs.NewLabel("workflow-status", "sample — pick Refresh for the live workflow — 5 states · 5 transitions · 1 unguarded move")
	workflow_status.Wrap = true
	workflow_status.SetStretch(1, 0)
	workflow_toolbar.AddChild(workflow_status)
	workflow.AddChild(workflow_toolbar)
	workflow_split := inputs.NewSplitter("workflow-split", inputs.SplitterVertical)
	workflow_split.Ratio = 0.7
	workflow_split.SetStretch(1, 1)
	workflow_graph := graphs.NewGraph("workflow-graph")
	workflow_graph.ShowGrid = true
	workflow_graph.SetStretch(1, 1)
	workflow_split.AddChild(workflow_graph)
	workflow_side := inputs.NewContainer("workflow-side")
	workflow_side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	workflow_side.SetStretch(0, 1)
	workflow_state_host := inputs.NewContainer("workflow-state-host")
	catalog.ApplyVariant(workflow_state_host, "Container", "Plain")
	workflow_state_host.SetLayout(layout.NewVerticalLayout(0))
	workflow_state_host.SetVisible(false)
	workflow_state_host.SetStretch(1, 1)
	workflowStatePanel := cards.NewWorkflowStatePanel()
	workflow_state_host.AddChild(workflowStatePanel)
	workflow_side.AddChild(workflow_state_host)
	workflow_side_hint := inputs.NewLabel("workflow-side-hint", "Pick a state on the diagram to edit its gates and routing.")
	workflow_side_hint.Typography = theme.UITextStyleCaption
	workflow_side_hint.Wrap = true
	workflow_side.AddChild(workflow_side_hint)
	workflow_split.AddChild(workflow_side)
	workflow.AddChild(workflow_split)
}
