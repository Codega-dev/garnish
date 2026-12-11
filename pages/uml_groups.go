package pages

import (
	"regexp"
	"sort"
	"strings"

	"example.com/garnish/app/models"
)

// Table groups for the UML page filter.
//
// Groups answer "which business area is this table part of" from two
// independent signals, because no single signal covers the schema: fragment
// groups come from the server's file organization (core-auth, mci, … —
// human-curated business areas, one group per plugin fragment), and anchor
// groups come from the FK graph (hub tables plus their 1-hop neighbourhood).
// A table may belong to several groups (union show semantics); a table in no
// group lands in the "other" catch-all so the filter can never orphan one.

// tableGroup is one filterable set of tables. ID is stable across imports
// (fragment name / anchor node / "other") so the persisted hidden set and
// the chip row survive re-imports; members resolve by NodeID.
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

// anchorFanIn is the minimum inbound-FK count for a table to anchor its own
// group. Below it every table would anchor (one group per table); far above
// it only Users would.
const anchorFanIn = 3

// maxAnchorGroups caps the FK-anchor chips so a dense schema cannot crowd
// the filter row. Fragments and "other" are never capped; tables only a
// capped-out anchor would have claimed fall through to "other" instead of
// becoming unfilterable.
const maxAnchorGroups = 8

// deriveGroups computes the filter groups for one import: one group per
// non-empty fragment (sorted for determinism), one per FK hub anchor
// (anchor plus 1-hop neighbours in either direction, so membership
// overlaps), and an "other" catch-all for tables nothing claimed.
func deriveGroups(tables []models.Table, refs []models.Reference, fragments map[string][]string) []tableGroup {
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

	indeg := map[string]int{}
	neighbours := map[string]map[string]bool{}
	link := func(a, b string) {
		if neighbours[a] == nil {
			neighbours[a] = map[string]bool{}
		}
		neighbours[a][b] = true
	}
	for _, r := range refs {
		indeg[r.ToNodeID]++
		link(r.FromNodeID, r.ToNodeID)
		link(r.ToNodeID, r.FromNodeID)
	}
	var anchors []string
	for id, n := range indeg {
		if n >= anchorFanIn {
			anchors = append(anchors, id)
		}
	}
	// Highest fan-in first (the biggest hubs earn their chips), name to
	// break ties; capped so a dense schema cannot crowd the filter row.
	// Tables only a capped-out anchor would have claimed fall through to
	// "other" below instead of becoming unfilterable.
	sort.Slice(anchors, func(i, j int) bool {
		if indeg[anchors[i]] != indeg[anchors[j]] {
			return indeg[anchors[i]] > indeg[anchors[j]]
		}
		return anchors[i] < anchors[j]
	})
	if len(anchors) > maxAnchorGroups {
		anchors = anchors[:maxAnchorGroups]
	}
	nodeName := map[string]string{}
	for _, t := range tables {
		nodeName[t.NodeID] = t.Name
	}
	for _, anchor := range anchors {
		members := map[string]bool{anchor: true}
		for nb := range neighbours[anchor] {
			members[nb] = true
		}
		name := nodeName[anchor]
		if name == "" {
			name = anchor
		}
		out = append(out, tableGroup{id: "anchor:" + anchor, label: name, members: members})
		for id := range members {
			claimed[id] = true
		}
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

// visibleNodes resolves the union show semantics: a node draws iff at least
// one of its groups is not hidden.
func visibleNodes(groups []tableGroup, hidden map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, g := range groups {
		if hidden[g.id] {
			continue
		}
		for id := range g.members {
			out[id] = true
		}
	}
	return out
}
