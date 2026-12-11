package models

// BoardSpec is the board half of a Dataset: which record fields feed a
// KanbanCard's slots, and whether card moves persist. It mirrors
// inputs.KanbanCardMapping so the designer edits exactly what the runtime
// projects — there is no translation step to get out of step with itself.
//
// Lanes live beside the spec (Dataset.BoardLanes, the board counterpart of
// ChartLayers): the lane set is authored independently of the slot mapping —
// derived from the lane-key field's values or hand-listed — while the spec
// names the fields.
//
// The widget stays ticket-agnostic by construction: lanes are data values
// (or explicit keys), never workflow-state assumptions, and move persistence
// writes the lane-key field back through a generic update.
type BoardSpec struct {
	// TitleField names the record field a card's headline reads. The one
	// slot a board cannot do without.
	TitleField string
	// BadgeField names the record field a card's badge reads. Empty hides it.
	BadgeField string
	// LabelsField names the record field a card's label chips read — a
	// list-valued field, or a single value read as one chip. Empty hides them.
	LabelsField string
	// AssigneesField names the record field a card's assignee avatars read.
	// Empty hides them.
	AssigneesField string
	// ColumnField names the record field whose value routes a card into a
	// lane: the card lands in the lane whose key equals the value. Empty
	// means an unroutable board (cards render in no lane per the board
	// invariant) — the Lanes step refuses to finish one.
	ColumnField string
	// Move selects what a drop does: local permutes with no persistence;
	// save writes ColumnField back through an update mutation
	// (fire-and-reconcile: a denied write never echoes, so the card stays
	// put); method calls the named page method with the card key and the new
	// lane key, which owns persistence itself; none disables card drags.
	Move BoardMoveKind
	// MoveMethod names the page method a method move calls. Only for
	// MoveMethod; empty elsewhere.
	MoveMethod string
}

// BoardMoveKind names what a board drop does.
type BoardMoveKind string

const (
	// BoardMoveLocal permutes drops with no persistence.
	BoardMoveLocal BoardMoveKind = "local"
	// BoardMoveSave writes the lane-key field back through an update.
	BoardMoveSave BoardMoveKind = "save"
	// BoardMoveMethod calls the named page method with key and lane key.
	BoardMoveMethod BoardMoveKind = "method"
	// BoardMoveNone disables card drags: the board emits SetMovable(false)
	// and no move source, so nothing accepts a card.
	BoardMoveNone BoardMoveKind = "none"
)

//go:generate go run github.com/ricochet2200/glimmer/cmd/genfieldcodec -type BoardLane -out boardlane_fields_gen.go

// BoardLane is one authored lane: the key a card's lane-key value matches,
// the title the header shows, and an optional WIP cap (0 = uncapped).
type BoardLane struct {
	Key      string
	Title    string
	WipLimit int
}

// BoardFields returns the record fields the board query projects, deduped.
// The mirror of ItemFields for the lane-grouped path. Card identity rides
// the row key (the record "id", as for every other rows flow), so no key
// field is projected.
func (s BoardSpec) BoardFields() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range []string{s.TitleField, s.BadgeField, s.LabelsField, s.AssigneesField, s.ColumnField} {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}
