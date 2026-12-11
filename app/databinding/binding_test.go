package databinding

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// fakeSource records every filter pushed through SetFilter.
type fakeSource struct {
	filters []map[string]any
}

func (f *fakeSource) SetFilter(m map[string]any) { f.filters = append(f.filters, m) }

func (f *fakeSource) last() map[string]any {
	if len(f.filters) == 0 {
		return nil
	}
	return f.filters[len(f.filters)-1]
}

// fakeScalar is a synchronous ScalarSource: SetFilter publishes a reload (like
// AggregateSource), and Fetch returns value immediately so tests need no Poll.
type fakeScalar struct {
	fakeSource
	changes core.Publisher[data.Change[float64]]
	value   float64
	fetches int
}

func (f *fakeScalar) Changes() *core.Publisher[data.Change[float64]] { return &f.changes }

func (f *fakeScalar) Fetch(done func(float64, error)) {
	f.fetches++
	done(f.value, nil)
}

func (f *fakeScalar) SetFilter(m map[string]any) {
	f.fakeSource.SetFilter(m)
	f.changes.Publish(data.Change[float64]{Kind: data.ChangeReload})
}

// widget is a tiny observable string value standing in for an Autocomplete /
// Tree selection: Set records the value and notifies subscribers.
type widget struct {
	val  string
	subs []func()
}

func (w *widget) read() any { return w.val }

func (w *widget) subscribe(fn func()) func() {
	w.subs = append(w.subs, fn)
	return func() {}
}

func (w *widget) set(v string) {
	w.val = v
	for _, fn := range w.subs {
		fn()
	}
}

func filterBindingFor(key string, w *widget, policy EmptyPolicy) FilterBinding {
	return FilterBinding{Key: key, Read: w.read, Subscribe: w.subscribe, OnEmpty: policy}
}

func TestRowsBindingPushesInitialAndReactsToChange(t *testing.T) {
	src := &fakeSource{}
	status := &widget{val: "open"}
	b := Bind(Config{
		Source:   src,
		Filters:  []FilterBinding{filterBindingFor("status", status, UseValue)},
		Debounce: Immediate, // this test asserts change→apply with no Poll
	})
	defer b.Close()

	if got := src.last(); got["status"] != "open" {
		t.Fatalf("initial filter = %v, want status=open", got)
	}
	status.set("closed")
	if got := src.last(); got["status"] != "closed" {
		t.Errorf("after change filter = %v, want status=closed", got)
	}
}

func TestFilterBindingNestsUnderOperator(t *testing.T) {
	src := &fakeSource{}
	name := &widget{val: "Ada"}
	b := Bind(Config{
		Source: src,
		Filters: []FilterBinding{
			{Key: "name", Read: name.read, Subscribe: name.subscribe, Op: "_eq"},
		},
	})
	defer b.Close()
	got := src.last()["name"]
	nested, ok := got.(map[string]any)
	if !ok || nested["_eq"] != "Ada" {
		t.Errorf("operand should nest under _eq, got %#v", got)
	}
}

func TestRowsBindingFoldsConstant(t *testing.T) {
	src := &fakeSource{}
	groups := &widget{val: "g-1"}
	b := Bind(Config{
		Source: src,
		Filters: []FilterBinding{
			{Key: "archived", Const: false},
			filterBindingFor("groupId", groups, UseValue),
		},
	})
	defer b.Close()
	got := src.last()
	if got["archived"] != false || got["groupId"] != "g-1" {
		t.Errorf("filter = %v, want archived=false groupId=g-1", got)
	}
}

func TestDropClauseOmitsEmptyOperand(t *testing.T) {
	src := &fakeSource{}
	q := &widget{val: ""}
	b := Bind(Config{
		Source:   src,
		Filters:  []FilterBinding{filterBindingFor("q", q, DropClause)},
		Debounce: Immediate,
	})
	defer b.Close()
	if _, ok := src.last()["q"]; ok {
		t.Errorf("empty DropClause operand should be omitted, got %v", src.last())
	}
	q.set("hello")
	if src.last()["q"] != "hello" {
		t.Errorf("after typing, filter = %v, want q=hello", src.last())
	}
}

