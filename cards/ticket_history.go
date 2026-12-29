package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/server/gqlws"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

const (
	// historyShown is how many of the newest events show before "Show all
	// history" is pressed; the ticket's creation always shows below them.
	historyShown = 10
	// historyMoveWindow is how close a program's own update must be to a
	// move to be the same step: a runner saves its notes, then moves.
	historyMoveWindow = 10 * time.Second
	// historyShortValue is the longest value quoted in an event's line; a
	// longer one (an objective, a description) is named, not quoted.
	historyShortValue = 60
	// historySettle is how long after a change the history is read again: one
	// step of a runner is several writes.
	historySettle = time.Second
)

// historyWatch runs onChange after every change of the ticket id until ctx
// ends. A var so tests can stand in for the server's subscription.
var historyWatch = func(ctx context.Context, client *gql.Client, id string, onChange func()) {
	gqlws.Watch(ctx, gqlws.Endpoint(client.Endpoint), client.APIKey,
		`subscription { ticketsEvents(filter: {resourceID: [`+detailLiteral(id)+`]}) { eventType } }`, onChange)
}

// TicketHistory lists what happened to one ticket, newest first: its
// creation, every move between states, and every edit, with who did it.
//
// Moves come from the ticket's log. Edits come from the audit trail, which
// only administrators may read; for everybody else the history is the
// creation, the moves, and one line for the ticket's last change.
//
// **invariant:** the newest event is never older than the ticket's own
// "updated" time, whatever the caller may read.
// **invariant:** a background result lands only if its generation is still
// the selection's.
// **invariant:** at most one subscription runs, for the shown ticket, and it
// ends when the ticket is cleared or the card leaves the tree.
type TicketHistory struct {
	*core.BaseWidget

	status *inputs.Label
	events *inputs.Timeline
	all    *inputs.Button

	// Client resolves the GraphQL client; nil means the app settings.
	Client func() *gql.Client

	id       string
	full     []inputs.TimelineEvent
	expanded bool
	stale    bool // the shown ticket's history is to be read

	stopWatch context.CancelFunc

	mu  sync.Mutex
	gen int
	q   uiQueue
}

// NewTicketHistory builds an empty history.
func NewTicketHistory(id string) *TicketHistory {
	h := &TicketHistory{BaseWidget: core.NewBaseWidget(id)}
	h.Build()
	h.SetMinSize(theme.Active().Tokens.Space(40), theme.Active().Tokens.Space(12))
	h.status, _ = core.FindByID(h, id+"-status").(*inputs.Label)
	h.events, _ = core.FindByID(h, id+"-events").(*inputs.Timeline)
	h.all, _ = core.FindByID(h, id+"-all").(*inputs.Button)
	h.OnUpdate = func() {
		h.q.drain()
		h.load()
	}
	h.OnUnmount = h.cancelWatch
	return h
}

// SetRecordID points the history at a ticket; "" clears it. Nothing is read
// until the card's next frame, so a history in a tab nobody opened costs no
// request.
func (h *TicketHistory) SetRecordID(id string) {
	if id == h.id {
		return
	}
	h.mu.Lock()
	h.gen++
	h.mu.Unlock()
	h.cancelWatch()
	h.id, h.expanded, h.stale = id, false, id != ""
	h.show(nil)
	h.setStatus("")
	if id != "" {
		h.setStatus("Loading…")
	}
}

// load reads the ticket's history when it is stale and starts following the
// ticket. Events already shown stay until the fresh ones land.
func (h *TicketHistory) load() {
	if !h.stale {
		return
	}
	h.stale = false
	h.mu.Lock()
	h.gen++
	gen := h.gen
	h.mu.Unlock()
	id, client := h.id, h.client()
	if h.stopWatch == nil && client != nil {
		h.startWatch(client, id)
	}
	go func() {
		var events []inputs.TimelineEvent
		err := fmt.Errorf("no server configured")
		if client != nil {
			events, err = fetchTicketHistory(client, id)
		}
		h.q.post(func() { h.land(gen, events, err) })
	}()
}

// Reload reads the shown ticket's history again.
func (h *TicketHistory) Reload() { h.stale = h.id != "" }

func (h *TicketHistory) startWatch(client *gql.Client, id string) {
	ctx, cancel := context.WithCancel(context.Background())
	h.stopWatch = cancel
	changed := make(chan struct{}, 1)
	go historyWatch(ctx, client, id, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-changed:
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(historySettle):
			}
			h.q.post(func() {
				if ctx.Err() == nil {
					h.Reload()
				}
			})
		}
	}()
}

