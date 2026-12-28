//go:build shots

package cards

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
)

// shotHistoryServer answers one ticket's log, audit rows and people: a
// person files, assigns and edits it, a runner works on it. {-5h} style
// marks become times relative to now, so the feed reads the same every day.
func shotHistoryServer() *httptest.Server {
	stamp := func(s string) string {
		now := time.Now().UTC()
		for _, d := range []string{"-20m", "-2h", "-3h", "-5h", "-26h", "-27h", "-28h", "-50h"} {
			by, _ := time.ParseDuration(d)
			s = strings.ReplaceAll(s, "{"+d+"}", now.Add(by).Format(time.RFC3339Nano))
		}
		return s
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		q := string(body)
		w.Header().Set("Content-Type", "application/json")
		answer := `{"data":{"users":[{"id":"u-ada","name":"Ada Park"},{"id":"u-sam","name":"Sam Ortiz"},{"id":"p-run","name":"Runner"}]}}`
		switch {
		case strings.Contains(q, "ticketLog"):
			answer = `{"data":{"ticketsByID":{"createdAt":"{-50h}","updatedAt":"{-20m}"},"ticketLog":[
 {"id":"l4","createdAt":"{-20m}","kind":"transition","status":"ok","actor":{"id":"u-ada","name":"Ada Park"},"fromState":{"name":"needs_person"},"toState":{"name":"running"}},
 {"id":"l3","createdAt":"{-3h}","kind":"transition","status":"ok","actor":{"id":"p-run","name":"Runner"},"fromState":{"name":"running"},"toState":{"name":"needs_person"}},
 {"id":"l2","createdAt":"{-26h}","kind":"transition","status":"denied","message":"An unfinished ticket blocks it.","actor":{"id":"p-run","name":"Runner"},"toState":{"name":"running"}},
 {"id":"l1","createdAt":"{-5h}","kind":"transition","status":"ok","actor":{"id":"p-run","name":"Runner"},"fromState":{"name":"queued"},"toState":{"name":"running"}}]}}`
		case strings.Contains(q, "auditEvents") && strings.Contains(q, "before after"):
			answer = `{"data":{"auditEvents":[
 {"id":"e3","occurredAt":"{-2h}","actorId":"u-ada","actorKind":"human","action":"update","before":{"priority":"medium"},"after":{"priority":"high"}},
 {"id":"e2","occurredAt":"{-27h}","actorId":"u-ada","actorKind":"human","action":"update","before":{"assignee_id":null},"after":{"assignee_id":"u-sam"}},
 {"id":"e1","occurredAt":"{-50h}","actorId":"u-ada","actorKind":"human","action":"create"}]}}`
		case strings.Contains(q, "auditEvents"):
			answer = `{"data":{"auditEvents":[
 {"id":"m2","occurredAt":"{-28h}","actorId":"p-run","actorKind":"plugin","action":"update"}]}}`
		}
		_, _ = io.WriteString(w, stamp(answer))
	}))
}

// StageTicketHistoryShot points h at a local server and pumps it until the
// events land, through the card's own setters.
func StageTicketHistoryShot(h *TicketHistory, ticketID string) {
	srv := shotHistoryServer()
	historyWatch = func(context.Context, *gql.Client, string, func()) {}
	h.Client = func() *gql.Client { return gql.New(srv.URL, "shot-key") }
	h.SetRecordID(ticketID)
	for deadline := time.Now().Add(5 * time.Second); len(h.full) == 0 && time.Now().Before(deadline); {
		pumpShot(h)
		time.Sleep(10 * time.Millisecond)
	}
	pumpShot(h)
}

// TicketHistoryShot is the history card alone.
func TicketHistoryShot() core.Widget {
	h := NewTicketHistory("ticket-history")
	StageTicketHistoryShot(h, "t-shot")
	return h
}