func TestUseValueKeepsEmptyOperand(t *testing.T) {
	src := &fakeSource{}
	q := &widget{val: ""}
	b := Bind(Config{
		Source:  src,
		Filters: []FilterBinding{filterBindingFor("q", q, UseValue)},
	})
	defer b.Close()
	if v, ok := src.last()["q"]; !ok || v != "" {
		t.Errorf("UseValue should keep the empty operand, got %v", src.last())
	}
}

func TestSkipQuerySuppressesUntilOperandArrives(t *testing.T) {
	src := &fakeSource{}
	master := &widget{val: ""}
	b := Bind(Config{
		Source:   src,
		Filters:  []FilterBinding{filterBindingFor("groupId", master, SkipQuery)},
		Debounce: Immediate,
	})
	defer b.Close()
	if len(src.filters) != 0 {
		t.Fatalf("SkipQuery with empty operand should not push a filter, got %v", src.filters)
	}
	master.set("g-7")
	if got := src.last(); got["groupId"] != "g-7" {
		t.Errorf("after master select, filter = %v, want groupId=g-7", got)
	}
}

func TestValueBindingDeliversScalar(t *testing.T) {
	sc := &fakeScalar{value: 42}
	status := &widget{val: "open"}
	var delivered float64
	got := 0
	b := BindValue(ValueConfig{
		Source:   sc,
		Set:      func(v float64) { delivered = v; got++ },
		Filters:  []FilterBinding{filterBindingFor("status", status, UseValue)},
		Debounce: Immediate,
	})
	defer b.Close()

	if delivered != 42 {
		t.Fatalf("initial delivered = %v, want 42", delivered)
	}
	if got != 1 {
		t.Fatalf("initial deliveries = %d, want 1 (no double fetch)", got)
	}
	sc.value = 7
	status.set("closed")
	if delivered != 7 {
		t.Errorf("after change delivered = %v, want 7", delivered)
	}
	if sc.last()["status"] != "closed" {
		t.Errorf("scalar filter = %v, want status=closed", sc.last())
	}
}

func TestValueBindingSkipDeliversZero(t *testing.T) {
	sc := &fakeScalar{value: 99}
	master := &widget{val: ""}
	var delivered float64 = -1
	b := BindValue(ValueConfig{
		Source:  sc,
		Set:     func(v float64) { delivered = v },
		Filters: []FilterBinding{filterBindingFor("groupId", master, SkipQuery)},
	})
	defer b.Close()
	if delivered != 0 {
		t.Errorf("skip should deliver 0 to the sink, got %v", delivered)
	}
	if len(sc.filters) != 0 {
		t.Errorf("skip should not push a filter, got %v", sc.filters)
	}
}

func TestDebounceCoalesces(t *testing.T) {
	src := &fakeSource{}
	q := &widget{val: "a"}
	b := Bind(Config{
		Source:   src,
		Filters:  []FilterBinding{filterBindingFor("q", q, UseValue)},
		Debounce: 200 * time.Millisecond,
		Manual:   true, // skip the initial push so we count only debounced applies
	})
	defer b.Close()
	now := time.Unix(0, 0)
	b.now = func() time.Time { return now }

	q.set("ab")
	q.set("abc")
	q.set("abcd")
	if len(src.filters) != 0 {
		t.Fatalf("debounced changes should not apply yet, got %v", src.filters)
	}
	now = now.Add(100 * time.Millisecond)
	b.Poll()
	if len(src.filters) != 0 {
		t.Fatalf("before the window elapses, no apply; got %v", src.filters)
	}
	now = now.Add(150 * time.Millisecond) // 250ms total > 200ms
	b.Poll()
	if len(src.filters) != 1 {
		t.Fatalf("debounce should coalesce 3 changes into 1 apply, got %d", len(src.filters))
	}
	if src.last()["q"] != "abcd" {
		t.Errorf("coalesced apply used %v, want q=abcd (latest)", src.last())
	}
}

