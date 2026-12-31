package gqlsource

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// KanbanAdapter holds a rows source's complete row set and serves it as
// inputs.KanbanSource — data.PagedSource[inputs.KanbanCard] — projecting
// each row's Record through a KanbanCardMapping. On construction and on the
// wrapped source's every change (any kind, each treated as a reload), it
// reads the wrapped source's complete row set with data.FetchAll, then
// publishes one ChangeReload of its own. Page answers from the rows it
// holds, after the local filter below, synchronously — the adapter never
// serves a window of the wrapped source.
//
// The board's filter (inputs.KanbanFilteringSource) and lane values
// (inputs.KanbanValueScopedSource) both apply over the held set. Each
// top-level child of the board's Where that the wrapped source accepts is
// handed to it with SetRules; the rest are compiled with predicate.Compile
// and applied to the held rows in memory. The binding's own fixed filter
// (Source.SetFilter) is untouched; the source already ANDs it with the
// rules.
//
// A lane's age cap (inputs.KanbanAgeScopedSource) is one more rule over
// the held rows, beside the lane values: a row whose ColumnField value
// has a cap is not served when its age field parses to a time more than
// the cap before now. What "changed" means here is the age field's text
// (SetAgeField), read as the server's timestamp text. With no age field
// set the caps do nothing.
//
// The source is the interface, not *Source, so a Go function source
// (data.PagedSource[data.Row]) binds a board exactly like a table query;
// one without push-down gets everything applied in memory.
//
// **invariant:** a card's key is its row's key, so a move persists against
// the same identity the query addressed.
// **invariant:** Page answers before it returns only once the adapter
// has loaded once — a walk that started while the wrapped source was
// awake has ended, with rows or with an error — and then always, from
// the held, filtered set. Before that, an empty-parent request is kept
// and Poll answers it once the adapter has loaded; a walk that started
// while the wrapped source was dormant does not count, whatever it
// returned.
// **invariant:** after SetValueMaxAge, once the adapter has published its
// ChangeReload, Page serves only rows whose Column value has no cap or
// whose last change (the age field) is within the cap.
type KanbanAdapter struct {
	src     data.PagedSource[data.Row]
	mapping inputs.KanbanCardMapping

	changes core.Publisher[data.Change[inputs.KanbanCard]]
	unsub   func()

	mu sync.Mutex
	// rows is every row the last fetch returned, in fetch order.
	rows []data.Row
	// byKey indexes rows by row key.
	byKey map[data.Key]int
	// lastErr is the last fetch's error; a failed fetch keeps rows.
	lastErr error
	// fetches counts the settled fetches: walks that replaced rows with no
	// change arriving mid-walk (Fetches).
	fetches uint64
	// reloadPending queues one ChangeReload for Poll (the UI goroutine).
	reloadPending bool
	// inflight marks a FetchAll walk in progress; restart asks for one
	// more walk when it lands (a change arrived mid-walk), and walkAgain
	// carries that request through Poll so walks never overlap.
	inflight  bool
	restart   bool
	walkAgain bool

	// loaded marks that a walk that started while the wrapped source was
	// awake has ended, with rows or with an error. A rate-limit refusal does
	// not count: the source reloads by itself when the wait is over, so the
	// board is still loading, not empty. Until then Page keeps
	// requests instead of answering them (see Page); firstLoadErr is that
	// walk's error, and pending holds the kept requests in request order.
	loaded       bool
	firstLoadErr error
	pending      []keptPageRequest

	// where is the board's filter; pushed are the children the wrapped
	// source accepted (handed to it with SetRules under FilterLogicAnd)
	// and mem are the ones refused at the last split, compiled below.
	where    predicate.Node
	pushed   map[int]predicate.Node
	pushSig  string
	memNodes []predicate.Node
	memProgs []*predicate.Program

	// laneValues restricts the served set to rows whose ColumnField is
	// one of them. nil means no restriction; an empty, non-nil list
	// serves nothing and fetches nothing.
	laneValues []data.Key
	laneSet    map[data.Key]bool

	// ageField is the record field holding when the row last changed, as
	// the server's timestamp text (RFC 3339). Empty means the age caps do
	// nothing.
	ageField string
	// maxAge caps each ColumnField value: a row holding a capped value is
	// served only while its age field is within the cap before now. A
	// value absent from the map has no cap; nil or empty means no caps.
	// A row whose age field is empty or does not parse is served.
	maxAge map[data.Key]time.Duration

	// Now reports the current time for the age caps; nil means time.Now.
	// Tests replace it with a fixed clock.
	Now func() time.Time

	decorator func(record map[string]any, card *inputs.KanbanCard)
}

