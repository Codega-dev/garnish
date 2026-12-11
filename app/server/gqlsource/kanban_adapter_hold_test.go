package gqlsource

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// kanbanFakeSource is a controllable rows source for adapter tests: it
// applies pushed rules server-side (with predicate.Evaluate, the same
// semantics the adapter's in-memory programs use) and queues every Page
// result and change broadcast for Poll, like *Source.
type kanbanFakeSource struct {
	mu            sync.Mutex
	rows          []data.Row
	changes       core.Publisher[data.Change[data.Row]]
	pending       []func()
	pushed        map[int]predicate.Node
	accept        map[string]bool
	pageLimit     int
	fetchErr      error
	pageCalls     int
	setRulesCalls int
	reloads       int
}

func newKanbanFakeSource(rows []data.Row) *kanbanFakeSource {
	return &kanbanFakeSource{rows: rows, accept: map[string]bool{}}
}

// Changes implements data.PagedSource[data.Row].
func (f *kanbanFakeSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &f.changes
}

// Page implements data.PagedSource[data.Row]: pushed rules filter
// server-side, the window clamps to pageLimit, and done queues for Poll.
func (f *kanbanFakeSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	f.mu.Lock()
	f.pageCalls++
	filtered := f.filteredLocked()
	if f.fetchErr != nil {
		err := f.fetchErr
		f.pending = append(f.pending, func() { done(data.Page[data.Row]{}, err) })
		f.mu.Unlock()
		return
	}
	n := limit
	if f.pageLimit > 0 && (n <= 0 || n > f.pageLimit) {
		n = f.pageLimit
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(filtered) {
		offset = len(filtered)
	}
	end := len(filtered)
	if n > 0 && offset+n < end {
		end = offset + n
	}
	window := append([]data.Row(nil), filtered[offset:end]...)
	total := len(filtered)
	f.pending = append(f.pending, func() { done(data.Page[data.Row]{Items: window, Total: total}, nil) })
	f.mu.Unlock()
}

// Poll delivers every queued result, on the caller's goroutine.
func (f *kanbanFakeSource) Poll() {
	f.mu.Lock()
	q := f.pending
	f.pending = nil
	f.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

// filteredLocked applies the pushed rules ANDed over the rows. Caller
// holds f.mu.
func (f *kanbanFakeSource) filteredLocked() []data.Row {
	if len(f.pushed) == 0 {
		return f.rows
	}
	var out []data.Row
	for _, r := range f.rows {
		rec := r.Record
		resolve := func(ref string) any { return RecordValue(rec, ref) }
		ok := true
		for _, n := range f.pushed {
			if pass, _ := predicate.Evaluate(n, resolve); !pass {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}

// SupportsRule accepts a rule when every leaf ref is in the known schema.
func (f *kanbanFakeSource) SupportsRule(_ int, rule predicate.Node) bool {
	refs := map[string]bool{}
	collectKanbanRefs(rule, refs)
	for ref := range refs {
		if !f.accept[ref] {
			return false
		}
	}
	return true
}

// SetRules stores the pushed rules and echoes a reload through Poll.
func (f *kanbanFakeSource) SetRules(rules map[int]predicate.Node, _ inputs.FilterLogic) {
	f.mu.Lock()
	f.setRulesCalls++
	cp := map[int]predicate.Node{}
	for k, v := range rules {
		cp[k] = v
	}
	f.pushed = cp
	f.pending = append(f.pending, func() {
		f.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
	})
	f.mu.Unlock()
}

// publishReload queues one wrapped reload, delivered on the next Poll.
func (f *kanbanFakeSource) publishReload() {
	f.mu.Lock()
	f.pending = append(f.pending, func() {
		f.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
	})
	f.mu.Unlock()
}

func collectKanbanRefs(n predicate.Node, out map[string]bool) {
	switch n.Op {
	case predicate.OpAnd, predicate.OpOr:
		for _, a := range n.Args {
			collectKanbanRefs(a, out)
		}
	case predicate.OpNot:
		if n.Arg != nil {
			collectKanbanRefs(*n.Arg, out)
		}
	default:
		if n.Ref != "" {
			out[n.Ref] = true
		}
	}
}

var _ kanbanRuleSource = (*kanbanFakeSource)(nil)
var _ data.Poller = (*kanbanFakeSource)(nil)

// kanbanTestRow builds one adapter-test row.
func kanbanTestRow(id, title, state, stateID, kind string) data.Row {
	return data.Row{Key: data.Key(id), Record: map[string]any{
		"id": id, "title": title, "state": state, "stateId": stateID, "kind": kind,
	}}
}

// pumpAdapter polls until cond holds or the deadline passes.
func pumpAdapter(t *testing.T, a *KanbanAdapter, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		a.Poll()
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition never held")
}

// adapterCards reads the adapter's served set synchronously.
func adapterCards(t *testing.T, a *KanbanAdapter) []inputs.KanbanCard {
	t.Helper()
	var got []inputs.KanbanCard
	var gotErr error
	done := false
	a.Page("", 0, 0, func(p data.Page[inputs.KanbanCard], err error) {
		got, gotErr, done = p.Items, err, true
	})
	if !done {
		t.Fatal("Page did not resolve synchronously")
	}
	if gotErr != nil {
		t.Fatalf("Page: %v", gotErr)
	}
	return got
}

func cardKeys(cards []inputs.KanbanCard) []string {
	keys := make([]string, len(cards))
	for i, c := range cards {
		keys[i] = string(c.Key)
	}
	return keys
}

// TestKanbanAdapterHoldsEveryRowOfPagedFake: the adapter holds every row
// of a fake that pages (more rows than one page); a wrapped reload causes
// one refetch and one reload of its own.
func TestKanbanAdapterHoldsEveryRowOfPagedFake(t *testing.T) {
	rows := []data.Row{
		kanbanTestRow("r1", "One", "todo", "s1", "bugs"),
		kanbanTestRow("r2", "Two", "doing", "s2", "bugs"),
		kanbanTestRow("r3", "Three", "todo", "s1", "tasks"),
		kanbanTestRow("r4", "Four", "doing", "s2", "tasks"),
		kanbanTestRow("r5", "Five", "done", "s3", "bugs"),
	}
	fake := newKanbanFakeSource(rows)
	fake.pageLimit = 2
	a := NewKanbanAdapter(fake, boardMapping())
	defer a.Close()

	reloads := 0
	unsub := a.Changes().Subscribe(func(c data.Change[inputs.KanbanCard]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()

	pumpAdapter(t, a, func() bool { return reloads >= 1 })
	if got := adapterCards(t, a); len(got) != 5 {
		t.Fatalf("served %d cards, want all 5 held rows: %v", len(got), cardKeys(got))
	}
	if fake.pageCalls != 3 {
		t.Errorf("pageCalls = %d, want 3 for one 5-row walk at 2 per page", fake.pageCalls)
	}

	before := fake.pageCalls
	fake.publishReload()
	pumpAdapter(t, a, func() bool { return reloads >= 2 })
	if fake.pageCalls-before != 3 {
		t.Errorf("reload caused %d page calls, want one refetch (3 pages)", fake.pageCalls-before)
	}
	if reloads != 2 {
		t.Errorf("reloads = %d, want exactly one more reload of its own", reloads)
	}
	if got := adapterCards(t, a); len(got) != 5 {
		t.Errorf("after reload served %d cards, want 5", len(got))
	}
}

// TestKanbanAdapterRecordAndDecorator: Record returns the held row's
// record, and the decorator runs over each projected card inside Page.
func TestKanbanAdapterRecordAndDecorator(t *testing.T) {
	fake := newKanbanFakeSource([]data.Row{kanbanTestRow("r1", "One", "todo", "s1", "bugs")})
	a := NewKanbanAdapter(fake, boardMapping())
	defer a.Close()
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })

	rec, ok := a.Record("r1")
	if !ok || rec["title"] != "One" {
		t.Fatalf("Record(r1) = %v, %v, want the held row's record", rec, ok)
	}
	if _, ok := a.Record("missing"); ok {
		t.Error("Record(missing) reported found")
	}

	a.SetCardDecorator(func(record map[string]any, card *inputs.KanbanCard) {
		card.Icon = "bug_report"
	})
	got := adapterCards(t, a)
	if len(got) != 1 || got[0].Icon != "bug_report" {
		t.Errorf("cards = %+v, want the decorator's icon", got)
	}
}

// TestKanbanAdapterIconAndIconLabel: ProjectKanbanCard reads IconField and
// IconLabelField.
func TestKanbanAdapterIconAndIconLabel(t *testing.T) {
	m := boardMapping()
	m.IconField = "kindIcon"
	m.IconLabelField = "kind"
	card := ProjectKanbanCard("r1", map[string]any{
		"title": "One", "state": "todo", "kindIcon": "bug_report", "kind": "Bug",
	}, m)
	if card.Icon != "bug_report" || card.IconLabel != "Bug" {
		t.Errorf("card = %+v, want icon and icon label projected", card)
	}
}

// TestKanbanAdapterPushdownSplit: a rule the fake accepts is pushed (and
// applied server-side) while one it refuses is applied in memory — and the
// served set is the same either way.
func TestKanbanAdapterPushdownSplit(t *testing.T) {
	rows := []data.Row{
		kanbanTestRow("r1", "Alpha", "todo", "s1", "bugs"),
		kanbanTestRow("r2", "Beta", "doing", "s2", "bugs"),
		kanbanTestRow("r3", "Alpha", "doing", "s2", "tasks"),
	}
	newAdapter := func(accept map[string]bool) (*KanbanAdapter, *kanbanFakeSource) {
		fake := newKanbanFakeSource(rows)
		fake.accept = accept
		return NewKanbanAdapter(fake, boardMapping()), fake
	}
	where := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "title", Val: "Alpha"},
		{Op: predicate.OpEq, Ref: "state", Val: "todo"},
	}}

	pushed, fake := newAdapter(map[string]bool{"state": true})
	defer pushed.Close()
	pushed.SetWhere(where)
	pumpAdapter(t, pushed, func() bool { return len(adapterCards(t, pushed)) == 1 })
	fake.mu.Lock()
	pushedCount := len(fake.pushed)
	setRulesCalls := fake.setRulesCalls
	fake.mu.Unlock()
	if setRulesCalls == 0 || pushedCount != 1 {
		t.Errorf("setRulesCalls = %d with %d pushed children, want the state rule pushed", setRulesCalls, pushedCount)
	}
	pushedKeys := cardKeys(adapterCards(t, pushed))
	if len(pushedKeys) != 1 || pushedKeys[0] != "r1" {
		t.Errorf("pushed served = %v, want [r1]", pushedKeys)
	}

	mem, _ := newAdapter(map[string]bool{})
	defer mem.Close()
	mem.SetWhere(where)
	pumpAdapter(t, mem, func() bool { return len(adapterCards(t, mem)) == 1 })
	memKeys := cardKeys(adapterCards(t, mem))
	if len(memKeys) != 1 || memKeys[0] != "r1" {
		t.Errorf("memory served = %v, want [r1] — the same set either way", memKeys)
	}
}

// TestKanbanAdapterHandsOverOnPoll: a child refused at first (the schema
// is not known yet) and accepted later is handed over from Poll, and the
// served set does not change.
func TestKanbanAdapterHandsOverOnPoll(t *testing.T) {
	rows := []data.Row{
		kanbanTestRow("r1", "Alpha", "todo", "s1", "bugs"),
		kanbanTestRow("r2", "Alpha", "doing", "s2", "bugs"),
	}
	fake := newKanbanFakeSource(rows) // schema unknown: nothing accepted
	a := NewKanbanAdapter(fake, boardMapping())
	defer a.Close()
	where := predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "state", Val: "todo"},
	}}
	a.SetWhere(where)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })
	fake.mu.Lock()
	if fake.setRulesCalls != 0 {
		t.Fatalf("setRulesCalls = %d before the schema is known, want none", fake.setRulesCalls)
	}
	fake.mu.Unlock()

	before := cardKeys(adapterCards(t, a))
	fake.mu.Lock()
	fake.accept["state"] = true // the table's shape has been learned
	fake.mu.Unlock()
	pumpAdapter(t, a, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.setRulesCalls >= 1
	})
	fake.mu.Lock()
	pushedCount := len(fake.pushed)
	fake.mu.Unlock()
	if pushedCount != 1 {
		t.Errorf("pushed children = %d after handover, want 1", pushedCount)
	}
	// The echo refetches; the served set stays the same throughout.
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })
	if after := cardKeys(adapterCards(t, a)); len(after) != 1 || after[0] != before[0] {
		t.Errorf("served = %v after handover, want %v", after, before)
	}
}

