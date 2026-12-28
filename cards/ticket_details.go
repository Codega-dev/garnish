package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/schemaadmin"
	"example.com/garnish/app/tickets"
	"example.com/omni/gen/parser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/timefmt"
)

func init() {
	tickets.Register(tickets.Spec{
		Kind: "*",
		View: "",
		New:  func() tickets.View { return NewTicketDetails() },
	})
}

// TicketDetails is the default bottom view for every ticket kind: the
// Tickets anchor (title, people, parent, times) rendered at once from the
// pushed queue row, then the kind's own row fetched in the background and
// laid out schema-first — the kind type's GraphQL fields in declaration
// order, humanized, with long text lifted into titled sections, the
// description rendered as read-only markdown, and the empty fields folded
// into one disclosure line. Template tickets additionally show their
// template's name beside the title and render their `data` keys named and
// ordered by the template's field definitions.
//
// No per-kind Go code: every kind with no compiled or served view lands
// here, and the layout follows whatever the server's schema says the kind
// has.
//
// **invariant:** SetRow(nil) and SetRecordID("") both clear — the host
// clears the hidden view whenever it shows another, so no view keeps a
// stale ticket.
// **invariant:** a background result lands only if its generation is still
// the selection's; a selection that moved on discards the late result.
type TicketDetails struct {
	*core.BaseWidget

	title           *inputs.Label
	template        *inputs.Label
	meta            *inputs.Container
	fields          *inputs.Container
	status          *inputs.Container
	long            *inputs.Container
	description     *editors.Editor
	descriptionHead *inputs.Label
	empty           *inputs.Accordion
	emptyList       *inputs.Label
	loading         *inputs.Skeleton
	errBox          *inputs.Container
	errText         *inputs.Label

	metaSrc  *inputs.SliceSource[detailRow]
	fieldSrc *inputs.SliceSource[detailRow]
	longSrc  *inputs.SliceSource[detailSection]

	// Client resolves the GraphQL client; nil means the app settings.
	// Tests inject a fake server's client so rendering stays offline.
	Client func() *gql.Client

	mu    sync.Mutex
	gen   int
	q     uiQueue
	fetch string // id of the row the last fetch was started for

	// retryID and retryKind name the last started fetch, so the error
	// line's Retry button can run it again. UI thread only.
	retryID   string
	retryKind string

	// Rendered state, UI thread only. Tests read it to assert the field
	// rules without reaching into the widget tree.
	shownMeta    []detailRow
	shownFields  []detailRow
	longSections []detailSection
	emptyLabels  []string
	templateName string
	loaded       bool // the last background fetch landed on this view

	// fullRow is the last fetched kind row and fullForID its ticket, kept
	// so a re-pushed anchor row does not wipe the fetched detail.
	fullRow   map[string]any
	fullForID string

	// headShown is false when the host shows the title and people above
	// this view: the card hides its own title row and leaves Assignee and
	// Owner out of its meta rows. Defaults true (a card placed on its own).
	headShown bool
	// headRow is the last row rendered, so applyHeadShown can re-render
	// the meta when the head setting flips.
	headRow map[string]any
}

var _ tickets.View = (*TicketDetails)(nil)

// detailRow is one label/value line as the field grids show it.
type detailRow struct{ Label, Value string }

// detailSection is one long text value shown below the field grid.
type detailSection struct{ Label, Text string }

// templateField is one TicketTemplateFields row: the data key's name and
// the order the template declares for it.
type templateField struct {
	Name  string
	Order int
}

// NewTicketDetails constructs the default ticket view.
//
// The static skeleton (title, template, grids, long-text host, description,
// empty-fields fold) lives in ticket_details.glimmer.go; this wires the
// declared controls.
// SetHeadShown hides (false) or shows (true) the card's own head: its title
// row, and the Assignee, Owner, Created and Updated rows of its meta. A host
// that shows the ticket's title, people and history around the view (the detail column's header)
// calls it with false; a view placed on its own keeps both. Call it after
// construction; the next render applies it.
func (d *TicketDetails) SetHeadShown(shown bool) {
	d.headShown = shown
	d.applyHeadShown()
}

// applyHeadShown hides or shows the title row and, for the people rows,
// re-renders the meta from the last row. A card that never had SetHeadShown
// called keeps its head.
func (d *TicketDetails) applyHeadShown() {
	if d.title == nil {
		return
	}
	d.title.Base().SetVisible(d.headShown)
	// The head container also holds the template's name; it is the title row
	// the host's header replaces, so it goes with the title.
	if head := core.FindByID(d, "td-head"); head != nil {
		head.Base().SetVisible(d.headShown)
	}
	if d.headRow != nil {
		d.renderMeta(d.headRow)
	}
}

