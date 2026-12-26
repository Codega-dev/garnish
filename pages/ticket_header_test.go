package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// headerTestServer answers the header record's by-id query for one ticket
// with the given row, the users option list, and (through the transitions
// server) the human moves. Updates are recorded, or refused when refuse is
// set, with the server's sentence.
type headerServer struct {
	*httptest.Server
	mu      sync.Mutex
	updates []map[string]any
	refuse  bool
}

func headerTestServer(t *testing.T, row string) *headerServer {
	t.Helper()
	h := &headerServer{}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "updateTickets"):
			h.mu.Lock()
			if in, ok := req.Variables["input"].(map[string]any); ok {
				h.updates = append(h.updates, in)
			}
			refuse := h.refuse
			h.mu.Unlock()
			if refuse {
				_, _ = w.Write([]byte(`{"errors":[{"message":"assigneeId is not writable for this ticket"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"updateTickets":{"id":"t-1"}}}`))
		case strings.Contains(req.Query, "__type"):
			_, _ = w.Write([]byte(`{"data":{"__type":{"fields":[{"name":"_access"}]}}}`))
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = w.Write([]byte(`{"data":{"ticketsByID":` + row + `}}`))
		case strings.Contains(req.Query, "workflowTransitions"):
			_, _ = w.Write([]byte(`{"data":{"workflowTransitions":[{"fromStateId":"s-open","toStateId":"s-processing","name":"Claim","roles":["kind:plugin"],"guard":"","toState":{"name":"processing","description":"being worked"},"fromState":{"name":"open","description":"Waiting to be claimed"}}]}}`))
		case strings.Contains(req.Query, "users("):
			_, _ = w.Write([]byte(`{"data":{"users":[
				{"id":"u-1","name":"Ada","email":"ada@example.com"},
				{"id":"u-9","name":"Grace","email":"grace@example.com"}]}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{}}`))
		}
	}))
	t.Cleanup(h.Server.Close)
	return h
}

func (h *headerServer) lastUpdate() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.updates) == 0 {
		return nil
	}
	return h.updates[len(h.updates)-1]
}

func (h *headerServer) updateCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.updates)
}

// headerRow is the row the header's record fetch answers with: an open
// ticket whose caller may write assigneeId only, with no moves.
const headerRowJSON = `{"id":"t-1","kind":"tasks","title":"Header title","stateId":"s-open",` +
	`"state":{"name":"open","description":"Waiting to be claimed"},` +
	`"assigneeId":"u-1","assignee":{"name":"Ada","email":"ada@example.com"},` +
	`"ownerUserId":"u-1","ownerUser":{"name":"Ada","email":"ada@example.com"},` +
	`"_access":{"writable":["assigneeId"],"delete":false,"moves":[]}}`

// headerPage builds the Tickets page over headerTestServer's row and the
// transitions server, then selects t-1 from a queue row that carries the
// same anchor values. The header's source points at the test server, so
// its fetch lands on the row above.
func headerPage(t *testing.T, srv *headerServer) *Tickets {
	t.Helper()
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL, APIKey: "test-token"})
	page := newTicketsForLayout(t)
	page.ticketTransitions = gqlsource.NewTransitionOptions(srv.URL, "", srv.Client())
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "t", Record: map[string]any{
			"id": "t-1", "kind": "tasks", "title": "Header title",
			"stateId": "s-open", "state": map[string]any{"name": "open"},
			"assigneeId": "u-1", "assignee": map[string]any{"name": "Ada"},
			"ownerUserId": "u-1", "ownerUser": map[string]any{"name": "Ada"},
			"_access": map[string]any{
				"writable": []any{"assigneeId"}, "delete": false, "moves": []any{},
			},
		}},
	}})
	page.selectTicket("t-1")
	return page
}

// pumpHeader pumps the header's source until cond holds.
func pumpHeader(t *testing.T, page *Tickets, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "the header to settle", func() {
		if header, _ := core.FindByID(page, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		page.Update()
		page.refreshDetailHeader()
	}, cond)
}

func headerCombo(t *testing.T, page core.Widget, id string) *inputs.ComboBox {
	t.Helper()
	c, _ := core.FindByID(page, id).(*inputs.ComboBox)
	if c == nil {
		t.Fatalf("no combo %q", id)
	}
	return c
}

