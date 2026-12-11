package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ticketDiscussion *TicketDiscussion) Build() {
	ticketDiscussion.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketDiscussion.SetStretch(1, 0)
	_alert := inputs.NewNotice(ticketDiscussion.ID()+".alert", "")
	_alert.SetVisible(false)
	_alert.SetSeverity(inputs.NoticeError)
	ticketDiscussion.AddChild(_alert)
	_discussion := inputs.NewDiscussion(ticketDiscussion.ID() + ".discussion")
	_discussion.OverflowY = inputs.OverflowVisible
	_discussion.SetStretch(1, 1)
	ticketDiscussion.AddChild(_discussion)
}