// keptPageRequest is one Page request made before the adapter has loaded
// once: its window and done, answered from Poll once it has.
type keptPageRequest struct {
	offset, limit int
	done          func(data.Page[inputs.KanbanCard], error)
}

// kanbanRuleSource is the push-down half of a wrapped source: what
// *Source offers beyond data.PagedSource[data.Row]. A wrapped source that
// does not implement it (a function source) gets nothing pushed and
// everything is applied in memory.
type kanbanRuleSource interface {
	data.PagedSource[data.Row]
	SupportsRule(col int, rule predicate.Node) bool
	SetRules(rules map[int]predicate.Node, logic inputs.FilterLogic)
}

// NewKanbanAdapter builds an adapter and starts its first fetch; the
// wrapped source's changes each trigger one refetch and one ChangeReload
// of the adapter's own. The adapter has loaded once when a walk that
// started while the wrapped source was awake has ended, with rows or with
// an error — a walk that started while it was dormant does not count, so
// over a dormant *Source Page keeps requests until the page appears and
// Activate runs. Call Close to drop the subscription when the adapter
// goes out of scope; not calling Close leaks one subscription slot per
// adapter.
func NewKanbanAdapter(src data.PagedSource[data.Row], mapping inputs.KanbanCardMapping) *KanbanAdapter {
	a := &KanbanAdapter{src: src, mapping: mapping, byKey: map[data.Key]int{}}
	a.unsub = src.Changes().Subscribe(func(data.Change[data.Row]) {
		a.refetch()
	})
	a.refetch()
	return a
}

// Close detaches the row-change subscription and drops kept Page
// requests without answering them. Idempotent.
func (a *KanbanAdapter) Close() {
	a.mu.Lock()
	a.pending = nil
	a.mu.Unlock()
	if a.unsub != nil {
		a.unsub()
		a.unsub = nil
	}
}

// Changes returns the broadcast point the board subscribes to.
func (a *KanbanAdapter) Changes() *core.Publisher[data.Change[inputs.KanbanCard]] {
	return &a.changes
}

// Err is the last fetch's error, or nil when the last fetch succeeded. A
// failed fetch keeps the rows it had.
func (a *KanbanAdapter) Err() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastErr
}

// Record returns the held row's record for key, or false when the key is
// unknown. It reads the held set, not the served set: a card the lane
// values or the memory rules hide still resolves for moves.
func (a *KanbanAdapter) Record(key data.Key) (map[string]any, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i, ok := a.byKey[key]
	if !ok || i < 0 || i >= len(a.rows) {
		return nil, false
	}
	return a.rows[i].Record, true
}

// Fetches counts the settled fetches of the wrapped source: walks that
// landed and replaced the held rows with no change arriving mid-walk. A
// walk a change superseded is not counted — its rows are already stale
// and the walk that follows it counts instead — and neither is a failed
// fetch or a Reproject. A host that derives something from the held rows
// (HeldRows) reads it each frame and acts only when it moved, so it asks
// once per settled reload, never for a set the next walk replaces.
func (a *KanbanAdapter) Fetches() uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.fetches
}

// HeldRows returns a copy of the held rows, in fetch order: the held set,
// not the served set, like Record. The records are shared, not copied;
// treat them as read-only.
func (a *KanbanAdapter) HeldRows() []data.Row {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]data.Row(nil), a.rows...)
}

// SetCardDecorator installs a finisher run over each projected card —
// something that is not a plain field read, like an icon chosen from a
// value. It runs after ProjectKanbanCard's field reads, inside Page.
func (a *KanbanAdapter) SetCardDecorator(fn func(record map[string]any, card *inputs.KanbanCard)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.decorator = fn
}

