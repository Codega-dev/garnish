package databinding

import (
	"context"
	"sync"

	"github.com/ricochet2200/glimmer/core"
)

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
	// Write sends one changed field back to the server for the row id — the
	// write-back half of the binding. Nil when the scope has no write path
	// (a push-only scope, or a binding generated before write-back); a field
	// change then updates only the local row, never the server.
	Write func(ctx context.Context, id string, fields map[string]any) error
	// Fields declares each bound field's write-back wiring: the write field
	// (the update-input name) and how to read the widget's current value and
	// subscribe to its change. A field with no write field (a function, a
	// display path with no foreign key) is never written back. Empty means
	// the binding is read-only, as before write-back.
	Fields []RecordFieldWrite
	// Access, when set, sets each bound field widget's access from the row
	// just applied (writable / moves / no _access). It runs on the UI
	// goroutine after Apply, for every applied row including nil.
	Access func(row map[string]any)
}

// RecordFieldWrite is one bound field's write-back wiring. Read returns the
// widget's current value in the shape the write field takes (the FK id for a
// relation field); Subscribe registers a change callback and returns an
// unsubscribe handle. The callback fires for every value change — the
// binding distinguishes a change the person made from one its own Apply
// caused with an apply guard, so a change subscription alone is enough.
type RecordFieldWrite struct {
	// WriteField is the update-input field the change commits to, or "" for
	// a field that never writes back.
	WriteField string
	// Transitions marks a workflow transition picker: its value is a state
	// id, and access is read when the row offers no legal moves.
	Transitions bool
	// Read returns the widget's current value.
	Read func() any
	// Subscribe registers a change callback and returns an unsubscribe
	// handle. Nil when the widget has no change subscription.
	Subscribe func(notify func()) func()
}

// RecordFieldAccess reports a bound field widget's access for a row just
// applied. A field with no write field is always read; a field whose write
// field is in the row's _access writable is write and one missing from it
// is read; a row carrying no _access leaves a field with a write field
// writable. A transitions field is read when the row offers no legal moves.
func RecordFieldAccess(row map[string]any, writeField string, transitions bool) core.Access {
	if writeField == "" {
		return core.AccessRead
	}
	acc, ok := AccessOf(row)
	if !ok {
		return core.AccessWrite
	}
	if transitions && len(acc.Moves) == 0 {
		return core.AccessRead
	}
	for _, f := range acc.Writable {
		if f == writeField {
			return core.AccessWrite
		}
	}
	return core.AccessRead
}

// AccessOf decodes the `_access` object a row carries, or reports false when
// the record carries no `_access`. It is the databinding view of the
// gqlsource decode (same shape, no import cycle).
func AccessOf(record map[string]any) (RowAccess, bool) {
	raw, ok := record["_access"].(map[string]any)
	if !ok || raw == nil {
		return RowAccess{}, false
	}
	acc := RowAccess{Delete: raw["delete"] == true}
	if ws, ok := raw["writable"].([]any); ok {
		for _, v := range ws {
			if s, ok := v.(string); ok {
				acc.Writable = append(acc.Writable, s)
			}
		}
	}
	if ms, ok := raw["moves"].([]any); ok {
		for _, v := range ms {
			if s, ok := v.(string); ok {
				acc.Moves = append(acc.Moves, s)
			}
		}
	}
	return acc, true
}

// RowAccess is the server's per-row answer to what the caller may change on
// this row: the update-input field names the caller may change, whether the
// row may be deleted, and the workflow state ids the caller may move it to.
type RowAccess struct {
	Writable []string
	Delete   bool
	Moves    []string
}