func NewTicketDetails() *TicketDetails {
	d := &TicketDetails{BaseWidget: core.NewBaseWidget("ticket-details"), headShown: true}
	d.Build()
	d.title, _ = core.FindByID(d, "td-title").(*inputs.Label)
	d.template, _ = core.FindByID(d, "td-template").(*inputs.Label)
	d.meta, _ = core.FindByID(d, "td-meta").(*inputs.Container)
	d.fields, _ = core.FindByID(d, "td-fields").(*inputs.Container)
	d.status, _ = core.FindByID(d, "td-status").(*inputs.Container)
	d.long, _ = core.FindByID(d, "td-long").(*inputs.Container)
	d.description, _ = core.FindByID(d, "td-description").(*editors.Editor)
	d.descriptionHead, _ = core.FindByID(d, "td-description-heading").(*inputs.Label)
	d.empty, _ = core.FindByID(d, "td-empty").(*inputs.Accordion)
	d.emptyList, _ = core.FindByID(d, "td-empty-list").(*inputs.Label)
	d.loading, _ = core.FindByID(d, "td-loading").(*inputs.Skeleton)
	d.errBox, _ = core.FindByID(d, "td-error").(*inputs.Container)
	d.errText, _ = core.FindByID(d, "td-error-text").(*inputs.Label)

	// meta source is wired in bindData, beside the field source.
	if d.description != nil {
		// conformance:ignore wire-config -- Flavor is not a catalog field and ticket_details.glimmer.go has no round-trip drop budget
		d.description.SetFlavor(editors.MarkdownFlavor{})
	}

	d.OnUpdate = d.q.drain
	databinding.AttachRecord(d, databinding.BindRecord(databinding.RecordConfig{
		Apply: func(row map[string]any) { d.applyRow(row) },
	}))
	d.applyRow(nil)
	return d
}

// SetRow renders the queue's anchor row at once, then fetches the kind's
// full row in the background. Nil clears.
func (d *TicketDetails) SetRow(row map[string]any) {
	if row == nil {
		d.clear()
		return
	}
	id := detailString(row, "id")
	d.mu.Lock()
	changed := id != "" && id != d.fetch
	gen := d.gen
	if changed {
		d.fetch = id
		d.gen++
		gen = d.gen
	}
	d.mu.Unlock()
	if changed {
		d.clearFetched()
	}
	databinding.SetRecordRow(d, row)
	if changed {
		kind := tickets.NormalizeKind(row)
		d.retryID, d.retryKind = id, kind
		d.setLoading(true)
		d.setError("")
		go d.fetchTicket(gen, id, kind)
	}
}

// SetRecordID clears on empty; a non-empty id fetches the ticket's kind
// first, then the kind's full row, and renders it the same way a pushed row
// is rendered.
func (d *TicketDetails) SetRecordID(id string) {
	if id == "" {
		d.clear()
		return
	}
	d.mu.Lock()
	d.fetch = id
	d.gen++
	gen := d.gen
	d.mu.Unlock()
	d.clearFetched()
	databinding.SetRecordRow(d, nil)
	d.retryID, d.retryKind = id, ""
	d.setLoading(true)
	d.setError("")
	go d.fetchTicket(gen, id, "")
}

// clear empties every face and discards any fetch still in flight, so a
// hidden view never keeps a stale ticket.
func (d *TicketDetails) clear() {
	d.mu.Lock()
	d.gen++
	d.fetch = ""
	d.retryID, d.retryKind = "", ""
	d.mu.Unlock()
	databinding.SetRecordRow(d, nil)
	d.setLoading(false)
	d.setError("")
}

// isCurrent reports whether gen is still the selection's generation.
func (d *TicketDetails) isCurrent(gen int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return gen == d.gen
}

func (d *TicketDetails) client() *gql.Client {
	if d.Client != nil {
		return d.Client()
	}
	return gql.ClientFromAppSettings()
}

