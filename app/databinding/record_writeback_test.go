package databinding

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A record binding's write-back, end to end through the runtime: a bound
// ComboBox on a relation field commits its foreign key, a refusal restores
// the stored value, and applying a row writes nothing. The fake server is
// the Write closure; the fake fetcher stands in for the record source.

// writeRecorder records the updates the fake server received. The write
// goroutine appends while the test polls, so calls is guarded.
type writeRecorder struct {
	mu     sync.Mutex
	calls  []writeCall
	refuse bool
}

type writeCall struct {
	id     string
	fields map[string]any
}

func (w *writeRecorder) write(ctx context.Context, id string, fields map[string]any) error {
	if w.refuse {
		return errors.New("permission denied: assigneeId is not writable")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls = append(w.calls, writeCall{id: id, fields: fields})
	return nil
}

func (w *writeRecorder) numCalls() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.calls)
}

func (w *writeRecorder) firstCall() writeCall {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls[0]
}

func TestRecordWriteBack_SendsOneField(t *testing.T) {
	src := &fakeFetcher{}
	combo := inputs.NewComboBox("assignee", nil)
	combo.SetOptionPairs([]inputs.ComboOption{
		{Value: "u-1", Label: "Ada"},
		{Value: "u-9", Label: "Grace"},
	})
	rec := &writeRecorder{}
	var notify func()
	b := BindRecord(RecordConfig{
		Source: src,
		Key:    func() string { return "t-1" },
		Apply: func(row map[string]any) {
			combo.SetValue(AsString(row["assigneeId"]))
		},
		Write: rec.write,
		Fields: []RecordFieldWrite{{
			WriteField: "assigneeId",
			Read:       func() any { return combo.Value() },
			Subscribe: func(n func()) func() {
				notify = n
				return combo.SubscribeChanged(func(inputs.ComboChangeEvent) { n() })
			},
		}},
	})
	defer b.Close()
	src.Deliver(map[string]any{"id": "t-1", "assigneeId": "u-1"})

	// The person picks Grace: the value lands and the change subscription
	// fires, as a user pick does (SetValue alone does not publish).
	combo.SetValue("u-9")
	notify()
	testwait.Until(t, 2*time.Second, "one update sent", func() bool { return rec.numCalls() == 1 })
	if c := rec.firstCall(); c.id != "t-1" {
		t.Fatalf("update id = %q, want t-1", c.id)
	}
	if got := rec.firstCall().fields; len(got) != 1 || got["assigneeId"] != "u-9" {
		t.Fatalf("update input = %v, want exactly {assigneeId: u-9}", got)
	}
	// Success takes the scope's row to the new value.
	testwait.Until(t, 2*time.Second, "stored row updated", func() bool {
		return src.Row()["assigneeId"] == "u-9"
	})
}

func TestRecordWriteBack_RefusalRestoresValue(t *testing.T) {
	src := &fakeFetcher{}
	combo := inputs.NewComboBox("assignee", nil)
	combo.SetOptionPairs([]inputs.ComboOption{
		{Value: "u-1", Label: "Ada"},
		{Value: "u-9", Label: "Grace"},
	})
	rec := &writeRecorder{refuse: true}
	scope := core.NewBaseWidget("scope")
	var notify func()
	b := BindRecord(RecordConfig{
		Source: src,
		Key:    func() string { return "t-1" },
		Apply: func(row map[string]any) {
			combo.SetValue(AsString(row["assigneeId"]))
		},
		Write: rec.write,
		Fields: []RecordFieldWrite{{
			WriteField: "assigneeId",
			Read:       func() any { return combo.Value() },
			Subscribe: func(n func()) func() {
				notify = n
				return combo.SubscribeChanged(func(inputs.ComboChangeEvent) { n() })
			},
		}},
	})
	AttachRecord(scope, b)
	t.Cleanup(func() { DetachRecord(scope) })
	src.Deliver(map[string]any{"id": "t-1", "assigneeId": "u-1"})

	var got RecordWriteError
	seen := make(chan RecordWriteError, 1)
	SubscribeRecordWriteFailed(scope, func(e RecordWriteError) {
		got = e
		seen <- e
	})
	combo.SetValue("u-9")
	notify()
	select {
	case <-seen:
	case <-time.After(2 * time.Second):
		t.Fatal("no write-failure published")
	}
	if got.Field != "assigneeId" || got.Err == nil || got.Err.Error() != "permission denied: assigneeId is not writable" {
		t.Fatalf("write failure = %+v, want assigneeId + the server's message", got)
	}
	// The stored row was applied again: the input shows the old value.
	if v := combo.Value(); v != "u-1" {
		t.Fatalf("input shows %q after refusal, want the stored u-1", v)
	}
	if src.Row()["assigneeId"] != "u-1" {
		t.Fatalf("stored row = %v, want the old assigneeId", src.Row())
	}
}