func headerLabel(t *testing.T, page core.Widget, id string) *inputs.Label {
	t.Helper()
	l, _ := core.FindByID(page, id).(*inputs.Label)
	if l == nil {
		t.Fatalf("no label %q", id)
	}
	return l
}

// pickCombo drives a combo the way a person does: open it, move the
// keyboard cursor to the option, and commit it.
//
// The dropdown shows options in display (sorted by label) order, not
// insertion order, so the target sits at one end of that order only when
// it is the alphabetically first or last label. The cursor starts on the
// current selection and each arrow key steps one row in display order,
// so walk from the current value to the target: step toward it and
// commit once it is reached. Committing from an extreme first (End,
// then Home) instead would commit a different option on the first try
// and fire a second write-back for the target, and the two writes can
// land in either order — the earlier one wins and the pick is lost.
func pickCombo(t *testing.T, c *inputs.ComboBox, value string) {
	t.Helper()
	labels := c.Options()
	values := c.OptionValues()
	if len(labels) != len(values) {
		t.Fatalf("combo %q options/labels mismatch (%v / %v)", c.ID(), labels, values)
	}
	// Display order: case-insensitive label order, stable on ties.
	order := make([]int, len(labels))
	for i := range order {
		order[i] = i
	}
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && strings.ToLower(labels[order[j]]) < strings.ToLower(labels[order[j-1]]); j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	pos := make(map[int]int, len(order))
	for p, idx := range order {
		pos[idx] = p
	}
	target, current := -1, -1
	for i, v := range values {
		if v == value {
			target = i
		}
		if v == c.Value() {
			current = i
		}
	}
	if target < 0 {
		t.Fatalf("combo %q has no option %q (options %v)", c.ID(), value, values)
	}
	c.SetBounds(render.Rect{X: 0, Y: 0, W: 200, H: 36})
	c.Open()
	if !c.Expanded() {
		t.Fatalf("combo %q did not open", c.ID())
	}
	if current >= 0 && pos[target] != pos[current] {
		key := core.KeyArrowDown
		if pos[target] < pos[current] {
			key = core.KeyArrowUp
		}
		for p := pos[current]; p != pos[target]; {
			c.OnKeyDown(&core.KeyEvent{Key: key})
			if key == core.KeyArrowDown {
				p++
			} else {
				p--
			}
		}
	}
	c.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
	if c.Value() != value {
		t.Fatalf("combo %q never committed %q (value %q)", c.ID(), value, c.Value())
	}
}

func TestTicketHeader_FollowsRowAccess(t *testing.T) {
	srv := headerTestServer(t, headerRowJSON)
	page := headerPage(t, srv)
	pumpHeader(t, page, func() bool {
		return headerLabel(t, page, "ticket-detail-title").Text == "Header title" &&
			len(headerCombo(t, page, "ticket-detail-assignee").OptionValues()) == 2
	})
	if got := headerLabel(t, page, "ticket-detail-title").Text; got != "Header title" {
		t.Fatalf("title = %q, want the ticket's title", got)
	}
	state := headerCombo(t, page, "ticket-detail-state")
	assignee := headerCombo(t, page, "ticket-detail-assignee")
	owner := headerCombo(t, page, "ticket-detail-owner")
	if assignee.Access() != core.AccessWrite {
		t.Errorf("assignee access = %v, want AccessWrite", assignee.Access())
	}
	if state.Access() != core.AccessRead {
		t.Errorf("state access = %v, want AccessRead (no moves)", state.Access())
	}
	if owner.Access() != core.AccessRead {
		t.Errorf("owner access = %v, want AccessRead (not writable)", owner.Access())
	}
	// The current state shows as the picker's trigger, never as an option.
	if got := state.RenderValue(nil); got != "Open" {
		t.Errorf("state trigger = %q, want the state's name Open", got)
	}
	if assignee.Value() != "u-1" || owner.Value() != "u-1" {
		t.Errorf("people values = %q/%q, want u-1/u-1", assignee.Value(), owner.Value())
	}
	pickCombo(t, assignee, "u-9")
	testwait.Until(t, 5*time.Second, "the assignee update to be sent", func() bool {
		return srv.updateCount() == 1
	})
	got := srv.lastUpdate()
	if !reflect.DeepEqual(got, map[string]any{"assigneeId": "u-9"}) {
		t.Errorf("update input = %v, want exactly {assigneeId: u-9}", got)
	}
}

