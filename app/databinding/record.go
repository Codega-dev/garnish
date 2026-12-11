package databinding

import "github.com/ricochet2200/glimmer/core"

// RecordFetcher is the single-row feed a record binding drives:
// gqlsource.RecordSource satisfies it. SetID points it at a row id (empty
// clears it); ID reports the id it is currently pointed at; Row returns the
// current row's columns (nil when cleared or before the first fetch); Changes
// fires after each fetch, drained on the scope container's per-frame Poll.
type RecordFetcher interface {
	SetID(id string)
	ID() string
	Row() map[string]any
	Changes() *core.Publisher[struct{}]
}

// RecordConfig configures a record binding: the single-row source, how to read
// and watch the record's id operand, and how to apply a fetched row to the
// scope's field widgets. It is the single-row sibling of Config (rows) and
// ValueConfig (scalar).
type RecordConfig struct {
	// Source fetches the row and broadcasts loads.
	Source RecordFetcher
	// Key reads the current record id — a master widget's selected key, a
	// context value, or a constant. Empty means "no record" (fields clear).
	Key func() string
	// SubscribeKey registers a change callback for the id operand and returns
	// an unsubscribe handle. Nil for a constant key (never changes).
	SubscribeKey func(notify func()) func()
	// Apply writes a fetched row into the bound field widgets. It runs on the
	// UI goroutine and must tolerate a nil row (the cleared state) by blanking
	// the fields.
	Apply func(row map[string]any)
}

// RecordBinding is the live state of a record binding. Close releases the id
// subscription.
//
// A scope has two drive modes. FETCH: an id (from Key, or from SetID) points
// the source at a row and Apply runs when it lands. PUSH: a caller that ALREADY
// holds the row hands it over with ApplyRow, and no query is made. Push is what
// a bound container does — it stamps one scope per row of a result it has
// fetched once, so making every stamped instance re-fetch its own row would
// turn one query into N+1.
//
// **invariant:** Row reports whatever was applied last, by either mode — a
// pushed row until an id supersedes it, the source's row otherwise.
type RecordBinding struct {
	unsub  func()
	source RecordFetcher
	apply  func(map[string]any)
	// pushed is the row ApplyRow handed over, held so Row can report what the
	// fields are actually showing. Cleared whenever the source takes over.
	pushed map[string]any
	// changed fires whenever the scope comes to rest on a different row, by
	// either drive mode. It is what a DEPENDENT query watches: a comment list
	// filtered on the bug this scope is showing has to reload when the scope
	// moves, and the source's own Changes only covers the fetch half.
	changed core.Publisher[struct{}]
}

// ID reports the row the scope is currently showing — the id it was pointed at,
// or the "id" column of a pushed row. Empty when the scope holds no record,
// which is the state a filter operand reading it should treat as "no rows".
//
// Safe on a nil binding: a widget that carries no scope reports no record, which
// is what lets every project widget be offered as a scope operand without the
// author having to set a record scope up first.
func (b *RecordBinding) ID() string {
	if b == nil {
		return ""
	}
	if b.pushed != nil {
		id, _ := b.pushed["id"].(string)
		return id
	}
	if b.source == nil {
		return ""
	}
	return b.source.ID()
}

// Changes fires when the scope comes to rest on a different row. Safe on a nil
// binding, which never fires.
func (b *RecordBinding) Changes() *core.Publisher[struct{}] {
	if b == nil {
		return nil
	}
	return &b.changed
}

// Close unsubscribes from id changes. Safe to call more than once, and on a nil
// binding — DetachRecord closes whatever the widget had, which is nil for a
// widget that was never attached, and tearing down an unbound widget must not
// be the thing that crashes the page.
func (b *RecordBinding) Close() {
	if b == nil {
		return
	}
	if b.unsub != nil {
		b.unsub()
		b.unsub = nil
	}
}

// SetID points the scope at a row id, the same operation a Key would perform —
// for a scope that has no Key because its id comes from outside the page. A
// reusable detail widget is the case: the widget owns the form, its host owns
// the selection. Empty clears the scope.
//
// Safe on a nil binding, so a caller needn't know whether the page it is
// driving actually carries one.
func (b *RecordBinding) SetID(id string) {
	if b == nil || b.source == nil {
		return
	}
	b.pushed = nil
	b.source.SetID(id)
	b.changed.Publish(struct{}{})
}

// ApplyRow drives the scope from a row the caller already has, without a query.
// It is the push half of the scope's contract: a bound container fetches a page
// of rows once and hands each stamped instance its own, so a card grid costs one
// query rather than one per card. A nil row blanks the fields, exactly as the
// cleared fetch state does.
//
// Safe on a nil binding, and on a binding with no source at all — pushing needs
// only the Apply closure, so a scope that will never fetch still works.
func (b *RecordBinding) ApplyRow(row map[string]any) {
	if b == nil {
		return
	}
	b.pushed = row
	if b.apply != nil {
		b.apply(row)
	}
	b.changed.Publish(struct{}{})
}

// Row returns the scope's current row, or nil before the first fetch. Safe on a
// nil binding.
func (b *RecordBinding) Row() map[string]any {
	if b == nil {
		return nil
	}
	if b.pushed != nil {
		return b.pushed
	}
	if b.source == nil {
		return nil
	}
	return b.source.Row()
}

// BindRecord installs a record binding: it applies the source's row to the
// fields whenever a fetch lands (Changes), and re-points the source at the id
// the Key operand reads — initially and whenever SubscribeKey reports a change.
// Apply runs on the UI goroutine, because Changes fires from the source's Poll,
// which the scope container pumps via its OnUpdate. The returned binding retains
// the subscription for the page's lifetime.
func BindRecord(cfg RecordConfig) *RecordBinding {
	// apply is retained before the no-source return: a scope driven only by
	// ApplyRow needs the closure and nothing else, and that is the shape a
	// container's stamped item template has.
	b := &RecordBinding{source: cfg.Source, apply: cfg.Apply}
	if cfg.Source == nil {
		return b
	}
	cfg.Source.Changes().Subscribe(func(struct{}) {
		// A landed fetch is the authority on what the scope shows, so it
		// supersedes any pushed row rather than being overwritten by one.
		b.pushed = nil
		if cfg.Apply != nil {
			cfg.Apply(cfg.Source.Row())
		}
		b.changed.Publish(struct{}{})
	})
	push := func() {
		if cfg.Key != nil {
			cfg.Source.SetID(cfg.Key())
		}
	}
	if cfg.SubscribeKey != nil {
		b.unsub = cfg.SubscribeKey(push)
	}
	push() // initial fetch
	// Apply the scope's CURRENT state once, which for a fresh source is the
	// no-record state. Without it the fields keep whatever the designer typed
	// into them until a row lands — and a placeholder sitting where a value
	// belongs reads as data, not as "nothing loaded". A scope waiting on its
	// host's SetRecordID never gets a row at all, so that placeholder is simply
	// what the form shows.
	if cfg.Apply != nil {
		cfg.Apply(cfg.Source.Row())
	}
	return b
}
