package wikifs

import (
	"reflect"
	"testing"
	"time"
)

// Paths go out as the repository has them and come back as the FS has them.
func TestAroundAPublish(t *testing.T) {
	f, w := open(t)
	answers := map[string]any{
		"draft.schedule": map[string]any{"status": "scheduled"},
		"draft.publish":  map[string]any{"status": "published"},
		"draft.sync": map[string]any{"status": "conflict", "head": "h", "trunk": "t", "choices": []any{
			map[string]any{"path": "a.md", "kind": "setting", "key": "owner", "draft": "x", "published": "y"}}},
		"draft.revert":     map[string]any{"status": "reverted"},
		"draft.unschedule": map[string]any{"ok": true},
	}
	f.with(func() {
		f.answer = func(op string, _ map[string]any) (int, any, bool) { a, ok := answers[op]; return 200, a, ok }
	})
	sent := func(op string, want map[string]any) {
		t.Helper()
		list := f.requests(op)
		if got := list[len(list)-1]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s sent %v, want %v", op, got, want)
		}
	}

	both := PublishOptions{MinorCorrection: true, SkipChangeLogs: true}
	var pub result[PublishResult]
	w.PublishDraftWith("d1", both, pub.set)
	if r, err := pub.wait(t, w); err != nil || r.Status != StatusPublished {
		t.Errorf("publish = %+v, %v", r, err)
	}
	sent("draft.publish", map[string]any{"draft": "d1", "statuses": true, "minor_correction": true, "skip_change_logs": true})
	pub = result[PublishResult]{}
	w.ScheduleDraft("d1", time.Date(2027, 1, 4, 10, 0, 0, 0, time.FixedZone("x", 3600)), "h", PublishOptions{}, pub.set)
	if r, err := pub.wait(t, w); err != nil || r.Status != StatusScheduled {
		t.Errorf("schedule = %+v, %v", r, err)
	}
	sent("draft.schedule", map[string]any{"draft": "d1", "publish_at": "2027-01-04T09:00:00Z", "head": "h"})

	var synced result[SyncResult]
	w.SyncDraft("d1", nil, synced.set)
	r, err := synced.wait(t, w)
	if err != nil || r.Status != StatusConflict || len(r.Choices) != 1 {
		t.Fatalf("sync = %+v, %v", r, err)
	}
	sent("draft.sync", map[string]any{"draft": "d1"})
	r.Choices[0].Take = TakePublished
	synced = result[SyncResult]{}
	w.SyncDraft("d1", &r, synced.set)
	_, _ = synced.wait(t, w)
	sent("draft.sync", map[string]any{"draft": "d1", "head": "h", "trunk": "t",
		"choices": []any{map[string]any{"path": "a.md", "kind": "setting", "key": "owner", "take": "published"}}})

	var done result[struct{}]
	w.RevertFiles("d1", []string{"/a.md"}, func(err error) { done.set(struct{}{}, err) })
	if _, err := done.wait(t, w); err != nil {
		t.Error(err)
	}
	sent("draft.revert", map[string]any{"draft": "d1", "paths": []any{"a.md"}})
}