// TestDefaultDebounceApplies confirms an unset Debounce adopts DefaultDebounce
// (250ms) rather than applying immediately — the change waits for the window
// and a Poll, not every keystroke.
func TestDefaultDebounceApplies(t *testing.T) {
	src := &fakeSource{}
	q := &widget{val: "a"}
	b := Bind(Config{
		Source:  src,
		Filters: []FilterBinding{filterBindingFor("q", q, UseValue)},
		Manual:  true, // count only debounced applies, not the initial push
	})
	defer b.Close()
	now := time.Unix(0, 0)
	b.now = func() time.Time { return now }

	q.set("ab")
	now = now.Add(DefaultDebounce - time.Millisecond)
	b.Poll()
	if len(src.filters) != 0 {
		t.Fatalf("before the %v default window elapses, no apply; got %v", DefaultDebounce, src.filters)
	}
	now = now.Add(2 * time.Millisecond) // now past DefaultDebounce
	b.Poll()
	if len(src.filters) != 1 || src.last()["q"] != "ab" {
		t.Errorf("unset Debounce should coalesce under the %v default, got %v", DefaultDebounce, src.filters)
	}
}

// TestImmediateAppliesSynchronously confirms the Immediate escape applies a
// change with no debounce window and no Poll.
func TestImmediateAppliesSynchronously(t *testing.T) {
	src := &fakeSource{}
	q := &widget{val: "a"}
	b := Bind(Config{
		Source:   src,
		Filters:  []FilterBinding{filterBindingFor("q", q, UseValue)},
		Debounce: Immediate,
	})
	defer b.Close()
	n := len(src.filters)
	q.set("ab")
	if len(src.filters) != n+1 || src.last()["q"] != "ab" {
		t.Errorf("Immediate should apply on change with no Poll, got %v", src.filters)
	}
}

// reloadableSource is a fakeSource that also implements Reloadable, recording
// hard re-page requests so a test can assert Refresh forces one.
type reloadableSource struct {
	fakeSource
	reloads int
}

func (r *reloadableSource) Reload() { r.reloads++ }

// TestBinding_RefreshForcesReload confirms Refresh forces a hard source re-page
// even when the operand (and thus the filter) is unchanged — the post-insert /
// delete reload a Tree fires, which SetFilter alone no-ops on an equal filter.
func TestBinding_RefreshForcesReload(t *testing.T) {
	src := &reloadableSource{}
	w := &widget{val: "ada"}
	b := Bind(Config{Source: src, Filters: []FilterBinding{filterBindingFor("name", w, DropClause)}, Manual: true})
	defer b.Close()

	b.Refresh()
	if src.reloads != 1 {
		t.Fatalf("Refresh should force one Reload, got %d", src.reloads)
	}
	b.Refresh() // same operand → a real source no-ops SetFilter, but must still re-page
	if src.reloads != 2 {
		t.Errorf("Refresh on an unchanged filter must still Reload, got %d", src.reloads)
	}
}

// TestBinding_RefreshSkipsReloadWhenSkipped confirms an empty SkipQuery operand
// suppresses the forced re-page (the source is meant to stay empty).
func TestBinding_RefreshSkipsReloadWhenSkipped(t *testing.T) {
	src := &reloadableSource{}
	w := &widget{val: ""} // empty → SkipQuery suppresses the query
	b := Bind(Config{Source: src, Filters: []FilterBinding{filterBindingFor("masterId", w, SkipQuery)}, Manual: true})
	defer b.Close()

	b.Refresh()
	if src.reloads != 0 {
		t.Errorf("a SkipQuery binding with an empty operand should not Reload, got %d", src.reloads)
	}
}

// cycleSource re-enters the binding from inside SetFilter (a self-cascade):
// the reentrancy guard must drop the nested apply so SetFilter is called once.
type cycleSource struct {
	fakeSource
	b       *Binding
	reenter *widget
}

func (c *cycleSource) SetFilter(m map[string]any) {
	c.fakeSource.SetFilter(m)
	if c.reenter != nil {
		c.reenter.set("again") // triggers notify → apply re-entry
	}
}

func TestReentrancyGuardBreaksSelfCascade(t *testing.T) {
	cs := &cycleSource{}
	w := &widget{val: "x"}
	b := Bind(Config{
		Source:  cs,
		Filters: []FilterBinding{filterBindingFor("k", w, UseValue)},
		Manual:  true,
	})
	defer b.Close()
	cs.b = b
	cs.reenter = w
	b.Refresh() // one apply → SetFilter → reenter → apply (must be dropped)
	if len(cs.filters) != 1 {
		t.Errorf("reentrancy guard failed: SetFilter called %d times, want 1", len(cs.filters))
	}
}
