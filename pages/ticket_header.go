package pages

import (
	"context"

	"slices"

	"example.com/garnish/app/appsettings"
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

// wireHeader installs the header's record binding on the detail column's
// header container: a gqlsource record source over tickets, keyed by the
// selected ticket's id, whose Apply renders the title and the three
// labelled inputs and whose Write/Access/Fields are the record binding's
// own write-back and access. It runs once, from wireDetail, after the
// column's Build has declared the header. The caller owns the alert: a
// refused change is reported through headerWriteError, which the Tickets
// page and the Board's ticket dialog both supply.
func (page *ticketDetail) wireHeader() {
	if page.header != nil {
		return
	}
	header, _ := core.FindByID(page.host, "ticket-detail-header").(*inputs.Container)
	if header == nil {
		return
	}
	title, _ := core.FindByID(header, headerTitle).(*inputs.Label)
	state, _ := core.FindByID(header, headerState).(*inputs.ComboBox)
	assignee, _ := core.FindByID(header, headerAssignee).(*inputs.ComboBox)
	owner, _ := core.FindByID(header, headerOwner).(*inputs.ComboBox)
	description, _ := core.FindByID(header, headerDescription).(*inputs.Label)
	waiting, _ := core.FindByID(header, headerWaiting).(*inputs.Label)

	cfg := appsettings.Load()
	src := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: cfg.ServerURL, APIKey: cfg.DataToken(), Query: "tickets",
		Fields: []string{
			"title", "stateId", "state.name", "state.description",
			"assigneeId", "assignee.name", "assignee.email",
			"ownerUserId", "ownerUser.name", "ownerUser.email",
		},
	})
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	header.OnUpdate = src.Poll
	page.headerSrc = src
	if page.ticketTransitions != nil {
		src.WatchTransitions(page.ticketTransitions)
	}
	src.LoadOptions(gqlsource.ValueQuery{Table: "users", LabelField: "name", Fallback: "email"}, func(o []gqlsource.Option) {
		assignee.SetOptionPairs(gqlsource.ComboOptions(o))
	})
	src.LoadOptions(gqlsource.ValueQuery{Table: "users", LabelField: "name", Fallback: "email"}, func(o []gqlsource.Option) {
		owner.SetOptionPairs(gqlsource.ComboOptions(o))
	})

	b := databinding.AttachRecord(header, databinding.BindRecord(databinding.RecordConfig{
		Source: src,
		Key:    func() string { return page.currentID },
		SubscribeKey: func(notify func()) func() {
			return page.selectedPub.Subscribe(func(string) { notify() })
		},
		Apply: func(row map[string]any) {
			page.applyHeaderRow(row, title, state, assignee, owner, description, waiting)
		},
		Write: func(ctx context.Context, id string, fields map[string]any) error {
			return src.Update(ctx, id, fields)
		},
		Fields: []databinding.RecordFieldWrite{
			{
				WriteField:  "stateId",
				Transitions: true,
				Read:        func() any { return state.Value() },
				Subscribe: func(notify func()) func() {
					return state.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
				},
			},
			{
				WriteField: "assigneeId",
				Read:       func() any { return assignee.Value() },
				Subscribe: func(notify func()) func() {
					return assignee.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
				},
			},
			{
				WriteField: "ownerUserId",
				Read:       func() any { return owner.Value() },
				Subscribe: func(notify func()) func() {
					return owner.SubscribeChanged(func(inputs.ComboChangeEvent) { notify() })
				},
			},
		},
		Access: func(row map[string]any) {
			state.SetAccess(databinding.RecordFieldAccess(row, "stateId", true))
			assignee.SetAccess(databinding.RecordFieldAccess(row, "assigneeId", false))
			owner.SetAccess(databinding.RecordFieldAccess(row, "ownerUserId", false))
		},
	}))
	page.header = b
	databinding.SubscribeRecordWriteFailed(header, func(e databinding.RecordWriteError) {
		page.headerWriteError(e)
	})
	databinding.SubscribeRecordChanged(header, func() {
		page.headerChanged()
	})
}

// applyHeaderRow renders one fetched or pushed row into the header: the
// title, the state picker (current state as its trigger, the allowed moves
// as its options), the assignee and owner pickers, the state's description
// and the waiting line. A nil row blanks every field.
func (page *ticketDetail) applyHeaderRow(row map[string]any, title *inputs.Label, state, assignee, owner *inputs.ComboBox, description, waiting *inputs.Label) {
	if title != nil {
		title.SetText(databinding.AsString(gqlsource.RecordValue(row, "title")))
	}
	if state != nil {
		cur := databinding.AsString(gqlsource.RecordValue(row, "stateId"))
		if page.ticketTransitions != nil {
			state.SetOptionPairs(gqlsource.ComboOptions(gqlsource.AllowedMoves(row, page.ticketTransitions.For(cur))))
		} else {
			state.SetOptionPairs(nil)
		}
		state.RenderValue = gqlsource.ConstLabel(gqlsource.StateLabel(gqlsource.FormatRecordValue(row, "state.name")))
		state.SetValue(cur)
	}
	if assignee != nil {
		assignee.SetValue(databinding.AsString(gqlsource.RecordValue(row, "assigneeId")))
	}
	if owner != nil {
		owner.SetValue(databinding.AsString(gqlsource.RecordValue(row, "ownerUserId")))
	}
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
	if row := page.rowOf(page.currentID); row != nil {
		databinding.SetRecordRow(page.headerScope(), row)
		return
	}
	// No held row: point the header's source at the id so the fetch
	// lands on its own record.
	if page.headerSrc != nil {
		page.headerSrc.SetID(page.currentID)
	}
}

// headerScope is the header container the binding is attached to.
func (page *ticketDetail) headerScope() core.Widget {
	h, _ := core.FindByID(page.host, "ticket-detail-header").(*inputs.Container)
	return h
}

// headerChanged runs when the header's row comes to rest on a different
// value: the owner's held row follows the change, so the list row and the
// board's card show it without a reload.
func (page *ticketDetail) headerChanged() {
	if page.header == nil || page.currentID == "" {
		return
	}
	row := page.header.Row()
	if row == nil {
		return
	}
	page.headerRowUpdate(row)
}

// headerRowUpdate copies the header row's writeable values into the row the
// host already holds for the selected ticket, when it holds one.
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
	if name := databinding.AsString(gqlsource.RecordValue(row, "state.name")); name != "" {
		held["state.name"] = name
		if st, ok := held["state"].(map[string]any); ok && st != nil {
			st["name"] = name
			if id := databinding.AsString(gqlsource.RecordValue(row, "stateId")); id != "" {
				st["id"] = id
			}
		}
	}
	if name := databinding.AsString(gqlsource.RecordValue(row, "assignee.name")); name != "" {
		held["assignee.name"] = name
	}
	if name := databinding.AsString(gqlsource.RecordValue(row, "ownerUser.name")); name != "" {
		held["ownerUser.name"] = name
	}
}

// headerWriteError reports a refused header change in the host's alert. The
// binding has already restored the input to the old value.
func (page *ticketDetail) headerWriteError(e databinding.RecordWriteError) {
	if page.reportHeaderError != nil {
		page.reportHeaderError(e)
	}
}
