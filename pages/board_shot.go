//go:build shots

package pages

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/ticketboard"
	"example.com/garnish/app/tickets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// boardShotNow is the fixture's fixed clock: every shot ticket carries
// updatedAt some time before it — the done ones inside the Done lane's
// 14-day cap — so the shot, its Changed fields included, never changes
// with the date. It reaches both the shot adapter's
// age clock and the page's scope clock.
var boardShotNow = time.Date(2026, time.November, 27, 15, 4, 0, 0, time.UTC)

// boardShotMoves is the staged-drag move guide for the board shots: fixed
// targets per card, accepted at once. It exercises the same target rows a
// live drag builds, without a server.
type boardShotMoves struct {
	targets map[data.Key][]inputs.KanbanMoveTarget
}

func (m boardShotMoves) MoveCard(data.Key, inputs.KanbanMoveTarget, int, func(ok bool)) {
}

func (m boardShotMoves) MoveTargets(card data.Key) []inputs.KanbanMoveTarget {
	return m.targets[card]
}

// boardShotRows is a synchronous in-memory PagedSource[data.Row] for the
// board shots: no server, no pump, Page invokes done before returning.
type boardShotRows struct {
	rows    []data.Row
	changes core.Publisher[data.Change[data.Row]]
}

// Changes implements data.PagedSource[data.Row].
func (s *boardShotRows) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page implements data.PagedSource[data.Row]: the whole row set, windowed,
// resolving synchronously like an in-memory log.
func (s *boardShotRows) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.rows)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: append([]data.Row(nil), s.rows[offset:end]...), Total: total}, nil)
}

// boardShotTicketRows is a dozen tickets across mci's epic and epic-task
// states, mirroring the board test's rows. Each carries updatedAt some
// minutes, hours or days before the fixture's fixed now — the done ones
// inside the Done lane's cap, so the lane's age rule keeps serving them —
// and so a card's Changed field reads the same on every run. Each epic
// task carries its parent epic's title.
func boardShotTicketRows() []data.Row {
	// Each fixture state's category, state type and turn, as the server's
	// workflow states give them: they choose the badge's tone.
	classes := map[string][3]string{
		"queued":       {"open", "todo", "computer"},
		"working":      {"in_progress", "in_progress", "computer"},
		"in_review":    {"open", "in_progress", "human"},
		"needs_person": {"open", "todo", "human"},
		"done":         {"done", "done", "human"},
	}
	// Parent epics' titles, by epic task key prefix.
	parents := map[string]string{
		"p457": "Epic 457 — converge the board page",
		"p449": "Epic 449 — the board",
		"p445": "Epic 445 — lanes",
		"p438": "Epic 438 — board data",
	}
	ticket := func(key, kind, title, state, assignee string, ago time.Duration) data.Row {
		c := classes[state]
		changed := boardShotNow.Add(-ago).Format(time.RFC3339)
		assigneeID, ownerID := "u-rick", "u-rick"
		if assignee == "" {
			assigneeID = "u-grace"
		}
		record := map[string]any{
			"id":          key,
			"kind":        kind,
			"title":       title,
			"state":       map[string]any{"name": state, "category": c[0], "stateType": c[1], "turn": c[2]},
			"stateId":     "st-" + state,
			"assigneeId":  assigneeID,
			"assignee":    map[string]any{"name": assignee, "email": "rick@example.com"},
			"ownerUserId": ownerID,
			"ownerUser":   map[string]any{"name": "Rick", "email": "rick@example.com"},
			"createdAt":   boardShotNow.Add(-ago - 3*24*time.Hour).Format(time.RFC3339),
			"updatedAt":   changed,
		}
		if kind == "epictasks" && len(key) >= 4 {
			if title, ok := parents[key[:4]]; ok {
				record["parent"] = map[string]any{"title": title}
			}
		}
		return data.Row{Key: data.Key(key), Record: record}
	}
	const day = 24 * time.Hour
	return []data.Row{
		ticket("p457-1", "plans", "Epic 457.1 — converge the board page", "queued", "Rick", 40*time.Second),
		ticket("p457-2", "epictasks", "Epic 457.2 — lane editor pass", "queued", "", 12*time.Minute),
		ticket("p457-3", "epictasks", "Epic 457.3 — shots and docs", "queued", "Rick", 3*time.Hour),
		ticket("p449-3", "epictasks", "Epic 449.3 — write board", "working", "Rick", 5*time.Minute),
		ticket("p449-4", "epictasks", "Epic 449.4 — wire moves", "working", "", 47*time.Minute),
		ticket("p448", "plans", "Epic 448 — review the lanes", "in_review", "Rick", 2*time.Hour),
		ticket("p445-2", "epictasks", "Epic 445.2 — The review step reads the whole diff once, names the first file that fails, and keeps its notes on the ticket so the next run starts from them", "needs_person", "Rick", 26*time.Hour),
		ticket("p447", "plans", "Epic 447 — docs", "needs_person", "", 2*day),
		ticket("p441", "plans", "Epic 441 — migrate", "done", "Rick", day),
		ticket("p439", "plans", "Epic 439 — done", "done", "", 5*day),
		ticket("p438-1", "epictasks", "Epic 438.1 — done", "done", "Rick", 8*day),
		ticket("p438-2", "epictasks", "Epic 438.2 — done", "done", "", 13*day),
	}
}