func (h *TicketHistory) cancelWatch() {
	if h.stopWatch != nil {
		h.stopWatch()
		h.stopWatch = nil
	}
}

func (h *TicketHistory) land(gen int, events []inputs.TimelineEvent, err error) {
	h.mu.Lock()
	current := gen == h.gen
	h.mu.Unlock()
	if !current {
		return
	}
	if err != nil {
		h.setStatus("The history could not be loaded: " + err.Error())
		return
	}
	h.setStatus("")
	h.show(events)
}

func (h *TicketHistory) client() *gql.Client {
	if h.Client != nil {
		return h.Client()
	}
	return gql.ClientFromAppSettings()
}

func (h *TicketHistory) setStatus(text string) {
	h.status.SetText(text)
	h.status.SetVisible(text != "")
}

func (h *TicketHistory) showAll() {
	h.expanded = true
	h.show(h.full)
}

// show renders events (newest first, the creation last), folding the middle
// of a long history until showAll.
func (h *TicketHistory) show(events []inputs.TimelineEvent) {
	h.full = events
	folded := !h.expanded && len(events) > historyShown+2
	if folded {
		last := events[len(events)-1]
		hidden := len(events) - historyShown - 1
		short := append([]inputs.TimelineEvent(nil), events[:historyShown]...)
		short = append(short, inputs.TimelineEvent{
			ID: "folded", Action: fmt.Sprintf("%d earlier changes", hidden),
			Timestamp: events[historyShown].Timestamp, Kind: inputs.TimelineSystem,
		})
		events = append(short, last)
	}
	h.events.SetEvents(events)
	h.all.SetVisible(folded)
}

// --- the server's records ---

type historyPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (p *historyPerson) label() string {
	if p == nil {
		return ""
	}
	if name := strings.TrimSpace(p.Name); name != "" {
		return name
	}
	return strings.TrimSpace(p.Email)
}

type historyState struct {
	Name string `json:"name"`
}

func (s *historyState) label() string {
	if s == nil {
		return ""
	}
	return gqlsource.StateLabel(s.Name)
}

type historyLog struct {
	ID         string         `json:"id"`
	CreatedAt  time.Time      `json:"createdAt"`
	Kind       string         `json:"kind"`
	Status     string         `json:"status"`
	Message    string         `json:"message"`
	Transition string         `json:"transition"`
	Data       map[string]any `json:"data"`
	Actor      *historyPerson `json:"actor"`
	From       *historyState  `json:"fromState"`
	To         *historyState  `json:"toState"`
}

type historyAudit struct {
	ID         string         `json:"id"`
	OccurredAt time.Time      `json:"occurredAt"`
	ActorID    string         `json:"actorId"`
	ActorKind  string         `json:"actorKind"`
	ActorName  string         `json:"actorName"`
	Action     string         `json:"action"`
	Before     map[string]any `json:"before"`
	After      map[string]any `json:"after"`
}

type historyRecords struct {
	Created time.Time
	Updated time.Time
	Log     []historyLog
	Edits   []historyAudit // people's, with the row before and after
	Updates []historyAudit // programs', without
	People  map[string]string
}

// fetchTicketHistory reads a ticket's log and, where the caller may, its
// audit rows. A program's rows are read without the row before and after:
// each carries the whole ticket, and a runner writes hundreds.
func fetchTicketHistory(client *gql.Client, id string) ([]inputs.TimelineEvent, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	lit := detailLiteral(id)
	var main struct {
		Ticket *struct {
			CreatedAt time.Time `json:"createdAt"`
			UpdatedAt time.Time `json:"updatedAt"`
		} `json:"ticketsByID"`
		Log []historyLog `json:"ticketLog"`
	}
	if err := historyQuery(ctx, client, `query TicketHistory { ticketsByID(id: `+lit+`) { createdAt updatedAt } `+
		`ticketLog(filter: {ticketId: {_eq: `+lit+`}}, orderBy: [{field: CREATED_AT, direction: DESC}], limit: 200) `+
		`{ id createdAt kind status message transition data actor { id name email } fromState { name } toState { name } } }`, &main); err != nil {
		return nil, err
	}
	if main.Ticket == nil {
		return nil, fmt.Errorf("the server has no ticket %s", id)
	}
	rec := historyRecords{Created: main.Ticket.CreatedAt, Updated: main.Ticket.UpdatedAt, Log: main.Log, People: map[string]string{}}

	audit := func(kinds string, limit int, extra string) []historyAudit {
		var out struct {
			Rows []historyAudit `json:"auditEvents"`
		}
		// A refusal is the ordinary answer for a caller who may not read the
		// audit trail: the history then shows what the log has.
		_ = historyQuery(ctx, client, `query TicketEdits { auditEvents(filter: {resourceId: {_eq: `+lit+`}, `+
			`action: {_in: ["create", "update"]}, result: {_eq: "ok"}, actorKind: `+kinds+`}, `+
			`orderBy: [{field: OCCURRED_AT, direction: DESC}], limit: `+strconv.Itoa(limit)+`) `+
			`{ id occurredAt actorId actorKind actorName action `+extra+` } }`, &out)
		return out.Rows
	}
	rec.Edits = audit(`{_eq: "human"}`, 50, "before after")
	rec.Updates = audit(`{_neq: "human"}`, 200, "")

	if len(rec.Edits)+len(rec.Updates) > 0 {
		var people struct {
			Users []historyPerson `json:"users"`
		}
		_ = historyQuery(ctx, client, `query People { users { id name email } }`, &people)
		for _, p := range people.Users {
			rec.People[p.ID] = p.label()
		}
	}
	return ticketHistoryEvents(rec), nil
}

