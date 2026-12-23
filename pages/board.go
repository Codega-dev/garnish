package pages

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/savedfilters"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/ticketboard"
	"example.com/garnish/app/tickets"
	"example.com/garnish/pkg/icons/material"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Board is the root widget defined by board.glimmer.go. Build() (in that
// file) lays out the initial child tree; the data binding below is
// hand-written in wireBoard because the designer's binding generator
// cannot express it (run-time lanes, filter fields, transition moves).
//
// The board is one person's watch over running mci tickets: four lanes
// whose arrangement they own, a filter bar with saved filters, and
// drag-and-drop moves along the workflow's legal edges.
type Board struct {
	*core.BaseWidget

	// OnOpen fires with the ticket id and kind when the person asks for the
	// Tickets page from the ticket dialog. The shell wires it to that page
	// through the same path the chat's tickets drawer uses. While it is nil
	// the dialog offers no such button.
	OnOpen func(id, kind string)

	// ticket is the dialog a clicked card opens (board_ticket.go), nil
	// until the first one.
	ticket *BoardTicket

	src         *gqlsource.Source
	adapter     *gqlsource.KanbanAdapter
	moves       *gqlsource.KanbanTransitionMoves
	states      *gqlsource.WorkflowStateIDs
	transitions *gqlsource.TransitionOptions
	colOptions  *gqlsource.ColumnOptions
	// extras holds what the anchor row lacks: tiers and children counts,
	// one request per board reload (ticketboard.Extras).
	extras *ticketboard.Extras
	// The extras bookkeeping, all on the UI goroutine (the source
	// publishes its changes, and lands its pages, from Poll):
	// extrasFetches is the adapter's settled-fetch count pollExtras last
	// saw. extrasStale records that the tickets changed since the last
	// extras request, so the reload's one request asks again even for an
	// unchanged set. scopeKey is the lane scope last handed to the
	// source; until there is one the lanes are unknown and the held rows
	// are not the board's. scopeOwn counts the changes the page's own lane
	// scope has queued (setScope) and the source has not yet published,
	// and extrasFrom is the fetch count when the latest one reached the
	// adapter: rows from fetches up to it predate the scope, so they are
	// never asked after, and the scope's change does not mark extras
	// stale.
	extrasFetches uint64
	extrasFrom    uint64
	extrasStale   bool
	scopeOwn      int
	scopeKey      string

	// statesSet guards the vocabulary and the first-run lanes: the
	// server's workflow states are applied once, when they arrive. A
	// person's saved layout, or an edit in the lane editor, wins over
	// the first-run lanes (the board ignores SetColumns after either).
	statesSet bool
	// kindOptsSet, assigneeOptsSet and stateOptsSet guard the choice
	// options: each field's list is set once, when its cache arrives.
	kindOptsSet     bool
	assigneeOptsSet bool
	stateOptsSet    bool

	// clock reports now for the lane-scope age cutoff; nil means
	// time.Now. Tests and shots replace it with a fixed clock so the
	// cutoff never depends on the wall clock.
	clock func() time.Time
	// scopeHour is the hour refreshLaneScope last ran for: a capped
	// lane's cutoff is the hour, so the page re-runs the scope when the
	// hour turns (checked in the per-frame pump) and never otherwise.
	scopeHour time.Time
	// cardMinute is the minute the cards' relative times were last read
	// for: the page re-projects the held rows when the minute turns
	// (checked in the per-frame pump), so "12m" becomes "13m" with no
	// request, and never otherwise.
	cardMinute time.Time
}

// BoardTicketsDataset binds Board1 to the tickets query. It carries the
// same relation information the Tickets dataset gives for assignee and
// state, so a rule on state.name or assignee.name reaches the server by
// label. There is no fixed state filter: which states are served follows
// from the lanes (the adapter's lane values), not from this dataset.
// updatedAt rides along so a capped lane's age rule knows when each
// ticket's row last changed, and the state's category, state type and
// turn ride along so each card's badge takes its state's tone
// (ticketboard.StateTone). The parent's title rides along for the
// Parent card field.
var BoardTicketsDataset = models.Dataset{
	Name:   "board",
	Target: "Board1",
	Op:     ops.TableQuery{Field: "tickets"},
	Columns: []models.ColumnBinding{
		{Field: "kind"},
		{Field: "title"},
		{Field: "state.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "workflowStates", LabelField: "name", FKField: "stateId"}, Dropdown: "options"},
		{Field: "state.category"},
		{Field: "state.stateType"},
		{Field: "state.turn"},
		{Field: "assignee.name", FilterSource: &models.ColumnFilterSource{Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "assigneeId"}, Dropdown: "options"},
		{Field: "parentId"},
		{Field: "parent.title"},
		{Field: "createdAt"},
		{Field: "updatedAt"},
	},
}

// Board filter-field positions: the "column" indices the board's filter
// interfaces speak of.
const (
	boardFieldKind = iota
	boardFieldName
	boardFieldState
	boardFieldAssignee
	boardFieldCreated
)

// Board column-option positions: the per-field option cache slots.
const (
	boardOptKind = iota
	boardOptAssignee
	boardOptState
)

// NewBoard constructs a Board: seeds the base widget, runs Build() to
// install the designer-defined layout, then wires the data binding.
func NewBoard() *Board {
	board := &Board{BaseWidget: core.NewBaseWidget("board")}
	board.Hints.StretchH, board.Hints.StretchV = 1, 1
	board.Build()
	board.wireBoard()
	return board
}

// wireBoard binds Board1 to the tickets query. The Kanban widget exposes
// no designer-mode hook (unlike the Tree's Designer.InDesigner), so this
// stays out of Build(): the designer owns the tree in board.glimmer.go
// and never runs this, while every constructed Board does.
func (board *Board) wireBoard() {
	if board == nil {
		return
	}
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil {
		return
	}
	cfg := appsettings.Load()
	// The watch context is cancellable and its cancel is registered on the
	// page, so FireUnmount (a permanent RemoveChild) ends the board's server
	// subscriptions and the goroutines they feed. context.Background() cannot
	// be cancelled, so those outlived the page — and each shell rebuild
	// added a fresh set. This is the shape the generator emits into every
	// page's bindData (app/models/datasetio); the board is hand-written
	// because the designer cannot express its lanes, not because it is
	// allowed a different lifetime.
	ctx, cancel := context.WithCancel(context.Background())
	board.AddUnmountCancel(cancel)

	// Source. A dataset over the tickets query with no fixed state
	// filter; token and auth-failure functions as on Tickets.
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), BoardTicketsDataset, gqlsource.FieldsFromNames(BoardTicketsDataset.Fields()))
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)
	board.src = src

	// Cards. The adapter projects rows onto cards; DecorateCard finishes
	// each card from the ticket's kind (icon and icon label) and state
	// (badge and its tone), which no plain field read resolves. The mapping's list
	// slots read flat fields only, so the nested assignee name would not
	// project through AssigneesField; it is finished here from the dotted
	// path, the way the mapping reads the title.
	adapter := gqlsource.NewKanbanAdapter(src, inputs.KanbanCardMapping{
		TitleField:  "title",
		ColumnField: "state.name",
	})
	// The adapter reads a card's age from when its row last changed, so a
	// lane's Days-shown cap hides done tickets the server still returns.
	adapter.SetAgeField("updatedAt")
	// The card fields' values (ticketboard.CardValues) read their
	// relative times against the adapter's clock, the one the age caps
	// read. Tier and Progress come from the extras cache, asked once per
	// settled board reload for every held row (pollExtras); the decorator
	// only reads it. Every change the tickets source publishes refetches
	// the adapter (it subscribed first): the page's own lane scope is
	// noted as the point the held rows start to be the board's, any other
	// change marks the extras stale, since a child's state can change
	// without its parent's row changing.
	board.extras = ticketboard.NewExtras(cfg.ServerURL, func() string { return appsettings.Load().DataToken() }, authstate.Fail, nil)
	src.Changes().Subscribe(func(data.Change[data.Row]) {
		if board.scopeOwn > 0 {
			board.scopeOwn--
			board.extrasFrom = adapter.Fetches()
			return
		}
		board.extrasStale = true
	})
	adapter.SetCardDecorator(func(record map[string]any, card *inputs.KanbanCard) {
		ticketboard.DecorateCard(record, card, adapter.CurrentTime(), board.extras)
		if len(card.Assignees) == 0 {
			if name := gqlsource.FormatRecordValue(record, "assignee.name"); name != "" {
				card.Assignees = []string{name}
			}
		}
	})
	board.adapter = adapter

	// Vocabulary and first-run lanes, over every kind. When the states
	// arrive the board gets the full value vocabulary and the first-run
	// lanes; a person's saved layout replaces what is shown.
	states := gqlsource.NewWorkflowStateIDsForKinds(cfg.ServerURL, cfg.DataToken(), nil, nil)
	board.states = states

	// Card fields: the ticket board's vocabulary; Changed, Tier and
	// Progress show by default.
	kb.SetCardFields(ticketboard.CardFields())

	// A person's lanes.
	kb.SetLayoutStore(savedfilters.ForBoardLayout(cfg, "pages.Board/Board1"))
	// Lane edits re-scope the tickets query to the states the shown
	// lanes collect.
	kb.SubscribeLayoutChanged(func(inputs.KanbanLayout) {
		board.refreshLaneScope()
	})

	// Filter fields, in band order.
	kb.SetFilterFields([]inputs.KanbanFilterField{
		{Ref: "kind", Title: "Kind", Kind: inputs.FilterKindEnum},
		{Ref: "title", Title: "Name", Kind: inputs.FilterKindText},
		{Ref: "state.name", Title: "State", Kind: inputs.FilterKindEnum},
		{Ref: "assignee.name", Title: "Assignee", Kind: inputs.FilterKindEnum},
		{Ref: "createdAt", Title: "Created", Kind: inputs.FilterKindDate},
	})

	// Choice options: kind labels read like the Tickets tree's, the
	// assignee list comes from the column-options cache, the state list
	// from the vocabulary. Each is set once, when its cache arrives.
	board.colOptions = gqlsource.NewColumnOptions(cfg.ServerURL, cfg.DataToken(), nil, map[int]gqlsource.ColumnOptionSpec{
		boardOptKind:     {Kind: gqlsource.OptionsDistinct, Table: "tickets", Field: "kind"},
		boardOptAssignee: {Kind: gqlsource.OptionsRelation, Table: "users", Field: "name", Fallback: "email", FKTable: "tickets", FKField: "assigneeId"},
		boardOptState:    {Kind: gqlsource.OptionsRelation, Table: "workflowStates", Field: "name", FKTable: "tickets", FKField: "stateId"},
	})
	src.SetRelationLabels(board.colOptions)
	go board.colOptions.PrefetchWhen(ctx, src.Activated())

	// Saved filters.
	kb.SetSavedFilters(savedfilters.ForTree(cfg, "pages.Board/Board1"))

	// Moves. Transition moves guide each drag to the legal edges out of
	// the card's state and persist a drop as a stateId write; a refusal
	// surfaces in the page's alert.
	transitions := gqlsource.NewTransitionOptions(cfg.ServerURL, cfg.DataToken(), nil)
	board.transitions = transitions
	moves := gqlsource.NewKanbanTransitionMoves(adapter, transitions, src.Update)
	board.moves = moves
	kb.SetMoveSource(moves)
	moves.SubscribeMoveError(func(e gqlsource.KanbanMoveError) {
		board.reportBoardWriteError(e.Title, e.Err)
	})

	// Bind and pump. One page Update per frame pumps the adapter's and
	// the moves' Poll, the two Drains and the extras; each does nothing
	// when nothing arrived. OnAppear activates the source; Watch follows it.
	kb.SetSource(adapter)
	board.OnUpdate = func() {
		adapter.Poll()
		moves.Poll()
		board.pollStates()
		transitions.Drain()
		board.pumpFilterOptions()
		board.pollScopeHour()
		board.pollCardMinute()
		board.pollExtras()
	}
	kb.OnAppear = func() { src.Activate() }
	go src.Watch(ctx)
}

