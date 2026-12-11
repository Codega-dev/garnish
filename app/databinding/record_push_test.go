package databinding

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// ApplyRow is the push half of a record scope: a caller that already holds the
// row drives the fields with it instead of making the scope fetch its own. It
// exists so a bound container costs ONE query for a page of cards rather than
// one per card, so these cover that the closure runs, that no id is pushed at
// the source, and that the two drive modes don't overwrite each other.

// A pushed row reaches Apply and never touches the source.
func TestApplyRow_DrivesFieldsWithoutQuerying(t *testing.T) {
	f := &fakeFetcher{}
	var rec applyRecorder
	b := BindRecord(RecordConfig{Source: f, Apply: rec.apply})
	defer b.Close()
	before := len(f.ids)

	b.ApplyRow(map[string]any{"body": "Looks right to me"})

	if n := len(rec.rows); n == 0 {
		t.Fatal("Apply never ran for the pushed row")
	}
	if got := rec.rows[len(rec.rows)-1]["body"]; got != "Looks right to me" {
		t.Errorf("Apply saw body %v, want the pushed row's", got)
	}
	if len(f.ids) != before {
		t.Errorf("pushing a row queried the source (ids=%q) — that is the N+1 this exists to avoid", f.ids)
	}
	if got := b.Row()["body"]; got != "Looks right to me" {
		t.Errorf("Row() = %v, want the pushed row so RecordRow reports what the fields show", got)
	}
}

// A scope with NO source at all is still push-drivable — the shape a stamped
// item template has when nothing ever points it at an id.
func TestApplyRow_WorksWithoutASource(t *testing.T) {
	var rec applyRecorder
	b := BindRecord(RecordConfig{Apply: rec.apply})
	defer b.Close()

	b.ApplyRow(map[string]any{"body": "no source needed"})

	if len(rec.rows) != 1 {
		t.Fatalf("Apply ran %d times, want 1 — a source-less scope must still push", len(rec.rows))
	}
}

// A nil row blanks the fields, the same state a cleared fetch produces.
func TestApplyRow_NilRowBlanksTheFields(t *testing.T) {
	var rec applyRecorder
	b := BindRecord(RecordConfig{Apply: rec.apply})
	defer b.Close()

	b.ApplyRow(map[string]any{"body": "x"})
	b.ApplyRow(nil)

	if len(rec.rows) != 2 {
		t.Fatalf("Apply ran %d times, want 2", len(rec.rows))
	}
	if rec.rows[1] != nil {
		t.Errorf("Apply saw %v for the cleared push, want nil", rec.rows[1])
	}
	if b.Row() != nil {
		t.Errorf("Row() = %v after a nil push, want nil", b.Row())
	}
}

// The two modes don't fight: pointing the scope at an id drops the pushed row,
// and the landed fetch is what Row reports from then on.
func TestApplyRow_AnIDSupersedesAPushedRow(t *testing.T) {
	f := &fakeFetcher{}
	var rec applyRecorder
	b := BindRecord(RecordConfig{Source: f, Apply: rec.apply})
	defer b.Close()

	b.ApplyRow(map[string]any{"body": "pushed"})
	b.SetID("t-9")
	if b.Row() != nil {
		t.Errorf("Row() = %v after SetID, want nil — the pushed row should be dropped once an id takes over", b.Row())
	}
	f.Deliver(map[string]any{"body": "fetched"})
	if got := b.Row()["body"]; got != "fetched" {
		t.Errorf("Row() = %v, want the landed row", got)
	}
}

// A nil binding tolerates both halves — a host drives a widget without knowing
// whether its data is wired up yet.
func TestApplyRow_NilBindingIsSafe(t *testing.T) {
	var b *RecordBinding
	b.ApplyRow(map[string]any{"body": "x"})
	if b.Row() != nil {
		t.Error("nil binding should report no row")
	}
}

// A widget with NO record scope must still answer the scope-operand accessors,
// because the designer offers every project widget as a scope operand rather
// than only those already configured with one. Filtering that list would force
// the author to set the scope up first — an ordering rule nothing explains.
// Reading empty is the honest answer; the clause's EmptyPolicy decides the rest.
func TestRecordIDFor_UnscopedWidgetReadsEmpty(t *testing.T) {
	w := core.NewBaseWidget("never-bound")
	if got := RecordIDFor(w); got != "" {
		t.Errorf("RecordIDFor on an unscoped widget = %q, want empty", got)
	}
	// And its subscribe must hand back a usable no-op handle, not nil.
	unsub := SubscribeRecordChanged(w, func() { t.Error("an unscoped widget must never fire") })
	if unsub == nil {
		t.Fatal("SubscribeRecordChanged returned a nil unsubscribe handle")
	}
	unsub()
	if got := RecordIDFor(nil); got != "" {
		t.Errorf("RecordIDFor(nil) = %q, want empty", got)
	}
}

// The operand's read half: a scope reports the row it is showing, by either
// drive mode.
func TestRecordIDFor_ReportsTheScopesRow(t *testing.T) {
	scope := core.NewBaseWidget("bug")
	f := &fakeFetcher{}
	AttachRecord(scope, BindRecord(RecordConfig{Source: f}))
	t.Cleanup(func() { DetachRecord(scope) })

	SetRecordID(scope, "bug-7")
	if got := RecordIDFor(scope); got != "bug-7" {
		t.Errorf("RecordIDFor = %q, want bug-7", got)
	}
	// Push mode carries its id in the row itself.
	SetRecordRow(scope, map[string]any{"id": "bug-9", "title": "x"})
	if got := RecordIDFor(scope); got != "bug-9" {
		t.Errorf("RecordIDFor after a push = %q, want bug-9", got)
	}
}

// The operand's subscribe half — what makes a dependent query reload. A comment
// list filtered on its enclosing bug is stale until this fires.
func TestSubscribeRecordChanged_FiresWhenTheScopeMoves(t *testing.T) {
	scope := core.NewBaseWidget("bug")
	f := &fakeFetcher{}
	AttachRecord(scope, BindRecord(RecordConfig{Source: f}))
	t.Cleanup(func() { DetachRecord(scope) })

	fired := 0
	unsub := SubscribeRecordChanged(scope, func() { fired++ })

	SetRecordID(scope, "bug-1")
	if fired == 0 {
		t.Fatal("pointing the scope at a row did not notify the dependent query")
	}
	was := fired
	f.Deliver(map[string]any{"id": "bug-1"})
	if fired == was {
		t.Error("a landed fetch did not notify")
	}
	was = fired
	SetRecordRow(scope, map[string]any{"id": "bug-2"})
	if fired == was {
		t.Error("a pushed row did not notify")
	}

	unsub()
	was = fired
	SetRecordID(scope, "bug-3")
	if fired != was {
		t.Error("unsubscribe did not stop the notifications")
	}
}
