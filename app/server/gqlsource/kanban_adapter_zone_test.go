package gqlsource

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/predicate"
)

func TestKanbanAdapterBeforeRuleUsesLocalTime(t *testing.T) {
	prev := time.Local
	time.Local = time.FixedZone("test", -4*3600)
	defer func() { time.Local = prev }()

	rows := []data.Row{
		{Key: data.Key("early"), Record: map[string]any{"id": "early", "title": "Early", "state": "todo", "createdAt": "2026-10-15 10:00:00"}},
		{Key: data.Key("late"), Record: map[string]any{"id": "late", "title": "Late", "state": "todo", "createdAt": "2026-10-15 06:00:00"}},
	}
	src := &kanbanPlainSource{rows: rows}
	a := NewKanbanAdapter(src, boardMapping())
	defer a.Close()

	where := predicate.Node{Op: predicate.OpBefore, Ref: "createdAt", Val: "2026-10-15T12:00:00Z"}
	a.SetWhere(where)

	pumpAdapter(t, a, func() bool { return len(a.HeldRows()) == 2 })

	got := map[string]bool{}
	for _, k := range cardKeys(adapterCards(t, a)) {
		got[k] = true
	}
	// 10:00 local (-4) = 14:00 UTC, after the 12:00 UTC threshold -> excluded.
	if got["early"] {
		t.Errorf("early card served, want excluded under local reading")
	}
	// 06:00 local (-4) = 10:00 UTC, before the threshold -> served.
	if !got["late"] {
		t.Errorf("late card not served, want served under local reading")
	}
}