// fetchTicket loads one ticket's kind (when unknown), its type's fields, its
// full row, and (for template tickets) the template's name and fields, then
// posts the result to the UI thread. A stale generation drops it. Any step
// that fails keeps the pushed row and reports one line saying the rest of
// the ticket could not be loaded, with the reason.
func (d *TicketDetails) fetchTicket(gen int, id, kind string) {
	client := d.client()
	if client == nil {
		d.postFetchFailure(gen, fmt.Errorf("no server configured"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if kind == "" {
		k, err := fetchTicketKindGQL(ctx, client, id)
		if err != nil {
			d.postFetchFailure(gen, err)
			return
		}
		kind = k
	}
	root, err := detailRootFor(ctx, client, kind)
	if err != nil {
		d.postFetchFailure(gen, err)
		return
	}
	fields, err := detailFieldsFor(ctx, client, root.Type)
	if err != nil {
		d.postFetchFailure(gen, err)
		return
	}
	fields = detailReorderBySchema(fields, detailSchemaOrder(ctx, client)[strings.ToLower(strings.TrimSpace(kind))])
	rels := detailRelationLabels(ctx, client, fields)
	row, err := fetchDetailRow(ctx, client, root, fields, rels, id)
	if err != nil {
		d.postFetchFailure(gen, err)
		return
	}
	tmplName := ""
	var tmplFields []templateField
	if kind == "templatetickets" {
		tmplName, tmplFields, err = fetchTemplateDetail(ctx, client, row)
		if err != nil {
			d.postFetchFailure(gen, err)
			return
		}
	}
	d.q.post(func() {
		if !d.isCurrent(gen) {
			return
		}
		d.setLoading(false)
		d.setError("")
		d.fullRow, d.fullForID = row, id
		d.loaded = true
		databinding.SetRecordRow(d, row)
		if tmplName != "" {
			d.templateName = tmplName
			d.renderTemplate()
		}
		d.renderFields(kind, row, fields, rels, tmplFields)
		d.Repaint()
	})
}

// postFetchFailure reports on the UI thread that the background fetch could
// not complete: the pushed row stays, and one line says the rest of the
// ticket could not be loaded, with the reason.
func (d *TicketDetails) postFetchFailure(gen int, err error) {
	reason := err.Error()
	d.q.post(func() {
		if !d.isCurrent(gen) {
			return
		}
		d.setLoading(false)
		d.setError("The rest of the ticket could not be loaded: " + reason)
	})
}

// retryFetch runs the last started fetch again: the Retry button beside the
// error line.
func (d *TicketDetails) retryFetch() {
	d.mu.Lock()
	gen := d.gen
	id, kind := d.retryID, d.retryKind
	d.mu.Unlock()
	if id == "" {
		return
	}
	d.setError("")
	d.setLoading(true)
	go d.fetchTicket(gen, id, kind)
}

// setLoading shows the loading indicator while a background fetch runs.
func (d *TicketDetails) setLoading(on bool) {
	if d.loading != nil {
		d.loading.Base().SetVisible(on)
	}
	d.syncStatus()
}

// setError shows the error line, or hides it on an empty message.
func (d *TicketDetails) setError(msg string) {
	if d.errBox == nil {
		return
	}
	if strings.TrimSpace(msg) == "" {
		d.errBox.Base().SetVisible(false)
	} else {
		if d.errText != nil {
			d.errText.SetText(msg)
		}
		d.errBox.Base().SetVisible(true)
	}
	d.syncStatus()
}

// syncStatus hides the status host when neither its indicator nor its error
// line shows, so an idle view takes no space for it.
func (d *TicketDetails) syncStatus() {
	if d.status == nil {
		return
	}
	show := (d.loading != nil && d.loading.Base().IsVisible()) ||
		(d.errBox != nil && d.errBox.Base().IsVisible())
	d.status.Base().SetVisible(show)
}

// applyRow renders what a row already carries: the title, template name,
// anchor people and times, and the description. Nil clears to the
// placeholder and empties the fetched parts.
func (d *TicketDetails) applyRow(row map[string]any) {
	if row == nil {
		d.headRow = nil
		d.fullRow, d.fullForID = nil, ""
		d.templateName = ""
		d.renderHeader(nil)
		d.renderTemplate()
		d.renderMeta(nil)
		d.renderDescription(nil)
		d.renderFields("", nil, nil, nil, nil)
		return
	}
	merged := d.mergedRow(row)
	d.headRow = merged
	d.renderHeader(merged)
	if name := detailString(merged, "templateName"); name != "" {
		d.templateName = name
	}
	d.renderTemplate()
	d.renderMeta(merged)
	d.renderDescription(merged)
}

// mergedRow is the pushed row over the last fetched full row for the same
// ticket, so a re-push of the anchor keeps the fetched columns.
func (d *TicketDetails) mergedRow(row map[string]any) map[string]any {
	id := detailString(row, "id")
	if d.fullRow == nil || id == "" || d.fullForID != id {
		return row
	}
	out := make(map[string]any, len(d.fullRow)+len(row))
	for k, v := range d.fullRow {
		out[k] = v
	}
	for k, v := range row {
		out[k] = v
	}
	return out
}

// clearFetched empties the fetched parts (grids, sections, empty fold,
// template name) when the selection moves on; the header renders from the
// new row right after.
func (d *TicketDetails) clearFetched() {
	d.fullRow, d.fullForID = nil, ""
	d.templateName = ""
	d.loaded = false
	d.renderTemplate()
	d.renderFields("", nil, nil, nil, nil)
}

// renderHeader writes the ticket title, or the placeholder when nothing is
// selected.
func (d *TicketDetails) renderHeader(row map[string]any) {
	if d.title == nil {
		return
	}
	title := detailString(row, "title")
	if strings.TrimSpace(title) == "" {
		if row == nil {
			title = "Activate a ticket in the table to read it here."
		} else {
			title = "Untitled ticket"
		}
	}
	d.title.SetText(title)
	if !d.headShown {
		d.title.Base().SetVisible(false)
	}
}

func (d *TicketDetails) renderTemplate() {
	if d.template == nil {
		return
	}
	d.template.SetText(d.templateName)
	d.template.Base().SetVisible(strings.TrimSpace(d.templateName) != "")
}

// renderMeta fills the header grid: the people, parent and times the anchor
// row carries. Before the full row has loaded, Assignee and Owner show only
// when the pushed row carries a person for the seat — a key the row does not
// carry must not claim Unassigned. Once it has loaded, an empty seat reads
// Unassigned. An empty grid takes no space.
func (d *TicketDetails) renderMeta(row map[string]any) {
	var rows []detailRow
	if row != nil && d.headShown {
		if d.loaded || detailHasPerson(row, "assignee") {
			rows = append(rows, detailRow{Label: "Assignee", Value: detailPeople(row, "assignee")})
		}
		if d.loaded || detailHasPerson(row, "ownerUser") {
			rows = append(rows, detailRow{Label: "Owner", Value: detailPeople(row, "ownerUser")})
		}
	}
	add := func(label, value string) {
		if row == nil || strings.TrimSpace(value) == "" {
			return
		}
		rows = append(rows, detailRow{Label: label, Value: value})
	}
	add("Parent", detailString(row, "parent.title"))
	// Under a host's header the times are in the ticket's history instead.
	if d.headShown {
		add("Created", detailValueText(gqlValue(row, "createdAt")))
		add("Updated", detailValueText(gqlValue(row, "updatedAt")))
	}
	d.shownMeta = rows
	if d.meta != nil {
		d.meta.Base().SetVisible(len(rows) > 0)
	}
	if d.metaSrc != nil {
		d.metaSrc.Items = append([]detailRow(nil), rows...)
		d.metaSrc.Reload()
	}
}

// detailPeople names a ticket person: the display name, the login email when
// the name is empty, Unassigned when there is no person at all.
func detailPeople(row map[string]any, path string) string {
	if name := detailString(row, path+".name"); strings.TrimSpace(name) != "" {
		return name
	}
	if email := detailString(row, path+".email"); strings.TrimSpace(email) != "" {
		return email
	}
	return "Unassigned"
}

// detailHasPerson reports whether a row carries a person for a seat: a
// display name or a login email. Until the full row has loaded, an absent
// seat stays hidden instead of claiming Unassigned.
func detailHasPerson(row map[string]any, path string) bool {
	return strings.TrimSpace(detailString(row, path+".name")) != "" ||
		strings.TrimSpace(detailString(row, path+".email")) != ""
}

// renderDescription shows the description as read-only markdown after the
// field grid, hidden when empty.
func (d *TicketDetails) renderDescription(row map[string]any) {
	if d.description == nil {
		return
	}
	text := detailString(row, "description")
	if strings.TrimSpace(text) == "" {
		d.description.SetSource("")
		d.description.Base().SetVisible(false)
		if d.descriptionHead != nil {
			d.descriptionHead.Base().SetVisible(false)
		}
		return
	}
	d.description.SetSource(text)
	d.description.Base().SetVisible(true)
	if d.descriptionHead != nil {
		d.descriptionHead.Base().SetVisible(true)
	}
}

// renderFields lays out the kind's own fields from introspection: the type's
// declaration order, anchor and hidden fields dropped, long text lifted into
// sections, empties folded, and template data keys last. rels maps each
// relation field to its display property, resolved by the background fetch
// (detailRelationLabels): rendering never touches the network.
func (d *TicketDetails) renderFields(kind string, row map[string]any, fields []detailFieldInfo, rels map[string]string, tmplFields []templateField) {
	var shown []detailRow
	var sections []detailSection
	var empty []string

	add := func(label string, value any) {
		text := detailValueText(value)
		if strings.TrimSpace(text) == "" {
			empty = append(empty, label)
			return
		}
		if detailIsLongText(value, text) {
			sections = append(sections, detailSection{Label: label, Text: text})
			return
		}
		shown = append(shown, detailRow{Label: label, Value: text})
	}

	for _, f := range fields {
		if detailHiddenField(f) || detailNumberInTitle(f.Name, gqlValue(row, f.Name), detailString(row, "title")) {
			continue
		}
		label := detailLabel(f.Name)
		if detailIsForeignKey(f) {
			base := strings.TrimSuffix(f.Name, "Id")
			prop := ""
			if rel, found := detailFieldNamed(fields, base); found {
				base = rel.Name
				prop = rels[rel.Name]
			}
			if prop == "" {
				continue
			}
			add(detailLabel(base), gqlValue(row, base+"."+prop))
			continue
		}
		add(label, gqlValue(row, f.Name))
	}

	if kind == "templatetickets" {
		data := detailDataMap(gqlValue(row, "data"))
		used := map[string]bool{}
		for _, tf := range sortedTemplateFields(tmplFields) {
			v, ok := data[tf.Name]
			if !ok {
				continue
			}
			used[tf.Name] = true
			add(detailLabel(tf.Name), v)
		}
		keys := make([]string, 0, len(data))
		for k := range data {
			if !used[k] {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(detailLabel(k), data[k])
		}
	}

	d.shownFields = shown
	d.longSections = sections
	d.emptyLabels = empty
	d.renderFieldCells(shown)
	d.renderLongSections(sections)
	d.renderEmptyFold(empty)
}

// renderFieldCells stamps the field grid through its slice source: one cell
// per short field, the label beside its value. The auto-fit grid flows the
// cells into as many columns as the width allows, down to one; with no
// fields the section takes no space.
func (d *TicketDetails) renderFieldCells(rows []detailRow) {
	if d.fieldSrc == nil {
		return
	}
	d.fieldSrc.Items = append([]detailRow(nil), rows...)
	d.fieldSrc.Reload()
}

// renderLongSections stamps one section per long text value below the grid;
// with no sections the host takes no space.
func (d *TicketDetails) renderLongSections(sections []detailSection) {
	if d.long != nil {
		d.long.Base().SetVisible(len(sections) > 0)
	}
	if d.longSrc == nil {
		return
	}
	d.longSrc.Items = append([]detailSection(nil), sections...)
	d.longSrc.Reload()
}

// renderEmptyFold shows the one-line empty count, listing the labels when
// opened.
func (d *TicketDetails) renderEmptyFold(labels []string) {
	if d.empty == nil {
		return
	}
	if len(labels) == 0 {
		d.empty.Base().SetVisible(false)
		return
	}
	word := "fields"
	if len(labels) == 1 {
		word = "field"
	}
	d.empty.SetTitle(fmt.Sprintf("%d empty %s", len(labels), word))
	if d.emptyList != nil {
		d.emptyList.SetText(strings.Join(labels, "\n"))
	}
	d.empty.Base().SetVisible(true)
}

// detailRowText reads a string key off a stamped row's record.
func detailRowText(record map[string]any, key string) string {
	return databinding.AsString(record[key])
}

// gqlValue reads a dotted path off a row, nil-safe.
func gqlValue(row map[string]any, path string) any {
	if row == nil {
		return nil
	}
	head, rest, nested := strings.Cut(path, ".")
	if !nested {
		return row[head]
	}
	sub, ok := row[head].(map[string]any)
	if !ok {
		return nil
	}
	return gqlValue(sub, rest)
}

// detailString reads a display scalar off a row.
func detailString(row map[string]any, path string) string {
	return databinding.AsString(gqlValue(row, path))
}

// detailValueText renders one field value for display: bools say Yes/No,
// times format as the queue's Created At column does, enums and everything
// else read as stored, and JSON structures render nothing (they are hidden
// before they get here).
func detailValueText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "Yes"
		}
		return "No"
	case string:
		if strings.TrimSpace(x) == "" {
			return ""
		}
		if t, ok := timefmt.Detect(x); ok {
			return timefmt.Auto(t, time.Now())
		}
		return x
	case time.Time:
		return timefmt.Auto(timefmt.Value{T: x}, time.Now())
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int:
		return strconv.Itoa(x)
	case json.Number:
		return x.String()
	case map[string]any, []any:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

// detailIsLongText reports a text value that belongs in a titled section
// rather than a grid cell: multi-line, or longer than 80 characters.
func detailIsLongText(v any, text string) bool {
	if _, ok := v.(string); !ok {
		return false
	}
	return strings.Contains(text, "\n") || utf8.RuneCountInString(text) > 80
}

// detailDataMap reads a `data` side-channel (map or JSON string form).
func detailDataMap(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case string:
		out := map[string]any{}
		if strings.TrimSpace(x) != "" {
			_ = json.Unmarshal([]byte(x), &out)
		}
		return out
	}
	return map[string]any{}
}

// sortedTemplateFields orders template field definitions by displayOrder,
// ties by name, so data keys read in the template's declared order.
func sortedTemplateFields(fields []templateField) []templateField {
	out := append([]templateField(nil), fields...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// detailLabel humanizes a camelCase field name: "execTier" -> "Exec tier",
// "createdAt" -> "Created at".
func detailLabel(name string) string {
	words := detailWords(name)
	if len(words) == 0 {
		return name
	}
	for i, w := range words {
		if i == 0 {
			words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
			continue
		}
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, " ")
}

// detailWords splits a camelCase or snake_case name into words, keeping
// acronym runs together ("HTTPStatus" -> "HTTP", "Status").
func detailWords(s string) []string {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			cur.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			prevLower := i > 0 && (runes[i-1] >= 'a' && runes[i-1] <= 'z' || runes[i-1] >= '0' && runes[i-1] <= '9')
			nextLower := i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z'
			if prevLower || (nextLower && cur.Len() > 0) {
				flush()
			}
			cur.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return words
}

// --- schema introspection and the background read ---

// detailFieldInfo is one field of a kind's GraphQL type, as introspection
// reports it: its name, innermost named type and kind, and argument count.
type detailFieldInfo struct {
	Name string
	Type string
	Kind string // SCALAR, ENUM, OBJECT, LIST, INPUT_OBJECT, …
	Args int
}

// detailRoot is a ticket kind's root query field: the list query's name,
// the GraphQL type it returns, and whether a byID query exists beside it.
type detailRoot struct {
	Name    string
	Type    string
	HasByID bool
}

// detailTypeRef is an introspected type reference, possibly wrapped in
// NON_NULL / LIST.
type detailTypeRef struct {
	Name   string         `json:"name"`
	Kind   string         `json:"kind"`
	OfType *detailTypeRef `json:"ofType"`
}

func (t detailTypeRef) innermost() detailTypeRef {
	for t.OfType != nil {
		t = *t.OfType
	}
	return t
}

func (t detailTypeRef) named() string     { return t.innermost().Name }
func (t detailTypeRef) namedKind() string { return t.innermost().Kind }

var (
	// detailRootCache is per endpoint: the root query fields by lower-cased
	// name, so a kind slug finds its table query case-insensitively.
	detailRootCache sync.Map // endpoint -> map[string]detailRootField
	// detailFieldCache is per endpoint and type: one type's fields in
	// declaration order.
	detailFieldCache sync.Map // endpoint+"\x00"+typeName -> []detailFieldInfo
	// detailOrderCache is per endpoint: each ticket kind's GraphQL field
	// names in the order its ticket block declares them.
	detailOrderCache sync.Map // endpoint -> map[string][]string
)

// detailRootField is a root query field before a kind claims it.
type detailRootField struct {
	Name string
	Type string
}

// detailRootFor finds a kind's root query field by matching the kind slug
// case-insensitively against the schema's root fields ("epictasks" ->
// "epicTasks"), falling back to the plural spelling ("ticket" -> "tickets").
func detailRootFor(ctx context.Context, client *gql.Client, kind string) (detailRoot, error) {
	roots, err := detailRootFields(ctx, client)
	if err != nil {
		return detailRoot{}, err
	}
	want := strings.ToLower(strings.TrimSpace(kind))
	f, ok := roots[want]
	if !ok {
		f, ok = roots[want+"s"]
	}
	if !ok {
		return detailRoot{}, fmt.Errorf("the schema has no query field for kind %q", kind)
	}
	if f.Type == "" {
		return detailRoot{}, fmt.Errorf("the schema names no type for kind %q", kind)
	}
	_, hasByID := roots[strings.ToLower(f.Name)+"byid"]
	return detailRoot{Name: f.Name, Type: f.Type, HasByID: hasByID}, nil
}

// detailRootFields introspects the root query fields once per endpoint.
// The query asks for four levels of ofType: the live server answers a list
// query field with NON_NULL > LIST > NON_NULL > OBJECT, so the named type
// sits three wrappers deep and a shallower query reads an empty name.
func detailRootFields(ctx context.Context, client *gql.Client) (map[string]detailRootField, error) {
	key := client.Endpoint
	if v, ok := detailRootCache.Load(key); ok {
		return v.(map[string]detailRootField), nil
	}
	const q = `{ __schema { queryType { fields { name type { name kind ofType { name kind ofType { name kind ofType { name kind ofType { name kind } } } } } } } } }`
	raw, err := client.Execute(ctx, q, nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Schema struct {
			QueryType struct {
				Fields []struct {
					Name string        `json:"name"`
					Type detailTypeRef `json:"type"`
				} `json:"fields"`
			} `json:"queryType"`
		} `json:"__schema"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	out := map[string]detailRootField{}
	for _, f := range resp.Schema.QueryType.Fields {
		out[strings.ToLower(f.Name)] = detailRootField{Name: f.Name, Type: f.Type.named()}
	}
	detailRootCache.Store(key, out)
	return out, nil
}

// detailFieldsFor introspects one GraphQL type's fields in declaration
// order, cached per endpoint and type.
func detailFieldsFor(ctx context.Context, client *gql.Client, typeName string) ([]detailFieldInfo, error) {
	if typeName == "" {
		return nil, fmt.Errorf("the kind's type has no name")
	}
	cacheKey := client.Endpoint + "\x00" + typeName
	if v, ok := detailFieldCache.Load(cacheKey); ok {
		return v.([]detailFieldInfo), nil
	}
	const q = `query D($t: String!) { __type(name: $t) { name fields { name args { name } type { name kind ofType { name kind ofType { name kind } } } } } }`
	raw, err := client.Execute(ctx, q, map[string]any{"t": typeName})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Type *struct {
			Fields []struct {
				Name string `json:"name"`
				Args []struct {
					Name string `json:"name"`
				} `json:"args"`
				Type detailTypeRef `json:"type"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	if resp.Type == nil {
		return nil, fmt.Errorf("the schema has no type %q", typeName)
	}
	out := make([]detailFieldInfo, 0, len(resp.Type.Fields))
	for _, f := range resp.Type.Fields {
		out = append(out, detailFieldInfo{Name: f.Name, Type: f.Type.named(), Kind: f.Type.namedKind(), Args: len(f.Args)})
	}
	detailFieldCache.Store(cacheKey, out)
	return out, nil
}

// detailSchemaOrder reads the server's schema text and returns, per lower-cased
// ticket kind, the kind's GraphQL field names in the order its ticket block
// declares them (snake_case columns camel-cased). The parsed order is cached
// per endpoint. A schema text that cannot be read or parsed returns nil: the
// view keeps the server's field order and shows no error for it.
func detailSchemaOrder(ctx context.Context, client *gql.Client) map[string][]string {
	key := client.Endpoint
	if v, ok := detailOrderCache.Load(key); ok {
		return v.(map[string][]string)
	}
	admin, err := schemaadmin.New(client.Endpoint, client.APIKey)
	if err != nil {
		return nil
	}
	dsl, err := admin.CurrentDSL(ctx)
	if err != nil {
		return nil
	}
	schema, err := parser.Parse("schema.dsl", []byte(dsl))
	if err != nil {
		return nil
	}
	out := map[string][]string{}
	for name, table := range schema.Tables {
		if table.Ticket == nil {
			continue
		}
		names := make([]string, 0, len(table.Fields))
		for _, f := range table.Fields {
			names = append(names, detailGQLName(f.Name))
		}
		out[strings.ToLower(name)] = names
	}
	detailOrderCache.Store(key, out)
	return out
}

// detailGQLName camel-cases a DSL column name the way omni generates its
// GraphQL field ("mid_val" -> "midVal").
func detailGQLName(column string) string {
	parts := strings.Split(column, "_")
	out := parts[0]
	for _, p := range parts[1:] {
		if p == "" {
			continue
		}
		out += strings.ToUpper(p[:1]) + p[1:]
	}
	return out
}

// detailReorderBySchema puts the fields the ticket block declares first, in
// the block's order; fields the block does not declare keep the server's
// order after them. An empty order leaves the fields untouched.
func detailReorderBySchema(fields []detailFieldInfo, order []string) []detailFieldInfo {
	if len(order) == 0 {
		return fields
	}
	declared := make(map[string]bool, len(order))
	for _, name := range order {
		declared[name] = true
	}
	byName := make(map[string]detailFieldInfo, len(fields))
	for _, f := range fields {
		byName[f.Name] = f
	}
	out := make([]detailFieldInfo, 0, len(fields))
	for _, name := range order {
		if f, ok := byName[name]; ok {
			out = append(out, f)
		}
	}
	for _, f := range fields {
		if !declared[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// detailHiddenField reports a field the grid never shows as a field: the
// anchor's own columns (rendered in the header, the state line or the
// description), JSON payloads, relations and list fields, argument-taking
// fields, and audit bookkeeping.
func detailHiddenField(f detailFieldInfo) bool {
	if f.Args > 0 || f.Kind == "LIST" || f.Kind == "OBJECT" {
		return true
	}
	if strings.Contains(strings.ToUpper(f.Type), "JSON") {
		return true
	}
	if detailAnchorField[f.Name] {
		return true
	}
	return detailAuditField[f.Name]
}

// detailNumberInTitle reports a ticket number the title already says: the
// epicNumber 1269 of "Epic 1269 — …", the taskNumber 4 of "Epic 1190.4 — …".
func detailNumberInTitle(field string, value any, title string) bool {
	n := detailValueText(value)
	if n == "" || !strings.HasSuffix(field, "Number") {
		return false
	}
	return slices.Contains(strings.FieldsFunc(title, func(r rune) bool { return r < '0' || r > '9' }), n)
}

// detailAuditField names the audit bookkeeping columns, matched exactly so
// an ordinary field that merely ends in "by" (nearby, standby) still shows.
// createdAt and updatedAt are anchor fields, shown in the header.
var detailAuditField = map[string]bool{
	"createdBy": true, "createdById": true,
	"updatedBy": true, "updatedById": true,
	"deletedAt": true, "deletedBy": true, "deletedById": true,
}

// detailAnchorField is the anchor's own field set: shown in the header (or
// not at all), never in the kind-field grid.
var detailAnchorField = map[string]bool{
	"id": true, "groupId": true, "group": true, "path": true, "kind": true,
	"title": true, "description": true, "data": true,
	"stateId": true, "state": true,
	"assigneeId": true, "assignee": true,
	"ownerUserId": true, "ownerUser": true,
	"parentId": true, "parent": true,
	"createdAt": true, "updatedAt": true,
}

// detailIsForeignKey reports a uuid id column whose sibling relation field
// may expose the related object.
func detailIsForeignKey(f detailFieldInfo) bool {
	return f.Type == "UUID" && strings.HasSuffix(f.Name, "Id")
}

// detailFieldNamed finds a field by name.
func detailFieldNamed(fields []detailFieldInfo, name string) (detailFieldInfo, bool) {
	for _, f := range fields {
		if strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return detailFieldInfo{}, false
}

// detailRelationLabels resolves, for every relation field beside a uuid
// foreign key (fooId + foo), the display property the related type exposes.
// It introspects the related types, so it runs in the background fetch only;
// the render reads the returned map. A relation with no readable label is
// absent and its foreign key stays hidden.
func detailRelationLabels(ctx context.Context, client *gql.Client, fields []detailFieldInfo) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
		if !detailIsForeignKey(f) {
			continue
		}
		rel, ok := detailFieldNamed(fields, strings.TrimSuffix(f.Name, "Id"))
		if !ok || rel.Kind != "OBJECT" {
			continue
		}
		if prop := detailRelationLabel(ctx, client, rel.Type); prop != "" {
			out[rel.Name] = prop
		}
	}
	return out
}

// detailRelationLabel picks the display property a related type exposes:
// its title, else its name. "" means the relation has no readable label and
// the foreign key field is hidden.
func detailRelationLabel(ctx context.Context, client *gql.Client, typeName string) string {
	if client == nil {
		return ""
	}
	fields, _ := detailFieldsFor(ctx, client, typeName)
	for _, want := range []string{"title", "name"} {
		if f, ok := detailFieldNamed(fields, want); ok && f.Kind != "OBJECT" && f.Kind != "LIST" {
			return f.Name
		}
	}
	return ""
}

// fetchTicketKindGQL reads one ticket's kind by id, like pages.fetchTicketKind.
func fetchTicketKindGQL(ctx context.Context, client *gql.Client, id string) (string, error) {
	raw, err := client.Execute(ctx, `query($id: ID!) { ticketsByID(id: $id) { id kind } }`, map[string]any{"id": id})
	if err != nil {
		return "", err
	}
	var resp struct {
		Ticket *struct {
			Kind string `json:"kind"`
		} `json:"ticketsByID"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	if resp.Ticket == nil {
		return "", fmt.Errorf("the server has no ticket %s", id)
	}
	kind := tickets.NormalizeKind(map[string]any{"kind": resp.Ticket.Kind})
	if kind == "" {
		return "", fmt.Errorf("the server reports no kind for ticket %s", id)
	}
	return kind, nil
}

// fetchDetailRow selects every renderable field of the kind's row and loads
// it by id (byID when the schema has one, else the list query filtered on
// id).
func fetchDetailRow(ctx context.Context, client *gql.Client, root detailRoot, fields []detailFieldInfo, rels map[string]string, id string) (map[string]any, error) {
	sel := detailSelection(fields, rels)
	if sel == "" || id == "" {
		return nil, fmt.Errorf("the kind exposes no field to load")
	}
	key := root.Name
	var doc string
	if root.HasByID {
		key = root.Name + "ByID"
		doc = fmt.Sprintf(`query Detail { %s(id: %s) { %s } }`, key, detailLiteral(id), sel)
	} else {
		doc = fmt.Sprintf(`query Detail { %s(filter: {id: {_eq: %s}}) { %s } }`, key, detailLiteral(id), sel)
	}
	raw, err := client.Execute(ctx, doc, nil)
	if err != nil {
		return nil, err
	}
	var resp map[string]json.RawMessage
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	payload, ok := resp[key]
	if !ok {
		return nil, fmt.Errorf("the server returned no %s row", key)
	}
	var node map[string]any
	if err := json.Unmarshal(payload, &node); err == nil && node != nil {
		return node, nil
	}
	var list []map[string]any
	if err := json.Unmarshal(payload, &list); err == nil && len(list) > 0 {
		return list[0], nil
	}
	return nil, fmt.Errorf("the server returned no %s row", key)
}

// detailSelection builds the row query's selection set: every scalar and
// enum field, the anchor's relation labels the header reads, and each
// foreign key's related display label when the type exposes one (rels, from
// detailRelationLabels).
func detailSelection(fields []detailFieldInfo, rels map[string]string) string {
	var parts []string
	seen := map[string]bool{}
	add := func(s string) {
		if seen[s] {
			return
		}
		seen[s] = true
		parts = append(parts, s)
	}
	for _, f := range fields {
		if f.Args > 0 || f.Kind == "LIST" || f.Kind == "INPUT_OBJECT" {
			continue
		}
		if f.Kind == "SCALAR" || f.Kind == "ENUM" {
			add(f.Name)
			continue
		}
		if f.Kind != "OBJECT" {
			continue
		}
		switch f.Name {
		case "assignee", "ownerUser":
			add(f.Name + " { name email }")
			continue
		case "parent":
			add(f.Name + " { title }")
			continue
		}
		if prop := rels[f.Name]; prop != "" {
			add(f.Name + " { " + prop + " }")
		}
	}
	return strings.Join(parts, " ")
}

// detailLiteral quotes id as a GraphQL string literal.
func detailLiteral(id string) string {
	raw, _ := json.Marshal(id)
	return string(raw)
}

// fetchTemplateDetail loads a template ticket's template name and field
// definitions: the name beside the title, the field rows naming and
// ordering the data keys. A lookup that fails reports the error so the
// caller shows the view's error line with its Retry.
func fetchTemplateDetail(ctx context.Context, client *gql.Client, row map[string]any) (string, []templateField, error) {
	id := detailString(row, "templateId")
	if id == "" {
		return "", nil, nil
	}
	raw, err := client.Execute(ctx, fmt.Sprintf(`query T { ticketTemplatesByID(id: %s) { name } }`, detailLiteral(id)), nil)
	if err != nil {
		return "", nil, err
	}
	var nameResp struct {
		Template *struct {
			Name string `json:"name"`
		} `json:"ticketTemplatesByID"`
	}
	if err := json.Unmarshal(raw, &nameResp); err != nil {
		return "", nil, err
	}
	name := ""
	if nameResp.Template != nil {
		name = nameResp.Template.Name
	}
	raw, err = client.Execute(ctx, fmt.Sprintf(`query F { ticketTemplateFields(filter: {templateId: {_eq: %s}}) { fieldName displayOrder } }`, detailLiteral(id)), nil)
	if err != nil {
		return "", nil, err
	}
	var fieldsResp struct {
		Fields []struct {
			FieldName    string `json:"fieldName"`
			DisplayOrder int    `json:"displayOrder"`
		} `json:"ticketTemplateFields"`
	}
	if err := json.Unmarshal(raw, &fieldsResp); err != nil {
		return "", nil, err
	}
	var fields []templateField
	for _, f := range fieldsResp.Fields {
		fields = append(fields, templateField{Name: f.FieldName, Order: f.DisplayOrder})
	}
	return name, fields, nil
}

// BodyText reports the description the view currently shows, so a test can
// assert a description reached the screen without reaching into the child
// tree.
func (d *TicketDetails) BodyText() string {
	if d.description == nil {
		return ""
	}
	return d.description.Source()
}