// pollStates publishes the vocabulary and the first-run lanes once the
// workflow states arrive: every state name with its display label, and
// the four default lanes collecting them. Reading States starts the
// background fetch on the first call, so the poll both kicks it and
// applies it; a saved layout showing already (or arriving later) wins
// over these first-run lanes.
func (board *Board) pollStates() {
	if board == nil || board.statesSet {
		return
	}
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil || board.states == nil {
		return
	}
	states := board.states.States()
	if states == nil {
		return
	}
	board.statesSet = true
	kb.SetValues(ticketboard.Values(states))
	kb.SetColumns(ticketboard.DefaultLanes(states))
	board.setStateOptions(states)
	board.refreshLaneScope()
}

// refreshLaneScope narrows the tickets query to the states the shown
// lanes collect: which states are fetched follows from the lanes, not
// from a fixed filter. A state name shared by several kinds contributes
// every id behind it; a lane with no values of its own (nil) collects
// its key. States whose lane caps how long they are shown (Days shown)
// are asked for only where updatedAt is on or after the on-the-hour
// cutoff — the server never sends old done tickets at all — joined under
// _or with the uncapped states' plain _in clause. With no caps the filter
// is exactly that one _in clause. Until the states arrive there is
// nothing to narrow by and the filter stays off. Runs on the UI
// goroutine, like every lane change that triggers it.
func (board *Board) refreshLaneScope() {
	if board == nil || board.src == nil || board.states == nil {
		return
	}
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil {
		return
	}
	states := board.states.States()
	if states == nil {
		return
	}
	collected := map[string]bool{}
	daysByValue := map[string]int{}
	for _, col := range kb.Columns() {
		if col.Values == nil {
			collected[string(col.Key)] = true
			daysByValue[string(col.Key)] = col.MaxAgeDays
			continue
		}
		for _, v := range col.Values {
			collected[string(v)] = true
			daysByValue[string(v)] = col.MaxAgeDays
		}
	}
	var plain []string
	capped := map[int][]string{}
	for _, st := range states {
		if st.Name == "" || !collected[st.Name] {
			continue
		}
		if d := daysByValue[st.Name]; d > 0 {
			capped[d] = append(capped[d], st.ID)
		} else {
			plain = append(plain, st.ID)
		}
	}
	sort.Strings(plain)
	if len(capped) == 0 {
		board.setScope(map[string]any{"stateId": map[string]any{"_in": plain}})
		return
	}
	days := make([]int, 0, len(capped))
	for d := range capped {
		days = append(days, d)
	}
	sort.Ints(days)
	now := board.scopeNow().UTC().Truncate(time.Hour)
	var clauses []any
	if len(plain) > 0 {
		clauses = append(clauses, map[string]any{"stateId": map[string]any{"_in": plain}})
	}
	for _, d := range days {
		ids := append([]string(nil), capped[d]...)
		sort.Strings(ids)
		cutoff := now.Add(-time.Duration(d) * 24 * time.Hour).Format(time.RFC3339)
		clauses = append(clauses, map[string]any{"_and": []any{
			map[string]any{"stateId": map[string]any{"_in": ids}},
			map[string]any{"updatedAt": map[string]any{"_gte": cutoff}},
		}})
	}
	if len(clauses) == 1 {
		board.setScope(clauses[0].(map[string]any))
		return
	}
	board.setScope(map[string]any{"_or": clauses})
}

