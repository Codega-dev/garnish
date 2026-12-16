package ticketboard

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestCardFields_Vocabulary: Kind, State, Assignee, Parent, Changed, Tier,
// Progress and Created, in that order, keys unique, Changed, Tier and
// Progress shown by default.
func TestCardFields_Vocabulary(t *testing.T) {
	want := []inputs.KanbanCardField{
		{Key: "kind", Label: "Kind"},
		{Key: "state", Label: "State"},
		{Key: "assignee", Label: "Assignee"},
		{Key: "parent", Label: "Parent"},
		{Key: "changed", Label: "Changed", Shown: true},
		{Key: "tier", Label: "Tier", Shown: true},
		{Key: "progress", Label: "Progress", Shown: true},
		{Key: "created", Label: "Created"},
	}
	got := CardFields()
	if len(got) != len(want) {
		t.Fatalf("CardFields() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("CardFields()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestDecorateCard_FillsValuesForEpicTaskWithParent: an epic task row with
// a parent carries every field's value — the kind's label, the state's
// label in its tone, the assignee, the parent's title, and Changed and
// Created as relative times against the given now.
func TestDecorateCard_FillsValuesForEpicTaskWithParent(t *testing.T) {
	now := time.Date(2026, time.November, 27, 15, 4, 0, 0, time.UTC)
	record := map[string]any{
		"kind":      "epictasks",
		"title":     "Epic 448.2 — review the lanes",
		"state":     map[string]any{"name": "in_review", "category": "open", "stateType": "in_progress", "turn": "human"},
		"assignee":  map[string]any{"name": "Rick"},
		"parent":    map[string]any{"title": "Epic 448 — ticket board"},
		"updatedAt": now.Add(-12 * time.Minute).Format(time.RFC3339),
		"createdAt": now.Add(-3 * 24 * time.Hour).Format(time.RFC3339),
	}
	var card inputs.KanbanCard
	DecorateCard(record, &card, now, nil)
	want := []inputs.KanbanCardValue{
		{Key: "kind", Text: "Epic task"},
		{Key: "state", Text: "In Review", Tone: inputs.ToneWarning},
		{Key: "assignee", Text: "Rick"},
		{Key: "parent", Text: "Epic 448 — ticket board"},
		{Key: "changed", Text: "12m"},
		{Key: "created", Text: "3d"},
	}
	if len(card.Values) != len(want) {
		t.Fatalf("values = %+v, want %+v", card.Values, want)
	}
	for i := range want {
		if card.Values[i] != want[i] {
			t.Errorf("values[%d] = %+v, want %+v", i, card.Values[i], want[i])
		}
	}

	// A row with no parent, assignee or times leaves those texts empty.
	var bare inputs.KanbanCard
	DecorateCard(map[string]any{"kind": "plans", "updatedAt": "not-a-time"}, &bare, now, nil)
	for _, v := range bare.Values {
		if v.Key != "kind" && v.Text != "" {
			t.Errorf("bare row value %q = %q, want empty", v.Key, v.Text)
		}
	}
}

// TestRelativeTime_Table: one short unit, rounded down, with "now" under
// a minute and for a time after now.
func TestRelativeTime_Table(t *testing.T) {
	now := time.Date(2026, time.November, 27, 15, 4, 0, 0, time.UTC)
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{-5 * time.Minute, "now"},
		{0, "now"},
		{59 * time.Second, "now"},
		{time.Minute, "1m"},
		{12*time.Minute + 30*time.Second, "12m"},
		{59 * time.Minute, "59m"},
		{time.Hour, "1h"},
		{3*time.Hour + 59*time.Minute, "3h"},
		{23 * time.Hour, "23h"},
		{24 * time.Hour, "1d"},
		{2*24*time.Hour + 5*time.Hour, "2d"},
		{6 * 24 * time.Hour, "6d"},
		{7 * 24 * time.Hour, "1w"},
		{5*7*24*time.Hour + 3*24*time.Hour, "5w"},
		{60 * 7 * 24 * time.Hour, "60w"},
	}
	for _, c := range cases {
		if got := RelativeTime(now.Add(-c.ago), now); got != c.want {
			t.Errorf("RelativeTime(now-%v) = %q, want %q", c.ago, got, c.want)
		}
	}
}

// extrasWith is an Extras holding answers as a landed request leaves
// them: tiers by id and {done, total} counted children by id.
func extrasWith(tiers map[string]string, children map[string][2]int) *Extras {
	return &Extras{tiers: tiers, children: children}
}

// cardValue is the card's value for key, and whether it has one.
func cardValue(card inputs.KanbanCard, key string) (inputs.KanbanCardValue, bool) {
	for _, v := range card.Values {
		if v.Key == key {
			return v, true
		}
	}
	return inputs.KanbanCardValue{}, false
}

// TestDecorateCard_TierAndProgress: an epic task with tier mid and no
// children has Tier and no Progress; 3 of 7 children done is a 3/7
// progress value in Info; 4 of 4 is Success; a bug has neither. Tier and
// Progress sit after Changed and before Created.
func TestDecorateCard_TierAndProgress(t *testing.T) {
	now := time.Date(2026, time.November, 27, 15, 4, 0, 0, time.UTC)
	extras := extrasWith(
		map[string]string{"pt1": "mid"},
		map[string][2]int{"p1": {3, 7}, "p2": {4, 4}},
	)
	decorate := func(key, kind string) inputs.KanbanCard {
		card := inputs.KanbanCard{Key: data.Key(key)}
		DecorateCard(map[string]any{"kind": kind}, &card, now, extras)
		return card
	}

	pt := decorate("pt1", "epictasks")
	if v, ok := cardValue(pt, "tier"); !ok || v.Text != "mid" || v.HasProgress {
		t.Errorf("epic task tier = %+v (%v), want the text mid", v, ok)
	}
	if v, ok := cardValue(pt, "progress"); ok {
		t.Errorf("epic task with no children has progress %+v, want none", v)
	}
	var keys []string
	for _, v := range pt.Values {
		keys = append(keys, v.Key)
	}
	if got := strings.Join(keys, ","); got != "kind,state,assignee,parent,changed,tier,created" {
		t.Errorf("value order = %s, want tier after changed", got)
	}

	p1 := decorate("p1", "plans")
	v, ok := cardValue(p1, "progress")
	if !ok || !v.HasProgress || v.Text != "3 of 7" || v.Tone != inputs.ToneInfo || math.Abs(v.Progress-3.0/7.0) > 1e-9 {
		t.Errorf("3 of 7 progress = %+v (%v), want 3/7, \"3 of 7\", Info", v, ok)
	}
	if v, ok := cardValue(p1, "tier"); ok {
		t.Errorf("an epic has tier %+v, want none", v)
	}

	p2 := decorate("p2", "plans")
	if v, ok := cardValue(p2, "progress"); !ok || v.Text != "4 of 4" || v.Tone != inputs.ToneSuccess || v.Progress != 1 {
		t.Errorf("4 of 4 progress = %+v (%v), want 1, \"4 of 4\", Success", v, ok)
	}

	bug := decorate("b1", "bugs")
	if _, ok := cardValue(bug, "tier"); ok {
		t.Error("a bug has a tier value")
	}
	if _, ok := cardValue(bug, "progress"); ok {
		t.Error("a bug has a progress value")
	}

	// No extras at all: neither field.
	var bare inputs.KanbanCard
	bare.Key = "pt1"
	DecorateCard(map[string]any{"kind": "epictasks"}, &bare, now, nil)
	if _, ok := cardValue(bare, "tier"); ok {
		t.Error("nil extras gave a tier")
	}
}