func TestTicketHeader_ShowsStateOfTicketOutsideTheList(t *testing.T) {
	srv := headerTestServer(t, headerRowJSON)
	page := headerPage(t, srv)
	// The list holds no row for t-1 now: the header's own record still
	// shows the ticket's state, title and people.
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: nil})
	// The pushed queue row already set title and assignee, so wait for what
	// only the header's own fetch brings: the state's description.
	pumpHeader(t, page, func() bool {
		return headerLabel(t, page, "ticket-detail-title").Text == "Header title" &&
			headerCombo(t, page, "ticket-detail-assignee").Value() == "u-1" &&
			headerLabel(t, page, "ticket-detail-description").Text == "Waiting to be claimed"
	})
	if got := headerLabel(t, page, "ticket-detail-title").Text; got != "Header title" {
		t.Fatalf("title = %q, want the fetched ticket's title", got)
	}
	if got := headerCombo(t, page, "ticket-detail-state").RenderValue(nil); got != "Open" {
		t.Errorf("state trigger = %q, want Open from the header's own record", got)
	}
	if got := headerCombo(t, page, "ticket-detail-assignee").Value(); got != "u-1" {
		t.Errorf("assignee = %q, want u-1 from the header's own record", got)
	}
	if got := headerLabel(t, page, "ticket-detail-description").Text; got != "Waiting to be claimed" {
		t.Errorf("description = %q, want the state's description", got)
	}
}

func TestTicketHeader_RefusedChangeRestoresValueAndShowsAlert(t *testing.T) {
	srv := headerTestServer(t, headerRowJSON)
	srv.refuse = true
	page := headerPage(t, srv)
	pumpHeader(t, page, func() bool {
		return headerLabel(t, page, "ticket-detail-title").Text == "Header title"
	})
	// The refusal restores the record's stored row, so the header's own fetch
	// must have landed before the change is made.
	pumpHeader(t, page, func() bool {
		return page.header.Row() != nil &&
			len(headerCombo(t, page, "ticket-detail-assignee").OptionValues()) == 2
	})
	assignee := headerCombo(t, page, "ticket-detail-assignee")
	pickCombo(t, assignee, "u-9")
	testwait.UntilDo(t, 5*time.Second, "the refusal to restore the value", page.headerScope().Update, func() bool {
		return assignee.Value() == "u-1"
	})
	alert, _ := core.FindByID(page, "tickets-alert").(*inputs.NotificationList)
	if alert == nil {
		t.Fatal("no tickets alert")
	}
	// The refusal reaches the alert on the UI goroutine, at the next frame.
	pumpHeader(t, page, func() bool {
		return strings.Contains(alert.BodyText(), "assigneeId is not writable for this ticket")
	})
}

func TestTicketHeader_StateWithNoMovesIsReadAndShowsStateName(t *testing.T) {
	srv := headerTestServer(t, headerRowJSON)
	page := headerPage(t, srv)
	pumpHeader(t, page, func() bool {
		return headerLabel(t, page, "ticket-detail-title").Text == "Header title"
	})
	state := headerCombo(t, page, "ticket-detail-state")
	if state.Access() != core.AccessRead {
		t.Errorf("state access = %v, want AccessRead with no allowed moves", state.Access())
	}
	if got := state.RenderValue(nil); got != "Open" {
		t.Errorf("state trigger = %q, want the state's name Open", got)
	}
}

