package workflowgraph

import "strings"

// Display normalization for the workflow surface: a few stored
// kind/category values lag the standing policy, and the page reads
// through these instead of the raw columns so cards, spine, and panel
// agree. The stored rows are untouched — save-back paths never write
// kind or category — so applying the same update in the database converges
// to the same picture; until then the UI shows intent, not drift.
//
// The rules, per workflow owner:
//   - done and dropped states are human states: nothing runs in them, so
//     no handler binder, terminal icon, or computer treatment.
//   - the initial state reads as human: a person picks the ticket up.
//   - applied and fix_proposed read as in_progress: work is underway,
//     so their borders carry primary, not outline.

// DisplayKind returns the kind the UI surfaces for st.
func DisplayKind(st State) string {
	if isTerminalCategory(st.Category) {
		return "human"
	}
	if strings.EqualFold(strings.TrimSpace(st.Kind), "initial") {
		return "human"
	}
	return st.Kind
}

// DisplayCategory returns the category the UI surfaces for st.
func DisplayCategory(st State) string {
	switch strings.ToLower(strings.TrimSpace(st.Name)) {
	case "applied", "fix_proposed":
		return "in_progress"
	default:
		return st.Category
	}
}

// DisplayGraph returns a copy of g with presentation normalization applied
// to every state's kind and category: names, IDs, handlers, outcomes,
// timeouts, and edges are shared by value, so only the two display
// attributes diverge from storage.
func DisplayGraph(g Graph) Graph {
	out := Graph{Kind: g.Kind, States: make(map[string]State, len(g.States)), Edges: g.Edges}
	for id, st := range g.States {
		st.Kind = DisplayKind(st)
		st.Category = DisplayCategory(st)
		out.States[id] = st
	}
	return out
}

// isTerminalCategory reports whether category names a state nothing runs
// in: done or dropped, case-insensitively.
func isTerminalCategory(category string) bool {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "done", "dropped":
		return true
	default:
		return false
	}
}

// IsComputerKind reports whether kind names an automated state: plugin or
// computer, case-insensitively. Human, initial, and anything else read as
// manual states.
func IsComputerKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "plugin", "computer":
		return true
	default:
		return false
	}
}

// IsComputerTurn reports whether turn names an automated state:
// computer, case-insensitively. Human and anything else (including the
// empty turn of an unmigrated row) read as manual states — the
// post-kind form of IsComputerKind, which findings and validation read.
func IsComputerTurn(turn string) bool {
	return strings.EqualFold(strings.TrimSpace(turn), "computer")
}

// legacyStateKind derives the Kind mirror FetchGraph stamps on a fetched
// state: states on the computer's turn read "plugin", human's-turn "human", and
// an empty turn stays empty rather than guessing. The graph draws node
// style from category and stateType, never from this mirror.
func legacyStateKind(turn string) string {
	switch strings.ToLower(strings.TrimSpace(turn)) {
	case "computer":
		return "plugin"
	case "human":
		return "human"
	default:
		return ""
	}
}

// OutcomeTrio is the enforced handler vocabulary: the plugin library
// makes every handler return exactly one of these words.
var OutcomeTrio = []string{"success", "failure", "crash"}

// TrioWords lists trio words absent from routed (matched case-
// insensitively), in trio order — the icons a computer state's outgoing
// edges must still show so the full trio always displays. Empty when the
// routed words already cover it.
func TrioWords(routed []string) []string {
	seen := make(map[string]bool, len(routed))
	for _, w := range routed {
		seen[strings.ToLower(w)] = true
	}
	var out []string
	for _, key := range OutcomeTrio {
		if !seen[key] {
			out = append(out, key)
		}
	}
	return out
}
