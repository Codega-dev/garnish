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
func (page *Tickets) threadHost() *inputs.Container {
	host, _ := core.FindByID(page, "ticket-thread").(*inputs.Container)
	return host
}

// wireDetail follows ticket selection: with none, the column shows its
// hint and nothing else; with one, the hint gives way to the header, the
// body and the thread, stacked in the column's one scroll. The runs panel
// is declared in the detail body's Build, so this only finds it by id.
func (page *Tickets) wireDetail() {
	page.showDetail(false)
	page.runs, _ = core.FindByID(page, "ticket-runs").(*cards.TicketRunsPanel)
	page.SubscribeTicketSelected(func(id string) {
		page.showDetail(id != "")
		if page.runs != nil {
			page.runs.SetRecordID(id)
		}
		page.refreshDetailHeader()
	})
	// A State edit moves the selected row, and the transitions behind the
	// waiting line load in the background; the tree's update pump is the one
	// tick that sees both.
	if tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree); tree != nil {
		tree.SubscribeUpdate(page.refreshDetailHeader)
	}
}

// actorWords names who performs a move that is not a person's.
var actorWords = map[string]string{"plugin": "plugin", "computer": "system", "ai": "AI"}

func actorWord(kind string) string {
	if w, ok := actorWords[strings.ToLower(kind)]; ok {
		return w
	}
	return kind
}

// waitingText says what a ticket waits for: one line per move a person does
// not drive, each followed by the guard conditions holding it back. Text
// only; the State dropdown stays the one control.
func waitingText(moves []gqlsource.WaitingMove) string {
	var lines []string
	for _, m := range moves {
		line := "Waiting for the " + actorWord(m.Actor) + " to " + m.Verb + " it"
		if m.ToState != "" {
			line += " (→ " + m.ToState + ")"
		}
		lines = append(lines, line)
		for _, c := range m.Conditions {
			lines = append(lines, "when "+c)
		}
	}
	return strings.Join(lines, "\n")
}

// refreshDetailHeader writes the state line and the waiting line for the
// selected ticket from its queue row and the transitions cache. It is cheap
// and idempotent (labels ignore unchanged text), so it runs on every tree
// update. A selected ticket the table does not hold leaves the header as it
// was.
func (page *Tickets) refreshDetailHeader() {
	state, _ := core.FindByID(page, "ticket-detail-state").(*inputs.Label)
	waiting, _ := core.FindByID(page, "ticket-detail-waiting").(*inputs.Label)
	if state == nil || waiting == nil || page.currentID == "" {
		return
	}
	row := page.listRowOf(page.currentID)
	if row == nil {
		return
	}
	stateID := gqlsource.FormatRecordValue(row, "stateId")
	text := "State: " + gqlsource.StateLabel(gqlsource.FormatRecordValue(row, "state.name"))
	var moves []gqlsource.WaitingMove
	if page.ticketTransitions != nil {
		info, mv, _ := page.ticketTransitions.Waiting(stateID)
		moves = mv
		if info.Description != "" {
			text += " · " + info.Description
		}
	}
	state.SetText(text)
	if page.runs != nil && page.stateIDs != nil {
		page.runs.SetTicketInFlight(slices.Contains(page.stateIDs.Matching("category", "in_progress"), stateID))
	}
	wt := waitingText(moves)
	waiting.SetText(wt)
	waiting.SetVisible(wt != "")
}

func (page *Tickets) showDetail(selected bool) {
	for id, visible := range map[string]bool{
		"ticket-detail-empty":  !selected,
		"ticket-detail-header": selected,
		"ticket-detail-body":   selected,
		"ticket-thread":        selected,
	} {
		if w := core.FindByID(page, id); w != nil {
			w.Base().SetVisible(visible)
		}
	}
}
