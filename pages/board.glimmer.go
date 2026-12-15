package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (board *Board) Build() {
	board.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	board_alert := inputs.NewNotificationList("board-alert")
	catalog.ApplyVariant(board_alert, "NotificationList", "Stack")
	board_alert.SetVisible(false)
	board_alert.MaxVisible = 1
	board_alert.Open = false
	board.AddChild(board_alert)
	Board1 := inputs.NewKanban("Board1")
	Board1.SetLaneLimit(20)
	Board1.SetStretch(1, 1)
	board.AddChild(Board1)

	// Wires
	Board1.SubscribeCardClicked(func(v string) { board.openTicket(v) })
	Board1.SubscribeCardActivated(func(v string) { board.openTicket(v) })
}