func historyQuery(ctx context.Context, client *gql.Client, doc string, into any) error {
	raw, err := client.Execute(ctx, doc, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// --- records to events ---

type historyItem struct {
	at     time.Time
	event  inputs.TimelineEvent
	repeat string // consecutive items with the same non-empty key are one
	count  int
}

// ticketHistoryEvents turns the server's records into the events shown,
// newest first, the creation last.
func ticketHistoryEvents(rec historyRecords) []inputs.TimelineEvent {
	var items []historyItem
	var moves []time.Time
	for _, l := range rec.Log {
		if historyRunnerEcho(l, rec.Log) {
			continue
		}
		if l.Kind == "transition" && l.Status == "ok" {
			moves = append(moves, l.CreatedAt)
		}
		items = append(items, historyLogItem(l))
	}

	creator, creatorKind := "", ""
	name := func(a historyAudit) string {
		if n := rec.People[a.ActorID]; n != "" {
			return n
		}
		if a.ActorName != "" {
			return a.ActorName
		}
		if a.ActorKind == "human" {
			return "Somebody"
		}
		return "The system"
	}
	for _, a := range append(append([]historyAudit(nil), rec.Edits...), rec.Updates...) {
		if a.Action == "create" {
			creator, creatorKind = name(a), a.ActorKind
		}
	}
	for _, a := range rec.Edits {
		if a.Action != "update" {
			continue
		}
		action, target, body := historyEdit(a, rec.People)
		if action == "" {
			continue
		}
		items = append(items, historyItem{at: a.OccurredAt, event: inputs.TimelineEvent{
			ID: a.ID, Actor: name(a), Action: action, Target: target, Body: body,
		}})
	}
	for _, a := range rec.Updates {
		if a.Action != "update" || historyNear(a.OccurredAt, moves) || a.OccurredAt.Sub(rec.Created) < historyMoveWindow {
			continue
		}
		items = append(items, historyItem{at: a.OccurredAt, repeat: "update " + a.ActorID, event: inputs.TimelineEvent{
			ID: a.ID, Actor: name(a), Action: "updated it", Kind: inputs.TimelineSystem,
		}})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.After(items[j].at) })

	// The ticket says when it last changed; when nothing readable explains
	// that change, say that it happened.
	if rec.Updated.Sub(rec.Created) > historyMoveWindow &&
		(len(items) == 0 || rec.Updated.Sub(items[0].at) > historyMoveWindow) {
		items = append([]historyItem{{at: rec.Updated, event: inputs.TimelineEvent{
			ID: "updated", Action: "Updated", Kind: inputs.TimelineSystem,
		}}}, items...)
	}

	var merged []historyItem
	for _, it := range items {
		if n := len(merged); n > 0 && it.repeat != "" && merged[n-1].repeat == it.repeat {
			merged[n-1].count++
			continue
		}
		it.count = 1
		merged = append(merged, it)
	}
	events := make([]inputs.TimelineEvent, 0, len(merged)+1)
	for _, it := range merged {
		ev := it.event
		ev.Timestamp = it.at.Unix()
		if it.count > 1 {
			ev.Action += fmt.Sprintf(" %d times", it.count)
		}
		events = append(events, ev)
	}
	created := inputs.TimelineEvent{ID: "created", Actor: creator, Action: "created it", Timestamp: rec.Created.Unix()}
	if creator == "" {
		created.Action, created.Kind = "Created", inputs.TimelineSystem
	} else if creatorKind != "human" {
		created.Kind = inputs.TimelineSystem
	}
	return append(events, created)
}

// historyRunnerEcho reports the second row a runner writes about a move the
// server already logged: it names a handler, no actor, and the same edge.
func historyRunnerEcho(l historyLog, log []historyLog) bool {
	if l.Actor != nil || l.Data["handler"] == nil || l.Status != "ok" {
		return false
	}
	for _, o := range log {
		if o.Actor != nil && o.Status == "ok" && o.Transition == l.Transition &&
			o.CreatedAt.Sub(l.CreatedAt).Abs() < historyMoveWindow {
			return true
		}
	}
	return false
}

func historyNear(at time.Time, moves []time.Time) bool {
	for _, m := range moves {
		if at.Sub(m).Abs() < historyMoveWindow {
			return true
		}
	}
	return false
}

func historyLogItem(l historyLog) historyItem {
	ev := inputs.TimelineEvent{ID: l.ID, Actor: l.Actor.label()}
	if ev.Actor == "" || l.Data["agent"] != nil || l.Data["handler"] != nil {
		ev.Kind = inputs.TimelineSystem
	}
	from, to := l.From.label(), l.To.label()
	it := historyItem{at: l.CreatedAt}
	switch {
	case l.Status != "ok":
		ev.Action, ev.Target = "could not move it to", to
		if to == "" || l.Kind != "transition" {
			ev.Action, ev.Target = "reported a problem", ""
		}
		ev.Body = l.Message
		it.repeat = strings.Join([]string{ev.Actor, ev.Action, to, l.Message}, "\x00")
	case l.Kind == "transition" && to != "":
		ev.Action, ev.Target = "moved it to", to
		if from != "" && from != to {
			ev.Action = "moved it from " + from + " to"
		}
	default:
		ev.Action = l.Message
	}
	if ev.Actor == "" {
		ev.Action = strings.ToUpper(ev.Action[:min(1, len(ev.Action))]) + ev.Action[min(1, len(ev.Action)):]
	}
	it.event = ev
	return it
}

// historyEdit words one person's edit. It returns "" when the row changed
// nothing worth a line: its own timestamps, or the state, which the log has.
func historyEdit(a historyAudit, people map[string]string) (action, target, body string) {
	before, after := historyFields(a.Before), historyFields(a.After)
	var keys []string
	for k, v := range after {
		switch k {
		case "id", "created_at", "updated_at", "state_id", "path", "kind", "data":
			continue
		}
		if !historySame(before[k], v) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "", "", ""
	}
	if len(keys) == 1 {
		k := keys[0]
		was, now := historyText(before[k]), historyText(after[k])
		switch k {
		case "assignee_id", "owner_user_id":
			who := people[now]
			if who == "" {
				who = "somebody else"
			}
			switch {
			case now == "" && k == "assignee_id":
				return "removed the assignee", "", ""
			case now == "":
				return "removed the owner", "", ""
			case k == "assignee_id":
				return "assigned it to", who, ""
			}
			return "changed the owner to", who, ""
		case "title":
			return "renamed it to", now, ""
		}
		label := detailLabel(k)
		switch {
		case now == "":
			return "cleared " + label, "", ""
		case len(now) <= historyShortValue && len(was) <= historyShortValue && !strings.Contains(now, "\n"):
			if was == "" {
				return "set " + label + " to", now, ""
			}
			return "changed " + label + " from " + was + " to", now, ""
		}
		return "edited " + label, "", ""
	}
	labels := make([]string, len(keys))
	for i, k := range keys {
		labels[i] = detailLabel(strings.TrimSuffix(strings.TrimSuffix(k, "_user_id"), "_id"))
	}
	return "edited " + strings.Join(labels[:len(labels)-1], ", ") + " and " + labels[len(labels)-1], "", ""
}

// historyFields is a row's fields by name. "data" is a program's bookkeeping,
// except on a template ticket, where it holds the form's own fields.
func historyFields(row map[string]any) map[string]any {
	form, _ := row["data"].(map[string]any)
	if row["kind"] != "templatetickets" || form == nil {
		return row
	}
	out := maps.Clone(row)
	for k, v := range form {
		if _, taken := out[k]; !taken {
			out[k] = v
		}
	}
	return out
}

// historySame compares two decoded JSON values.
func historySame(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

func historyText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case map[string]any, []any:
		raw, _ := json.Marshal(x)
		return string(raw)
	}
	return detailValueText(v)
}