// setScope hands the lane scope to the tickets source. When the scope
// differs from the last one and the source is active — so SetFilter
// queues one change, published on the source's next Poll — it first
// counts that change as the page's own (scopeOwn): until it reaches the
// adapter the held rows predate the scope and the extras wait, and the
// change itself does not mark them stale. The page builds every scope
// the same way, so its encoding differs exactly when SetFilter's
// comparison does.
func (board *Board) setScope(filter map[string]any) {
	if key, err := json.Marshal(filter); err == nil && string(key) != board.scopeKey {
		board.scopeKey = string(key)
		select {
		case <-board.src.Activated():
			board.scopeOwn++
		default:
		}
	}
	board.src.SetFilter(filter)
}

// scopeNow reports the current time for the lane-scope age cutoff: the
// clock the tests and shots pin, or the wall clock.
func (board *Board) scopeNow() time.Time {
	if board != nil && board.clock != nil {
		return board.clock()
	}
	return time.Now()
}

// pollScopeHour re-runs refreshLaneScope when the hour changes: a capped
// lane's cutoff is the hour, so a board left open narrows its tickets
// request as the hour turns. Within an hour the stored hour matches and
// nothing runs — an unchanged filter would be a no-op anyway — so the
// page still goes idle.
func (board *Board) pollScopeHour() {
	if board == nil {
		return
	}
	h := board.scopeNow().UTC().Truncate(time.Hour)
	if h.Equal(board.scopeHour) {
		return
	}
	board.scopeHour = h
	board.refreshLaneScope()
}

