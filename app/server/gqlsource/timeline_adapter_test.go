package gqlsource

import (
	"net/http"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

// timelineSpec is the ticket-shaped projection the tests project through:
// actor/action/target, a time, and a mark value — no workflow assumptions.
func timelineSpec() models.TimelineSpec {
	return models.TimelineSpec{
		ActorField:  "actor",
		ActionField: "action",
		TargetField: "target",
		TimeField:   "created_at",
		MarkField:   "state",
		Marks: []inputs.ValueIcon{
			{Value: "done", Icon: "check", Tone: inputs.ToneSuccess},
			{Value: "blocked", Icon: "close", Tone: inputs.ToneError},
			{Value: "pending", Tone: inputs.ToneWarning},
		},
	}
}

// TestProjectTimelineEvent is the pure projection contract: slots read their
// mapped fields, identity rides the row key, the mark reads its icon and
// tone from the value list (case-insensitively, whitespace ignored), and a
// no-match mark leaves the event ordinary.
func TestProjectTimelineEvent(t *testing.T) {
	spec := timelineSpec()
	record := map[string]any{
		"actor":      "rick",
		"action":     "commented on",
		"target":     "ENG-142",
		"created_at": "2026-12-12T10:30:00Z",
		"state":      " DONE ",
	}
	ev := ProjectTimelineEvent("e1", record, spec)
	if ev.ID != "e1" || ev.Actor != "rick" || ev.Action != "commented on" || ev.Target != "ENG-142" {
		t.Fatalf("event = %+v, want key/actor/action/target projected", ev)
	}
	if want := time.Date(2026, 12, 12, 10, 30, 0, 0, time.UTC).Unix(); ev.Timestamp != want {
		t.Errorf("Timestamp = %d, want %d (unix seconds)", ev.Timestamp, want)
	}
	if ev.Icon != "check" || ev.Tone != inputs.ToneSuccess {
		t.Errorf("mark = (%q, %v), want (check, success) — the padded DONE value matches the done entry", ev.Icon, ev.Tone)
	}

	// A no-match mark leaves the event ordinary: no icon, neutral tone.
	plain := ProjectTimelineEvent("e2", map[string]any{"state": "shipped"}, spec)
	if plain.Icon != "" || plain.Tone != inputs.ToneNeutral {
		t.Errorf("mark = (%q, %v), want no icon and neutral tone", plain.Icon, plain.Tone)
	}
	// An entry with a tone but no icon draws the toned event: the pending
	// value reads as itself with the warning tone, no glyph.
	pending := ProjectTimelineEvent("e3", map[string]any{"state": "PENDING"}, spec)
	if pending.Icon != "" || pending.Tone != inputs.ToneWarning {
		t.Errorf("pending mark = (%q, %v), want no icon and warning tone", pending.Icon, pending.Tone)
	}
	// No mark field, no time: the event carries neither.
	noMark := ProjectTimelineEvent("e4", map[string]any{}, models.TimelineSpec{TitleField: "title"})
	if noMark.Icon != "" || noMark.Tone != inputs.ToneNeutral || noMark.Timestamp != 0 {
		t.Errorf("event = %+v, want no mark and no time", noMark)
	}
	// An unparsable time leaves the event without a time.
	bad := ProjectTimelineEvent("e5", map[string]any{"created_at": "yesterday"}, spec)
	if bad.Timestamp != 0 {
		t.Errorf("Timestamp = %d, want 0 for an unparsable time", bad.Timestamp)
	}
}

// TestTimelineAdapterFeedsTimeline binds a Timeline through the adapter to a
// live source and asserts the feed's events populate from the projected
// rows — marks and all.
func TestTimelineAdapterFeedsTimeline(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		rows := `{"id":"e1","actor":"rick","action":"commented on","target":"ENG-142","created_at":"2026-12-12T10:30:00Z","state":"done"},` +
			`{"id":"e2","actor":"morty","action":"moved","target":"ENG-7","created_at":"2026-12-12T11:00:00Z","state":"blocked"}`
		return listJSON("activity", rows), 200
	})
	src := New(Config{Endpoint: srv.URL, Query: "activity", Eager: true, Fields: []Field{
		{Name: "actor", Column: inputs.TreeColumn{Title: "Actor"}},
		{Name: "action", Column: inputs.TreeColumn{Title: "Action"}},
		{Name: "target", Column: inputs.TreeColumn{Title: "Target"}},
		{Name: "created_at", Column: inputs.TreeColumn{Title: "Created"}},
		{Name: "state", Column: inputs.TreeColumn{Title: "State"}},
	}})
	adapter := NewTimelineAdapter(src, timelineSpec())
	defer adapter.Close()

	tl := inputs.NewTimeline("feed")
	tl.SetSource(adapter)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tl.Update()
		if len(tl.Events()) == 2 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	events := tl.Events()
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].ID != "e1" || events[0].Actor != "rick" || events[0].Icon != "check" || events[0].Tone != inputs.ToneSuccess {
		t.Errorf("event[0] = %+v, want rick's commented-on event with the done mark", events[0])
	}
	if events[1].ID != "e2" || events[1].Icon != "close" || events[1].Tone != inputs.ToneError {
		t.Errorf("event[1] = %+v, want morty's moved event with the blocked mark", events[1])
	}
}