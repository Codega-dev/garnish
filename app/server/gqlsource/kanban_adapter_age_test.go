package gqlsource

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// ageTestNow is the fixed clock the age tests pin the adapter to, so no
// case depends on the wall clock.
var ageTestNow = time.Date(2026, time.November, 27, 15, 4, 0, 0, time.UTC)

// ageTestRow builds an adapter-test row holding state with the given age
// text; an empty age leaves the field out of the record entirely.
func ageTestRow(id, title, state, age string) data.Row {
	r := kanbanTestRow(id, title, state, "s-"+state, "bugs")
	if age != "" {
		r.Record["updatedAt"] = age
	}
	return r
}

// ageTestAdapter binds an adapter over rows with the age field installed
// and the fixed clock pinned.
func ageTestAdapter(t *testing.T, rows []data.Row) *KanbanAdapter {
	t.Helper()
	fake := newKanbanFakeSource(rows)
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	a.SetAgeField("updatedAt")
	a.Now = func() time.Time { return ageTestNow }
	return a
}

func ageText(t time.Time) string { return t.Format(time.RFC3339) }

// TestKanbanAdapterAgeCapsServeOnlyRecentCappedRows: with a fixed now, a
// capped value's old row is not served while its recent row is; an
// uncapped value's old row is served; an unparsable or empty age is
// served.
func TestKanbanAdapterAgeCapsServeOnlyRecentCappedRows(t *testing.T) {
	recent := ageText(ageTestNow.Add(-24 * time.Hour))
	old := ageText(ageTestNow.Add(-30 * 24 * time.Hour))
	a := ageTestAdapter(t, []data.Row{
		ageTestRow("r-old", "Old done", "done", old),
		ageTestRow("r-new", "New done", "done", recent),
		ageTestRow("r-doing", "Old doing", "doing", old),
		ageTestRow("r-bad", "Bad time", "done", "not-a-time"),
		ageTestRow("r-empty", "No time", "done", ""),
	})
	a.SetValueMaxAge(map[data.Key]time.Duration{"done": 14 * 24 * time.Hour})
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 4 })

	got := map[string]bool{}
	for _, k := range cardKeys(adapterCards(t, a)) {
		got[k] = true
	}
	for _, want := range []string{"r-new", "r-doing", "r-bad", "r-empty"} {
		if !got[want] {
			t.Errorf("served = %v, want %q served", got, want)
		}
	}
	if got["r-old"] {
		t.Errorf("served = %v, want the old done row hidden past its cap", got)
	}

	// Clearing the caps serves everything again.
	a.SetValueMaxAge(nil)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 5 })
	if got := adapterCards(t, a); len(got) != 5 {
		t.Errorf("after clearing caps served %d cards, want all 5", len(got))
	}

	// Record still resolves a row the caps hide.
	a.SetValueMaxAge(map[data.Key]time.Duration{"done": 14 * 24 * time.Hour})
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 4 })
	if rec, ok := a.Record("r-old"); !ok || rec["title"] != "Old done" {
		t.Errorf("Record(r-old) = %v, %v, want the held row though the caps hide it", rec, ok)
	}
}

// TestKanbanAdapterAgeCapsNeedAnAgeField: with no age field set the caps
// do nothing — every held row is served.
func TestKanbanAdapterAgeCapsNeedAnAgeField(t *testing.T) {
	old := ageText(ageTestNow.Add(-30 * 24 * time.Hour))
	fake := newKanbanFakeSource([]data.Row{ageTestRow("r-old", "Old done", "done", old)})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	a.Now = func() time.Time { return ageTestNow }
	a.SetValueMaxAge(map[data.Key]time.Duration{"done": 14 * 24 * time.Hour})
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })
	if got := adapterCards(t, a); len(got) != 1 {
		t.Errorf("without an age field served %d cards, want the held row anyway", len(got))
	}
}

