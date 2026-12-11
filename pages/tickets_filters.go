package pages

import (
	"example.com/garnish/app/server/gqlsource"
)

// This file is the tickets queue's inclusion filter: the tree lists only
// tickets sitting in an open-category state — the human's queue, per the
// vocabulary (category open = human's, in_progress = AI's, done =
// terminal). Done terminals and AI-turn states never list; initial states
// (a detected bug, a proposed requirement, the Tests kind's tracked state)
// list because triage itself is human work — detected fires Confirm and
// Dismiss, both human edges. The ids come from the server's
// workflowStates — per-environment data, never literals — so while the
// lookup is in flight (or nothing matches) the operand reads nil and the
// clause drops under DropClause, showing everything rather than filtering
// on a guess.

// stateInclusionRead is the Read half of the tickets inclusion binding: the
// open-category state ids, or nil while the union is empty.
// bindData (tickets.glimmer.go, generated) calls it; tests call it directly
// against a httptest-backed WorkflowStateIDs.
func stateInclusionRead(states *gqlsource.WorkflowStateIDs) any {
	out := states.Matching("category", "open")
	if len(out) == 0 {
		return nil
	}
	return out
}