// pollCardMinute re-projects the held rows when the minute changes, so a
// card's relative times (Changed, Created) stay current on a board left
// open: one ChangeReload through the decorator, no request. The minute is
// the adapter's clock's, the one the decorator reads. The first frame
// only records the minute — the first fetch reads the times fresh — and
// within a minute nothing runs, so the page still goes idle.
func (board *Board) pollCardMinute() {
	if board == nil || board.adapter == nil {
		return
	}
	m := board.adapter.CurrentTime().UTC().Truncate(time.Minute)
	if m.Equal(board.cardMinute) {
		return
	}
	first := board.cardMinute.IsZero()
	board.cardMinute = m
	if !first {
		board.adapter.Reproject()
	}
}

// pollExtras keeps the cards' tier and progress current. After each
// settled adapter fetch (KanbanAdapter.Fetches) it hands Extras the held
// rows' ids by kind — a new set sends the reload's one extras request —
// and when the tickets changed since and the set is unchanged, it calls
// Refresh instead, since a child's state can change without its parent
// changing. Refresh waits for the reload to land so the reload's ids and
// the refresh share one request. Rows fetched before the lane scope
// reached the adapter (setScope) are not the board's — the first,
// unscoped walk of a page load holds tickets no lane shows — so they are
// never asked after: a page load makes one extras request, for the
// scoped rows. When answers arrive it re-projects the held rows (no
// tickets request). With no fetch landed and nothing arrived it does
// nothing, so the page still goes idle.
func (board *Board) pollExtras() {
	if board == nil || board.adapter == nil || board.extras == nil {
		return
	}
	if n := board.adapter.Fetches(); n != board.extrasFetches {
		board.extrasFetches = n
		if board.scopeKey != "" && board.scopeOwn == 0 && n > board.extrasFrom {
			ids := map[string][]string{}
			for _, r := range board.adapter.HeldRows() {
				kind := tickets.NormalizeKind(r.Record)
				ids[kind] = append(ids[kind], string(r.Key))
			}
			asked := board.extras.Want(ids)
			if board.extrasStale && !asked {
				board.extras.Refresh()
			}
			board.extrasStale = false
		}
	}
	if board.extras.Drain() {
		board.adapter.Reproject()
	}
}