// Page serves the held, filtered set synchronously: every held row minus
// the in-memory rules, the lane values and the age caps, windowed by
// offset and limit (limit <= 0 serves all remaining from offset). A
// non-empty parent has no children — the held set is flat.
//
// Until the adapter has loaded once — a walk that started while the
// wrapped source was awake has ended, with rows or with an error — an
// empty-parent request does not call done: it is kept, and Poll answers
// every kept request exactly once, in request order, once it has loaded.
// If the walk that made it loaded failed, the kept requests are answered
// with that error and no cards. Once it has loaded, Page answers before
// it returns whatever later walks do; a refetch in flight does not make
// it wait again — the held rows stay the answer until the new walk
// replaces them.
func (a *KanbanAdapter) Page(parent data.Key, offset, limit int, done func(data.Page[inputs.KanbanCard], error)) {
	if done == nil {
		return
	}
	if parent != "" {
		done(data.Page[inputs.KanbanCard]{}, nil)
		return
	}
	a.mu.Lock()
	if !a.loaded {
		a.pending = append(a.pending, keptPageRequest{offset: offset, limit: limit, done: done})
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	a.answerPage(offset, limit, done)
}

// answerPage serves one empty-parent request from the held set, at once.
// It is what Page does once the adapter has loaded, and what Poll does
// for each kept request once it has loaded.
func (a *KanbanAdapter) answerPage(offset, limit int, done func(data.Page[inputs.KanbanCard], error)) {
	a.mu.Lock()
	cards := make([]inputs.KanbanCard, 0, len(a.rows))
	for _, r := range a.rows {
		if !a.serveLocked(r) {
			continue
		}
		card := ProjectKanbanCard(r.Key, r.Record, a.mapping)
		if a.decorator != nil {
			a.decorator(r.Record, &card)
		}
		cards = append(cards, card)
	}
	a.mu.Unlock()
	total := len(cards)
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
	done(data.Page[inputs.KanbanCard]{Items: cards[offset:end], Total: total}, nil)
}

// serveLocked reports whether row belongs in the served set: it passes the
// lane values, the age caps and every in-memory rule. Caller holds a.mu.
func (a *KanbanAdapter) serveLocked(r data.Row) bool {
	if a.laneValues != nil {
		if len(a.laneValues) == 0 {
			return false
		}
		col := data.Key(FormatRecordValue(r.Record, a.mapping.ColumnField))
		if !a.laneSet[col] {
			return false
		}
	}
	if a.ageField != "" && len(a.maxAge) > 0 {
		col := data.Key(FormatRecordValue(r.Record, a.mapping.ColumnField))
		if max, ok := a.maxAge[col]; ok && max > 0 && a.tooOldLocked(r) {
			return false
		}
	}
	if len(a.memProgs) == 0 {
		return true
	}
	resolve := func(ref string) any { return RecordValue(r.Record, ref) }
	for _, p := range a.memProgs {
		if p == nil || !p.Match(resolve) {
			return false
		}
	}
	return true
}

// tooOldLocked reports whether row's age field parses to a time more than
// the ColumnField value's cap before now. An empty or unparsable age is
// not old: it is served. Caller holds a.mu.
func (a *KanbanAdapter) tooOldLocked(r data.Row) bool {
	col := data.Key(FormatRecordValue(r.Record, a.mapping.ColumnField))
	max, ok := a.maxAge[col]
	if !ok || max <= 0 {
		return false
	}
	raw := FormatRecordValue(r.Record, a.ageField)
	if raw == "" {
		return false
	}
	ts, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return false
	}
	return a.CurrentTime().Sub(ts) > max
}

// CurrentTime reports now as the adapter's clock reads it: Now when set,
// else the wall clock. The age caps read it, and a card decorator that
// shows a relative time reads it too, so both follow the clock a test or
// shot pins. It takes no lock and may be called from a decorator.
func (a *KanbanAdapter) CurrentTime() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Reproject queues one ChangeReload for Poll so the board re-reads the
// held rows through the mapping and the decorator — what a decorator
// derives from the clock (a relative time) follows the clock — without
// paging the wrapped source. The served set is not recomputed beyond
// what Page always does.
func (a *KanbanAdapter) Reproject() {
	a.mu.Lock()
	a.reloadPending = true
	a.mu.Unlock()
}

