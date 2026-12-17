package pages

import (
	"slices"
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
	page.SubscribeTicketSelected(func(id string) {
		page.showDetail(id != "")
		if page.runs != nil {
			page.runs.SetRecordID(id)
		}
		page.refreshDetailHeader()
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

// refreshDetailHeader writes the state line and the waiting line for the
// selected ticket from its queue row and the transitions cache. It is cheap
// and idempotent (labels ignore unchanged text), so it runs on every
// frame (drain). A selected ticket the table does not hold leaves the header as it
// was.
func (page *ticketDetail) refreshDetailHeader() {
	state, _ := core.FindByID(page.host, "ticket-detail-state").(*inputs.Label)
	waiting, _ := core.FindByID(page.host, "ticket-detail-waiting").(*inputs.Label)
	if state == nil || waiting == nil || page.currentID == "" {
		return
	}
	row := page.rowOf(page.currentID)
	if row == nil {
		return
	}
	stateID := gqlsource.FormatRecordValue(row, "stateId")
	text := "State: " + gqlsource.StateLabel(gqlsource.FormatRecordValue(row, "state.name"))
	var moves []gqlsource.WaitingMove
	humanMoves, loaded := 0, false
	if page.ticketTransitions != nil {
		info, mv, ok := page.ticketTransitions.Waiting(stateID)
		moves, loaded = mv, ok
		humanMoves = len(page.ticketTransitions.For(stateID))
		if info.Description != "" {
			text += " · " + info.Description
		}
	}
	state.SetText(text)
	if page.runs != nil && page.stateIDs != nil {
		page.runs.SetTicketInFlight(slices.Contains(page.stateIDs.Matching("category", "in_progress"), stateID))
	}
	wt := ""
	if loaded {
		wt = waitingText(humanMoves, moves)
	}
	waiting.SetText(wt)
	waiting.SetVisible(wt != "")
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