// TestKanbanAdapterLaneValues: lane values restrict the set; an empty,
// non-nil list serves nothing and fetches nothing.
func TestKanbanAdapterLaneValues(t *testing.T) {
	rows := []data.Row{
		kanbanTestRow("r1", "One", "todo", "s1", "bugs"),
		kanbanTestRow("r2", "Two", "doing", "s2", "bugs"),
		kanbanTestRow("r3", "Three", "done", "s3", "bugs"),
	}
	fake := newKanbanFakeSource(rows)
	a := NewKanbanAdapter(fake, boardMapping())
	defer a.Close()
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 3 })

	a.SetLaneValues([]data.Key{"todo", "doing"})
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 2 })
	if got := cardKeys(adapterCards(t, a)); len(got) != 2 || got[0] != "r1" || got[1] != "r2" {
		t.Errorf("laned = %v, want [r1 r2]", got)
	}

	calls := func() int {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.pageCalls
	}
	before := calls()
	a.SetLaneValues([]data.Key{})
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 0 })
	if got := calls(); got != before {
		t.Errorf("empty lane list fetched: %d page calls, want none", got-before)
	}

	a.SetLaneValues(nil)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 3 })
}

// TestKanbanAdapterFunctionSourceGetsAllInMemory: a wrapped source that is
// not a *Source gets nothing pushed and everything applied in memory.
func TestKanbanAdapterFunctionSourceGetsAllInMemory(t *testing.T) {
	rows := []data.Row{
		kanbanTestRow("r1", "Alpha", "todo", "s1", "bugs"),
		kanbanTestRow("r2", "Beta", "todo", "s1", "bugs"),
	}
	plain := &kanbanPlainSource{rows: rows}
	a := NewKanbanAdapter(plain, boardMapping())
	defer a.Close()
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 2 })

	a.SetWhere(predicate.Node{Op: predicate.OpEq, Ref: "title", Val: "Alpha"})
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })
	if got := cardKeys(adapterCards(t, a)); len(got) != 1 || got[0] != "r1" {
		t.Errorf("served = %v, want [r1] applied in memory", got)
	}
}