// Poll drains the wrapped source when it delivers off background goroutines
// (a *Source always does; a function source does when it implements
// data.Poller), hands newly-accepted children to the wrapped source, and
// publishes the adapter's own queued ChangeReload. The board pumps the
// adapter off its own Update each frame.
func (a *KanbanAdapter) Poll() {
	if p, ok := a.src.(data.Poller); ok {
		p.Poll()
	}
	a.drainPending()
	a.mu.Lock()
	if a.walkAgain && !a.inflight {
		a.walkAgain = false
		a.inflight = true
		a.mu.Unlock()
		a.startWalk()
	} else {
		a.mu.Unlock()
	}
	a.recheckPushed()
	a.mu.Lock()
	pending := a.reloadPending
	a.reloadPending = false
	a.mu.Unlock()
	if pending {
		a.changes.Publish(data.Change[inputs.KanbanCard]{Kind: data.ChangeReload})
	}
}

// drainPending answers the kept Page requests once the adapter has
// loaded once, in request order, each with what Page serves at that
// moment for its own offset and limit. When the walk that made it loaded
// failed, they are answered with that error and no cards. It runs on the
// UI goroutine, with Poll.
func (a *KanbanAdapter) drainPending() {
	a.mu.Lock()
	if !a.loaded || len(a.pending) == 0 {
		a.mu.Unlock()
		return
	}
	kept := a.pending
	a.pending = nil
	err := a.firstLoadErr
	a.mu.Unlock()
	if err != nil {
		for _, req := range kept {
			req.done(data.Page[inputs.KanbanCard]{}, err)
		}
		return
	}
	for _, req := range kept {
		a.answerPage(req.offset, req.limit, req.done)
	}
}

// SetWhere implements inputs.KanbanFilteringSource: it stores the board's
// filter, splits it into pushed and in-memory children, and re-applies.
// Children the wrapped source newly accepts go to it with SetRules (its
// echo refetches); otherwise the served set follows at once and one
// ChangeReload is queued for Poll.
func (a *KanbanAdapter) SetWhere(where predicate.Node) {
	a.mu.Lock()
	if where.Canonical() == a.where.Canonical() {
		a.mu.Unlock()
		return
	}
	a.where = where
	a.mu.Unlock()
	if a.resplit() {
		return // pushed changed; the source's echo refetches
	}
	a.mu.Lock()
	a.reloadPending = true
	a.mu.Unlock()
}

// SetLaneValues implements inputs.KanbanValueScopedSource: it stores which
// card values some lane collects and re-applies. nil means no restriction;
// an empty, non-nil list serves nothing and fetches nothing. The values
// become one more rule — the mapping's ColumnField is one of them —
// applied over the held rows; the served set follows at once and one
// ChangeReload is queued for Poll.
func (a *KanbanAdapter) SetLaneValues(values []data.Key) {
	a.mu.Lock()
	nilNow, nilBefore := values == nil, a.laneValues == nil
	if nilNow == nilBefore && slices.Equal(values, a.laneValues) {
		a.mu.Unlock()
		return
	}
	a.laneValues = nil
	a.laneSet = nil
	if values != nil {
		// Keep the slice non-nil even when empty: an empty, non-nil
		// list serves nothing, while nil means no restriction.
		a.laneValues = append([]data.Key{}, values...)
		a.laneSet = make(map[data.Key]bool, len(values))
		for _, v := range values {
			a.laneSet[v] = true
		}
	}
	// The lane values apply over the held rows, so the served set follows
	// at once with no fetch — including the empty list, which serves
	// nothing and fetches nothing.
	a.reloadPending = true
	a.mu.Unlock()
}

// SetAgeField installs the record field holding when the row last
// changed, as the server's timestamp text. The age caps read it; with no
// age field set they do nothing. The served set follows at once and one
// ChangeReload is queued for Poll, as SetLaneValues does; no fetch.
func (a *KanbanAdapter) SetAgeField(field string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ageField == field {
		return
	}
	a.ageField = field
	a.reloadPending = true
}