// TestKanbanAdapterSetValueMaxAgeMakesNoFetch: storing caps recomputes
// the served set over the held rows — one ChangeReload for Poll — without
// paging the wrapped source again.
func TestKanbanAdapterSetValueMaxAgeMakesNoFetch(t *testing.T) {
	recent := ageText(ageTestNow.Add(-24 * time.Hour))
	fake := newKanbanFakeSource([]data.Row{ageTestRow("r-new", "New done", "done", recent)})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	a.SetAgeField("updatedAt")
	a.Now = func() time.Time { return ageTestNow }

	reloads := 0
	unsub := a.Changes().Subscribe(func(c data.Change[inputs.KanbanCard]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	pumpAdapter(t, a, func() bool { return reloads >= 1 })

	fake.mu.Lock()
	before := fake.pageCalls
	fake.mu.Unlock()
	a.SetValueMaxAge(map[data.Key]time.Duration{"done": 14 * 24 * time.Hour})
	pumpAdapter(t, a, func() bool { return reloads >= 2 })
	fake.mu.Lock()
	after := fake.pageCalls
	fake.mu.Unlock()
	if after != before {
		t.Errorf("SetValueMaxAge paged the wrapped source %d time(s), want none", after-before)
	}
	if reloads != 2 {
		t.Errorf("reloads = %d, want exactly one more reload of its own", reloads)
	}
}

// TestKanbanAdapterAgeCapsEqualIsNoOp: storing the same caps twice
// publishes no second reload.
func TestKanbanAdapterAgeCapsEqualIsNoOp(t *testing.T) {
	fake := newKanbanFakeSource([]data.Row{ageTestRow("r-new", "New done", "done", ageText(ageTestNow))})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)

	reloads := 0
	unsub := a.Changes().Subscribe(func(c data.Change[inputs.KanbanCard]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	pumpAdapter(t, a, func() bool { return reloads >= 1 })

	caps := map[data.Key]time.Duration{"done": 14 * 24 * time.Hour}
	a.SetValueMaxAge(caps)
	pumpAdapter(t, a, func() bool { return reloads >= 2 })
	a.SetValueMaxAge(map[data.Key]time.Duration{"done": 14 * 24 * time.Hour})
	a.Poll()
	a.Poll()
	if reloads != 2 {
		t.Errorf("reloads = %d after storing equal caps, want no second reload", reloads)
	}
}

// TestKanbanAdapterReprojectQueuesOneReloadWithoutFetch: Reproject queues
// exactly one ChangeReload, published on the next Poll, and pages the
// wrapped source not at all; the re-read cards follow the decorator's
// clock.
func TestKanbanAdapterReprojectQueuesOneReloadWithoutFetch(t *testing.T) {
	fake := newKanbanFakeSource([]data.Row{ageTestRow("r1", "One", "doing", ageText(ageTestNow))})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	now := ageTestNow
	a.Now = func() time.Time { return now }
	a.SetCardDecorator(func(_ map[string]any, card *inputs.KanbanCard) {
		card.Badge = a.CurrentTime().Format(time.Kitchen)
	})

	reloads := 0
	unsub := a.Changes().Subscribe(func(c data.Change[inputs.KanbanCard]) {
		if c.Kind == data.ChangeReload {
			reloads++
		}
	})
	defer unsub()
	pumpAdapter(t, a, func() bool { return reloads >= 1 })
	if got := adapterCards(t, a); len(got) != 1 || got[0].Badge != "3:04PM" {
		t.Fatalf("cards = %+v, want one card decorated at 3:04PM", got)
	}

	fake.mu.Lock()
	before := fake.pageCalls
	fake.mu.Unlock()
	now = ageTestNow.Add(time.Minute)
	a.Reproject()
	a.Poll()
	a.Poll()
	fake.mu.Lock()
	after := fake.pageCalls
	fake.mu.Unlock()
	if after != before {
		t.Errorf("Reproject paged the wrapped source %d time(s), want none", after-before)
	}
	if reloads != 2 {
		t.Errorf("reloads = %d, want exactly one more from Reproject", reloads)
	}
	if got := adapterCards(t, a); len(got) != 1 || got[0].Badge != "3:05PM" {
		t.Errorf("cards after Reproject = %+v, want the decorator re-run at 3:05PM", got)
	}
}
