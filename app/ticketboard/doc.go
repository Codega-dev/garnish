// Package ticketboard maps tickets onto a glimmer Kanban board: the
// state-name vocabulary, the four default lanes, the tone a state reads
// in, and the card decoration.
// A ticket's state is grouped by the state's name — state ids are
// per-environment data, names are stable — and a move is an ordinary
// update of stateId, driven through gqlsource.KanbanTransitionMoves.
//
// **invariant:** none — see individual exported symbols.
package ticketboard