// SetValueMaxAge implements inputs.KanbanAgeScopedSource: it stores, for
// each card value that has a cap, how long a card holding it is served
// after it last changed. A value absent from the map has no cap; nil or
// empty means no caps. The caps are one more rule over the held rows,
// beside the lane values; the served set follows at once and one
// ChangeReload is queued for Poll, as SetLaneValues does; no fetch.
func (a *KanbanAdapter) SetValueMaxAge(maxAge map[data.Key]time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ageCapsEqual(maxAge, a.maxAge) {
		return
	}
	var cp map[data.Key]time.Duration
	for k, v := range maxAge {
		if v <= 0 {
			continue
		}
		if cp == nil {
			cp = make(map[data.Key]time.Duration, len(maxAge))
		}
		cp[k] = v
	}
	a.maxAge = cp
	a.reloadPending = true
}

// ageCapsEqual reports whether two cap maps hold the same caps; nil and
// empty both mean no caps.
func ageCapsEqual(a, b map[data.Key]time.Duration) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// resplit divides the board's Where into pushed and in-memory children and
// hands the pushed ones to the wrapped source. It reports whether the
// pushed set changed (the caller then waits for the source's echo instead
// of publishing its own reload).
func (a *KanbanAdapter) resplit() (pushedChanged bool) {
	children := splitKanbanWhere(a.snapshotWhere())
	var pushed map[int]predicate.Node
	var mem []predicate.Node
	if rs, ok := a.src.(kanbanRuleSource); ok {
		for i, c := range children {
			if rs.SupportsRule(i, c) {
				if pushed == nil {
					pushed = map[int]predicate.Node{}
				}
				pushed[len(pushed)] = c
				continue
			}
			mem = append(mem, c)
		}
	} else {
		mem = children
	}
	sig := pushedSig(pushed)
	progs := make([]*predicate.Program, 0, len(mem))
	for _, c := range mem {
		p, err := predicate.CompileIn(c, time.Local)
		if err != nil {
			progs = append(progs, nil) // fail closed: denies every row
			continue
		}
		progs = append(progs, p)
	}
	a.mu.Lock()
	a.memNodes = mem
	a.memProgs = progs
	same := sig == a.pushSig
	if !same {
		a.pushed = pushed
		a.pushSig = sig
	}
	a.mu.Unlock()
	if same {
		return false
	}
	if rs, ok := a.src.(kanbanRuleSource); ok {
		rs.SetRules(pushed, inputs.FilterLogicAnd)
	}
	return true
}

// recheckPushed hands over children the wrapped source has started to
// accept since the split — SupportsRule answers false until the table's
// shape is known. It calls SetRules only when the pushed set actually
// changed, so a Poll with nothing new never refetches.
func (a *KanbanAdapter) recheckPushed() {
	a.mu.Lock()
	if len(a.memNodes) == 0 {
		a.mu.Unlock()
		return
	}
	where := a.where
	a.mu.Unlock()
	rs, ok := a.src.(kanbanRuleSource)
	if !ok {
		return
	}
	children := splitKanbanWhere(where)
	var pushed map[int]predicate.Node
	// Re-run the split, keeping each child's current side unless it newly
	// accepts: a child already pushed stays pushed, a refused one stays in
	// memory until the source accepts it.
	a.mu.Lock()
	pushedNow := a.pushed
	a.mu.Unlock()
	pushedIDs := map[string]bool{}
	for _, c := range pushedNow {
		pushedIDs[c.Canonical()] = true
	}
	for i, c := range children {
		if pushedIDs[c.Canonical()] {
			if pushed == nil {
				pushed = map[int]predicate.Node{}
			}
			pushed[len(pushed)] = c
			continue
		}
		if rs.SupportsRule(i, c) {
			if pushed == nil {
				pushed = map[int]predicate.Node{}
			}
			pushed[len(pushed)] = c
		}
	}
	sig := pushedSig(pushed)
	a.mu.Lock()
	if sig == a.pushSig {
		a.mu.Unlock()
		return
	}
	a.pushed = pushed
	a.pushSig = sig
	// The handed-over children stay compiled in memory too: the held rows
	// predate the newly-pushed filter, so dropping the memory rule before
	// the source's echo refetches would briefly widen the served set. Both
	// sides applying one rule serves the same set.
	a.mu.Unlock()
	rs.SetRules(pushed, inputs.FilterLogicAnd)
}

