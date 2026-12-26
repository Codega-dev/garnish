//go:build shots

package pages

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// shotTransitions serves the open state's guarded plugin Claim and a human
// Withdraw, which is what an open Task waits on in the live workflow. Every
// requested state gets the same two edges, each row naming the state it
// leaves.
func shotTransitions() *httptest.Server {
	const edges = `[
			{"toStateId":"s-processing","name":"Claim","roles":["kind:plugin"],
			 "guard":"v2:{\"op\":\"and\",\"args\":[{\"op\":\"eq\",\"ref\":\"links.blocked_by_open\",\"val\":\"0\",\"msg\":\"no unfinished ticket blocks it\"},{\"op\":\"eq\",\"ref\":\"ticket.repo_free\",\"val\":\"true\",\"msg\":\"the repo has no other plan running\"}]}",
			 "toState":{"name":"processing","description":"being worked"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-withdrawn","name":"Withdraw","roles":["kind:human"],"guard":"",
			 "toState":{"name":"withdrawn","description":"dropped"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}}]`
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables struct {
				S []string `json:"s"`
			} `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		rows := []map[string]any{}
		for _, id := range req.Variables.S {
			var out []map[string]any
			_ = json.Unmarshal([]byte(edges), &out)
			for _, row := range out {
				row["fromStateId"] = id
				rows = append(rows, row)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"workflowTransitions": rows}})
	}))
}

// shotTaskTitle and shotTaskDescription are the selected Task's anchor: the
// detail column's fetched row carries the same title and description, so the
// loaded view reads as one ticket.
const shotTaskTitle = "Add the detail column to the tickets page"
const shotTaskDescription = "The detail column sits beside the list and shows the ticket's state, what it waits for, its plan runs and its comments.\n\n" +
	"Plan\n1. Split the page into a list and a column.\n2. Show the state and the waiting line in a header.\n3. Mount the Runs table above the body."

// shotTaskDSL declares the Task kind's columns in the order the detail view
// shows them, so the shot demonstrates the schema-first field order.
const shotTaskDSL = `ticket Tasks {
  repo           text
  effort         text
  objective      text
  acceptance     text
  blocked_reason text
  closed_at      text
}
`

// shotTaskRowJSON answers the kind's by-id query: Rick owns the ticket as
// the list's Owner column shows, nobody holds the assignee seat, two long
// text fields lift into sections, and two empty fields fold.
func shotTaskRowJSON() string {
	row := map[string]any{
		"id":            "t-open",
		"kind":          "tasks",
		"title":         shotTaskTitle,
		"repo":          "garnish",
		"effort":        "S",
		"objective":     "The detail column sits beside the list and shows the ticket's state, what it waits for, its plan runs and its comments.",
		"acceptance":    "1. the list and the column share the page's selection\n2. the state and waiting lines read from the workflow\n3. the shot is committed",
		"description":   shotTaskDescription,
		"ownerUserId":   "u-rick",
		"ownerUser":     map[string]any{"name": "Rick", "email": "rick@example.com"},
		"assigneeId":    "u-rick",
		"assignee":      map[string]any{"name": "Rick", "email": "rick@example.com"},
		"createdAt":     "2026-10-27T09:40:00Z",
		"updatedAt":     "2026-12-10T16:05:00Z",
		"blockedReason": "",
	}
	payload, _ := json.Marshal(row)
	return `{"data":{"tasksByID":` + string(payload) + `}}`
}

// shotTaskFieldsJSON answers the kind type's introspection: the columns the
// row carries, in the server's order.
func shotTaskFieldsJSON() string {
	fields := []struct{ name, typ string }{
		{"repo", "String"},
		{"effort", "String"},
		{"objective", "String"},
		{"acceptance", "String"},
		{"blockedReason", "String"},
		{"closedAt", "DateTime"},
	}
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		parts = append(parts, fmt.Sprintf(`{"name":%q,"args":[],"type":{"name":%q,"kind":"SCALAR","ofType":null}}`, f.name, f.typ))
	}
	return strings.Join(parts, ",")
}

// shotTaskListTypeJSON renders the root list field's type wrapped the way
// the live server wraps it — NON_NULL > LIST > NON_NULL > OBJECT — cut to
// the nesting depth the introspection query asked for.
func shotTaskListTypeJSON(typeName string, depth int) string {
	levels := []struct{ kind, name string }{
		{"NON_NULL", ""},
		{"LIST", ""},
		{"NON_NULL", ""},
		{"OBJECT", typeName},
	}
	if depth > len(levels) {
		depth = len(levels)
	}
	if depth <= 0 {
		return fmt.Sprintf(`{"name":%q,"kind":"OBJECT","ofType":null}`, typeName)
	}
	name := func(n string) string {
		if n == "" {
			return "null"
		}
		return fmt.Sprintf("%q", n)
	}
	out := fmt.Sprintf(`{"name":%s,"kind":%q,"ofType":null}`, name(levels[depth-1].name), levels[depth-1].kind)
	for i := depth - 2; i >= 0; i-- {
		out = fmt.Sprintf(`{"name":%s,"kind":%q,"ofType":%s}`, name(levels[i].name), levels[i].kind, out)
	}
	return out
}

// shotTaskServer answers the detail column's live fetch offline: the root
// query's list field wrapped the way the live server wraps it, the kind
// type's fields, the shot's row, and the schema text at /schema/dsl. It
// lives for the process: a shot run is short.
func shotTaskServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/schema/dsl" {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, shotTaskDSL)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__schema"):
			depth := strings.Count(req.Query, "ofType")
			fmt.Fprintf(w, `{"data":{"__schema":{"queryType":{"fields":[`+
				`{"name":"tasks","type":%s},`+
				`{"name":"tasksByID","type":{"name":"Tasks","kind":"OBJECT","ofType":null}}]}}}}`,
				shotTaskListTypeJSON("Tasks", depth))
		case strings.Contains(req.Query, "__type"):
			if typeName, _ := req.Variables["t"].(string); typeName == "Tasks" {
				fmt.Fprintf(w, `{"data":{"__type":{"name":"Tasks","fields":[%s]}}}`, shotTaskFieldsJSON())
				return
			}
			fmt.Fprint(w, `{"data":{"__type":null}}`)
		case strings.Contains(req.Query, "tasksByID"):
			_, _ = io.WriteString(w, shotTaskRowJSON())
		case strings.Contains(req.Query, "users("):
			// The header's Assignee and Owner pickers read their
			// options from the users list, so the shot serves it.
			_, _ = io.WriteString(w, `{"data":{"users":[{"id":"u-rick","name":"Rick","email":"rick@example.com"},{"id":"u-grace","name":"Grace","email":"grace@example.com"}]}}`)
		default:
			fmt.Fprint(w, `{"data":{}}`)
		}
	}))
}

// shotDetailSettled reports whether the detail column has landed its fetched
// row: no loading skeleton, no error line, and the meta grid showing.
func shotDetailSettled(d *cards.TicketDetails) bool {
	skel, _ := core.FindByID(d, "td-loading").(*inputs.Skeleton)
	errBox, _ := core.FindByID(d, "td-error").(*inputs.Container)
	meta, _ := core.FindByID(d, "td-meta").(*inputs.Container)
	return (skel == nil || !skel.Base().IsVisible()) &&
		(errBox == nil || !errBox.Base().IsVisible()) &&
		(meta != nil && meta.Base().IsVisible())
}

// TicketsDetailShot is the Tickets page with static rows and one open Task
// selected: the detail column beside the list, its header with the title and
// the State, Assignee and Owner inputs, the state's description and waiting
// line, the Runs table above the body, Comments heading the thread, and the
// ticket's fetched fields and description loaded from a local server. It goes
// through the page's own selection and the panel's own setters; only the
// network is replaced by local servers.
func TicketsDetailShot() core.Widget {
	return ticketsDetailShot(false)
}

// TicketsDetailReadShot is TicketsDetailShot for a person whose `_access`
// gives the selected ticket no writable fields and no moves: the header
// still shows the title, the state's description and the waiting line, but
// State, Assignee and Owner all sit at read access.
func TicketsDetailReadShot() core.Widget {
	return ticketsDetailShot(true)
}

func ticketsDetailShot(readOnly bool) core.Widget {
	TicketViewSource = nil
	ticketChatAutoConnect = false
	page := NewTickets()

	srv := shotTransitions()
	page.ticketTransitions = gqlsource.NewTransitionOptions(srv.URL, "", srv.Client())

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	// Columns: Type (headerless kind icon, from Label), Name, Assignee,
	// Owner, State, Created At. The rows are data, fed through a slice
	// source so the list pages them like any other source.
	type shotTicket struct {
		id, kind, title, state, stateName, desc string
	}
	tree.SetSource(&inputs.SliceSource[shotTicket]{
		Items: []shotTicket{
			{"t-1", "requirements", "Filter suggests only tickets the table can show", "Needs Verification", "needs_verification", ""},
			{"t-open", "tasks", shotTaskTitle, "Open", "open", shotTaskDescription},
			{"t-3", "bugs", "Chat links open in the browser", "Done", "done", ""},
		},
		Key: func(t shotTicket) inputs.RowKey { return inputs.RowKey(t.id) },
		Row: func(t shotTicket) inputs.Row {
			record := map[string]any{"id": t.id, "kind": t.kind, "title": t.title, "description": t.desc,
				"stateId": "s-" + t.stateName, "state": map[string]any{"name": t.stateName},
				"assigneeId": "u-rick", "assignee": map[string]any{"name": "Rick", "email": "rick@example.com"},
				"ownerUserId": "u-rick", "ownerUser": map[string]any{"name": "Rick", "email": "rick@example.com"}}
			if readOnly && t.id == "t-open" {
				// The header's record reads the anchor row the list holds,
				// so the read-only `_access` rides on the row the list
				// already shows.
				record["_access"] = map[string]any{
					"writable": []any{}, "delete": false, "moves": []any{},
				}
			}
			return inputs.Row{Key: inputs.RowKey(t.id), Label: t.kind,
				Texts:  []string{t.kind, t.title, "", "Rick", t.state, "2026-10-27"},
				Record: record}
		},
	})
	var open *inputs.TreeNode
	for _, n := range tree.VisibleNodes() {
		if id, _ := n.Record["id"].(string); id == "t-open" {
			open = n
			break
		}
	}
	if open != nil {
		tree.Select(open)
	}
	page.selectTicket("t-open")
	cards.StageTicketRunsShot(page.runs, "t-open")
	// The detail column's background read answers from a local server, so the
	// shot settles on the loaded view offline: point the view at it, run the
	// fetch again, and pump the view's queue until the row has landed.
	srvDetail := shotTaskServer()
	if d, _ := core.FindByID(page, "ticket-details").(*cards.TicketDetails); d != nil {
		d.Client = func() *gql.Client { return gql.New(srvDetail.URL, "shot-key") }
		d.SetRecordID("")
		d.SetRow(open.Record)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			d.Update()
			if shotDetailSettled(d) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		for i := 0; i < 10; i++ {
			d.Update()
			time.Sleep(5 * time.Millisecond)
		}
	}
	// The thread shows the Discussion over the design's sample rows; the
	// card stays offline (autoconnect is off).
	page.ticketChat.Discussion().SetSource(inputs.NewSampleCommentSource(time.Now()))

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		page.refreshDetailHeader()
		if l, _ := core.FindByID(page, "ticket-detail-description").(*inputs.Label); l != nil && strings.Contains(l.Text, "Waiting to be claimed") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return page
}
