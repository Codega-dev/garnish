package cards

import (
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (designTicketPanel *DesignTicketPanel) Build() {
	designTicketPanel.SetLayout(layout.NewVerticalLayout(0))
	designTicketPanel.SetStretch(1, 0)
	page_design := NewPageDesignView()
	page_design.SetVisible(false)
	designTicketPanel.AddChild(page_design)
	design_board := NewDesignBoardView()
	design_board.SetVisible(false)
	designTicketPanel.AddChild(design_board)
	ticket_details := NewTicketDetails()
	designTicketPanel.AddChild(ticket_details)
}
