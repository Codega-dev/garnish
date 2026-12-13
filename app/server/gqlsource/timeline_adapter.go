package gqlsource

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TimelineAdapter holds a rows source's complete row set and serves it as
// inputs.TimelineSource — data.PagedSource[inputs.TimelineEvent] — projecting
// each row's Record through a TimelineSpec. On construction and on the
// wrapped source's every change (any kind, each treated as a reload), it
// walks the source to exhaustion, replaces the held events, and queues one
// ChangeReload for Poll — the feed re-pages from the held set.
//
// The mark row is a pure projection: a row whose MarkField value matches a
// Marks entry (case-insensitively, whitespace ignored) draws that entry's
// icon and tone — an entry with no icon draws nothing — and a row with no
// match draws the ordinary event. A row with no actor is a system event;
// one with an actor is a comment. A row whose time field is empty, an RFC
// 3339 text, or a number of seconds carries that unix time; anything else
// carries no time (Timestamp 0).
//
// The source is the interface, not *Source, so a Go function source
// (data.PagedSource[data.Row]) binds a timeline exactly like a table query.
//
// **invariant:** an event's ID is its row's key, so the feed's identity and
// the query's identity are the same.
// **invariant:** Page serves the held events in fetch order, windowed by
// offset and limit — never a window of the wrapped source.
type TimelineAdapter struct {
	src  data.PagedSource[data.Row]
	spec models.TimelineSpec

	changes core.Publisher[data.Change[inputs.TimelineEvent]]
	unsub   func()

	mu sync.Mutex
	// rows is every row the last fetch returned, in fetch order.
	rows []data.Row
	// lastErr is the last fetch's error; a failed fetch keeps rows.
	lastErr error
	// reloadPending queues one ChangeReload for Poll (the UI goroutine).
	reloadPending bool
	// inflight marks a FetchAll walk in progress; restart asks for one
	// more walk when it lands (a change arrived mid-walk), and walkAgain
	// carries that request through Poll so walks never overlap.
	inflight  bool
	restart   bool
	walkAgain bool
}

// NewTimelineAdapter builds an adapter and starts its first fetch; the
// wrapped source's changes each trigger one refetch and one ChangeReload
// of the adapter's own. Call Close to drop the subscription when the
// adapter goes out of scope; not calling Close leaks one subscription slot
// per adapter.
func NewTimelineAdapter(src data.PagedSource[data.Row], spec models.TimelineSpec) *TimelineAdapter {
	a := &TimelineAdapter{src: src, spec: spec}
	a.unsub = src.Changes().Subscribe(func(data.Change[data.Row]) {
		a.refetch()
	})
	a.refetch()
	return a
}

// Close detaches the row-change subscription. Idempotent.
func (a *TimelineAdapter) Close() {
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
}

// Changes returns the broadcast point the feed subscribes to.
func (a *TimelineAdapter) Changes() *core.Publisher[data.Change[inputs.TimelineEvent]] {
	return &a.changes
}

// Err is the last fetch's error, or nil when the last fetch succeeded. A
// failed fetch keeps the events it had.
func (a *TimelineAdapter) Err() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastErr
}

// Page serves the held events synchronously in fetch order, windowed by
// offset and limit (limit <= 0 serves all remaining from offset). A
// non-empty parent has no children — the held set is flat.
func (a *TimelineAdapter) Page(parent data.Key, offset, limit int, done func(data.Page[inputs.TimelineEvent], error)) {
	if done == nil {
		return
	}
	if parent != "" {
		done(data.Page[inputs.TimelineEvent]{}, nil)
		return
	}
	a.mu.Lock()
	events := make([]inputs.TimelineEvent, 0, len(a.rows))
	for _, r := range a.rows {
		events = append(events, ProjectTimelineEvent(r.Key, r.Record, a.spec))
	}
	a.mu.Unlock()
	total := len(events)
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
	done(data.Page[inputs.TimelineEvent]{Items: events[offset:end], Total: total}, nil)
}

