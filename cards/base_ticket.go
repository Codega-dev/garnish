package cards

import (
	"encoding/json"
	"sort"
	"strings"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func init() {
	tickets.Register(tickets.Spec{
		Kind: "*",
		View: "",
		New:  func() tickets.View { return NewBaseTicket() },
	})
}

// BaseTicket is the fallback bottom view: the Tickets anchor (title, state,
// people), the ticket body, plus the generic `data` custom-fields summary.
// It serves the bare anchor, every TemplateTickets row, and any typed kind
// with no registered view — so an instance without the mci vocabulary
// still renders.
//
// It is push-only: the host hands it the queue's anchor row and it never
// queries a typed view. Every control is nil-tolerated, so a piece deleted
// or renamed in the designer simply goes unfilled rather than panicking.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear — the host
// clears the hidden view whenever it shows another, so no view keeps a
// stale ticket.
type BaseTicket struct {
	*core.BaseWidget

	title  *inputs.Label
	body   *inputs.Label
	custom *inputs.Label
}

var _ tickets.View = (*BaseTicket)(nil)

// NewBaseTicket constructs a BaseTicket with its push-only record scope
// attached: Apply renders the pushed anchor row into the labels.
//
// The static skeleton (title, body, custom-fields labels) lives in
// base_ticket.glimmer.go; this wires the declared controls.
func NewBaseTicket() *BaseTicket {
	b := &BaseTicket{BaseWidget: core.NewBaseWidget("base-ticket")}
	b.Build()
	b.title, _ = core.FindByID(b, "base-title").(*inputs.Label)
	b.body, _ = core.FindByID(b, "base-body").(*inputs.Label)
	b.custom, _ = core.FindByID(b, "base-custom").(*inputs.Label)

	databinding.AttachRecord(b, databinding.BindRecord(databinding.RecordConfig{
		Apply: func(row map[string]any) { b.applyRow(row) },
	}))
	b.applyRow(nil)
	return b
}

// SetRow renders the queue's anchor row with no query. Nil clears.
func (b *BaseTicket) SetRow(row map[string]any) {
	databinding.SetRecordRow(b, row)
}

// SetRecordID clears on empty; a non-empty id is ignored — the anchor-only
// view never fetches. The host routes typed ids to their own view.
func (b *BaseTicket) SetRecordID(id string) {
	if id == "" {
		databinding.SetRecordRow(b, nil)
	}
}

func (b *BaseTicket) applyRow(row map[string]any) {
	if b.title != nil {
		title := databinding.AsString(gqlsource.RecordValue(row, "title"))
		if strings.TrimSpace(title) == "" {
			if row == nil {
				title = "Activate a ticket in the table to read it here."
			} else {
				title = "Untitled ticket"
			}
		}
		b.title.SetText(title)
	}
	if b.body != nil {
		body := databinding.AsString(gqlsource.RecordValue(row, "description"))
		b.body.SetText(body)
		b.body.Base().SetVisible(strings.TrimSpace(body) != "")
	}
	if b.custom != nil {
		b.custom.SetText(customFieldsSummary(row))
	}
}

// BodyText reports the body the view currently shows, so a test can assert
// a description reached the screen without reaching into the child tree.
func (b *BaseTicket) BodyText() string {
	if b.body == nil {
		return ""
	}
	return b.body.Text
}

// customFieldsSummary renders the ticket's data side-channel as one honest
// line: the sorted key list, so a template's custom fields are visible
// without per-template Go code. Empty data says so rather than blanking.
func customFieldsSummary(row map[string]any) string {
	data := baseTicketData(row)
	if len(data) == 0 {
		return "no custom fields"
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return "custom fields: " + strings.Join(keys, ", ")
}

func baseTicketData(row map[string]any) map[string]any {
	if row == nil {
		return map[string]any{}
	}
	switch v := gqlsource.RecordValue(row, "data").(type) {
	case map[string]any:
		return v
	case string:
		out := map[string]any{}
		if strings.TrimSpace(v) != "" {
			_ = json.Unmarshal([]byte(v), &out)
		}
		return out
	}
	return map[string]any{}
}