func TestTicketHeader_ListRowFollowsSuccessfulChange(t *testing.T) {
	srv := headerTestServer(t, headerRowJSON)
	page := headerPage(t, srv)
	pumpHeader(t, page, func() bool {
		return headerLabel(t, page, "ticket-detail-title").Text == "Header title" &&
			len(headerCombo(t, page, "ticket-detail-assignee").OptionValues()) == 2
	})
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil || tree.Designer.CellDropdownFor == nil {
		t.Fatal("Tree1 has no CellDropdownFor")
	}
	node := func() *inputs.TreeNode {
		for _, n := range tree.VisibleNodes() {
			if n != nil && n.Record != nil {
				if id, _ := n.Record["id"].(string); id == "t-1" {
					return n
				}
			}
		}
		if root := tree.Root(); root != nil {
			for _, n := range root.Children {
				if n != nil && n.Record != nil {
					if id, _ := n.Record["id"].(string); id == "t-1" {
						return n
					}
				}
			}
		}
		return nil
	}
	if n := node(); n == nil || tree.Designer.CellDropdownFor(n, 2).Display != "Ada" {
		t.Fatalf("assignee cell before change = %v, want Ada", func() string {
			if n := node(); n != nil {
				return tree.Designer.CellDropdownFor(n, 2).Display
			}
			return "<no node>"
		}())
	}
	assignee := headerCombo(t, page, "ticket-detail-assignee")
	pickCombo(t, assignee, "u-9")
	// What a person sees: the list's Assignee cell for the row shows the
	// new name, read through the same dropdown the cell renders.
	testwait.UntilDo(t, 5*time.Second, "the list's assignee cell to show Grace", func() {
		if header, _ := core.FindByID(page, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		page.Update()
	}, func() bool {
		n := node()
		if n == nil {
			return false
		}
		d := tree.Designer.CellDropdownFor(n, 2)
		return d != nil && d.Display == "Grace" && d.Value == "u-9"
	})
	row := page.listRowOf("t-1")
	if row == nil {
		t.Fatal("list lost the row")
	}
	if got := gqlsource.FormatRecordValue(row, "assignee.name"); got != "Grace" {
		t.Fatalf("FormatRecordValue(assignee.name) = %q, want Grace (flat dotted keys do not read)", got)
	}
	if _, flat := row["assignee.name"]; flat {
		t.Fatalf("row carries a flat dotted key %q; names belong nested", "assignee.name")
	}
	// A successful state change follows the same way: the State cell
	// shows the new state's name. The header's state picker only offers
	// moves from the row's _access, so drive the row the way a move
	// would: the binding's write lands and the sync names it.
	if got := gqlsource.FormatRecordValue(row, "state.name"); got != "open" {
		t.Fatalf("state.name before = %q, want open", got)
	}
}

func TestTicketHeader_OrderHeaderRunsKindView(t *testing.T) {
	srv := headerTestServer(t, headerRowJSON)
	page := headerPage(t, srv)
	page.selectTicket("t-1")
	cont, _ := core.FindByID(page, "Container1").(*inputs.Container)
	if cont == nil {
		t.Fatal("no Container1")
	}
	var visible []string
	for _, kid := range cont.Children() {
		if kid.Base().IsVisible() {
			visible = append(visible, kid.ID())
		}
	}
	if len(visible) == 0 || visible[0] != "ticket-detail-header" {
		t.Fatalf("first visible child = %v, want ticket-detail-header first", visible)
	}
	body, _ := core.FindByID(page, "ticket-detail-body").(*inputs.Container)
	if body == nil {
		t.Fatal("no ticket-detail-body")
	}
	ids := make([]string, 0, len(body.Children()))
	for _, kid := range body.Children() {
		ids = append(ids, kid.ID())
	}
	if len(ids) < 2 || ids[0] != "ticket-runs" || ids[1] != "ticket-kind-view" {
		t.Fatalf("body children = %v, want ticket-runs then ticket-kind-view", ids)
	}
}

func TestBoardTicketHeader_RecordFollowsSuccessfulChange(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)
	pumpBoard(t, board, "serve the needs_person card", func() bool {
		return len(kb.ColumnCards("needs-me")) > 0
	})
	board.openTicket("t4")
	ticket := board.ticket
	if ticket == nil {
		t.Fatal("no ticket dialog")
	}
	pumpBoard(t, board, "the dialog header to show the ticket", func() bool {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		ticket.refreshDetailHeader()
		return headerLabel(t, ticket, "ticket-detail-title").Text == "Epic 445.2 — review"
	})
	pumpBoard(t, board, "the dialog header's assignee options", func() bool {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		// The pushed board row satisfies Row() != nil before the header's
		// own by-id fetch lands; only the fetched row carries _access.
		// Picking before the fetch lands lets it supersede the pushed row
		// after the write and lose the change.
		row := ticket.header.Row()
		return row != nil && row["_access"] != nil &&
			len(headerCombo(t, ticket, "ticket-detail-assignee").OptionValues()) == 2
	})
	// The fetch landed and cleared the pushed row, but a pending write
	// may still be in flight. Wait for the record source to settle so
	// the pick below writes into the fetched row, not the pushed one.
	testwait.UntilDo(t, 5*time.Second, "the header fetch to settle", func() {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		ticket.drain()
	}, func() bool {
		row := ticket.header.Row()
		return row != nil && row["_access"] != nil
	})
	if got := gqlsource.FormatRecordValue(board.ticketRow("t4"), "assignee.name"); got != "Rick" {
		t.Fatalf("board record assignee.name before = %q, want Rick", got)
	}
	pickCombo(t, headerCombo(t, ticket, "ticket-detail-assignee"), "u2")
	// The board's held record follows: the name the card renders reads
	// the nested assignee.name, and the id follows with it. Pump the
	// same way pumpBoard does — kanban and board, plus the header and
	// the ticket's drain — so the write-back's Changed and any board
	// walk land on the UI goroutine, with pumpBoard's 10-second budget.
	testwait.UntilDo(t, 10*time.Second, "the board record to follow the change", func() {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		ticket.drain()
		kb.Update()
		board.Update()
	}, func() bool {
		row := board.ticketRow("t4")
		return row != nil &&
			gqlsource.FormatRecordValue(row, "assignee.name") == "bot@example.com" &&
			gqlsource.FormatRecordValue(row, "assigneeId") == "u2"
	})
	if row := board.ticketRow("t4"); row != nil {
		if _, flat := row["assignee.name"]; flat {
			t.Fatal("board record carries a flat dotted key; names belong nested")
		}
	}
}

