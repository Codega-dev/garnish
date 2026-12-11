package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func init() {
	tickets.Register(tickets.Spec{
		Kind: "templatetickets",
		View: "templatetickets",
		New:  func() tickets.View { return NewTemplateTicketPanel() },
	})
}

// TemplateTicketPanel renders a runtime-templated ticket (Feature — the
// genuine runtime-defined example that stays a template after Task, Dev and
// Chat moved to their typed kinds): the template name, title, description,
// and data fields as key: value lines. Before it existed these rows fell back to
// BaseTicket, which shows only title plus a key list — a filed SFT ticket
// read as a bare "Ticket" with "no custom fields" even though its
// description and data were stored server-side.
//
// It is push-only for rows and fetch-on-id for typed selections: SetRow
// renders a pushed anchor row with no query, SetRecordID fetches the full
// row (description, data, template name). Either tolerates absence by
// clearing or by honest placeholders, never blanking.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear — the host
// clears the hidden view whenever it shows another, so no view keeps a
// stale ticket.
type TemplateTicketPanel struct {
	*core.BaseWidget

	title    *inputs.Label
	template *inputs.Label
	body     *inputs.Label
	fields   *inputs.Label
}

var _ tickets.View = (*TemplateTicketPanel)(nil)

// NewTemplateTicketPanel constructs an empty view.
//
// The static skeleton (title, template, body, fields labels) lives in
// template_ticket_panel.glimmer.go; this wires the declared controls.
func NewTemplateTicketPanel() *TemplateTicketPanel {
	p := &TemplateTicketPanel{BaseWidget: core.NewBaseWidget("template-ticket")}
	p.Build()
	p.title, _ = core.FindByID(p, "template-title").(*inputs.Label)
	p.template, _ = core.FindByID(p, "template-kind").(*inputs.Label)
	p.body, _ = core.FindByID(p, "template-body").(*inputs.Label)
	p.fields, _ = core.FindByID(p, "template-fields").(*inputs.Label)

	p.clear()
	return p
}

// SetRow renders a pushed anchor row with no query. Nil clears. Columns
// beyond the anchor (description, data) render when the row carries them.
func (p *TemplateTicketPanel) SetRow(row map[string]any) {
	if row == nil {
		p.clear()
		return
	}
	p.render(
		scalarOf(row, "title"),
		scalarOf(row, "templateName"),
		scalarOf(row, "description"),
		dataOf(row),
	)
}

// SetRecordID fetches the full row for a typed selection (the host calls
// this because View is set); "" clears. The fetch runs off-thread; a
// selection that moved on discards the late result.
func (p *TemplateTicketPanel) SetRecordID(id string) {
	if id == "" {
		p.clear()
		return
	}
	go func() {
		client := gql.ClientFromAppSettings()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		row, ok, err := fetchTemplateTicket(ctx, client, id)
		if err != nil {
			p.fail(fmt.Sprintf("reading ticket: %v", err))
			return
		}
		if !ok {
			p.fail("ticket resolves null — falling back to the pushed row")
			return
		}
		p.render(row.Title, row.Template, row.Body, row.Data)
		p.Repaint()
	}()
}

// templateTicketRow is the fetched full row: anchor title plus the
// template extension (display name, description, data map).
type templateTicketRow struct {
	Title    string
	Template string
	Body     string
	Data     map[string]any
}

// fetchTemplateTicket loads one template ticket with everything the view
// renders. ok=false when the id is not a template ticket.
func fetchTemplateTicket(ctx context.Context, client *gql.Client, id string) (templateTicketRow, bool, error) {
	var resp struct {
		Ticket *struct {
			ID          string         `json:"id"`
			Title       string         `json:"title"`
			Description string         `json:"description"`
			Data        map[string]any `json:"data"`
			TemplateID  string         `json:"templateId"`
		} `json:"templateTicketsByID"`
	}
	const q = `query($id: ID!) { templateTicketsByID(id: $id) { id title description data templateId } }`
	raw, err := client.Execute(ctx, q, map[string]any{"id": id})
	if err != nil {
		return templateTicketRow{}, false, err
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return templateTicketRow{}, false, err
	}
	if resp.Ticket == nil {
		return templateTicketRow{}, false, nil
	}
	name := ""
	if resp.Ticket.TemplateID != "" {
		name, _ = fetchTemplateName(ctx, client, resp.Ticket.TemplateID)
	}
	data := resp.Ticket.Data
	if data == nil {
		data = map[string]any{}
	}
	return templateTicketRow{
		Title:    resp.Ticket.Title,
		Template: name,
		Body:     resp.Ticket.Description,
		Data:     data,
	}, true, nil
}

// fetchTemplateName resolves a template ID to its display name. Empty
// (never an error) means the label falls back to the id tag.
func fetchTemplateName(ctx context.Context, client *gql.Client, id string) (string, error) {
	var resp struct {
		Template *struct {
			Name string `json:"name"`
		} `json:"ticketTemplatesByID"`
	}
	const q = `query($id: ID!) { ticketTemplatesByID(id: $id) { id name } }`
	raw, err := client.Execute(ctx, q, map[string]any{"id": id})
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	if resp.Template == nil {
		return "", nil
	}
	return resp.Template.Name, nil
}

// render paints one ticket: title, template name, description, and data
// fields as key: value lines. Empty description/data read as nothing —
func (p *TemplateTicketPanel) render(title, template, body string, fields map[string]any) {
	if p.title != nil {
		p.title.SetText(title)
	}
	if p.template != nil {
		p.template.SetText(template)
		p.template.Base().SetVisible(strings.TrimSpace(template) != "")
	}
	if p.body != nil {
		p.body.SetText(body)
		p.body.Base().SetVisible(strings.TrimSpace(body) != "")
	}
	if p.fields != nil {
		p.fields.SetText(dataFieldsSummary(fields))
		p.fields.Base().SetVisible(len(fields) != 0)
	}
	p.Repaint()
}

// clear empties every face, so a hidden view never keeps a stale ticket
// (the View invariant the host relies on).
func (p *TemplateTicketPanel) clear() {
	p.render("", "", "", nil)
}

// fail surfaces a fetch error without touching the faces underneath.
func (p *TemplateTicketPanel) fail(msg string) {
	p.render("Ticket unavailable", "", msg, nil)
	p.Repaint()
}

// scalarOf reads a display scalar off a pushed row.
func scalarOf(row map[string]any, key string) string {
	return databinding.AsString(gqlsource.RecordValue(row, key))
}

// dataOf extracts the data side-channel map off a pushed row (map or JSON
// string form), like BaseTicket.
func dataOf(row map[string]any) map[string]any {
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

// dataFieldsSummary renders the data map as sorted key: value lines, so a
// template's fields read without per-template Go code. Empty data says so
// rather than blanking.
func dataFieldsSummary(data map[string]any) string {
	if len(data) == 0 {
		return "no custom fields"
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s: %s", k, gqlsource.FormatRecordValue(map[string]any{"v": data[k]}, "v"))
	}
	return b.String()
}
