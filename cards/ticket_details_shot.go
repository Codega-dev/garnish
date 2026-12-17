//go:build shots

package cards

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
)

// shotDetailTitle is the shot's Epic-like ticket title: long enough that the
// wrapped title proves it is never cut off at the view's width.
const shotDetailTitle = "Ship the ticket detail view against the live schema, keep the pushed row visible while the background read runs, and report every failure with a Retry"

// shotDetailDSL declares the kind's columns in the order the view shows
// them, so the shot demonstrates the schema-first field order.
const shotDetailDSL = `ticket Epics {
  epic_number    text
  exec_tier      text
  repo           text
  objective      text
  acceptance     text
  blocked_reason text
  closed_at      text
}
`

// shotDetailRowJSON answers the kind's by-id query: an owner, an assignee
// whose name is empty, short fields, two long text fields, a
// multi-paragraph description, and two empty fields.
func shotDetailRowJSON() string {
	row := map[string]any{
		"id":         "d-1",
		"kind":       "epics",
		"title":      shotDetailTitle,
		"epicNumber": 1030,
		"execTier":   "tier-1",
		"repo":       "garnish",
		"objective":  "The detail view is the default bottom view for every ticket kind: the anchor's people and times render at once, then the kind's own fields follow the order the schema text declares.",
		"acceptance": "1. the diff builds\n2. the tests pass\n3. the shot is committed",
		"description": "# Epic 1030\n\n" +
			"The detail view reads the ticket's fields from the live schema and lays them out without a fixed column count.\n\n" +
			"## Notes\n\n" +
			"- short fields flow into as many columns as the width allows\n" +
			"- long text lifts into titled sections\n" +
			"- empty fields fold into one disclosure line",
		"ownerUser":     map[string]any{"name": "Rick Smith", "email": "rick@example.com"},
		"assignee":      map[string]any{"name": "", "email": "ada@example.com"},
		"createdAt":     "2026-10-27T09:40:00Z",
		"updatedAt":     "2026-12-10T16:05:00Z",
		"blockedReason": "",
	}
	payload, _ := json.Marshal(row)
	return `{"data":{"epicsByID":` + string(payload) + `}}`
}

// shotEpicsFieldsJSON answers the kind type's introspection: the columns
// the row carries, in the server's order.
func shotEpicsFieldsJSON() string {
	fields := []struct{ name, typ string }{
		{"epicNumber", "Int"},
		{"execTier", "String"},
		{"repo", "String"},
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

// shotListTypeJSON renders a list root field's type wrapped the way the
// live server wraps it — NON_NULL > LIST > NON_NULL > OBJECT — cut to the
// nesting depth the introspection query asked for, so a shallow query sees
// exactly what the live server sends it.
func shotListTypeJSON(typeName string, depth int) string {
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

// shotDetailServer answers the detail view's live fetch offline: the root
// query's list field wrapped the way the live server wraps it, the kind
// type's fields, the shot's row, and the schema text at /schema/dsl. It
// lives for the process: a shot run is short.
func shotDetailServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/schema/dsl" {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, shotDetailDSL)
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
				`{"name":"epics","type":%s},`+
				`{"name":"epicsByID","type":{"name":"Epics","kind":"OBJECT","ofType":null}}]}}}}`,
				shotListTypeJSON("Epics", depth))
		case strings.Contains(req.Query, "__type"):
			if typeName, _ := req.Variables["t"].(string); typeName == "Epics" {
				fmt.Fprintf(w, `{"data":{"__type":{"name":"Epics","fields":[%s]}}}`, shotEpicsFieldsJSON())
				return
			}
			fmt.Fprint(w, `{"data":{"__type":null}}`)
		case strings.Contains(req.Query, "epicsByID"):
			_, _ = io.WriteString(w, shotDetailRowJSON())
		default:
			fmt.Fprint(w, `{"data":{}}`)
		}
	}))
}

// TicketDetailsShot is the default detail view alone, offline: an Epic-like
// ticket fetched from a local server that answers with the live nesting —
// a wrapped title, the people and the dates, short fields in schema order,
// two long text sections, a multi-paragraph description, and the
// empty-fields line.
func TicketDetailsShot() core.Widget {
	d := NewTicketDetails()
	srv := shotDetailServer()
	d.Client = func() *gql.Client { return gql.New(srv.URL, "shot-key") }
	d.SetRow(map[string]any{"id": "d-1", "kind": "epics", "title": shotDetailTitle})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		d.Update()
		if d.loaded {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for i := 0; i < 10; i++ {
		d.Update()
		time.Sleep(5 * time.Millisecond)
	}
	return d
}