// kanbanPlainSource is a bare function source: Page plus Changes, no
// push-down, resolving synchronously like an in-memory log.
type kanbanPlainSource struct {
	rows    []data.Row
	changes core.Publisher[data.Change[data.Row]]
}

func (s *kanbanPlainSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

func (s *kanbanPlainSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	total := len(s.rows)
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
	done(data.Page[data.Row]{Items: append([]data.Row(nil), s.rows[offset:end]...), Total: total}, nil)
}

// TestKanbanAdapterFetchErrorKeepsRows: a fetch that fails keeps the rows
// it had and exposes the error through Err.
func TestKanbanAdapterFetchErrorKeepsRows(t *testing.T) {
	fake := newKanbanFakeSource([]data.Row{kanbanTestRow("r1", "One", "todo", "s1", "bugs")})
	a := NewKanbanAdapter(fake, boardMapping())
	defer a.Close()
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })

	fake.mu.Lock()
	fake.fetchErr = errors.New("boom")
	fake.mu.Unlock()
	fake.publishReload()
	pumpAdapter(t, a, func() bool { return a.Err() != nil })
	if got := adapterCards(t, a); len(got) != 1 {
		t.Errorf("after failed fetch served %d cards, want the kept row", len(got))
	}

	fake.mu.Lock()
	fake.fetchErr = nil
	fake.mu.Unlock()
	fake.publishReload()
	pumpAdapter(t, a, func() bool { return a.Err() == nil && len(adapterCards(t, a)) == 1 })
}

