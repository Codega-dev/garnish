package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/inputs"
)

var historyT0 = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

func historyLine(e inputs.TimelineEvent) string {
	return strings.Join(strings.Fields(e.Actor+" "+e.Action+" "+e.Target), " ")
}

func historyLines(events []inputs.TimelineEvent) []string {
	var out []string
	for _, e := range events {
		out = append(out, historyLine(e))
	}
	return out
}

func wantHistory(t *testing.T, events []inputs.TimelineEvent, want ...string) {
	t.Helper()
	if got := historyLines(events); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("history:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Moves, people's edits, programs' updates and the creation read as one list,
// newest first; the runner's second row about a move and the updates that
// belong to a move add nothing.
func TestTicketHistoryEvents(t *testing.T) {
	at := func(min int) time.Time { return historyT0.Add(time.Duration(min) * time.Minute) }
	mci := &historyPerson{ID: "p", Name: "MCI Service"}
	rec := historyRecords{
		Created: at(0), Updated: at(40).Add(time.Second),
		People: map[string]string{"u": "Ada", "g": "Grace", "p": "MCI Service"},
		Log: []historyLog{
			{ID: "l4", CreatedAt: at(40).Add(time.Second), Kind: "transition", Status: "ok", Transition: "Integrated", Data: map[string]any{"handler": "mci"}, From: &historyState{"integrating"}, To: &historyState{"running"}},
			{ID: "l3", CreatedAt: at(40), Kind: "transition", Status: "ok", Transition: "Integrated", Actor: mci, From: &historyState{"integrating"}, To: &historyState{"running"}},
			{ID: "l2", CreatedAt: at(30), Kind: "transition", Status: "denied", Message: "a person must approve it", Actor: mci, To: &historyState{"done"}},
		},
		Edits: []historyAudit{
			{ID: "e3", OccurredAt: at(20), ActorID: "u", ActorKind: "human", Action: "update", Before: map[string]any{"assignee_id": nil}, After: map[string]any{"assignee_id": "g"}},
			{ID: "e2", OccurredAt: at(19), ActorID: "u", ActorKind: "human", Action: "update", Before: map[string]any{"state_id": "a", "updated_at": "1"}, After: map[string]any{"state_id": "b", "updated_at": "2"}},
			{ID: "e1", OccurredAt: at(18), ActorID: "u", ActorKind: "human", Action: "update", Before: map[string]any{"priority": "low", "title": "x"}, After: map[string]any{"priority": "high", "title": "x"}},
			{ID: "c", OccurredAt: at(0), ActorID: "u", ActorKind: "human", Action: "create"},
		},
		Updates: []historyAudit{
			{ID: "m3", OccurredAt: at(40), ActorID: "p", ActorKind: "plugin", Action: "update"},
			{ID: "m2", OccurredAt: at(11), ActorID: "p", ActorKind: "plugin", Action: "update"},
			{ID: "m1", OccurredAt: at(10), ActorID: "p", ActorKind: "plugin", Action: "update"},
		},
	}
	wantHistory(t, ticketHistoryEvents(rec),
		"MCI Service moved it from Integrating to Running",
		"MCI Service could not move it to Done",
		"Ada assigned it to Grace",
		"Ada changed Priority from low to high",
		"MCI Service updated it 2 times",
		"Ada created it",
	)
}

// A caller who may not read the audit trail still sees when the ticket was
// created and last changed.
func TestTicketHistoryEvents_UpdatedAlwaysHasAnEntry(t *testing.T) {
	rec := historyRecords{Created: historyT0, Updated: historyT0.Add(3 * time.Hour)}
	events := ticketHistoryEvents(rec)
	wantHistory(t, events, "Updated", "Created")
	if events[0].Timestamp != rec.Updated.Unix() || events[1].Timestamp != rec.Created.Unix() {
		t.Errorf("times = %d, %d", events[0].Timestamp, events[1].Timestamp)
	}
	rec.Updated = historyT0.Add(20 * time.Millisecond)
	wantHistory(t, ticketHistoryEvents(rec), "Created")
}

func TestHistoryEditWording(t *testing.T) {
	people := map[string]string{"g": "Grace"}
	long := strings.Repeat("word ", 40)
	for _, c := range []struct {
		before, after map[string]any
		want          string
	}{
		{map[string]any{"owner_user_id": "g"}, map[string]any{"owner_user_id": nil}, "removed the owner"},
		{map[string]any{"assignee_id": "g"}, map[string]any{"assignee_id": ""}, "removed the assignee"},
		{map[string]any{"title": "a"}, map[string]any{"title": "b"}, "renamed it to b"},
		{map[string]any{"objective": "a"}, map[string]any{"objective": long}, "edited Objective"},
		{map[string]any{"repo": ""}, map[string]any{"repo": "omni"}, "set Repo to omni"},
		{map[string]any{"repo": "omni"}, map[string]any{"repo": nil}, "cleared Repo"},
		{map[string]any{"a": 1.0, "owner_user_id": "x"}, map[string]any{"a": 2.0, "owner_user_id": "g"}, "edited A and Owner"},
		{map[string]any{"updated_at": "1"}, map[string]any{"updated_at": "2"}, ""},
		{map[string]any{"kind": "epics", "data": map[string]any{"filing": true}}, map[string]any{"kind": "epics", "data": map[string]any{}}, ""},
		{map[string]any{"kind": "templatetickets", "data": map[string]any{"room": "A"}}, map[string]any{"kind": "templatetickets", "data": map[string]any{"room": "B"}}, "changed Room from A to B"},
	} {
		action, target, _ := historyEdit(historyAudit{Before: c.before, After: c.after}, people)
		if got := strings.TrimSpace(action + " " + target); got != c.want {
			t.Errorf("%v -> %v = %q, want %q", c.before, c.after, got, c.want)
		}
	}
}

// historyServer answers a ticket with n moves; audit rows are refused.
func historyServer(t *testing.T, n int, fail *atomic.Bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if fail != nil && fail.Load() || !strings.Contains(string(body), "ticketLog") {
			fmt.Fprint(w, `{"errors":[{"message":"permission denied"}]}`)
			return
		}
		var log []map[string]any
		for i := n; i > 0; i-- {
			log = append(log, map[string]any{"id": fmt.Sprint(i), "createdAt": historyT0.Add(time.Duration(i) * time.Hour), "kind": "transition", "status": "ok",
				"actor": map[string]any{"name": "Ada"}, "fromState": map[string]any{"name": "open"}, "toState": map[string]any{"name": fmt.Sprintf("step_%d", i)}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
			"ticketsByID": map[string]any{"createdAt": historyT0, "updatedAt": historyT0.Add(time.Duration(n) * time.Hour)}, "ticketLog": log}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func settleHistory(t *testing.T, h *TicketHistory, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "the history to settle", func() { h.Update() }, cond)
}

// watchStub replaces the server's subscription and hands back its onChange.
func watchStub(t *testing.T) (change func(), running *atomic.Int32) {
	t.Helper()
	running = &atomic.Int32{}
	changes := make(chan struct{}, 8)
	prev := historyWatch
	historyWatch = func(ctx context.Context, _ *gql.Client, _ string, onChange func()) {
		running.Add(1)
		defer running.Add(-1)
		for {
			select {
			case <-ctx.Done():
				return
			case <-changes:
				onChange()
			}
		}
	}
	t.Cleanup(func() { historyWatch = prev })
	return func() { changes <- struct{}{} }, running
}

// A long history folds to its newest events and the creation until "Show all
// history" is pressed.
func TestTicketHistory_FoldsAndShowsAll(t *testing.T) {
	_, running := watchStub(t)
	srv := historyServer(t, 30, nil)
	h := NewTicketHistory("h")
	h.Client = func() *gql.Client { return gql.New(srv.URL, "k") }
	h.SetRecordID("t-1")
	settleHistory(t, h, func() bool { return len(h.full) == 31 })
	if !h.all.IsVisible() || h.status.IsVisible() {
		t.Errorf("show-all visible %v, status visible %v; want true, false", h.all.IsVisible(), h.status.IsVisible())
	}
	h.all.TriggerClick()
	if h.all.IsVisible() {
		t.Error("the button stays after everything is shown")
	}
	h.SetRecordID("")
	settleHistory(t, h, func() bool { return running.Load() == 0 })
	if len(h.full) != 0 {
		t.Error("a cleared history keeps its events")
	}
}

// A change of the ticket is read without the reader doing anything, and a
// failed read says so.
func TestTicketHistory_FollowsChangesAndReportsFailure(t *testing.T) {
	change, running := watchStub(t)
	fail := &atomic.Bool{}
	fail.Store(true)
	srv := historyServer(t, 2, fail)
	h := NewTicketHistory("h")
	h.Client = func() *gql.Client { return gql.New(srv.URL, "k") }
	h.SetRecordID("t-1")
	settleHistory(t, h, func() bool { return strings.Contains(h.status.Text, "could not be loaded") })
	fail.Store(false)
	change()
	settleHistory(t, h, func() bool { return len(h.full) == 3 && !h.status.IsVisible() })
	h.OnUnmount()
	settleHistory(t, h, func() bool { return running.Load() == 0 })
}