// pumpFilterOptions sets each choice field's options once its cache is
// ready: the kind list from the column-options cache (labelled like the
// Tickets tree), the assignee list from the same cache, the state list
// from the vocabulary at applyStates.
func (board *Board) pumpFilterOptions() {
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil || board.colOptions == nil {
		return
	}
	if !board.kindOptsSet {
		if opts := board.colOptions.FilterOptions(boardOptKind); len(opts) > 0 {
			// The query compares the stored kind, so the value stays
			// the slug while only the label reads as the user's word.
			kb.SetFilterFieldOptions("kind", kindFilterOptions(gqlsource.ComboOptions(opts)))
			board.kindOptsSet = true
		}
	}
	if !board.assigneeOptsSet {
		if opts := board.colOptions.FilterOptions(boardOptAssignee); len(opts) > 0 {
			kb.SetFilterFieldOptions("assignee.name", gqlsource.ComboOptions(opts))
			board.assigneeOptsSet = true
		}
	}
}

// setStateOptions sets the State field's options from the state
// vocabulary: every served state name with its display label.
func (board *Board) setStateOptions(states []gqlsource.WorkflowState) {
	if board.stateOptsSet {
		return
	}
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil {
		return
	}
	seen := map[string]bool{}
	var opts []inputs.ComboOption
	for _, st := range states {
		if st.Name == "" || seen[st.Name] {
			continue
		}
		seen[st.Name] = true
		opts = append(opts, inputs.ComboOption{Value: st.Name, Label: gqlsource.StateLabel(st.Name)})
	}
	if len(opts) == 0 {
		return
	}
	kb.SetFilterFieldOptions("state.name", opts)
	board.stateOptsSet = true
}

// reportBoardWriteError shows a refused move in the page's alert: the
// card's title and the refusal, replacing whatever the alert showed
// before — the same surface the Tickets page gives row write failures.
func (board *Board) reportBoardWriteError(title string, err error) {
	alert, _ := core.FindByID(board, "board-alert").(*inputs.NotificationList)
	if alert == nil || err == nil {
		return
	}
	msg := err.Error()
	if strings.TrimSpace(title) != "" {
		msg = title + ": " + msg
	}
	alert.ShowError(msg)
}

// viewKanbanSVG is the official Material Symbols view_kanban glyph
// (Apache 2.0, © Google LLC), registered here because the curated set
// garnish builds against does not ship it yet. No drawing code: the path
// below is the published glyph, white-filled like the set's masks so the
// theme tints it.
func init() {
	const name = "view_kanban"
	if material.Get(name, 24) != nil {
		return
	}
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M5 21q-.825 0-1.412-.587T3 19V5q0-.825.588-1.412T5 3h14q.825 0 1.413.588T21 5v14q0 .825-.587 1.413T19 21zm2-4h2V7H7zm8-2h2V7h-2zm-4-3h2V7h-2z" fill="white"/></svg>`
	_ = material.Register(name, []byte(svg))
}
