package ticketboard

import (
	"testing"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// boardStates builds the mci plan and plan-task workflow states from the
// plans pipeline guide: name, ticket kind, category, state type and turn.
func boardStates() []gqlsource.WorkflowState {
	st := func(name, kind, category, typ, turn string) gqlsource.WorkflowState {
		return gqlsource.WorkflowState{Name: name, TicketKind: kind, Category: category, StateType: typ, Turn: turn}
	}
	var out []gqlsource.WorkflowState
	// PlanTask workflow (kind plantasks).
	for _, s := range [][3]string{
		{"queued", "open", "todo"}, {"preparing", "in_progress", "in_progress"},
		{"executing", "in_progress", "in_progress"}, {"checking", "in_progress", "in_progress"},
		{"judging", "in_progress", "in_progress"}, {"gating", "in_progress", "in_progress"},
		{"fixing", "in_progress", "in_progress"}, {"merging", "in_progress", "in_progress"},
		{"escalating", "in_progress", "in_progress"},
	} {
		out = append(out, st(s[0], "plantasks", s[1], s[2], "computer"))
	}
	for _, s := range [][3]string{
		{"needs_person", "open", "todo"}, {"failed", "open", "todo"},
	} {
		out = append(out, st(s[0], "plantasks", s[1], s[2], "human"))
	}
	out = append(out, st("done", "plantasks", "done", "done", "human"))
	out = append(out, st("withdrawn", "plantasks", "dropped", "dropped", "human"))
	// Plan workflow (kind devplans).
	for _, s := range [][3]string{
		{"designing", "in_progress", "in_progress"}, {"clarifying", "in_progress", "in_progress"},
		{"running", "in_progress", "in_progress"}, {"integrating", "in_progress", "in_progress"},
		{"replanning", "in_progress", "in_progress"}, {"accepting", "in_progress", "in_progress"},
		{"landing", "in_progress", "in_progress"},
	} {
		out = append(out, st(s[0], "devplans", s[1], s[2], "computer"))
	}
	for _, s := range [][3]string{
		{"answering", "open", "todo"}, {"approval", "open", "todo"}, {"asking", "open", "todo"},
	} {
		out = append(out, st(s[0], "devplans", s[1], s[2], "human"))
	}
	out = append(out, st("review", "devplans", "open", "in_progress", "human"))
	out = append(out, st("done", "devplans", "done", "done", "human"))
	out = append(out, st("withdrawn", "devplans", "dropped", "dropped", "human"))
	return out
}

func laneByKey(lanes []inputs.KanbanColumn, key string) inputs.KanbanColumn {
	for _, l := range lanes {
		if string(l.Key) == key {
			return l
		}
	}
	return inputs.KanbanColumn{}
}

func valueSet(l inputs.KanbanColumn) map[string]bool {
	out := map[string]bool{}
	for _, v := range l.Values {
		out[string(v)] = true
	}
	return out
}

// TestDefaultLanes_SortsPlanAndPlanTaskStates: the four lanes hold what
// the rule says — computer todos queued, computer in-progress working,
// open human turns needing me, done done — withdrawn in none, and a name
// shared by kinds appears once.
func TestDefaultLanes_SortsPlanAndPlanTaskStates(t *testing.T) {
	lanes := DefaultLanes(boardStates())
	if len(lanes) != 4 {
		t.Fatalf("lanes = %d, want the four default lanes", len(lanes))
	}
	if lanes[0].Key != "queued" || lanes[0].Title != "Queued" {
		t.Errorf("lane 0 = %q/%q, want queued/Queued", lanes[0].Key, lanes[0].Title)
	}
	if lanes[1].Title != "Working" || lanes[2].Title != "Needs me" || lanes[3].Title != "Done" {
		t.Errorf("titles = %q %q %q, want Working Needs me Done", lanes[1].Title, lanes[2].Title, lanes[3].Title)
	}
	for _, tc := range []struct {
		lane string
		want []string
	}{
		{"queued", []string{"queued"}},
		{"working", []string{"preparing", "executing", "checking", "judging", "gating", "fixing", "merging", "escalating", "designing", "clarifying", "running", "integrating", "replanning", "accepting", "landing"}},
		{"needs-me", []string{"needs_person", "failed", "answering", "approval", "asking", "review"}},
		{"done", []string{"done"}},
	} {
		got := valueSet(laneByKey(lanes, tc.lane))
		if len(got) != len(tc.want) {
			t.Errorf("%s = %v, want %v", tc.lane, got, tc.want)
			continue
		}
		for _, name := range tc.want {
			if !got[name] {
				t.Errorf("%s missing %q: %v", tc.lane, name, got)
			}
		}
	}
	// withdrawn is in no lane.
	for _, l := range lanes {
		for _, v := range l.Values {
			if string(v) == "withdrawn" {
				t.Errorf("withdrawn is in lane %q, want none", l.Key)
			}
		}
	}
	// done is shared by two kinds and appears once.
	n := 0
	for _, l := range lanes {
		for _, v := range l.Values {
			if string(v) == "done" {
				n++
			}
		}
	}
	if n != 1 {
		t.Errorf("done appears %d times, want once", n)
	}
	// A lane with no values is still returned, collecting nothing.
	empty := DefaultLanes(nil)
	if len(empty) != 4 {
		t.Fatalf("empty lanes = %d, want 4", len(empty))
	}
	for _, l := range empty {
		if l.Values == nil {
			t.Errorf("lane %q values is nil, want an empty non-nil list", l.Key)
		}
		if len(l.Values) != 0 {
			t.Errorf("lane %q = %v, want no values", l.Key, l.Values)
		}
	}
}

// TestDefaultLanes_DoneLaneFallsOffAfterDefaultDoneDays: only the Done
// lane caps its age — at the exported 14-day default — so old done
// tickets fall off while every other lane shows its cards indefinitely.
func TestDefaultLanes_DoneLaneFallsOffAfterDefaultDoneDays(t *testing.T) {
	if DefaultDoneDays != 14 {
		t.Errorf("DefaultDoneDays = %d, want 14", DefaultDoneDays)
	}
	lanes := DefaultLanes(boardStates())
	if len(lanes) != 4 {
		t.Fatalf("lanes = %d, want the four default lanes", len(lanes))
	}
	for _, l := range lanes {
		if string(l.Key) == "done" {
			if l.MaxAgeDays != DefaultDoneDays {
				t.Errorf("Done MaxAgeDays = %d, want DefaultDoneDays (%d)", l.MaxAgeDays, DefaultDoneDays)
			}
			continue
		}
		if l.MaxAgeDays != 0 {
			t.Errorf("lane %q caps its age at %d days, want no cap", l.Key, l.MaxAgeDays)
		}
	}
}

// TestValues_ListsDistinctNamesFirstSeen: one entry per distinct state
// name, labelled with the state's display label.
func TestValues_ListsDistinctNamesFirstSeen(t *testing.T) {
	vals := Values(boardStates())
	seen := map[string]bool{}
	for _, v := range vals {
		if seen[string(v.Key)] {
			t.Errorf("name %q appears twice", v.Key)
		}
		seen[string(v.Key)] = true
	}
	if len(vals) == 0 {
		t.Fatal("no values")
	}
	if vals[0].Key != "queued" {
		t.Errorf("first value = %q, want queued in first-seen order", vals[0].Key)
	}
	for _, v := range vals {
		if v.Label == "" {
			t.Errorf("value %q has no label", v.Key)
		}
	}
	byKey := map[data.Key]inputs.KanbanValue{}
	for _, v := range vals {
		byKey[v.Key] = v
	}
	if byKey["needs_person"].Label != "Needs Person" {
		t.Errorf("needs_person label = %q, want the state's display label", byKey["needs_person"].Label)
	}
	if byKey["done"].Label != "Done" {
		t.Errorf("done label = %q, want Done", byKey["done"].Label)
	}
}

// TestDecorateCard_SetsIconLabelAndBadge: icon and icon label come from
// the ticket's kind faces, badge from the state's label.
func TestDecorateCard_SetsIconLabelAndBadge(t *testing.T) {
	card := inputs.KanbanCard{Key: "c1", Title: "Fix it"}
	DecorateCard(map[string]any{
		"kind":  "bugs",
		"state": map[string]any{"name": "needs_person"},
	}, &card, time.Time{}, nil)
	if card.Icon != "bug_report" {
		t.Errorf("icon = %q, want the bug face", card.Icon)
	}
	if card.IconLabel != "Bug" {
		t.Errorf("icon label = %q, want the kind label", card.IconLabel)
	}
	if card.Badge != "Needs Person" {
		t.Errorf("badge = %q, want the state label", card.Badge)
	}

	// The dotted record path reads too; unknown kinds show no icon.
	dotted := inputs.KanbanCard{Key: "c2"}
	DecorateCard(map[string]any{"kind": "tasks", "state.name": "done"}, &dotted, time.Time{}, nil)
	if dotted.Icon != "task" || dotted.IconLabel != "Task" || dotted.Badge != "Done" {
		t.Errorf("dotted = %+v, want task face and Done badge", dotted)
	}
	unknown := inputs.KanbanCard{Key: "c3"}
	DecorateCard(map[string]any{"kind": "frobnicate", "state": map[string]any{"name": "open"}}, &unknown, time.Time{}, nil)
	if unknown.Icon != "" {
		t.Errorf("unknown kind icon = %q, want none", unknown.Icon)
	}
	if unknown.Badge != "Open" {
		t.Errorf("unknown kind badge = %q, want the state label anyway", unknown.Badge)
	}
}

// TestStateTone_FollowsTheLaneRule: the tone reads the default lanes'
// tests — computer todo neutral, computer in progress Info, a person's
// open turn Warning, done Success, anything else neutral — compared
// without case or surrounding space.
func TestStateTone_FollowsTheLaneRule(t *testing.T) {
	cases := []struct {
		name               string
		category, typ, who string
		want               inputs.Tone
	}{
		{"computer todo", "open", "todo", "computer", inputs.ToneNeutral},
		{"computer in progress", "in_progress", "in_progress", "computer", inputs.ToneInfo},
		{"human open", "open", "todo", "human", inputs.ToneWarning},
		{"person open in progress", "open", "in_progress", "person", inputs.ToneWarning},
		{"done", "done", "done", "human", inputs.ToneSuccess},
		{"done any turn", "done", "done", "", inputs.ToneSuccess},
		{"dropped", "dropped", "dropped", "human", inputs.ToneNeutral},
		{"no turn", "open", "todo", "", inputs.ToneNeutral},
		{"empty", "", "", "", inputs.ToneNeutral},
		{"case and space", " Open ", "TODO", " Human", inputs.ToneWarning},
	}
	for _, c := range cases {
		if got := StateTone(c.category, c.typ, c.who); got != c.want {
			t.Errorf("%s: StateTone(%q, %q, %q) = %v, want %v", c.name, c.category, c.typ, c.who, got, c.want)
		}
	}

	// Every state's tone is its default lane's tone: the two read the
	// same predicates.
	lanes := DefaultLanes(boardStates())
	for _, st := range boardStates() {
		key, ok := laneFor(st)
		got := StateTone(st.Category, st.StateType, st.Turn)
		if !ok {
			if got != inputs.ToneNeutral {
				t.Errorf("state %q is in no lane but tones %v, want neutral", st.Name, got)
			}
			continue
		}
		if lane := laneByKey(lanes, key); lane.Tone != got {
			t.Errorf("state %q tones %v, its lane %q tones %v", st.Name, got, key, lane.Tone)
		}
	}
}

// TestDefaultLanes_Tones: Queued neutral, Working Info, Needs me Warning,
// Done Success.
func TestDefaultLanes_Tones(t *testing.T) {
	lanes := DefaultLanes(boardStates())
	want := map[string]inputs.Tone{
		LaneQueued:  inputs.ToneNeutral,
		LaneWorking: inputs.ToneInfo,
		LaneNeedsMe: inputs.ToneWarning,
		LaneDone:    inputs.ToneSuccess,
	}
	if len(lanes) != len(want) {
		t.Fatalf("lanes = %d, want %d", len(lanes), len(want))
	}
	for key, tone := range want {
		if got := laneByKey(lanes, key).Tone; got != tone {
			t.Errorf("lane %q tone = %v, want %v", key, got, tone)
		}
	}
	// With no states at all the lanes still carry their tones.
	for _, l := range DefaultLanes(nil) {
		if l.Tone != want[string(l.Key)] {
			t.Errorf("empty-vocabulary lane %q tone = %v, want %v", l.Key, l.Tone, want[string(l.Key)])
		}
	}
}

// TestDecorateCard_SetsBadgeTone: the badge tone follows the state row's
// category, state type and turn; a row with no state stays neutral.
func TestDecorateCard_SetsBadgeTone(t *testing.T) {
	state := func(name, cat, typ, turn string) map[string]any {
		return map[string]any{"kind": "plantasks", "state": map[string]any{
			"name": name, "category": cat, "stateType": typ, "turn": turn,
		}}
	}
	cases := []struct {
		record map[string]any
		want   inputs.Tone
	}{
		{state("a", "open", "todo", "computer"), inputs.ToneNeutral},
		{state("b", "in_progress", "in_progress", "computer"), inputs.ToneInfo},
		{state("c", "open", "todo", "human"), inputs.ToneWarning},
		{state("d", "done", "done", "human"), inputs.ToneSuccess},
		{state("e", "dropped", "dropped", "human"), inputs.ToneNeutral},
		{map[string]any{"kind": "plantasks"}, inputs.ToneNeutral},
	}
	for i, c := range cases {
		card := inputs.KanbanCard{Key: "c"}
		DecorateCard(c.record, &card, time.Time{}, nil)
		if card.BadgeTone != c.want {
			t.Errorf("case %d: badge tone = %v, want %v", i, card.BadgeTone, c.want)
		}
	}
}
