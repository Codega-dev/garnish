// Edit this file visually:
//
//	GARNISH_OPEN=cards/ticket_runs_panel.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ticketRunsPanel *TicketRunsPanel) Build() {
	ticketRunsPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketRunsPanel.SetMinSize(theme.Active().Tokens.Space(40), theme.Active().Tokens.Space(32))
	title := inputs.NewLabel(ticketRunsPanel.ID()+"-title", "Runs")
	ticketRunsPanel.AddChild(title)
	tree := inputs.NewTree(ticketRunsPanel.ID() + "-tree")
	tree.OverflowY = inputs.OverflowAuto
	tree.SetStretch(1, 0)
	ticketRunsPanel.AddChild(tree)
	transcript := inputs.NewButton(ticketRunsPanel.ID()+"-transcript", "Transcript")
	catalog.ApplyVariant(transcript, "Button", "Text")
	ticketRunsPanel.AddChild(transcript)
}
