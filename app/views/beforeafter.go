package views

import (
	"example.com/garnish/app/models"
)

// BeforeAfterType names the served-doc node a renderer stages a ticket's
// before/after pair into: the component as it is beside the component with
// the ticket's proposed fix applied, so the reviewer compares rather than
// imagines. The renderer builds both sides from the scope row on every
// arrival and clears them with the scopes; a ticket with no linked fix
// stages the before side with a note instead of an empty pair.
const BeforeAfterType = "BeforeAfter"

// BeforeAfterColumns lists the record columns the BeforeAfter nodes inside
// scope (or scope itself) read — the row's component column, the bug's data
// side-channel (holding data.evidence and data.patch), and the bug's state
// (its id and name, deciding the offered actions) — so a fetching scope
// carries them in its projection. A doc with no BeforeAfter nodes yields
// nothing.
func BeforeAfterColumns(doc *Doc, scope string) []string {
	if doc == nil || scope == "" {
		return nil
	}
	sub, ok := findNode(doc.Root, scope)
	if !ok {
		return nil
	}
	found := false
	var walk func(n models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if n.Type == BeforeAfterType {
			found = true
			return
		}
		for i := range n.Children {
			walk(n.Children[i])
		}
	}
	walk(sub)
	if !found {
		return nil
	}
	return []string{"component", "data", "stateId", "state.name"}
}
