package pages

import (
	"strings"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// threadHost is the Comments section under the body in the detail column:
// the thread title and the ticket's Discussion. It scrolls with the rest of
// the column (Container1) and is as tall as its comments and composer.
func (page *ticketDetail) threadHost() *inputs.Container {
	host, _ := core.FindByID(page.host, "ticket-thread").(*inputs.Container)
	return host
}

// wireDetail follows ticket selection: with none, the column shows its
// hint and nothing else; with one, the hint gives way to the header, the
// body and the thread, stacked in the column's one scroll. The runs panel
// is declared in the detail body's Build, so this only finds it by id.
func (page *ticketDetail) wireDetail() {
	page.showDetail(false)
	page.runs, _ = core.FindByID(page.host, "ticket-runs").(*cards.TicketRunsPanel)
	page.wireHeader()
	page.SubscribeTicketSelected(func(id string) {
		page.showDetail(id != "")
		if page.runs != nil {
			page.runs.SetRecordID(id)
		}
		page.headerRow()
	})
}

// waitingText says what a ticket waits for: when a person can make no move
// from the state, the ticket moves on by itself; when exactly one automatic
// move holds it back with conditions, a second line says what must hold
// first. A state a person can move has no waiting line. Text only; a
// transition's verb never appears here.
func waitingText(humanMoves int, moves []gqlsource.WaitingMove) string {
	if humanMoves > 0 {
		return ""
	}
	lines := []string{"Nothing for you to do: this moves on by itself."}
	if len(moves) == 1 && len(moves[0].Conditions) > 0 {
		lines = append(lines, "Waits until: "+strings.Join(moves[0].Conditions, "; "))
	}
	return strings.Join(lines, "\n")
}

// refreshDetailHeader re-renders the header from the row its own record
// holds: the state, the state's description and the waiting line come from
// the header's record, not from the list's row, so a ticket the list does
// not hold shows its own state. It is cheap and idempotent, so it runs on
// every frame (drain).
func (page *ticketDetail) refreshDetailHeader() {
	if page.header == nil {
		return
	}
	row := page.header.Row()
	if row == nil {
		return
	}
	header, _ := core.FindByID(page.host, "ticket-detail-header").(*inputs.Container)
	title, _ := core.FindByID(header, headerTitle).(*inputs.Label)
	state, _ := core.FindByID(header, headerState).(*inputs.ComboBox)
	assignee, _ := core.FindByID(header, headerAssignee).(*inputs.ComboBox)
	owner, _ := core.FindByID(header, headerOwner).(*inputs.ComboBox)
	description, _ := core.FindByID(header, headerDescription).(*inputs.Label)
	waiting, _ := core.FindByID(header, headerWaiting).(*inputs.Label)
	page.applyHeaderRow(row, title, state, assignee, owner, description, waiting)
}

func (page *ticketDetail) showDetail(selected bool) {
	for id, visible := range map[string]bool{
		"ticket-detail-empty":  !selected,
		"ticket-detail-header": selected,
		"ticket-detail-body":   selected,
		"ticket-thread":        selected,
	} {
		if w := core.FindByID(page.host, id); w != nil {
			w.Base().SetVisible(visible)
		}
	}
}