// Poll drains the wrapped source when it delivers off background goroutines
// (a *Source always does; a function source does when it implements
// data.Poller), starts a queued follow-up walk once no walk is in flight,
// and publishes the adapter's own queued ChangeReload. The feed pumps the
// adapter off its own Update each frame.
func (a *TimelineAdapter) Poll() {
	if p, ok := a.src.(data.Poller); ok {
		p.Poll()
	}
	a.mu.Lock()
	if a.walkAgain && !a.inflight {
		a.walkAgain = false
		a.inflight = true
		a.mu.Unlock()
		a.startWalk()
	} else {
		a.mu.Unlock()
	}
	a.mu.Lock()
	pending := a.reloadPending
	a.reloadPending = false
	a.mu.Unlock()
	if pending {
		a.changes.Publish(data.Change[inputs.TimelineEvent]{Kind: data.ChangeReload})
	}
}

// refetch reads the wrapped source's complete row set. Overlapping walks
// never run: a change mid-walk sets restart and one more walk follows,
// started by Poll once the walk in flight lands.
func (a *TimelineAdapter) refetch() {
	a.mu.Lock()
	if a.inflight {
		a.restart = true
		a.mu.Unlock()
		return
	}
	if a.walkAgain {
		// A follow-up walk is already queued for Poll; it reads the
		// change too.
		a.mu.Unlock()
		return
	}
	a.inflight = true
	a.mu.Unlock()
	a.startWalk()
}

// startWalk pages the wrapped source to exhaustion off the caller's
// goroutine; the walk advances through the wrapped source's Poll queue,
// so an asynchronous source paces it across Polls.
func (a *TimelineAdapter) startWalk() {
	data.FetchAll(a.src, "", func(rows []data.Row, err error) {
		a.mu.Lock()
		if err != nil {
			a.lastErr = err
		} else {
			a.rows = rows
			a.lastErr = nil
		}
		// This walk is over either way. A change that arrived mid-walk
		// asks Poll for one more (walkAgain); Poll starts it only once no
		// walk is in flight, so the flag must clear here too.
		a.inflight = false
		if a.restart {
			a.restart = false
			a.walkAgain = true
		}
		a.reloadPending = true
		a.mu.Unlock()
	})
}

// ProjectTimelineEvent reads one row's Record through spec into the event
// the feed renders. Event identity is the row key — the same identity the
// query addressed. Each slot reads its mapped field; empty reads leave the
// slot empty. An event with no actor is a system event (TimelineSystem);
// one with an actor is a comment (TimelineComment). The time field reads
// as unix seconds from an RFC 3339 string or a number of seconds; empty or
// unparsable leaves the event without a time. The mark reads as the first
// Marks entry whose value matches the MarkField value case-insensitively,
// whitespace ignored — that entry's icon and tone are the event's, and no
// match, no mark field, or an entry with no icon leaves both zero.
func ProjectTimelineEvent(key data.Key, record map[string]any, spec models.TimelineSpec) inputs.TimelineEvent {
	ev := inputs.TimelineEvent{
		ID:     string(key),
		Actor:  FormatRecordValue(record, spec.ActorField),
		Action: FormatRecordValue(record, spec.ActionField),
		Target: FormatRecordValue(record, spec.TargetField),
		Title:  FormatRecordValue(record, spec.TitleField),
		Body:   FormatRecordValue(record, spec.BodyField),
	}
	if ev.Actor == "" {
		ev.Kind = inputs.TimelineSystem
	} else {
		ev.Kind = inputs.TimelineComment
	}
	if raw := FormatRecordValue(record, spec.TimeField); raw != "" {
		if secs, err := strconv.ParseFloat(raw, 64); err == nil {
			ev.Timestamp = int64(secs)
		} else if ts, err := time.Parse(time.RFC3339, raw); err == nil {
			ev.Timestamp = ts.Unix()
		}
	}
	if spec.MarkField != "" {
		mark := strings.TrimSpace(FormatRecordValue(record, spec.MarkField))
		for _, m := range spec.Marks {
			if strings.EqualFold(mark, strings.TrimSpace(m.Value)) {
				if m.Icon != "" {
					ev.Icon = m.Icon
					ev.Tone = m.Tone
				}
				break
			}
		}
	}
	return ev
}

// Compile-time assertions: TimelineAdapter serves the feed's event seam and
// the per-frame pump.
var (
	_ inputs.TimelineSource = (*TimelineAdapter)(nil)
	_ data.Poller           = (*TimelineAdapter)(nil)
)
