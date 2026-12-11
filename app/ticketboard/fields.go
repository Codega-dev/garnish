package ticketboard

import (
	"strconv"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/inputs"
)

// Card field keys: the ticket board's card-field vocabulary (CardFields).
const (
	FieldKind     = "kind"
	FieldState    = "state"
	FieldAssignee = "assignee"
	FieldParent   = "parent"
	FieldChanged  = "changed"
	FieldTier     = "tier"
	FieldProgress = "progress"
	FieldCreated  = "created"
)

// CardFields is the ticket board's card-field vocabulary, in the order a
// card shows them: Kind, State, Assignee, Parent, Changed, Tier, Progress
// and Created. Changed, Tier and Progress show until the person chooses
// otherwise. Changed is the time since the ticket's row last changed
// (updatedAt), not the time the ticket has spent in its current state.
// Tier and Progress come from the board's Extras, not the ticket row.
func CardFields() []inputs.KanbanCardField {
	return []inputs.KanbanCardField{
		{Key: FieldKind, Label: "Kind"},
		{Key: FieldState, Label: "State"},
		{Key: FieldAssignee, Label: "Assignee"},
		{Key: FieldParent, Label: "Parent"},
		{Key: FieldChanged, Label: "Changed", Shown: true},
		{Key: FieldTier, Label: "Tier", Shown: true},
		{Key: FieldProgress, Label: "Progress", Shown: true},
		{Key: FieldCreated, Label: "Created"},
	}
}

// CardValues reads a ticket row's value for every field CardFields
// declares: the kind's label, the state's label in the state's tone
// (StateTone), the assignee's name, the parent's title, and Changed and
// Created as short relative times (RelativeTime) from updatedAt and
// createdAt against now. A field the row has nothing for carries empty
// text, which shows nothing.
//
// Tier and Progress are read from extras for the ticket id: Tier's text
// is the tier word; Progress carries HasProgress, the fraction of counted
// children done, the text "n of m", and the Success tone when every
// counted child is done (Info otherwise). A ticket with no tier, or no
// counted children, has no value for that field at all, and a nil extras
// gives neither.
func CardValues(id string, record map[string]any, now time.Time, extras *Extras) []inputs.KanbanCardValue {
	kind := tickets.NormalizeKind(record)
	vals := []inputs.KanbanCardValue{
		{Key: FieldKind, Text: tickets.KindLabel(kind)},
	}
	state := inputs.KanbanCardValue{Key: FieldState}
	if name := tickets.NormalizeState(record); name != "" {
		state.Text = gqlsource.StateLabel(name)
		state.Tone = StateTone(
			gqlsource.FormatRecordValue(record, "state.category"),
			gqlsource.FormatRecordValue(record, "state.stateType"),
			gqlsource.FormatRecordValue(record, "state.turn"),
		)
	}
	vals = append(vals,
		state,
		inputs.KanbanCardValue{Key: FieldAssignee, Text: gqlsource.FormatRecordValue(record, "assignee.name")},
		inputs.KanbanCardValue{Key: FieldParent, Text: gqlsource.FormatRecordValue(record, "parent.title")},
		inputs.KanbanCardValue{Key: FieldChanged, Text: relativeField(record, "updatedAt", now)},
	)
	if tier := extras.Tier(id); tier != "" {
		vals = append(vals, inputs.KanbanCardValue{Key: FieldTier, Text: tier})
	}
	if done, total, ok := extras.Children(id); ok {
		tone := inputs.ToneInfo
		if done == total {
			tone = inputs.ToneSuccess
		}
		vals = append(vals, inputs.KanbanCardValue{
			Key:         FieldProgress,
			Text:        strconv.Itoa(done) + " of " + strconv.Itoa(total),
			Tone:        tone,
			Progress:    float64(done) / float64(total),
			HasProgress: true,
		})
	}
	vals = append(vals, inputs.KanbanCardValue{Key: FieldCreated, Text: relativeField(record, "createdAt", now)})
	return vals
}

// relativeField is RelativeTime over a record's timestamp text, or "" when
// the field is empty or does not parse as RFC 3339.
func relativeField(record map[string]any, field string, now time.Time) string {
	raw := gqlsource.FormatRecordValue(record, field)
	if raw == "" {
		return ""
	}
	ts, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return RelativeTime(ts, now)
}

// RelativeTime is how long before now t was, in one short unit, rounded
// down: "now" under a minute (and for a t after now), then "Nm" under an
// hour, "Nh" under a day, "Nd" under a week, and "Nw" from a week on.
// It reads no clock: now is the caller's.
func RelativeTime(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	case d < 7*24*time.Hour:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	default:
		return strconv.Itoa(int(d/(7*24*time.Hour))) + "w"
	}
}