// snapshotWhere reads the board's filter under the lock.
func (a *KanbanAdapter) snapshotWhere() predicate.Node {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.where
}

// refetch reads the wrapped source's complete row set, unless the lane
// values serve nothing (then it only republishes). Overlapping walks never
// run: a change mid-walk sets restart and one more walk follows, started
// by Poll once the walk in flight lands.
func (a *KanbanAdapter) refetch() {
	a.mu.Lock()
	if a.laneValues != nil && len(a.laneValues) == 0 {
		a.reloadPending = true
		a.mu.Unlock()
		return
	}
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
// so an asynchronous source paces it across Polls. Whether the walk
// counts toward loaded-once is decided at the start, from whether the
// wrapped source is awake then.
func (a *KanbanAdapter) startWalk() {
	counts := a.srcAwake()
	data.FetchAll(a.src, "", func(rows []data.Row, err error) {
		a.mu.Lock()
		var refused RateLimitedError
		if counts && !a.loaded && !errors.As(err, &refused) {
			a.loaded = true
			a.firstLoadErr = err
		}
		if err != nil {
			a.lastErr = err
		} else {
			a.rows = rows
			a.reindexLocked()
			a.lastErr = nil
			if !a.restart {
				a.fetches++
			}
		}
		// This walk is over either way. A change that arrived mid-walk
		// asks Poll for one more (walkAgain); Poll starts it only once no
		// walk is in flight, so the flag must clear here too — leaving it
		// set parked the follow-up for good, and every later change then
		// only set restart on a walk that never ran.
		a.inflight = false
		if a.restart {
			a.restart = false
			a.walkAgain = true
		}
		a.reloadPending = true
		a.mu.Unlock()
	})
}

// srcAwake reports whether the wrapped source is awake: a source with
// an Activated channel whose channel is still open is asleep; any other
// source (a function source, which has no such method) is always awake.
func (a *KanbanAdapter) srcAwake() bool {
	type activatedSource interface{ Activated() <-chan struct{} }
	s, ok := a.src.(activatedSource)
	if !ok {
		return true
	}
	select {
	case <-s.Activated():
		return true
	default:
		return false
	}
}

// reindexLocked rebuilds the key index over rows. Caller holds a.mu.
func (a *KanbanAdapter) reindexLocked() {
	idx := make(map[data.Key]int, len(a.rows))
	for i, r := range a.rows {
		idx[r.Key] = i
	}
	a.byKey = idx
}

// splitKanbanWhere divides the board's Where into its top-level children:
// the AND root's children, or the whole node when any other root — so one
// OR (or one leaf) is pushed or memoried whole, and ANDed children divide.
func splitKanbanWhere(where predicate.Node) []predicate.Node {
	if kanbanWhereEmpty(where) {
		return nil
	}
	if where.Op == predicate.OpAnd {
		return append([]predicate.Node(nil), where.Args...)
	}
	return []predicate.Node{where}
}

// kanbanWhereEmpty reports a zero filter: no constraint.
func kanbanWhereEmpty(n predicate.Node) bool {
	return n.Op == "" && n.Ref == "" && n.ValRef == "" && len(n.Args) == 0 && n.Arg == nil && n.Val == nil && n.Msg == ""
}

// pushedSig canonicalises a pushed set for change detection.
func pushedSig(pushed map[int]predicate.Node) string {
	if len(pushed) == 0 {
		return ""
	}
	keys := make([]int, 0, len(pushed))
	for k := range pushed {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := ""
	for _, k := range keys {
		out += pushed[k].Canonical() + "\x00"
	}
	return out
}

// ProjectKanbanCard reads one row's Record through mapping into the card the
// board renders. Card identity is the row key — the same identity a move
// persists against. A list-valued slot reads a list field (each entry one
// chip) or a single value (one chip); anything else leaves the slot empty.
// Icon and IconLabel read their mapped fields; empty reads leave them empty.
func ProjectKanbanCard(key data.Key, record map[string]any, m inputs.KanbanCardMapping) inputs.KanbanCard {
	card := inputs.KanbanCard{
		Key:       key,
		Column:    data.Key(FormatRecordValue(record, m.ColumnField)),
		Title:     FormatRecordValue(record, m.TitleField),
		Badge:     FormatRecordValue(record, m.BadgeField),
		Labels:    stringList(record, m.LabelsField),
		Assignees: stringList(record, m.AssigneesField),
		Icon:      FormatRecordValue(record, m.IconField),
		IconLabel: FormatRecordValue(record, m.IconLabelField),
	}
	// A board card's row access follows the row's `_access`: an empty
	// `writable` makes the card read-only, so it cannot be dragged.
	if acc, ok := AccessOf(record); ok && len(acc.Writable) == 0 {
		card.Access = core.AccessRead
	}
	return card
}

// stringList reads a chip slot: a list field yields one chip per entry, a
// single value yields one chip, anything else yields none.
func stringList(record map[string]any, field string) []string {
	if field == "" || record == nil {
		return nil
	}
	switch v := record[field].(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, FormatRecordValue(map[string]any{"v": e}, "v"))
		}
		return out
	case nil:
		return nil
	default:
		if s := FormatRecordValue(record, field); s != "" {
			return []string{s}
		}
		return nil
	}
}

