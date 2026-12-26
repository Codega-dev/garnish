package pages

import (
	"slices"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Header IDs the detail column's header declares. The column's header is a
// record scope over tickets, keyed by the selected ticket's id, so a ticket
// the list does not hold shows its own state, title and people.
const (
	headerTitle       = "ticket-detail-title"
	headerState       = "ticket-detail-state"
	headerAssignee    = "ticket-detail-assignee"
	headerOwner       = "ticket-detail-owner"
	headerDescription = "ticket-detail-description"
	headerWaiting     = "ticket-detail-waiting"
)

// wireHeader reaches the record binding the column's own bindRecords
// declared on the header container (ticket_column.glimmer.go): a record
// scope over tickets whose Apply renders the title, State, Assignee and
// Owner and whose write-back and access are the binding's own. It runs once,
// from wireDetail, after the column's Build. What stays here is what the
// declaration cannot say: following the binding's change and refusal into
// the host (the list's row, the alert) and the waiting line. The caller owns
// the alert: a refused change is reported through headerWriteError, which
// the Tickets page and the Board's ticket dialog both supply.
func (page *ticketDetail) wireHeader() {
	if page.header != nil {
		return
	}
	header := page.headerScope()
	if header == nil {
		return
	}
	page.header = databinding.RecordFor(header)
	if page.header == nil {
		return
	}
	databinding.SubscribeRecordWriteFailed(header, func(e databinding.RecordWriteError) {
		page.headerWriteError(e)
	})
	databinding.SubscribeRecordChanged(header, func() {
		page.headerChanged()
	})
}

// applyHeaderExtras renders what the record declaration does not: the
// state's description (shown only when it has one, falling back to the
// transitions cache when a pushed row lacks it), the waiting line, and the
// runs panel's in-flight state. A nil row blanks them.
func (page *ticketDetail) applyHeaderExtras(row map[string]any) {
	description, _ := core.FindByID(page.host, headerDescription).(*inputs.Label)
	waiting, _ := core.FindByID(page.host, headerWaiting).(*inputs.Label)
	if description != nil {
		text := databinding.AsString(gqlsource.RecordValue(row, "state.description"))
		if text == "" && row != nil && page.ticketTransitions != nil {
			// The pushed row rarely carries the state's description; the
			// transitions cache carries it on the state's fromState.
			if info, _, loaded := page.ticketTransitions.Waiting(databinding.AsString(gqlsource.RecordValue(row, "stateId"))); loaded {
				text = info.Description
			}
		}
		description.SetText(text)
		description.SetVisible(text != "")
	}
	if waiting != nil {
		wt := ""
		if row != nil && page.ticketTransitions != nil {
			stateID := databinding.AsString(gqlsource.RecordValue(row, "stateId"))
			if _, mv, loaded := page.ticketTransitions.Waiting(stateID); loaded {
				wt = waitingText(len(page.ticketTransitions.For(stateID)), mv)
			}
		}
		waiting.SetText(wt)
		waiting.SetVisible(wt != "")
	}
	// After a change the row's names lag its ids; follow them.
	if row != nil {
		if rid, _ := row["id"].(string); rid != "" && rid == page.currentID {
			page.syncHeaderNames(row, page.rowOf(page.currentID))
		}
	}
	// The runs panel's in-flight state follows the header's own state.
	if page.runs != nil && page.stateIDs != nil && row != nil {
		stateID := databinding.AsString(gqlsource.RecordValue(row, "stateId"))
		page.runs.SetTicketInFlight(slices.Contains(page.stateIDs.Matching("category", "in_progress"), stateID))
	}
}

// headerRow feeds the header's own record the anchor row the host already
// holds, when one exists. It runs on selection, before the fetch lands, so
// the header never waits on the network for a ticket the host already
// knows. When the host holds no row the header's source fetches by id
// instead; the fetch's arrival re-applies and supersedes the push.
func (page *ticketDetail) headerRow() {
	if page.header == nil {
		return
	}
	if page.currentID == "" {
		databinding.SetRecordRow(page.headerScope(), nil)
		return
	}
	// Point the header's scope at the id first: SetID drops a pushed row, so
	// the push goes after it. With a held row the fetch supersedes the push
	// when it lands; without one the fetch is the only source.
	databinding.SetRecordID(page.headerScope(), page.currentID)
	if row := page.rowOf(page.currentID); row != nil {
		databinding.SetRecordRow(page.headerScope(), row)
	}
}

// headerScope is the header container the binding is attached to.
func (page *ticketDetail) headerScope() core.Widget {
	h, _ := core.FindByID(page.host, "ticket-detail-header").(*inputs.Container)
	if h == nil {
		return nil
	}
	return h
}

// headerChanged runs when the header's row comes to rest on a different
// value. The binding publishes it from its write goroutine after a write
// lands, so the work is queued for the UI goroutine (drain), where the held
// row and the labels may be touched: the owner's held row follows the
// change, so the list row and the board's card show it without a reload.
func (page *ticketDetail) headerChanged() {
	page.enqueue(page.applyHeaderChange)
}

func (page *ticketDetail) applyHeaderChange() {
	if page.header == nil || page.currentID == "" {
		return
	}
	row := page.headerRowFor(page.currentID)
	if row == nil {
		return
	}
	page.applyHeaderExtras(row)
	page.headerRowUpdate(row)
}

// headerRowFor is the header record's row when it is the row of id: right
// after a selection change the binding still holds the previous ticket's row
// until the new one lands, and that row must not be shown or copied for id.
func (page *ticketDetail) headerRowFor(id string) map[string]any {
	if page.header == nil || id == "" {
		return nil
	}
	row := page.header.Row()
	if row == nil {
		return nil
	}
	if rid, _ := row["id"].(string); rid != id {
		return nil
	}
	return row
}

// headerRowNow is the row the header shows: its own record's, or until that
// record's fetch lands the row the host already holds for the selection.
func (page *ticketDetail) headerRowNow() map[string]any {
	if page.header == nil || page.currentID == "" {
		return nil
	}
	if row := page.headerRowFor(page.currentID); row != nil {
		return row
	}
	return page.rowOf(page.currentID)
}

// headerOptionLabel is the label the combo shows for value, "" when the
// combo has no such option.
func headerOptionLabel(c *inputs.ComboBox, value string) (string, bool) {
	if c == nil {
		return "", false
	}
	if value == "" {
		return "", true
	}
	labels, values := c.Options(), c.OptionValues()
	for i, v := range values {
		if v == value && i < len(labels) {
			return labels[i], true
		}
	}
	return "", false
}

// syncHeaderNames brings the display names (state.name, assignee.name,
// ownerUser.name) in line with the ids the row now holds. The binding's
// write-back records only the id it wrote, so after a successful change the
// row still carries the old names; the list's cells and the board's card
// render those names, and the State trigger renders state.name.
func (page *ticketDetail) syncHeaderNames(row map[string]any, held map[string]any) {
	set := func(key, name string) {
		row[key] = name
		if held != nil {
			held[key] = name
		}
	}
	for _, f := range []struct{ id, name, widget string }{
		{"assigneeId", "assignee.name", headerAssignee},
		{"ownerUserId", "ownerUser.name", headerOwner},
	} {
		combo, _ := core.FindByID(page.host, f.widget).(*inputs.ComboBox)
		id := databinding.AsString(gqlsource.RecordValue(row, f.id))
		if name, ok := headerOptionLabel(combo, id); ok && name != databinding.AsString(gqlsource.RecordValue(row, f.name)) {
			set(f.name, name)
		}
	}
	stateID := databinding.AsString(gqlsource.RecordValue(row, "stateId"))
	if stateID == "" || page.ticketTransitions == nil {
		return
	}
	info, _, loaded := page.ticketTransitions.Waiting(stateID)
	if !loaded || info.Name == "" {
		return
	}
	if info.Name != databinding.AsString(gqlsource.RecordValue(row, "state.name")) {
		set("state.name", info.Name)
		if st, ok := row["state"].(map[string]any); ok && st != nil {
			st["name"], st["id"] = info.Name, stateID
		}
		if held != nil {
			if st, ok := held["state"].(map[string]any); ok && st != nil {
				st["name"], st["id"] = info.Name, stateID
			}
		}
	}
	if combo, _ := core.FindByID(page.host, headerState).(*inputs.ComboBox); combo != nil && page.headerStateName != info.Name {
		page.headerStateName = info.Name
		combo.RenderValue = gqlsource.ConstLabel(gqlsource.StateLabel(info.Name))
		combo.Repaint()
	}
}

// headerRowUpdate copies the header row's writeable values into the row the
// host already holds for the selected ticket, when it holds one, with the
// display names that go with them.
func (page *ticketDetail) headerRowUpdate(row map[string]any) {
	held := page.rowOf(page.currentID)
	if held == nil {
		return
	}
	for _, f := range []string{"stateId", "assigneeId", "ownerUserId"} {
		if v, ok := row[f]; ok {
			held[f] = v
		}
	}
	page.syncHeaderNames(row, held)
}

// headerWriteError reports a refused header change in the host's alert. The
// binding has already restored the input to the old value.
func (page *ticketDetail) headerWriteError(e databinding.RecordWriteError) {
	if page.reportHeaderError == nil {
		return
	}
	// The binding publishes a refusal from its write goroutine; the alert is
	// the UI goroutine's.
	page.enqueue(func() { page.reportHeaderError(e) })
}
