package ticketboard

import (
	"strings"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// Values builds the board's vocabulary from workflow states: one entry per
// distinct state name, in first-seen order, labelled with the state's
// display label. A name shared by two kinds appears once.
func Values(states []gqlsource.WorkflowState) []inputs.KanbanValue {
	seen := map[string]bool{}
	var out []inputs.KanbanValue
	for _, st := range states {
		if st.Name == "" || seen[st.Name] {
			continue
		}
		seen[st.Name] = true
		out = append(out, inputs.KanbanValue{Key: data.Key(st.Name), Label: gqlsource.StateLabel(st.Name)})
	}
	return out
}

// Lane keys and titles for the four default lanes.
const (
	LaneQueued  = "queued"
	LaneWorking = "working"
	LaneNeedsMe = "needs-me"
	LaneDone    = "done"
)

// DefaultDoneDays is the Done lane's Days-shown cap in a fresh
// arrangement: done tickets stay on the board for this many days after
// the ticket's row last changed, then fall off. The person changes it in
// the lane editor; a saved arrangement from before caps existed has no
// cap until they set one.
const DefaultDoneDays = 14

// DefaultLanes sorts state names into four lanes — Queued, Working, Needs
// me, Done — by each name's first row: Queued when the turn is the
// computer's and the state type is todo; Working when the turn is the
// computer's and the state type is in progress; Needs me when the turn is
// a person's and the category is open; Done when the category is done. A
// name matching none (dropped states, states with no turn) is in no lane.
// A lane with no values is still returned, with an empty (non-nil) list
// so it collects nothing rather than falling back to its key.
//
// Each lane takes the tone its cards' states read in (StateTone): Queued
// neutral, Working Info, Needs me Warning, Done Success.
//
// Only the Done lane caps its age: done tickets fall off DefaultDoneDays
// after the ticket's row last changed. The lane editor offers Days shown
// on every lane, but a fresh arrangement caps Done alone.
func DefaultLanes(states []gqlsource.WorkflowState) []inputs.KanbanColumn {
	lanes := []inputs.KanbanColumn{
		{Key: LaneQueued, Title: "Queued", Values: []data.Key{}, Tone: toneFor(classQueued)},
		{Key: LaneWorking, Title: "Working", Values: []data.Key{}, Tone: toneFor(classWorking)},
		{Key: LaneNeedsMe, Title: "Needs me", Values: []data.Key{}, Tone: toneFor(classNeedsMe)},
		{Key: LaneDone, Title: "Done", Values: []data.Key{}, MaxAgeDays: DefaultDoneDays, Tone: toneFor(classDone)},
	}
	at := map[string]int{LaneQueued: 0, LaneWorking: 1, LaneNeedsMe: 2, LaneDone: 3}
	seen := map[string]bool{}
	for _, st := range states {
		if st.Name == "" || seen[st.Name] {
			continue
		}
		seen[st.Name] = true
		key, ok := laneFor(st)
		if !ok {
			continue
		}
		i := at[key]
		lanes[i].Values = append(lanes[i].Values, data.Key(st.Name))
	}
	return lanes
}

// laneFor answers which default lane a state name belongs in, from its
// first row's turn, state type and category. It reads the same predicates
// StateTone reads, through stateClassOf, so a lane and its cards' tone
// cannot drift apart.
func laneFor(st gqlsource.WorkflowState) (string, bool) {
	switch stateClassOf(st.Category, st.StateType, st.Turn) {
	case classQueued:
		return LaneQueued, true
	case classWorking:
		return LaneWorking, true
	case classNeedsMe:
		return LaneNeedsMe, true
	case classDone:
		return LaneDone, true
	}
	return "", false
}

// stateClass is the one sorting of a workflow state by its category,
// state type and turn that both the default lanes and the card tone read.
type stateClass int

const (
	classNone stateClass = iota
	classQueued
	classWorking
	classNeedsMe
	classDone
)

// stateClassOf sorts a state by its reporting columns, compared without
// case or surrounding space: the computer's todo is queued, the
// computer's in progress is working, a person's turn while open needs me,
// category done is done, and anything else is none. The cases are tried
// in that order.
func stateClassOf(category, stateType, turn string) stateClass {
	t := strings.ToLower(strings.TrimSpace(turn))
	typ := strings.ToLower(strings.TrimSpace(stateType))
	cat := strings.ToLower(strings.TrimSpace(category))
	switch {
	case t == "computer" && typ == "todo":
		return classQueued
	case t == "computer" && typ == "in_progress":
		return classWorking
	case (t == "human" || t == "person") && cat == "open":
		return classNeedsMe
	case cat == "done":
		return classDone
	}
	return classNone
}

// StateTone is the tone a state reads in, from the same category, state
// type and turn tests the default lanes sort by: the computer's todo is
// neutral, the computer's in progress is Info, a person's turn while open
// is Warning, category done is Success, and anything else is neutral.
// Nothing but a state's name tells a failed state from any other state
// waiting on a person, so a failed ticket reads Warning, not Error.
func StateTone(category, stateType, turn string) inputs.Tone {
	return toneFor(stateClassOf(category, stateType, turn))
}

// toneFor is a state class's tone; DefaultLanes gives each lane the tone
// of the class it collects.
func toneFor(c stateClass) inputs.Tone {
	switch c {
	case classWorking:
		return inputs.ToneInfo
	case classNeedsMe:
		return inputs.ToneWarning
	case classDone:
		return inputs.ToneSuccess
	}
	return inputs.ToneNeutral
}

// DecorateCard finishes a projected board card from the ticket's kind and
// state: Icon and IconLabel from the kind's faces, Badge from the state's
// label, and BadgeTone from the state's category, state type and turn
// (StateTone over state.category, state.stateType and state.turn). It
// complements ProjectKanbanCard through the adapter's
// SetCardDecorator: plain field reads come from the mapping, and this
// resolves what no field holds. A row with no kind reads as a ticket; a
// row with no state leaves the badge empty and neutral. Values carries the
// row's value for every card field (CardValues), its relative times read
// against now and its tier and progress from extras by the card's key
// (nil extras gives neither).
func DecorateCard(record map[string]any, card *inputs.KanbanCard, now time.Time, extras *Extras) {
	kind := tickets.NormalizeKind(record)
	card.IconLabel = tickets.KindLabel(kind)
	card.Icon = kindIcon(kind)
	if state := tickets.NormalizeState(record); state != "" {
		card.Badge = gqlsource.StateLabel(state)
		card.BadgeTone = StateTone(
			gqlsource.FormatRecordValue(record, "state.category"),
			gqlsource.FormatRecordValue(record, "state.stateType"),
			gqlsource.FormatRecordValue(record, "state.turn"),
		)
	}
	card.Values = CardValues(string(card.Key), record, now, extras)
}

// kindIcons maps a storage slug to its theme icon name. It mirrors
// app/tickets' kind faces (KindFaces), which owns the list; unknown kinds
// show no icon.
var kindIcons = func() map[string]string {
	out := map[string]string{}
	for _, f := range tickets.KindFaces() {
		out[f.Kind] = f.Icon
	}
	return out
}()

// kindIcon is the theme icon name for a storage slug, or "" when the kind
// has none.
func kindIcon(kind string) string {
	return kindIcons[strings.ToLower(strings.TrimSpace(kind))]
}
