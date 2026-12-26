package databinding

import (
	"sync"

	"github.com/ricochet2200/glimmer/core"
)

// A record scope's source is a local inside the generated bindRecords method,
// which is where it belongs — one page, one wiring pass. But the id sometimes
// has to arrive from OUTSIDE that method: a reusable detail widget (a Bug form
// dropped on a page) owns the fields while its host owns the selection, so the
// host needs a way to say "show this row".
//
// Attaching the binding to its scope widget is what makes that reachable
// without hoisting the source into package state. Package state would be shared
// by every instance of a widget type, so two Bug forms on one page would fight
// over one row — the attachment is per widget, so they don't.
var (
	attachedMu sync.RWMutex
	attached   = map[core.Widget]*RecordBinding{}
)

// AttachRecord records b as the binding driving w's record scope. Generated
// code calls it once per scope, right where the binding is installed. Binding
// the same widget again replaces the entry — a page rebuild rewires rather than
// accumulating.
//
// The entry is released when the widget is permanently removed from the tree.
// The map holds a strong reference to every scope it has ever seen, so without
// that an app that navigates between pages accumulates one dead page's worth of
// widgets per visit — and each dead binding still holds a live subscription to
// its master's selection.
func AttachRecord(w core.Widget, b *RecordBinding) *RecordBinding {
	if w == nil {
		return b
	}
	attachedMu.Lock()
	prev, rebind := attached[w]
	attached[w] = b
	attachedMu.Unlock()
	// The binding being replaced keeps its master subscription alive otherwise,
	// re-pointing a source nothing reads any more on every selection change.
	if prev != b {
		prev.Close()
	}
	if !rebind {
		w.Base().AddUnmountCancel(func() { DetachRecord(w) })
	}
	return b
}

// DetachRecord drops w's binding, closing its id subscription. Call it when a
// scope widget is discarded so the map doesn't retain it.
func DetachRecord(w core.Widget) {
	if w == nil {
		return
	}
	attachedMu.Lock()
	b := attached[w]
	delete(attached, w)
	attachedMu.Unlock()
	b.Close()
}

// RecordFor returns the binding driving w's record scope, or nil when w has
// none — an unbound widget, or a page whose binding was skipped.
func RecordFor(w core.Widget) *RecordBinding {
	if w == nil {
		return nil
	}
	attachedMu.RLock()
	defer attachedMu.RUnlock()
	return attached[w]
}

// SetRecordID points w's record scope at a row id (empty clears it). A no-op
// when w carries no binding, so a host can drive a widget without knowing
// whether its data is wired up yet.
func SetRecordID(w core.Widget, id string) { RecordFor(w).SetID(id) }

// SetRecordRow drives w's record scope from a row the caller already holds, with
// no query — the push half of SetRecordID. A bound container uses it to hand
// each stamped item template its own row out of the page it fetched once. A
// no-op when w carries no binding.
func SetRecordRow(w core.Widget, row map[string]any) { RecordFor(w).ApplyRow(row) }

// RecordRow returns the row currently shown in w's record scope, or nil.
func RecordRow(w core.Widget) map[string]any { return RecordFor(w).Row() }

// RecordIDFor reports the row id w's record scope is showing, or "" when w has
// no scope. It is the read half of a RefKindRecord filter operand: a query
// nested inside a record scope — a comment list under the bug it belongs to —
// filters on whatever row the scope currently holds.
//
// It is a free function over the attach map rather than a method the widget
// generates, and that is the point: EVERY project widget can be offered as a
// scope operand, whether or not it has a record scope yet. Restricting the
// offer to widgets that already have one would force the author to set the
// scope up before the widget appeared in the list — an ordering that is
// annoying to hit and invisible to explain. A widget without a scope simply
// reads "", and the clause's EmptyPolicy decides what that means.
func RecordIDFor(w core.Widget) string { return RecordFor(w).ID() }

// SubscribeRecordChanged registers fn to run whenever w's record scope comes to
// rest on a different row, returning an unsubscribe handle. The subscribe half
// of a RefKindRecord operand: it is what makes a dependent query reload when the
// scope moves. A widget with no scope never fires, and its handle is a no-op.
func SubscribeRecordChanged(w core.Widget, fn func()) func() {
	ch := RecordFor(w).Changes()
	if ch == nil || fn == nil {
		return func() {}
	}
	return ch.Subscribe(func(struct{}) { fn() })
}

// SubscribeRecordWriteFailed registers fn to run when a write-back for w's
// record scope is refused by the server. The stored row has already been
// re-applied (the input shows the old value) before fn runs, so fn reports
// the failure — the field and the server's message — rather than repairing
// anything. A widget with no scope never fires, and its handle is a no-op.
func SubscribeRecordWriteFailed(w core.Widget, fn func(RecordWriteError)) func() {
	ch := RecordFor(w).WriteFailed()
	if ch == nil || fn == nil {
		return func() {}
	}
	return ch.Subscribe(func(e RecordWriteError) { fn(e) })
}
