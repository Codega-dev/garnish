package databinding

import (
	"strconv"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/numfmt"
)

// FormatScalar renders a scalar query result for a text value-sink: a whole
// number drops its fraction (count/row totals read as "5", not "5.000000"),
// a fractional value keeps the shortest exact decimal. It is the default
// float64→string the emitted value-binding writes into a Label.
func FormatScalar(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// FormatAs renders a scalar query result in the value sink's configured number
// format. An empty format keeps the default FormatScalar output; any other
// string goes through glimmer's numfmt (an unknown one parses to KindAuto and
// writes as a plain grouped number).
func FormatAs(v float64, format string, decimals int, fromFraction bool) string {
	if format == "" {
		return FormatScalar(v)
	}
	return numfmt.Format{Kind: numfmt.ParseKind(format), Decimals: decimals, FromFraction: fromFraction}.Full(v)
}

// FilterSource is the data source a binding drives. Both gqlsource.Source
// (rows) and gqlsource.AggregateSource (scalar) satisfy it: SetFilter swaps
// the query's filter literal and re-pages / re-fetches.
type FilterSource interface {
	SetFilter(map[string]any)
}

// ScalarSource is the value-sink feed: a FilterSource that also resolves to a
// single scalar and broadcasts reloads. gqlsource.AggregateSource implements
// it. Fetch is asynchronous; Changes fires when SetFilter or a backend event
// invalidates the value.
type ScalarSource interface {
	FilterSource
	Fetch(done func(float64, error))
	Changes() *core.Publisher[data.Change[float64]]
}

// Suspendable is an optional FilterSource capability: while suspended the
// source yields no rows, so a rows-sink shows nothing. The binding toggles it
// to honour a SkipQuery operand on a rows query (a master-detail detail that
// is empty until a master row is picked). gqlsource.Source implements it.
type Suspendable interface {
	SetSuspended(bool)
}

// Reloadable is an optional FilterSource capability: a coarse re-page from the
// top that ignores whether the filter literal changed. Refresh uses it so a
// caller-driven reload after a mutation (where the filter is unchanged) still
// refetches — SetFilter alone no-ops on a byte-for-byte equal filter, which is
// why a freshly inserted/deleted row otherwise wouldn't appear until a restart.
// gqlsource.Source implements it.
type Reloadable interface {
	Reload()
}

// EmptyPolicy decides what an empty operand (nil or "") means for a filter
// key — the most common master-detail confusion, made explicit per operand.
type EmptyPolicy int

const (
	// UseValue passes the empty value straight into the filter (the query
	// runs with an empty operand). The default.
	UseValue EmptyPolicy = iota
	// DropClause omits this key from the filter when the operand is empty —
	// the query runs without that predicate.
	DropClause
	// SkipQuery suppresses the whole query while this operand is empty: the
	// source's filter is not updated and a value-sink is cleared to 0. Used
	// for a master-detail detail that should show nothing until a master
	// row is picked.
	SkipQuery
)

// FilterBinding ties one filter key to a live operand. Exactly one of Const
// or Read is meaningful: a Const operand is a literal folded into every
// rebuilt filter; a Read operand is a widget value re-read on each change,
// with Subscribe registering the change callback.
type FilterBinding struct {
	// Key is the GraphQL filter key (camelCase column, e.g. "groupId").
	Key string

	// Const, when non-nil, is a constant operand. Read / Subscribe are
	// ignored for a constant binding.
	Const any

	// Read returns the operand's current value (a widget accessor result).
	Read func() any

	// Subscribe registers a change callback and returns an unsubscribe
	// handle. The binding calls notify on every change. Nil for a constant.
	Subscribe func(notify func()) func()

	// Op is the comparison operator key (e.g. "_eq", "_ilike"). When set, the
	// operand is nested under it (`{col: {_eq: val}}`) to match the engine's
	// per-column filter shape; empty emits the bare value (flat).
	Op string

	// OnEmpty is the policy applied when the operand reads empty.
	OnEmpty EmptyPolicy
}

// DefaultDebounce is the debounce window applied when a Config leaves Debounce
// at its zero value. Coalescing keystrokes by a quarter second is the safe
// default for a live search filter — firing a query on every keystroke (the
// old zero-means-immediate behaviour) is a footgun. Pass Immediate to opt out.
const DefaultDebounce = 250 * time.Millisecond

// Immediate is the Debounce value that opts out of debouncing entirely, so an
// operand change applies synchronously with no Poll required. It exists because
// a plain 0 now means "use DefaultDebounce", not "apply immediately".
const Immediate time.Duration = -1

// resolveDebounce maps a configured Debounce to the effective window: the zero
// value adopts DefaultDebounce; a negative value (Immediate) disables it.
func resolveDebounce(d time.Duration) time.Duration {
	switch {
	case d < 0:
		return 0
	case d == 0:
		return DefaultDebounce
	default:
		return d
	}
}

// Config configures a rows binding (Source drives a Tree/Table/List that
// re-pages itself off the source's Changes). Debounce coalesces rapid operand
// changes (e.g. keystrokes in a search box); the zero value applies
// DefaultDebounce (250ms), Immediate applies with no debounce. A debounced
// rows binding must have its Poll pumped each frame (the generated bindData
// wires tree.OnUpdate = binding.Poll).
type Config struct {
	Source   FilterSource
	Filters  []FilterBinding
	Debounce time.Duration
	// Manual, when true, suppresses the initial filter push — the binding
	// waits for an explicit Refresh() (models.RefreshManual). Default
	// (false) pushes the initial filter on Bind (models.RefreshOnMount).
	Manual bool
}

// ValueConfig configures a value binding: Source resolves to a scalar that is
// written into the sink via Set (e.g. a Label's SetText after formatting).
type ValueConfig struct {
	Source   ScalarSource
	Set      func(float64)
	Filters  []FilterBinding
	Debounce time.Duration
	Manual   bool
}

// Binding is a live data binding. It owns the operand subscriptions and the
// reentrancy / debounce state; Close releases everything.
type Binding struct {
	source  FilterSource
	filters []FilterBinding
	unsubs  []func()

	applying   bool // reentrancy guard — see the package invariant
	debounce   time.Duration
	dirty      bool
	dirtySince time.Time
	now        func() time.Time

	// value-sink fields; nil scalar means this is a rows binding.
	scalar  ScalarSource
	set     func(float64)
	unsubCh func()
	fetchN  int // count of Fetch issues, so init can detect a no-op SetFilter
}

// Bind installs a rows binding from cfg and returns it. It subscribes to each
// widget operand and, unless cfg.Manual, pushes the initial filter so the
// bound widget pages with the right predicate from the first fetch.
func Bind(cfg Config) *Binding {
	b := &Binding{
		source:   cfg.Source,
		filters:  cfg.Filters,
		debounce: resolveDebounce(cfg.Debounce),
		now:      time.Now,
	}
	b.subscribeOperands()
	if !cfg.Manual {
		b.apply()
	}
	return b
}

// BindValue installs a value binding from cfg and returns it. It subscribes
// to each widget operand and to the scalar source's Changes (so SetFilter and
// backend events both refetch), then — unless cfg.Manual — pushes the initial
// filter and fetches the first value.
func BindValue(cfg ValueConfig) *Binding {
	b := &Binding{
		source:   cfg.Source,
		scalar:   cfg.Source,
		set:      cfg.Set,
		filters:  cfg.Filters,
		debounce: resolveDebounce(cfg.Debounce),
		now:      time.Now,
	}
	b.subscribeOperands()
	// Every reload (SetFilter-driven or backend-event-driven) funnels
	// through Changes → fetch. Subscribe before the initial push.
	b.unsubCh = cfg.Source.Changes().Subscribe(func(data.Change[float64]) {
		b.fetch()
	})
	if !cfg.Manual {
		b.applyInitial()
	}
	return b
}

// applyInitial pushes the initial filter and ensures the first scalar value
// is fetched. SetFilter normally drives the fetch via Changes; when the
// initial filter equals the source's construction filter SetFilter no-ops, so
// applyInitial falls back to an explicit fetch (avoids both a missed first
// value and a double fetch).
func (b *Binding) applyInitial() {
	filter, skip := b.buildFilter()
	if skip {
		b.deliver(0)
		return
	}
	before := b.fetchN
	b.source.SetFilter(filter)
	if b.scalar != nil && b.fetchN == before {
		b.fetch()
	}
}

// subscribeOperands wires notify to every non-constant operand's change
// publisher and remembers the unsubscribe handles for Close.
func (b *Binding) subscribeOperands() {
	for _, fb := range b.filters {
		if fb.Subscribe == nil {
			continue
		}
		b.unsubs = append(b.unsubs, fb.Subscribe(b.notify))
	}
}

// notify is the per-operand change callback. With no debounce it applies
// immediately; otherwise it marks the binding dirty for Poll to flush once
// the debounce window elapses (keeping the actual SetFilter on the UI
// goroutine that drives Poll).
func (b *Binding) notify() {
	if b.debounce <= 0 {
		b.apply()
		return
	}
	b.dirty = true
	b.dirtySince = b.now()
}

// Poll advances debounce and drains the scalar source's async fetch results.
// Call it once per frame on the UI goroutine for a debounced or value
// binding; a rows binding with no debounce needs no polling.
func (b *Binding) Poll() {
	if p, ok := b.scalar.(data.Poller); ok && p != nil {
		p.Poll()
	}
	if b.dirty && b.now().Sub(b.dirtySince) >= b.debounce {
		b.dirty = false
		b.apply()
	}
}

// Refresh forces an immediate filter rebuild + push, bypassing debounce. The
// trigger for models.RefreshManual and a caller-driven reload (a refresh button,
// a filter submit, or the reload a Tree fires after an insert/delete).
//
// apply() pushes the latest filter, but SetFilter no-ops when the filter is
// unchanged — the common case for a post-mutation reload, where without a forced
// re-page the new/removed row wouldn't show until a restart. So after applying,
// force a hard re-page (unless a SkipQuery operand is empty, where the source is
// meant to stay empty).
func (b *Binding) Refresh() {
	b.dirty = false
	b.apply()
	if _, skip := b.buildFilter(); skip {
		return
	}
	if r, ok := b.source.(Reloadable); ok {
		r.Reload()
	}
}

// apply rebuilds the filter and pushes it to the source. Non-reentrant: a
// SetFilter that cascades back into this binding is dropped.
func (b *Binding) apply() {
	if b.applying {
		return
	}
	b.applying = true
	defer func() { b.applying = false }()

	filter, skip := b.buildFilter()
	if skip {
		// Value sink: clear to zero. Rows sink: suspend the source so the
		// bound widget shows nothing until a required operand arrives.
		if b.scalar != nil {
			b.deliver(0)
		} else if s, ok := b.source.(Suspendable); ok {
			s.SetSuspended(true)
		}
		return
	}
	if s, ok := b.source.(Suspendable); ok {
		s.SetSuspended(false)
	}
	b.source.SetFilter(filter)
	// A value binding refetches via the Changes subscription SetFilter
	// triggers; a rows binding's widget re-pages off the same Changes.
}

// buildFilter assembles the filter literal from the operands, applying each
// operand's EmptyPolicy. skip is true when a SkipQuery operand reads empty —
// the caller suppresses the query entirely.
func (b *Binding) buildFilter() (filter map[string]any, skip bool) {
	filter = make(map[string]any, len(b.filters))
	for _, fb := range b.filters {
		v := fb.Const
		if fb.Read != nil {
			v = fb.Read()
		}
		if isEmpty(v) {
			switch fb.OnEmpty {
			case SkipQuery:
				return nil, true
			case DropClause:
				continue
			}
		}
		if fb.Op != "" {
			filter[fb.Key] = map[string]any{fb.Op: v}
		} else {
			filter[fb.Key] = v
		}
	}
	return filter, false
}

// fetch issues a scalar fetch and routes the result into the sink. No-op for
// a rows binding.
func (b *Binding) fetch() {
	if b.scalar == nil {
		return
	}
	b.fetchN++
	b.scalar.Fetch(func(v float64, err error) {
		if err != nil {
			return // leave the last value; transient backend errors are not fatal
		}
		b.deliver(v)
	})
}

// deliver writes v into the value sink, guarding a nil setter.
func (b *Binding) deliver(v float64) {
	if b.set != nil {
		b.set(v)
	}
}

// Close releases every operand subscription and the scalar Changes
// subscription. Safe to call once; the binding is inert afterwards.
func (b *Binding) Close() {
	for _, u := range b.unsubs {
		if u != nil {
			u()
		}
	}
	b.unsubs = nil
	if b.unsubCh != nil {
		b.unsubCh()
		b.unsubCh = nil
	}
}

// isEmpty reports whether an operand value counts as "empty" for EmptyPolicy.
// nil and the empty string are empty; numbers and bools are always present
// (0 / false are meaningful filter values).
func isEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case map[string]any:
		// A per-column predicate operand (e.g. a Tree's own funnel) returns a
		// nil/empty map when the funnel is blank; treat that as empty so the
		// clause's OnEmpty policy (DropClause) omits the key.
		return len(x) == 0
	case []string:
		// A derived id-set operand (e.g. workflow-state exclusions) reads nil
		// while its lookup is in flight and empty while no state matches;
		// both mean "no constraint" under DropClause. (A nil slice in an
		// interface is non-nil, so without this case it would emit {_nin: []}.)
		return len(x) == 0
	default:
		return false
	}
}
