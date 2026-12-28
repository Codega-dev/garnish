package pages

import (
	"sync"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// ticketDetail drives one TicketColumn: the state header, the view for the
// ticket's kind, its runs and its comments. The Tickets page embeds one for
// its detail column and the Board's ticket dialog owns another
// (board_ticket.go), so a ticket reads the same in both places.
//
// The owner sets host, owner and rowOf, then calls startDetail once the
// column is built, and runs drain every frame.
//
// **invariant:** host holds exactly one TicketColumn; every lookup goes
// through it, so two controllers never touch each other's column.
type ticketDetail struct {
	// host is the widget the column is found under.
	host core.Widget
	// owner is the page whose ancestors reach the shell's commands. It is
	// not host when the column sits in a dialog, which leaves the tree
	// while shown.
	owner core.Widget
	// rowOf answers the anchor row the owner already holds for a ticket
	// (title, kind, state), or nil when it holds none.
	rowOf func(id string) map[string]any

	// view is the column's current kind view; switching kinds builds the
	// next kind's view afresh, and repeat selections reuse the held one.
	view     tickets.View
	viewKind string

	// ticketReg builds plugin-served docs into the same widget types the
	// compiled views use; viewScope seals the one command scope of the
	// descriptor view, resolving descriptor wire commands to host
	// behavior. viewDoc remembers which doc the descriptor view
	// mounted, so a changed doc remounts instead of going stale.
	ticketReg *catalog.Registry
	viewScope *views.Scope
	viewDoc   *views.Doc

	// pending carries load completions onto the UI goroutine; currentID
	// is the last selection, so a late-arriving view file re-drives it.
	// lastViewLoad bounds re-reads: a fallback selection long after a
	// failed load retries once the interval has passed, so a file saved
	// after page mount still delivers its views.
	pmu          sync.Mutex
	pending      []func()
	currentID    string
	lastViewLoad time.Time

	// ticketChat is the per-ticket Discussion pinned under the detail
	// column: one view for every kind, repointed on each selection. (The
	// field keeps its name for the update pump in ticket_views_load.go.)
	ticketChat *cards.TicketDiscussion

	// fileOpener opens a Files row (an attachment, an original mail).
	fileOpener func(fileID, name string)

	// selectedPub broadcasts ticket selection ("" on clear) for the
	// command provider feeding verbs and the palette.
	selectedPub core.Publisher[string]

	// ticketTransitions is the shared human-transition cache bindData builds
	// for the State column's dropdown — reused by bulk verify (tickets_bulk.go)
	// so "does this row have a Verify move" reads the same cache the dropdown
	// does, instead of standing up a second one.
	ticketTransitions *gqlsource.TransitionOptions

	// stateIDs is the workflow-state cache bindData builds for the queue
	// scope; the detail column reads it to tell whether a ticket is in flight.
	stateIDs *gqlsource.WorkflowStateIDs

	// runs lists the selected ticket's plan runs at the top of the body.
	runs *cards.TicketRunsPanel

	// history lists what happened to the selected ticket, in the Activity
	// section's second tab.
	history *cards.TicketHistory

	// header is the detail column header's record binding, declared by the
	// column's bindRecords and reached by wireHeader.
	header *databinding.RecordBinding
	// reportHeaderError shows a refused header change in the host's
	// alert; the Tickets page and the Board's ticket dialog set it.
	reportHeaderError func(databinding.RecordWriteError)

	// headerStateName is the raw state name the State input's trigger shows,
	// so a change of state refreshes the trigger once.
	headerStateName string

	// lastStateID is the state id the header last synced, captured on
	// selection and after each successful change. A state change resolves
	// the new state's name from the previous state's transition targets,
	// so the previous id has to survive until the sync runs.
	lastStateID string
}

// startDetail loads the kinds' view files, mounts the comments thread and
// wires the column to the selection. Call it once, after the column is built.
func (page *ticketDetail) startDetail() {
	page.loadTicketViews()
	page.mountTicketChat()
	page.wireDetail()
}