// Applying a fetched row — including the initial blank apply — must not
// write anything: the apply guard drops the change the binding caused.
func TestRecordWriteBack_ApplyingARowWritesNothing(t *testing.T) {
	src := &fakeFetcher{}
	in := inputs.NewTextInput("title")
	rec := &writeRecorder{}
	b := BindRecord(RecordConfig{
		Source: src,
		Key:    func() string { return "t-1" },
		Apply: func(row map[string]any) {
			in.SetText(AsString(row["title"]))
		},
		Write: rec.write,
		Fields: []RecordFieldWrite{{
			WriteField: "title",
			Read:       func() any { return in.Text() },
			Subscribe: func(notify func()) func() {
				return in.SubscribeChanged(func(string) { notify() })
			},
		}},
	})
	defer b.Close()
	src.Deliver(map[string]any{"id": "t-1", "title": "Dropdown hangs"})
	// A settled Apply fires no write; give the write goroutine a chance to
	// (incorrectly) run, then assert silence.
	testwait.Stays(t, 50*time.Millisecond, "no update from applying a row", func() bool { return rec.numCalls() == 0 })
}

// Access follows the row's _access: a listed write field is write, a
// missing one read, a field with no write field read, and no _access at
// all leaves a write field writable.
func TestRecordFieldAccess_FollowsWritable(t *testing.T) {
	row := map[string]any{"_access": map[string]any{
		"writable": []any{"title"},
		"delete":   true,
		"moves":    []any{},
	}}
	if got := RecordFieldAccess(row, "title", false); got != core.AccessWrite {
		t.Errorf("listed write field access = %v, want write", got)
	}
	if got := RecordFieldAccess(row, "assigneeId", false); got != core.AccessRead {
		t.Errorf("unlisted write field access = %v, want read", got)
	}
	if got := RecordFieldAccess(row, "", false); got != core.AccessRead {
		t.Errorf("no-write-field access = %v, want read", got)
	}
	if got := RecordFieldAccess(map[string]any{"id": "t-1"}, "title", false); got != core.AccessWrite {
		t.Errorf("no _access access = %v, want write", got)
	}
	if got := RecordFieldAccess(row, "stateId", true); got != core.AccessRead {
		t.Errorf("transitions with no moves access = %v, want read", got)
	}
}

// Two quick changes reach the server in the order they were made, however slow
// the first is.
func TestRecordWriteBack_QuickChangesStayInOrder(t *testing.T) {
	src := &fakeFetcher{}
	var mu sync.Mutex
	var stored []any
	value, notify := "", func() {}
	slow := make(chan struct{})
	b := BindRecord(RecordConfig{
		Source: src,
		Key:    func() string { return "t-1" },
		Apply:  func(map[string]any) {},
		Write: func(_ context.Context, _ string, fields map[string]any) error {
			if fields["assigneeId"] == "u-1" {
				<-slow
			}
			mu.Lock()
			defer mu.Unlock()
			stored = append(stored, fields["assigneeId"])
			return nil
		},
		Fields: []RecordFieldWrite{{
			WriteField: "assigneeId",
			Read:       func() any { return value },
			Subscribe:  func(n func()) func() { notify = n; return func() {} },
		}},
	})
	defer b.Close()
	src.Deliver(map[string]any{"id": "t-1", "assigneeId": ""})
	for _, v := range []string{"u-1", "u-9"} {
		value = v
		notify()
	}
	testwait.Stays(t, 20*time.Millisecond, "the second change waiting for the first", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(stored) == 0
	})
	close(slow)
	testwait.Until(t, 2*time.Second, "both changes", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(stored) == 2
	})
	if stored[1] != "u-9" {
		t.Errorf("stored in the order %v", stored)
	}
}
