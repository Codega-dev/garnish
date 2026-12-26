package databinding

import (
	"sync"
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// fakeFetcher is a RecordFetcher with no server behind it: it records what a
// binding points it at (id is the latest, ids the whole sequence — order
// matters when a test asserts what happened at install), and Deliver hands over
// a row the way a completed fetch would.
type fakeFetcher struct {
	mu      sync.RWMutex
	id      string
	ids     []string
	row     map[string]any
	changes core.Publisher[struct{}]
}

func (f *fakeFetcher) SetID(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.id = id
	f.ids = append(f.ids, id)
}
func (f *fakeFetcher) ID() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.id
}
func (f *fakeFetcher) Row() map[string]any {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.row
}
func (f *fakeFetcher) Changes() *core.Publisher[struct{}] { return &f.changes }

// SetRowValue mirrors RecordSource.SetRowValue: the write goroutine commits an
// accepted value into the stored row under the fake's own lock.
func (f *fakeFetcher) SetRowValue(field string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.row != nil {
		f.row[field] = value
	}
}

// Deliver simulates a landed fetch: the row becomes current and Changes fires,
// which is what RecordSource.Poll does on the UI goroutine.
func (f *fakeFetcher) Deliver(row map[string]any) {
	f.mu.Lock()
	f.row = row
	f.mu.Unlock()
	f.changes.Publish(struct{}{})
}

// The seam a reusable detail widget is driven through: its host sets the id,
// the scope fetches. Without an attachment the binding lives as a local inside
// the generated method and nothing outside can reach it.
func TestAttachRecord_HostCanPointAScopeAtARow(t *testing.T) {
	scope := core.NewBaseWidget("detail-card")
	src := &fakeFetcher{row: map[string]any{"title": "Ada"}}
	AttachRecord(scope, BindRecord(RecordConfig{Source: src}))
	t.Cleanup(func() { DetachRecord(scope) })

	SetRecordID(scope, "t-7")
	if src.id != "t-7" {
		t.Errorf("source id = %q, want t-7", src.id)
	}
	if got := RecordRow(scope)["title"]; got != "Ada" {
		t.Errorf("RecordRow = %v, want the source's row", got)
	}

	SetRecordID(scope, "")
	if src.id != "" {
		t.Errorf("empty id should clear the scope, got %q", src.id)
	}
}

// Two instances of the same widget type on one page must not share a row. Per
// widget, not per package — the reason the binding is attached rather than
// hoisted into a package var.
func TestAttachRecord_InstancesAreIndependent(t *testing.T) {
	a, b := core.NewBaseWidget("card-a"), core.NewBaseWidget("card-b")
	srcA, srcB := &fakeFetcher{}, &fakeFetcher{}
	AttachRecord(a, BindRecord(RecordConfig{Source: srcA}))
	AttachRecord(b, BindRecord(RecordConfig{Source: srcB}))
	t.Cleanup(func() { DetachRecord(a); DetachRecord(b) })

	SetRecordID(a, "row-1")
	SetRecordID(b, "row-2")
	if srcA.id != "row-1" || srcB.id != "row-2" {
		t.Errorf("instances share state: a=%q b=%q", srcA.id, srcB.id)
	}
}

// A host shouldn't have to know whether the page it drives has its data wired
// yet — an unbound widget takes the call and does nothing.
func TestSetRecordID_OnAnUnboundWidgetIsANoop(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("driving an unbound widget panicked: %v", r)
		}
	}()
	SetRecordID(core.NewBaseWidget("never-bound"), "x")
	if row := RecordRow(core.NewBaseWidget("never-bound")); row != nil {
		t.Errorf("unbound widget returned a row: %v", row)
	}
	SetRecordID(nil, "x")
}

// Rebinding replaces rather than stacking, so a page rebuilt in place drives
// its new source and not a stale one.
func TestAttachRecord_RebindingReplaces(t *testing.T) {
	scope := core.NewBaseWidget("detail-card")
	first, second := &fakeFetcher{}, &fakeFetcher{}
	AttachRecord(scope, BindRecord(RecordConfig{Source: first}))
	AttachRecord(scope, BindRecord(RecordConfig{Source: second}))
	t.Cleanup(func() { DetachRecord(scope) })

	SetRecordID(scope, "row-9")
	if second.id != "row-9" {
		t.Errorf("new binding did not receive the id: %q", second.id)
	}
	if first.id != "" {
		t.Errorf("stale binding still driven: %q", first.id)
	}
}

// Rebinding also has to release what it replaced. The displaced binding is
// unreachable but not inert: it still holds a subscription to its master's
// selection and goes on re-pointing a source nothing reads.
func TestAttachRecord_RebindingClosesTheBindingItReplaces(t *testing.T) {
	scope := core.NewBaseWidget("detail-card")
	closed := 0
	first := BindRecord(RecordConfig{
		Source:       &fakeFetcher{},
		Key:          func() string { return "t-1" },
		SubscribeKey: func(func()) func() { return func() { closed++ } },
	})
	AttachRecord(scope, first)
	AttachRecord(scope, BindRecord(RecordConfig{Source: &fakeFetcher{}}))
	t.Cleanup(func() { DetachRecord(scope) })

	if closed != 1 {
		t.Errorf("the replaced binding was closed %d times, want 1", closed)
	}
}

// Removing the scope from the tree releases its entry. The attachment map holds
// a strong reference to every scope it has ever been given, so an app that
// navigates between pages otherwise retains one dead page's worth of widgets
// per visit — invisible until it is a memory graph nobody can read.
func TestAttachRecord_UnmountingTheScopeReleasesIt(t *testing.T) {
	parent := core.NewBaseWidget("page")
	scope := core.NewBaseWidget("detail-card")
	parent.AddChild(scope)

	closed := 0
	AttachRecord(scope, BindRecord(RecordConfig{
		Source:       &fakeFetcher{},
		Key:          func() string { return "t-1" },
		SubscribeKey: func(func()) func() { return func() { closed++ } },
	}))
	if RecordFor(scope) == nil {
		t.Fatal("precondition: the binding was never attached")
	}

	parent.RemoveChild(scope)

	if RecordFor(scope) != nil {
		t.Error("the binding survived the scope leaving the tree — the attachment map retains the dead widget")
	}
	if closed != 1 {
		t.Errorf("the removed scope's binding was closed %d times, want 1 (its master subscription is still live)", closed)
	}
}

// Tearing down a widget that never carried a binding is the ordinary case on
// any page teardown — every widget in the tree gets unmounted, and only a
// handful are scopes. It must not be the thing that crashes the app.
func TestDetachRecord_OnAnUnattachedWidgetIsSafe(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("detaching an unattached widget panicked: %v", r)
		}
	}()
	DetachRecord(core.NewBaseWidget("never-attached"))
	DetachRecord(nil)

	scope := core.NewBaseWidget("detail-card")
	AttachRecord(scope, BindRecord(RecordConfig{Source: &fakeFetcher{}}))
	DetachRecord(scope)
	DetachRecord(scope) // twice: an explicit detach followed by the unmount hook
}