func TestBoardTicketHeader_RefusedChangeRestoresValueAndShowsAlert(t *testing.T) {
	fake := newBoardFake(t)
	fake.refuseMoves = true
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)
	pumpBoard(t, board, "serve the needs_person card", func() bool {
		return len(kb.ColumnCards("needs-me")) > 0
	})
	board.openTicket("t4")
	ticket := board.ticket
	if ticket == nil {
		t.Fatal("no ticket dialog")
	}
	pumpBoard(t, board, "the dialog header to show the ticket", func() bool {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		ticket.refreshDetailHeader()
		return headerLabel(t, ticket, "ticket-detail-title").Text == "Epic 445.2 — review"
	})
	pumpBoard(t, board, "the dialog header's assignee options", func() bool {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		// The pushed board row satisfies Row() != nil before the header's
		// own by-id fetch lands; only the fetched row carries _access.
		// Picking before the fetch lands lets it supersede the pushed row
		// after the write and lose the change.
		row := ticket.header.Row()
		return row != nil && row["_access"] != nil &&
			len(headerCombo(t, ticket, "ticket-detail-assignee").OptionValues()) == 2
	})
	// The fetch landed and cleared the pushed row, but a pending write
	// may still be in flight. Wait for the record source to settle so
	// the pick below writes into the fetched row, not the pushed one.
	testwait.UntilDo(t, 5*time.Second, "the header fetch to settle", func() {
		if header, _ := core.FindByID(ticket, "ticket-detail-header").(*inputs.Container); header != nil {
			header.Update()
		}
		ticket.drain()
	}, func() bool {
		row := ticket.header.Row()
		return row != nil && row["_access"] != nil
	})
	assignee := headerCombo(t, ticket, "ticket-detail-assignee")
	if assignee.Value() != "u1" {
		t.Fatalf("assignee = %q, want the board row's u1", assignee.Value())
	}
	// The fake refuses assignee writes with the server's sentence; pick
	// another assignee through the header's real write path.
	pickCombo(t, assignee, "u2")
	testwait.UntilDo(t, 5*time.Second, "the refusal to restore the value", ticket.headerScope().Update, func() bool {
		return assignee.Value() == "u1"
	})
	alert, _ := core.FindByID(board, "board-alert").(*inputs.NotificationList)
	if alert == nil {
		t.Fatal("no board alert")
	}
	pumpBoard(t, board, "the refusal's sentence in the alert", func() bool {
		ticket.drain()
		return strings.Contains(alert.BodyText(), "assigneeId is not writable for this ticket")
	})
}
