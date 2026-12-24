package gqlsource

import (
	"net/http"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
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
// mapped fields, identity rides the row key, an actor-less event is a system
// event, the time reads as unix seconds from RFC 3339 or a number, the mark
// reads its icon and tone from the value list (case-insensitively,
// whitespace ignored), and a no-match mark — or one with no icon — leaves
// the event ordinary.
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
	if ev.Kind != inputs.TimelineComment {
		t.Errorf("Kind = %v, want TimelineComment for a row with an actor", ev.Kind)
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
	if plain.Kind != inputs.TimelineSystem {
		t.Errorf("Kind = %v, want TimelineSystem for a row with no actor", plain.Kind)
	}
	// An entry with no icon draws nothing: the pending value carries a tone
	// but no glyph, so the event keeps both zero — today's marker.
	pending := ProjectTimelineEvent("e3", map[string]any{"state": "PENDING"}, spec)
	if pending.Icon != "" || pending.Tone != inputs.ToneNeutral {
		t.Errorf("pending mark = (%q, %v), want both zero — an entry with no icon draws nothing", pending.Icon, pending.Tone)
	}
	// A numeric time reads as unix seconds.
	secs := ProjectTimelineEvent("e6", map[string]any{"created_at": "1765535400"}, spec)
	if secs.Timestamp != 1765535400 {
		t.Errorf("Timestamp = %d, want 1765535400 from a number of seconds", secs.Timestamp)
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

// fakeRowSource is a synchronous in-memory row source: it serves the rows
// it holds, windowed, and re-publishes whatever it is given.
type fakeRowSource struct {
	pub  core.Publisher[data.Change[data.Row]]
	rows []data.Row
}

func (s *fakeRowSource) Changes() *core.Publisher[data.Change[data.Row]] { return &s.pub }

func (s *fakeRowSource) Page(parent data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if parent != "" {
		done(data.Page[data.Row]{}, nil)
		return
	}
	if offset > len(s.rows) {
		offset = len(s.rows)
	}
	end := len(s.rows)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: s.rows[offset:end], Total: len(s.rows)}, nil)
}

// TestTimelineAdapter_Pages asserts the feed's paging contract: the held
// events serve in fetch order windowed by offset and limit, with the row
// keys as the events' IDs — and a change on the wrapped source refetches
// and republishes one reload, so the feed re-pages from the updated set.
func TestTimelineAdapter_Pages(t *testing.T) {
	src := &fakeRowSource{rows: []data.Row{
		{Key: "e1", Record: map[string]any{"actor": "rick", "title": "one"}},
		{Key: "e2", Record: map[string]any{"actor": "morty", "title": "two"}},
		{Key: "e3", Record: map[string]any{"title": "three"}},
	}}
	adapter := NewTimelineAdapter(src, timelineSpec())
	defer adapter.Close()

	reloads := 0
	unsub := adapter.Changes().Subscribe(func(data.Change[inputs.TimelineEvent]) { reloads++ })
	defer unsub()

	page := func(offset, limit int) data.Page[inputs.TimelineEvent] {
		var p data.Page[inputs.TimelineEvent]
		adapter.Page("", offset, limit, func(got data.Page[inputs.TimelineEvent], err error) {
			if err != nil {
				t.Fatalf("Page(%d, %d): %v", offset, limit, err)
			}
			p = got
		})
		return p
	}
	if p := page(0, 2); len(p.Items) != 2 || p.Items[0].ID != "e1" || p.Items[1].ID != "e2" || p.Total != 3 {
		t.Errorf("page(0, 2) = %+v, want e1 and e2 of 3", p)
	}
	if p := page(2, 5); len(p.Items) != 1 || p.Items[0].ID != "e3" {
		t.Errorf("page(2, 5) = %+v, want e3 alone", p)
	}
	all := page(0, 0)
	if len(all.Items) != 3 {
		t.Fatalf("page(0, 0) served %d events, want all 3", len(all.Items))
	}
	if all.Items[2].Kind != inputs.TimelineSystem {
		t.Errorf("the actor-less row projected Kind %v, want TimelineSystem", all.Items[2].Kind)
	}

	// A source change refetches and republishes: one reload for Poll, and
	// the next page reads the updated set.
	src.rows = append(src.rows, data.Row{Key: "e4", Record: map[string]any{"actor": "rick", "title": "four"}})
	src.pub.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
	adapter.Poll()
	if reloads == 0 {
		t.Error("a source change republished no reload")
	}
	if p := page(0, 0); len(p.Items) != 4 || p.Items[3].ID != "e4" {
		t.Errorf("after the change page(0, 0) = %+v, want 4 events ending at e4", p)
	}
}
