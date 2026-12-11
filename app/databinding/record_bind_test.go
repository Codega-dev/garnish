package databinding

import "testing"

// BindRecord is the whole runtime contract of a record scope — when the source
// is re-pointed, when Apply runs, and what the fields show before any row
// arrives — and it had no tests. Everything here is driven through the
// fakeFetcher in record_attach_test.go, so the behaviour under test is the
// binding's, not the network's.

// applyRecorder collects every row Apply is handed, so a test can assert both
// how many times it ran and what it saw.
type applyRecorder struct{ rows []map[string]any }

func (a *applyRecorder) apply(row map[string]any) { a.rows = append(a.rows, row) }

// The happy path: the key's id is pushed at install, the landed row reaches
// Apply, and a key change re-points the source.
func TestBindRecord_PushesTheKeyAndAppliesLandedRows(t *testing.T) {
	f := &fakeFetcher{}
	var rec applyRecorder
	id := "t-1"
	var notify func()
	b := BindRecord(RecordConfig{
		Source:       f,
		Key:          func() string { return id },
		SubscribeKey: func(n func()) func() { notify = n; return func() {} },
		Apply:        rec.apply,
	})
	defer b.Close()

	if len(f.ids) == 0 || f.ids[len(f.ids)-1] != "t-1" {
		t.Fatalf("source ids = %q, want the key's value pushed at install", f.ids)
	}
	f.Deliver(map[string]any{"title": "Dropdown hangs"})
	if n := len(rec.rows); n == 0 {
		t.Fatal("Apply never ran for the landed row")
	}
	if got := rec.rows[len(rec.rows)-1]["title"]; got != "Dropdown hangs" {
		t.Errorf("Apply saw title %v, want the landed row's", got)
	}

	id = "t-2"
	notify()
	if f.ids[len(f.ids)-1] != "t-2" {
		t.Errorf("source ids = %q, want t-2 after the key changed", f.ids)
	}
}

// A scope with no row yet must BLANK its fields, not leave them showing what
// the designer typed into them. Every field of a detail form is authored with
// placeholder text ("Label1", a sample title); if Apply never runs until a row
// lands, that placeholder is what the user sees on a form that is waiting for an
// id — and it reads as real data, because it is in the right place and looks
// like a value.
//
// This is the state a reusable detail widget starts in every single time: its
// host has not called SetRecordID yet.
func TestBindRecord_BlanksTheFieldsBeforeAnyRowArrives(t *testing.T) {
	f := &fakeFetcher{}
	var rec applyRecorder
	b := BindRecord(RecordConfig{Source: f, Apply: rec.apply})
	defer b.Close()

	if len(rec.rows) == 0 {
		t.Fatal("Apply never ran at install — the fields keep their design-time text on a form with no record")
	}
	if rec.rows[0] != nil {
		t.Errorf("the install-time Apply saw %v, want nil (the no-record state)", rec.rows[0])
	}
}

// A keyless scope must install without fetching: it is waiting for its host, and
// pushing an empty id would query for the record "".
func TestBindRecord_KeylessScopeNeverPushesAnID(t *testing.T) {
	f := &fakeFetcher{}
	b := BindRecord(RecordConfig{Source: f, Apply: func(map[string]any) {}})
	defer b.Close()

	if len(f.ids) != 0 {
		t.Errorf("a keyless scope pushed ids %q, want none", f.ids)
	}
}

// SetID is the seam the generated setter drives. It reaches the source through
// the binding, which is the only handle a host has.
func TestRecordBinding_SetIDReachesTheSource(t *testing.T) {
	f := &fakeFetcher{}
	b := BindRecord(RecordConfig{Source: f, Apply: func(map[string]any) {}})
	defer b.Close()

	b.SetID("t-9")
	if len(f.ids) == 0 || f.ids[len(f.ids)-1] != "t-9" {
		t.Errorf("source ids = %q, want t-9", f.ids)
	}
	b.SetID("")
	if f.ids[len(f.ids)-1] != "" {
		t.Errorf("source ids = %q, want the clear to reach the source", f.ids)
	}
}

// Close releases the key subscription so a torn-down page stops re-pointing its
// source, and is safe to call more than once (a page closed twice, a Detach
// after an explicit Close).
func TestRecordBinding_CloseUnsubscribesOnceAndIsIdempotent(t *testing.T) {
	f := &fakeFetcher{}
	unsubs := 0
	b := BindRecord(RecordConfig{
		Source:       f,
		Key:          func() string { return "t-1" },
		SubscribeKey: func(func()) func() { return func() { unsubs++ } },
		Apply:        func(map[string]any) {},
	})
	b.Close()
	b.Close()
	if unsubs != 1 {
		t.Errorf("unsubscribed %d times, want exactly 1", unsubs)
	}
}

// Every entry point tolerates the degenerate configs a half-authored document
// produces, because a designer save happens mid-edit: a scope with a table but
// no fields, a binding whose source could not be built. None of them may panic
// the running page.
func TestBindRecord_TolerantOfMissingParts(t *testing.T) {
	if b := BindRecord(RecordConfig{}); b == nil {
		t.Fatal("BindRecord with no source returned nil — the setter would have nothing to hold")
	} else {
		b.SetID("x") // no source: must not panic
		if row := b.Row(); row != nil {
			t.Errorf("Row() = %v on a sourceless binding, want nil", row)
		}
		b.Close()
	}

	f := &fakeFetcher{}
	b := BindRecord(RecordConfig{Source: f}) // no Apply, no Key
	f.Deliver(map[string]any{"title": "x"})  // must not panic
	if got := b.Row()["title"]; got != "x" {
		t.Errorf("Row()[title] = %v, want the delivered row", got)
	}
	b.Close()

	var nilBinding *RecordBinding
	nilBinding.SetID("x")
	nilBinding.Close()
	if nilBinding.Row() != nil {
		t.Error("Row() on a nil binding should be nil")
	}
}

// A key that reads empty (a master with nothing selected) clears rather than
// fetching, and the fields blank — the deselected state has to be visible, or
// the form goes on showing the row the user just deselected.
func TestBindRecord_EmptyKeyClearsTheScope(t *testing.T) {
	f := &fakeFetcher{}
	var rec applyRecorder
	id := "t-1"
	var notify func()
	b := BindRecord(RecordConfig{
		Source:       f,
		Key:          func() string { return id },
		SubscribeKey: func(n func()) func() { notify = n; return func() {} },
		Apply:        rec.apply,
	})
	defer b.Close()
	f.Deliver(map[string]any{"title": "Dropdown hangs"})

	id = ""
	notify()
	if f.ids[len(f.ids)-1] != "" {
		t.Fatalf("source ids = %q, want the empty key to clear the source", f.ids)
	}
	f.Deliver(nil) // the source publishes its cleared state
	if got := rec.rows[len(rec.rows)-1]; got != nil {
		t.Errorf("Apply saw %v after the key cleared, want nil so the fields blank", got)
	}
}
