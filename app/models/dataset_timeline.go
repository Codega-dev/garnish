package models

import (
	"github.com/ricochet2200/glimmer/inputs"
)

// TimelineSpec is the event-feed half of a Dataset: which record field each
// part of a TimelineEvent reads, and the value list the mark row draws from.
// It mirrors the inputs.TimelineEvent projection so the designer edits
// exactly what the runtime projects — there is no translation step to get out
// of step with itself.
//
// The widget stays ticket-agnostic by construction: events are pure data
// (actor / action / target / title / body / time), and the mark is a value
// list, never a workflow-state assumption.
type TimelineSpec struct {
	// ActorField names the record field the event's actor reads. Empty
	// omits the actor.
	ActorField string
	// ActionField names the record field the event's verb phrase reads
	// ("commented on", "moved"). Empty omits the action.
	ActionField string
	// TargetField names the record field the event's target reads
	// ("ENG-142"). Empty omits the target.
	TargetField string
	// TitleField names the record field the event's headline reads. Empty
	// omits the title. With ActionField, at least one of the two the feed
	// needs before it can show a line — the Bind step's Done waits on one.
	TitleField string
	// BodyField names the record field the event's body reads. Empty
	// omits the body.
	BodyField string
	// TimeField names the record field the event's timestamp reads. Empty
	// omits the time from the header.
	TimeField string
	// MarkField names the record field the mark row reads: the row's value
	// picks the Marks entry whose icon and tone the event draws. Empty
	// means events render without a mark.
	MarkField string
	// Marks is the value list the mark row reads: one entry per known
	// value, each pairing the value (compared case-insensitively) with the
	// icon and tone its rows draw. An entry with no icon draws the value
	// as text. Color is never authored here — a mark's colour is its tone.
	Marks []inputs.ValueIcon
}

// TimelineFields returns the record fields the timeline query projects,
// deduped. The mirror of BoardFields for the event-feed path. Event identity
// rides the row key (the record "id", as for every other rows flow), so no
// key field is projected.
func (s TimelineSpec) TimelineFields() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{s.ActorField, s.ActionField, s.TargetField, s.TitleField, s.BodyField, s.TimeField, s.MarkField} {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// HasLine reports whether the spec can show an event's line: the projection
// needs Action or Title (eventLine reads Actor, Action, Target and Title,
// and a line with neither action nor target reads only as the actor — the
// feed refuses to call that an event).
func (s TimelineSpec) HasLine() bool {
	return s.ActionField != "" || s.TitleField != ""
}
