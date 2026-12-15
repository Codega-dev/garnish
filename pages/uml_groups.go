package pages

import (
	"regexp"
	"sort"
	"strings"

	"example.com/garnish/app/models"
)

// Table groups for the UML page filter.
//
// Groups answer "which business area is this table part of" from the
// server's file organization: fragment groups come from the fragment
// markers in the served DSL (core-auth, mci, … — human-curated business
// areas, one group per fragment). A table in no fragment lands in the
// "other" catch-all so the filter can never orphan one. Hub neighbourhoods
// are not groups — the card menu's "Show linked tables" / "Focus on this
// table" actions cover that job per table.

// tableGroup is one filterable set of tables. ID is stable across imports
// (fragment name / "other") so the persisted shown set and the chip row
// survive re-imports; members resolve by NodeID.
type tableGroup struct {
	id      string
	label   string
	members map[string]bool // NodeID set
}

// fragmentMarker matches the provenance comments the server's fragment merge
// emits ahead of each fragment (`# --- mci.dsl ---`). See the marker
// contract in omni/docs/kb/plugin-schema.md: the served text carries one
// marker per fragment, in merge order.
var fragmentMarkerRe = regexp.MustCompile(`^# --- (.+?\.dsl) ---\s*$`)

// parseFragments attributes DSL block names to the fragment whose marker
// precedes them. Blocks before the first marker (deployments mid-migration)
// collect under the "" key. Returns nil when the text carries no markers at
// all, so callers fall back to FK-only groups.
func parseFragments(dsl string) map[string][]string {
	var out map[string][]string
	current := ""
	seenMarker := false
	for _, line := range strings.Split(dsl, "\n") {
		if m := fragmentMarkerRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			current = strings.TrimSuffix(m[1], ".dsl")
			seenMarker = true
			continue
		}
		name, ok := blockName(line)
		if !ok {
			continue
		}
		if out == nil {
			out = map[string][]string{}
		}
		out[current] = append(out[current], name)
	}
	if !seenMarker {
		return nil
	}
	return out
}

// fragmentLabel humanises a fragment name for the chip row: the core-
// prefix is organisation, not meaning ("core-auth" reads as "auth").
func fragmentLabel(name string) string {
	return strings.TrimPrefix(name, "core-")
}

// deriveGroups computes the filter groups for one import: one group per
// non-empty fragment (sorted for determinism) and an "other" catch-all for
// tables no fragment claimed. refs is retained for call-site compatibility
// but no longer shapes groups — hub neighbourhoods moved to the card menu.
func deriveGroups(tables []models.Table, refs []models.Reference, fragments map[string][]string) []tableGroup {
	_ = refs
	byName := make(map[string]string, len(tables)) // table name → NodeID
	for _, t := range tables {
		byName[t.Name] = t.NodeID
	}
	var out []tableGroup
	claimed := map[string]bool{}

	fragNames := make([]string, 0, len(fragments))
	for name := range fragments {
		fragNames = append(fragNames, name)
	}
	sort.Strings(fragNames)
	for _, name := range fragNames {
		if name == "" {
			continue // pre-marker blocks: no fragment owns them; "other" claims them below
		}
		members := map[string]bool{}
		for _, tbl := range fragments[name] {
			id, ok := byName[tbl]
			if !ok {
				continue // fragment lists a block this import didn't yield; ignore
			}
			members[id] = true
			claimed[id] = true
		}
		if len(members) == 0 {
			continue
		}
		out = append(out, tableGroup{id: "frag:" + name, label: fragmentLabel(name), members: members})
	}

	var rest []string
	for _, t := range tables {
		if !claimed[t.NodeID] {
			rest = append(rest, t.NodeID)
		}
	}
	if len(rest) > 0 {
		members := make(map[string]bool, len(rest))
		for _, id := range rest {
			members[id] = true
		}
		out = append(out, tableGroup{id: "other", label: "other", members: members})
	}
	return out
}

// visibleNodes resolves the show semantics: a node draws iff a shown
// group claims it OR its NodeID is in the individually shown tables.
func visibleNodes(groups []tableGroup, shown map[string]bool, shownTables map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, g := range groups {
		if !shown[g.id] {
			continue
		}
		for id := range g.members {
			out[id] = true
		}
	}
	for id := range shownTables {
		out[id] = true
	}
	return out
}
