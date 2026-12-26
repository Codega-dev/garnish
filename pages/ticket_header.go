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
	// The row's names follow its ids after a change; the sync itself
	// converges (it writes only what differs), so re-running it on each
	// apply is a no-op once the names are current.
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
		page.lastStateID = databinding.AsString(gqlsource.RecordValue(row, "stateId"))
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
	// The sync resolves a changed state from page.lastStateID (the
	// previous state), so advance it only after the sync ran.
	page.applyHeaderExtras(row)
	page.headerRowUpdate(row)
	if sid := databinding.AsString(gqlsource.RecordValue(row, "stateId")); sid != "" {
		page.lastStateID = sid
	}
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

// headerOptions converts a combo's current option pairs into the
// gqlsource.Option list OptionLabel reads, so a label lookup goes through
// the same helper the list's own edit path uses.
func headerOptions(c *inputs.ComboBox) []gqlsource.Option {
	if c == nil {
		return nil
	}
	labels, values := c.Options(), c.OptionValues()
	opts := make([]gqlsource.Option, 0, len(values))
	for i, v := range values {
		label := v
		if i < len(labels) {
			label = labels[i]
		}
		opts = append(opts, gqlsource.Option{Value: v, Label: label})
	}
	return opts
}

// stateNameFor resolves a state id's raw name from the transitions cache:
// the new state's name comes from the previous state's transition targets
// (the moves the person picked from), falling back to the state's own
// Waiting entry once it has loaded.
func (page *ticketDetail) stateNameFor(prevID, stateID string) (string, bool) {
	if page.ticketTransitions == nil || stateID == "" {
		return "", false
	}
	if prevID != "" && prevID != stateID {
		for _, tg := range page.ticketTransitions.Targets(prevID) {
			if tg.StateID == stateID && tg.StateName != "" {
				return tg.StateName, true
			}
		}
	}
	if info, _, loaded := page.ticketTransitions.Waiting(stateID); loaded && info.Name != "" {
		return info.Name, true
	}
	return "", false
}

// syncHeaderNames brings the display names (state.name, assignee.name,
// ownerUser.name) in line with the ids the row now holds. The binding's
// write-back records only the id it wrote, so after a successful change
// the row still carries the old names; the list's cells and the board's
// card render those names, and the State trigger renders state.name.
//
// Every write goes through gqlsource.SetRecordValue on the same nested
// paths RecordValue/FormatRecordValue read — never a flat dotted key —
// and each write is guarded by a RecordValue comparison, so the sync
// converges: once the nested values are equal it writes nothing. Labels
// come from the same option lists the list uses: the header combos'
// loaded users options, and the state's name from the transitions cache.
func (page *ticketDetail) syncHeaderNames(row map[string]any, held map[string]any) {
	setName := func(path, name string) {
		// Write to whichever records the caller's row and the host's
		// held row name; the same map reached twice writes once, and
		// the RecordValue guard keeps a repeat call a no-op.
		if databinding.AsString(gqlsource.RecordValue(row, path)) != name {
			gqlsource.SetRecordValue(row, path, name)
		}
		if held != nil && databinding.AsString(gqlsource.RecordValue(held, path)) != name {
			gqlsource.SetRecordValue(held, path, name)
		}
	}
	for _, f := range []struct{ id, path, widget string }{
		{"assigneeId", "assignee.name", headerAssignee},
		{"ownerUserId", "ownerUser.name", headerOwner},
	} {
		id := databinding.AsString(gqlsource.RecordValue(row, f.id))
		if id == "" {
			continue
		}
		combo, _ := core.FindByID(page.host, f.widget).(*inputs.ComboBox)
		name := gqlsource.OptionLabel(headerOptions(combo), id)
		if name == id {
			// The combo has no such option yet (options still warming);
			// leave the row as it is rather than writing the id as a
			// name. The next apply retries.
			continue
		}
		setName(f.path, name)
	}
	stateID := databinding.AsString(gqlsource.RecordValue(row, "stateId"))
	if name, ok := page.stateNameFor(page.lastStateID, stateID); ok {
		setName("state.name", name)
		if combo, _ := core.FindByID(page.host, headerState).(*inputs.ComboBox); combo != nil && page.headerStateName != name {
			page.headerStateName = name
			combo.RenderValue = gqlsource.ConstLabel(gqlsource.StateLabel(name))
			combo.Repaint()
		}
	}
}

// headerRowUpdate copies the header row's writeable values into the row
// the host already holds for the selected ticket, when it holds one, with
// the display names that go with them.
func (page *ticketDetail) headerRowUpdate(row map[string]any) {
	held := page.rowOf(page.currentID)
	if held == nil {
		return
	}
	for _, f := range []string{"stateId", "assigneeId", "ownerUserId"} {
		if v, ok := row[f]; ok {
			gqlsource.SetRecordValue(held, f, v)
		}
	}
	page.syncHeaderNames(row, held)
	page.refreshHeldViews()
}

// refreshHeldViews makes the held list and board re-render from the rows
// the sync just updated: the tickets Tree invalidates the Assignee, Owner
// and State columns so their dropdown cells re-read the nested names,
// and the board re-projects its cards from its held records.
func (page *ticketDetail) refreshHeldViews() {
	if tp, ok := page.host.(*Tickets); ok {
		if tree, _ := core.FindByID(tp, "Tree1").(*inputs.Tree); tree != nil {
			for _, col := range []int{2, 3, 4} {
				tree.InvalidateColumnCells(col)
			}
		}
		return
	}
	if b, ok := page.owner.(*Board); ok && b.adapter != nil {
		b.adapter.Reproject()
	}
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
