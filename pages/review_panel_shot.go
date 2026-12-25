//go:build shots

package pages

import (
	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
)

// This file stages the review panel shots for the widget-shots harness.
// ReviewPanelShot stages the extracted review panel the way the app shows
// it: through a Review, with the production extras applied and a live
// evidence pair on screen. Built through the same path the app renders, so
// the shot cannot drift from it.
func ReviewPanelShot() core.Widget {
	r := NewModels()
	r.addCardExtras()
	r.wireActions()
	pair, ok := liveMutants["syn-switch-on-off"]
	if !ok {
		return core.FindByID(r, "review-card")
	}
	it := adjudication.Item{}
	it.Row.FindingID = "syn-switch-on-off"
	it.Row.Widget = "ButtonGroup"
	r.showLive(pair, it)
	r.setFinding(
		"Switch on-vs-off (medium) · label real · oracle false-positive",
		"Oracle: the On segment is checked in the base, Off in the variant.",
		"",
	)
	return core.FindByID(r, "review-card")
}

// ReviewPanelTextShot stages the review panel on an SFT text row: task as
// premise, candidate code as finding, score and refusing rules as oracle
// line. Built through renderTextCard, the same path the app renders, so
// the shot cannot drift from it.
func ReviewPanelTextShot() core.Widget {
	r := NewModels()
	r.addCardExtras()
	r.wireActions()
	r.filter = "disputes"
	r.renderTextCard(adjudication.Item{
		Row: adjudication.Row{
			FindingID: "gen-rej-demo-1", Widget: "inputs", Rule: "sft-gen",
			Lens: "claude-harness", Severity: "0.50",
			Verdict: "false-positive", OracleVerdict: "real",
			Operator: "Button,Container",
		},
		Task:  "Make a card with a title label and a dismiss button, stacked vertically.",
		Code:  "package widget\n\nimport (\n\t\"github.com/ricochet2200/glimmer/inputs\"\n\t\"github.com/ricochet2200/glimmer/layout\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\n\n// NewDismissCard stacks a title label above a dismiss button.\nfunc NewDismissCard(id, title string) *inputs.Container {\n\tc := inputs.NewContainer(id)\n\tc.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))\n\tc.AddChild(inputs.NewLabel(id+\"-title\", title))\n\tc.AddChild(inputs.NewButton(id+\"-dismiss\", \"Dismiss\"))\n\treturn c\n}",
		Rules: []string{"raw-color", "empty-widget"},
	})
	return core.FindByID(r, "review-card")
}