// boardShotTiers is each shot epic task's execTier as the shot's local
// server answers it; the epics have none. Epic 457.2, changed twelve
// minutes ago, reads "12m · mid".
var boardShotTiers = map[string]string{
	"p457-2": "mid",
	"p457-3": "fast",
	"p449-3": "strong",
	"p449-4": "mid",
	"p445-2": "local",
	"p438-1": "fast",
	"p438-2": "mid",
}

// boardShotChildren is the state category of each child the shot's local
// server answers, by parent: Epic 448, in review, has three of seven
// counted children done (its dropped child is not counted); Epic 441, in
// Done, has all four done.
var boardShotChildren = map[string][]string{
	"p448": {"done", "done", "done", "in_progress", "open", "open", "open", "dropped"},
	"p441": {"done", "done", "done", "done"},
}

// boardShotExtrasAnswer is the shot's local GraphQL server: it answers the
// board extras request (ticketboard.ExtrasDocument) the way omni does.
// Each typed alias is named like its id variable, so every variable but
// the parents list gets one row per id with its tier (null when it has
// none), and the children alias lists each wanted parent's children.
func boardShotExtrasAnswer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Variables map[string][]string `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	out := map[string]any{}
	children := []any{}
	for name, ids := range req.Variables {
		if name == "parents" {
			for _, id := range ids {
				for _, category := range boardShotChildren[id] {
					children = append(children, map[string]any{"parentId": id, "state": map[string]any{"category": category}})
				}
			}
			continue
		}
		rows := []any{}
		for _, id := range ids {
			var tier any
			if t, ok := boardShotTiers[id]; ok {
				tier = t
			}
			rows = append(rows, map[string]any{"id": id, "execTier": tier})
		}
		out[name] = rows
	}
	out["children"] = children
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
}

// boardShotExtras asks the shot's local server for the rows' extras — the
// same one request a board reload sends — and returns the cache once the
// answers have landed, so the first frame draws the tiers and the
// progress bars.
func boardShotExtras(rows []data.Row) *ticketboard.Extras {
	srv := httptest.NewServer(http.HandlerFunc(boardShotExtrasAnswer))
	defer srv.Close()
	extras := ticketboard.NewExtras(srv.URL, nil, nil, srv.Client())
	ids := map[string][]string{}
	for _, r := range rows {
		kind := tickets.NormalizeKind(r.Record)
		ids[kind] = append(ids[kind], string(r.Key))
	}
	extras.Want(ids)
	for deadline := time.Now().Add(5 * time.Second); !extras.Drain() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	return extras
}

// boardShotBoard builds the Board page over static tickets: a dozen rows
// across mci's epic and epic-task states, served by an age-scoped adapter
// (the network is replaced the way TicketsDetailShot replaces it — the
// live source is detached and the vocabulary, lanes and cards are set
// directly). The Done lane carries the 14-day default, so its header reads
// "last 14 days". The lanes carry the default lanes' tones and each
// card's badge its state's tone. The cards' tiers and children come from
// the shot's local server (boardShotExtras).
func boardShotBoard() *Board {
	page := NewBoard()
	page.clock = func() time.Time { return boardShotNow }
	kb, _ := core.FindByID(page, "Board1").(*inputs.Kanban)
	kb.SetMoveSource(nil)
	kb.SetValues([]inputs.KanbanValue{
		{Key: "queued", Label: "Queued"},
		{Key: "working", Label: "Working"},
		{Key: "needs_person", Label: "Needs Person"},
		{Key: "in_review", Label: "In Review"},
		{Key: "done", Label: "Done"},
		{Key: "archived", Label: "Archived"},
	})
	kb.SetColumns([]inputs.KanbanColumn{
		{Key: "queued", Title: "Queued", Values: []data.Key{"queued"}},
		{Key: "working", Title: "Working", Values: []data.Key{"working", "in_review"}, Tone: inputs.ToneInfo},
		{Key: "needs-me", Title: "Needs me", Values: []data.Key{"needs_person"}, Tone: inputs.ToneWarning},
		{Key: "done", Title: "Done", Values: []data.Key{"done"}, MaxAgeDays: ticketboard.DefaultDoneDays, Tone: inputs.ToneSuccess},
	})
	rows := boardShotTicketRows()
	extras := boardShotExtras(rows)
	adapter := gqlsource.NewKanbanAdapter(&boardShotRows{rows: rows}, inputs.KanbanCardMapping{
		TitleField:  "title",
		ColumnField: "state.name",
	})
	adapter.SetCardDecorator(func(record map[string]any, card *inputs.KanbanCard) {
		ticketboard.DecorateCard(record, card, boardShotNow, extras)
		if len(card.Assignees) == 0 {
			if name := gqlsource.FormatRecordValue(record, "assignee.name"); name != "" {
				card.Assignees = []string{name}
			}
		}
	})
	adapter.SetAgeField("updatedAt")
	adapter.Now = func() time.Time { return boardShotNow }
	kb.SetSource(adapter)
	page.adapter = adapter
	return page
}

// BoardShot is the Board page over a dozen epic and epic-task tickets:
// the filter band, four toned lanes with counts, and raised cards with
// kind, title, a toned state chip, the Changed field (how long ago the
// ticket last changed, against the fixture's fixed clock) and an epic
// task's Tier in the caption, assignee, and a Progress bar on the two
// epics with children — 3 of 7 in Info, 4 of 4 in Success.
func BoardShot() core.Widget {
	return boardShotBoard()
}

// BoardDragShot is the same board with one card's drag staged: the Needs
// me card's two legal moves show as target rows in the Working lane,
// which collects both states.
func BoardDragShot() core.Widget {
	page := boardShotBoard()
	kb, _ := core.FindByID(page, "Board1").(*inputs.Kanban)
	kb.SetMoveSource(boardShotMoves{targets: map[data.Key][]inputs.KanbanMoveTarget{
		"p445-2": {
			{ID: "st-working", Value: "working", Label: "Resume → Working"},
			{ID: "st-review", Value: "in_review", Label: "Send to review → In Review"},
		},
	}})
	kb.StageCardDrag("p445-2", 0)
	return page
}

// DrawBoardTicket opens one in-flight card's ticket over a laid-out
// BoardShot and paints the dialog, which lives on the overlay layer no
// widget's Draw reaches. The thread shows the Discussion's sample rows.
func DrawBoardTicket(w core.Widget, surf canvas.Surface) { drawBoardTicket(w, surf, false) }

// DrawBoardTicketHistory is DrawBoardTicket with the History tab open.
func DrawBoardTicketHistory(w core.Widget, surf canvas.Surface) { drawBoardTicket(w, surf, true) }

func drawBoardTicket(w core.Widget, surf canvas.Surface, history bool) {
	page, _ := w.(*Board)
	if page == nil {
		return
	}
	TicketViewSource = nil
	ticketChatAutoConnect = false
	page.OnOpen = func(string, string) {}
	t := page.ticketDialog()
	t.ticketChat.Discussion().SetSource(inputs.NewSampleCommentSource(time.Now()))
	page.openTicket("p445-2")
	cards.StageTicketHistoryShot(t.history, "p445-2")
	if tabs, _ := core.FindByID(t, "ticket-activity-tabs").(*inputs.TabView); tabs != nil && history {
		tabs.Select(1)
	}
	// Settle before the capture: the board rows carry no id, so the detail
	// view renders the pushed row without a background fetch — but pump the
	// view's queue and the page anyway, so no transient state is ever drawn.
	for i := 0; i < 10; i++ {
		if v := core.FindByID(t, "ticket-details"); v != nil {
			v.Update()
		}
		page.Update()
		time.Sleep(5 * time.Millisecond)
	}
	t.dlg.DrawOverlay(surf)
	t.dlg.Close()
}