// KanbanSaver adapts a row-update call to inputs.KanbanMoveSource: a drop
// writes the lane-key field back, fire-and-reconcile — a denied write never
// echoes, so the card stays put with no rollback code. It is ticket-agnostic
// by construction: any table with a lane-key field persists moves through it.
type KanbanSaver struct {
	// Update writes fields on the row id; typically src.Update from the
	// emitted binding, closing over the board's own query source.
	Update func(ctx context.Context, id string, fields map[string]any) error
	// Field is the lane-key field a drop writes (the spec's ColumnField).
	Field string
}

// MoveCard persists the drop — writing the target's value to the lane-key
// field — and reports through done exactly once, per the KanbanMoveSource
// invariant. The saver is not a guide: every lane stays a target.
func (s KanbanSaver) MoveCard(key data.Key, target inputs.KanbanMoveTarget, _ int, done func(ok bool)) {
	go func() {
		done(s.Update(context.Background(), string(key), map[string]any{s.Field: string(target.Value)}) == nil)
	}()
}

// KanbanMethodMove adapts a page method to inputs.KanbanMoveSource: a drop
// calls the method with the card key and the new lane key, which owns
// persistence itself. It reports done(true) immediately — fire-and-forget —
// because there is no echo contract to honor: unlike the saver, a method
// move never reconciles against a write result.
type KanbanMethodMove struct {
	// Call runs the author's page method (key, new lane key).
	Call func(key, column string)
}

// MoveCard calls the page method with the card key and the target's value
// and reports through done. A nil Call still reports done(true): an
// unconfigured method must not hang the board's in-flight bookkeeping. The
// method move is not a guide: every lane stays a target.
func (m KanbanMethodMove) MoveCard(key data.Key, target inputs.KanbanMoveTarget, _ int, done func(ok bool)) {
	go func() {
		if m.Call != nil {
			m.Call(string(key), string(target.Value))
		}
		done(true)
	}()
}

// Compile-time assertions: KanbanAdapter serves the board's card, filter,
// lane-value and lane-age seams plus Poller; both move adapters satisfy the
// move seam.
var (
	_ inputs.KanbanSource            = (*KanbanAdapter)(nil)
	_ inputs.KanbanFilteringSource   = (*KanbanAdapter)(nil)
	_ inputs.KanbanValueScopedSource = (*KanbanAdapter)(nil)
	_ inputs.KanbanAgeScopedSource   = (*KanbanAdapter)(nil)
	_ data.Poller                    = (*KanbanAdapter)(nil)
	_ inputs.KanbanMoveSource        = KanbanSaver{}
	_ inputs.KanbanMoveSource        = KanbanMethodMove{}
)