// RecordWriteError is a failed write-back: the field whose change the server
// refused, and the server's error. Published through
// SubscribeRecordWriteFailed; the stored row is re-applied first, so the
// input shows the value it had before the edit.
type RecordWriteError struct {
	Field string
	Err   error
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
	// writeFailed fires when a write-back is refused; the stored row has
	// already been re-applied, so listeners report, never repair.
	writeFailed core.Publisher[RecordWriteError]
	// applying is the guard that tells a change Apply caused (writing a
	// fetched row into the widgets) from a change the person made: a
	// subscription fired while applying is not a write-back. Guarded by mu
	// because a write runs off the UI goroutine. mu also guards pushed:
	// the write goroutine reads and mutates the stored row (recordValue,
	// restoreRow) while ApplyRow, SetID and the fetch-landing path touch
	// it on the UI goroutine.
	mu       sync.Mutex
	applying bool
	// writeUnsubs releases the per-field change subscriptions.
	writeUnsubs []func()
	// write is the configured write-back, kept for the subscription handlers.
	write func(ctx context.Context, id string, fields map[string]any) error
	// writeQueue holds the write under way and those waiting for it. Guarded
	// by mu.
	writeQueue []func()
	// access sets field access after each applied row.
	access func(row map[string]any)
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
	b.mu.Lock()
	pushed := b.pushed
	b.mu.Unlock()
	if pushed != nil {
		id, _ := pushed["id"].(string)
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
	for _, unsub := range b.writeUnsubs {
		unsub()
	}
	b.writeUnsubs = nil
}

// WriteFailed publishes when a write-back is refused. Safe on a nil binding,
// which never fires.
func (b *RecordBinding) WriteFailed() *core.Publisher[RecordWriteError] {
	if b == nil {
		return nil
	}
	return &b.writeFailed
}

// applyRow runs cfg.Apply under the apply guard and then cfg.Access, so a
// field change caused by applying the row never writes back, and access
// follows the row just shown. The guard is released before Access: setting
// access is not a value write, but a re-entrant change during it must not be
// mistaken for a person edit either way — Access only sets access.
func (b *RecordBinding) applyRow(row map[string]any) {
	if b.apply != nil {
		b.mu.Lock()
		b.applying = true
		b.mu.Unlock()
		b.apply(row)
		b.mu.Lock()
		b.applying = false
		b.mu.Unlock()
	}
	if b.access != nil {
		b.access(row)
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
	b.mu.Lock()
	b.pushed = nil
	b.mu.Unlock()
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
	b.mu.Lock()
	b.pushed = row
	b.mu.Unlock()
	b.applyRow(row)
	b.changed.Publish(struct{}{})
}

// Row returns the scope's current row, or nil before the first fetch. Safe on a
// nil binding.
func (b *RecordBinding) Row() map[string]any {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	pushed := b.pushed
	b.mu.Unlock()
	if pushed != nil {
		return pushed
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
	b := &RecordBinding{source: cfg.Source, apply: cfg.Apply, write: cfg.Write, access: cfg.Access}
	b.installWriteBack(cfg.Fields)
	if cfg.Source == nil {
		return b
	}
	cfg.Source.Changes().Subscribe(func(struct{}) {
		// A landed fetch is the authority on what the scope shows, so it
		// supersedes any pushed row rather than being overwritten by one.
		b.mu.Lock()
		b.pushed = nil
		b.mu.Unlock()
		b.applyRow(cfg.Source.Row())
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
	b.applyRow(cfg.Source.Row())
	return b
}

// installWriteBack subscribes each declared field's change. A change made by
// the person writes that one field, off the UI goroutine; a change the
// binding's own Apply caused is dropped by the apply guard. On success the
// scope's row takes the new value and Changed listeners hear it; on failure
// the stored row is applied again (restoring the input) and the failure is
// published with the server's error.
func (b *RecordBinding) installWriteBack(fields []RecordFieldWrite) {
	for _, f := range fields {
		if f.WriteField == "" || f.Subscribe == nil || f.Read == nil {
			continue
		}
		field := f
		if unsub := field.Subscribe(func() { b.onFieldChanged(field) }); unsub != nil {
			b.writeUnsubs = append(b.writeUnsubs, unsub)
		}
	}
}

// onFieldChanged handles one field's change subscription. It runs on the UI
// goroutine (the widget's publisher); the write itself goes to a goroutine,
// after the binding's earlier writes.
func (b *RecordBinding) onFieldChanged(f RecordFieldWrite) {
	b.mu.Lock()
	if b.applying {
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	id := b.ID()
	if id == "" {
		return
	}
	value := f.Read()
	// A fetch already under way may carry the value this change replaces, so
	// the source holds it back from here until the row has the outcome, which
	// it delivers on the UI goroutine. A source that does neither gets the
	// outcome on the write goroutine.
	finish := func(outcome func()) { outcome() }
	if h, ok := b.source.(interface{ HoldFetches() func(func()) }); ok {
		finish = h.HoldFetches()
	}
	b.enqueueWrite(func() {
		var err error
		if b.write != nil {
			err = b.write(context.Background(), id, map[string]any{f.WriteField: value})
		}
		finish(func() {
			if err != nil {
				b.restoreRow(f, err)
				return
			}
			b.recordValue(f, value)
			b.changed.Publish(struct{}{})
		})
	})
}

// enqueueWrite runs write after the ones before it, off the UI goroutine: two
// quick changes sent side by side could reach the server in either order, and
// the older one would win.
func (b *RecordBinding) enqueueWrite(write func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.writeQueue = append(b.writeQueue, write)
	if len(b.writeQueue) > 1 {
		return
	}
	go func() {
		for next := write; next != nil; {
			next()
			b.mu.Lock()
			b.writeQueue = b.writeQueue[1:]
			next = nil
			if len(b.writeQueue) > 0 {
				next = b.writeQueue[0]
			}
			b.mu.Unlock()
		}
	}()
}

// recordValue writes the accepted value into the scope's stored row without
// touching the widgets: the input already shows it, and the row is what
// dependents and the next refusal restore from. It runs on the write
// goroutine, so it takes mu for pushed; the source's own row is mutated
// through SetRowValue (locked in the source) when available.
func (b *RecordBinding) recordValue(f RecordFieldWrite, value any) {
	b.mu.Lock()
	pushed := b.pushed
	if pushed != nil {
		pushed[f.WriteField] = value
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	if b.source != nil {
		if setter, ok := b.source.(interface{ SetRowValue(string, any) }); ok {
			setter.SetRowValue(f.WriteField, value)
		} else if row := b.source.Row(); row != nil {
			row[f.WriteField] = value
		}
	}
}

// restoreRow re-applies the stored row after a refused write and publishes
// the failure. The stored row still holds the old value, so the input shows
// it again. The apply runs under the apply guard and reads the stored row
// under mu, so a UI-goroutine ApplyRow racing the write goroutine cannot
// tear the row it re-applies.
func (b *RecordBinding) restoreRow(f RecordFieldWrite, err error) {
	b.mu.Lock()
	b.applying = true
	b.mu.Unlock()
	row := b.Row()
	if b.apply != nil {
		b.apply(row)
	}
	if b.access != nil {
		b.access(row)
	}
	b.mu.Lock()
	b.applying = false
	b.mu.Unlock()
	b.writeFailed.Publish(RecordWriteError{Field: f.WriteField, Err: err})
}