// TestKanbanAdapterChangeMidWalkWalksAgain: a wrapped change that lands
// while a walk is paging causes exactly one more walk once it lands, and
// a later change still refetches — the follow-up walk is never parked.
// Fetches counts settled walks only: the walk the change superseded does
// not count, the one after it does.
func TestKanbanAdapterChangeMidWalkWalksAgain(t *testing.T) {
	src := newKanbanFakeSource([]data.Row{
		kanbanTestRow("a", "A", "open", "s1", "bugs"),
		kanbanTestRow("b", "B", "open", "s1", "bugs"),
		kanbanTestRow("c", "C", "open", "s1", "bugs"),
	})
	src.pageLimit = 1
	a := NewKanbanAdapter(src, inputs.KanbanCardMapping{TitleField: "title", ColumnField: "state"})
	defer a.Close()
	pageCalls := func() int {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.pageCalls
	}
	// The first page is queued; the change lands with it, mid-walk.
	src.publishReload()
	pumpAdapter(t, a, func() bool { return a.Fetches() == 1 })
	for i := 0; i < 20; i++ {
		a.Poll()
	}
	if n := a.Fetches(); n != 1 {
		t.Fatalf("a change mid-walk settled %d fetches, want 1 (the superseded walk not counted)", n)
	}
	twoWalks := pageCalls()
	src.publishReload()
	pumpAdapter(t, a, func() bool { return a.Fetches() == 2 })
	for i := 0; i < 20; i++ {
		a.Poll()
	}
	if oneWalk := pageCalls() - twoWalks; oneWalk == 0 || twoWalks != 2*oneWalk {
		t.Errorf("page calls = %d for the superseded walk and its follow-up, %d for one walk; want exactly two walks first", twoWalks, oneWalk)
	}
	if got := strings.Join(cardKeys(adapterCards(t, a)), ","); got != "a,b,c" {
		t.Errorf("held cards = %s, want a,b,c", got)
	}
	if rows := a.HeldRows(); len(rows) != 3 {
		t.Errorf("HeldRows = %d rows, want 3", len(rows))
	}
}
